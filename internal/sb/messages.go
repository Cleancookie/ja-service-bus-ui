package sb

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"sync"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/messaging/azservicebus"
)

// maxScanBatch bounds a single ReceiveMessages call. Service Bus caps a batch
// well below this in practice; the value only stops a pathological request.
const maxScanBatch = 250

// key identifies an entity including its dead-letter flag, which addresses a
// genuinely separate message store.
func (r EntityRef) key() string {
	if r.Kind == KindQueue {
		return fmt.Sprintf("%s|q:%s:%t", r.Namespace, r.Name, r.DeadLetter)
	}
	return fmt.Sprintf("%s|s:%s/%s:%t", r.Namespace, r.Topic, r.Name, r.DeadLetter)
}

// Path renders the entity the way Service Bus itself addresses it.
func (r EntityRef) Path() string {
	base := r.Name
	if r.Kind == KindSubscription {
		base = fmt.Sprintf("%s/Subscriptions/%s", r.Topic, r.Name)
	}
	if r.DeadLetter {
		base += "/$DeadLetterQueue"
	}
	return base
}

func (r EntityRef) validate() error {
	if r.Namespace == "" {
		return errors.New("no namespace selected")
	}
	if r.Name == "" {
		return errors.New("no entity selected")
	}
	if r.Kind == KindSubscription && r.Topic == "" {
		return errors.New("subscription reference is missing its topic")
	}
	return nil
}

// lockSession holds an open PeekLock receiver plus the messages it has locked.
// It exists because AMQP lock tokens are only settleable on the link that
// issued them, so the link has to outlive the call that fetched the messages.
type lockSession struct {
	mu       sync.Mutex
	receiver *azservicebus.Receiver
	held     map[int64]*azservicebus.ReceivedMessage
}

func (s *lockSession) close(ctx context.Context) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.receiver != nil {
		// Closing the link abandons everything still held, returning those
		// messages to the entity immediately.
		_ = s.receiver.Close(ctx)
		s.receiver = nil
	}
	s.held = nil
}

func (m *Manager) newReceiver(ref EntityRef, mode azservicebus.ReceiveMode) (*azservicebus.Receiver, error) {
	client, err := m.conn()
	if err != nil {
		return nil, err
	}

	opts := &azservicebus.ReceiverOptions{ReceiveMode: mode}
	if ref.DeadLetter {
		opts.SubQueue = azservicebus.SubQueueDeadLetter
	}

	if ref.Kind == KindQueue {
		return client.NewReceiverForQueue(ref.Name, opts)
	}
	return client.NewReceiverForSubscription(ref.Topic, ref.Name, opts)
}

// Peek reads a window of messages without locking or removing anything. This is
// the only genuinely non-destructive way to browse, and it is the default view.
//
// from is the sequence number to start at; pass 0 to start at the beginning of
// whatever is currently in the entity.
func (m *Manager) Peek(ctx context.Context, ref EntityRef, from int64, count int) (*PeekPage, error) {
	if err := ref.validate(); err != nil {
		return nil, err
	}
	if count <= 0 || count > maxScanBatch {
		count = 50
	}

	receiver, err := m.newReceiver(ref, azservicebus.ReceiveModePeekLock)
	if err != nil {
		return nil, friendlyErr(err)
	}
	defer func() { _ = receiver.Close(context.WithoutCancel(ctx)) }()

	opts := &azservicebus.PeekMessagesOptions{}
	if from > 0 {
		opts.FromSequenceNumber = &from
	}

	raw, err := receiver.PeekMessages(ctx, count, opts)
	if err != nil {
		return nil, friendlyErr(err)
	}

	page := &PeekPage{Messages: make([]Message, 0, len(raw))}
	for _, r := range raw {
		page.Messages = append(page.Messages, toMessage(r, false))
	}

	if len(raw) == 0 {
		page.Exhausted = true
		return page, nil
	}
	// Continue from one past the last message we saw.
	page.NextSequence = page.Messages[len(page.Messages)-1].SequenceNumber + 1
	page.Exhausted = len(raw) < count
	return page, nil
}

// Lock pulls messages into a held lock session so they can be settled. The
// messages become invisible to other consumers until settled or until the lock
// expires. This is the operation the Service Bus HTTP API calls peek-lock.
func (m *Manager) Lock(ctx context.Context, ref EntityRef, count int, waitSeconds int) (*LockedBatch, error) {
	if err := ref.validate(); err != nil {
		return nil, err
	}
	if count <= 0 || count > maxScanBatch {
		count = 10
	}
	if waitSeconds <= 0 {
		waitSeconds = 5
	}

	session, err := m.lockSessionFor(ref)
	if err != nil {
		return nil, err
	}

	recvCtx, cancel := context.WithTimeout(ctx, time.Duration(waitSeconds)*time.Second)
	defer cancel()

	session.mu.Lock()
	receiver := session.receiver
	session.mu.Unlock()
	if receiver == nil {
		return nil, errors.New("lock session was closed")
	}

	raw, err := receiver.ReceiveMessages(recvCtx, count, nil)
	if err != nil && len(raw) == 0 {
		if errors.Is(err, context.DeadlineExceeded) {
			return &LockedBatch{Messages: []Message{}, SessionID: ref.key()}, nil
		}
		return nil, friendlyErr(err)
	}

	batch := &LockedBatch{Messages: make([]Message, 0, len(raw)), SessionID: ref.key()}
	session.mu.Lock()
	for _, r := range raw {
		if r.SequenceNumber != nil {
			session.held[*r.SequenceNumber] = r
		}
		batch.Messages = append(batch.Messages, toMessage(r, true))
	}
	session.mu.Unlock()

	return batch, nil
}

func (m *Manager) lockSessionFor(ref EntityRef) (*lockSession, error) {
	k := ref.key()

	m.mu.RLock()
	existing, ok := m.locks[k]
	m.mu.RUnlock()
	if ok {
		return existing, nil
	}

	receiver, err := m.newReceiver(ref, azservicebus.ReceiveModePeekLock)
	if err != nil {
		return nil, friendlyErr(err)
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	// Another caller may have created the session while we were opening a link.
	if existing, ok := m.locks[k]; ok {
		go func() { _ = receiver.Close(context.Background()) }()
		return existing, nil
	}
	session := &lockSession{receiver: receiver, held: map[int64]*azservicebus.ReceivedMessage{}}
	m.locks[k] = session
	return session, nil
}

// HeldMessages lists what this app currently has locked for an entity.
func (m *Manager) HeldMessages(ref EntityRef) []Message {
	m.mu.RLock()
	session, ok := m.locks[ref.key()]
	m.mu.RUnlock()
	if !ok {
		return []Message{}
	}

	session.mu.Lock()
	defer session.mu.Unlock()
	out := make([]Message, 0, len(session.held))
	for _, msg := range session.held {
		out = append(out, toMessage(msg, true))
	}
	return out
}

// SettleAction names what to do with a locked message.
type SettleAction string

const (
	ActionComplete   SettleAction = "complete"
	ActionAbandon    SettleAction = "abandon"
	ActionDeadLetter SettleAction = "deadletter"
	ActionDefer      SettleAction = "defer"
)

// Settle applies an action to messages already held under lock. Each message is
// settled independently so one expired lock does not abort the rest.
func (m *Manager) Settle(ctx context.Context, ref EntityRef, sequenceNumbers []int64, action SettleAction, reason, description string) (*OpResult, error) {
	if err := ref.validate(); err != nil {
		return nil, err
	}

	m.mu.RLock()
	session, ok := m.locks[ref.key()]
	m.mu.RUnlock()
	if !ok {
		return nil, errors.New("no messages are locked for this entity")
	}

	result := &OpResult{Succeeded: []int64{}, Failed: map[string]string{}}

	for _, seq := range sequenceNumbers {
		session.mu.Lock()
		msg, held := session.held[seq]
		receiver := session.receiver
		session.mu.Unlock()

		if !held {
			result.Failed[strconv.FormatInt(seq, 10)] = "not held under lock by this app"
			continue
		}
		if receiver == nil {
			result.Failed[strconv.FormatInt(seq, 10)] = "lock session was closed"
			continue
		}

		var err error
		switch action {
		case ActionComplete:
			err = receiver.CompleteMessage(ctx, msg, nil)
		case ActionAbandon:
			err = receiver.AbandonMessage(ctx, msg, nil)
		case ActionDeadLetter:
			opts := &azservicebus.DeadLetterOptions{}
			if reason != "" {
				opts.Reason = &reason
			}
			if description != "" {
				opts.ErrorDescription = &description
			}
			err = receiver.DeadLetterMessage(ctx, msg, opts)
		case ActionDefer:
			err = receiver.DeferMessage(ctx, msg, nil)
		default:
			err = fmt.Errorf("unknown action %q", action)
		}

		if err != nil {
			result.Failed[strconv.FormatInt(seq, 10)] = friendlyErr(err).Error()
			continue
		}

		result.Succeeded = append(result.Succeeded, seq)
		session.mu.Lock()
		delete(session.held, seq)
		session.mu.Unlock()
	}

	result.Message = fmt.Sprintf("%s: %d succeeded, %d failed", action, len(result.Succeeded), len(result.Failed))
	return result, nil
}

// RenewLocks extends the lock on held messages so a long investigation does not
// silently lose the ability to settle them.
func (m *Manager) RenewLocks(ctx context.Context, ref EntityRef, sequenceNumbers []int64) (*OpResult, error) {
	if err := ref.validate(); err != nil {
		return nil, err
	}

	m.mu.RLock()
	session, ok := m.locks[ref.key()]
	m.mu.RUnlock()
	if !ok {
		return nil, errors.New("no messages are locked for this entity")
	}

	result := &OpResult{Succeeded: []int64{}, Failed: map[string]string{}}
	for _, seq := range sequenceNumbers {
		session.mu.Lock()
		msg, held := session.held[seq]
		receiver := session.receiver
		session.mu.Unlock()

		if !held || receiver == nil {
			result.Failed[strconv.FormatInt(seq, 10)] = "not held under lock by this app"
			continue
		}
		if err := receiver.RenewMessageLock(ctx, msg, nil); err != nil {
			result.Failed[strconv.FormatInt(seq, 10)] = friendlyErr(err).Error()
			continue
		}
		result.Succeeded = append(result.Succeeded, seq)
	}

	result.Message = fmt.Sprintf("renewed %d of %d locks", len(result.Succeeded), len(sequenceNumbers))
	return result, nil
}

// ReleaseLocks abandons everything held for an entity and closes the session,
// making the messages immediately visible to other consumers again.
func (m *Manager) ReleaseLocks(ctx context.Context, ref EntityRef) error {
	if err := ref.validate(); err != nil {
		return err
	}

	m.mu.Lock()
	session, ok := m.locks[ref.key()]
	delete(m.locks, ref.key())
	m.mu.Unlock()

	if !ok {
		return nil
	}
	session.close(ctx)
	return nil
}
