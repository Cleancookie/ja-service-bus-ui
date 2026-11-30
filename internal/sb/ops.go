package sb

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/messaging/azservicebus"
)

// ScanReport describes the collateral of a targeted operation. Finding a
// specific message means receiving the ones in front of it, and abandoning
// those increments their delivery count - which can eventually dead-letter
// them. The UI shows this so the cost is never hidden.
type ScanReport struct {
	Scanned          int   `json:"scanned"`
	Abandoned        int   `json:"abandoned"`
	TargetsFound     int   `json:"targetsFound"`
	TargetsRequested int   `json:"targetsRequested"`
	HitScanLimit     bool  `json:"hitScanLimit"`
	ElapsedMS        int64 `json:"elapsedMs"`
}

// TargetedResult pairs a settlement outcome with what the scan cost to get it.
type TargetedResult struct {
	OpResult
	Scan ScanReport `json:"scan"`
}

// DeleteBySequence removes specific messages that the user identified while
// browsing. Peeked messages carry no lock token, so the only way to settle one
// is to receive it: this walks the entity under PeekLock, completes the
// targets, and abandons everything else it had to look at.
//
// scanLimit bounds how deep it will go before giving up, because a target that
// sits behind ten thousand other messages is not worth the delivery-count
// damage of finding it.
func (m *Manager) DeleteBySequence(ctx context.Context, ref EntityRef, sequenceNumbers []int64, scanLimit int) (*TargetedResult, error) {
	return m.settleBySequence(ctx, ref, sequenceNumbers, scanLimit, ActionComplete, "", "")
}

// DeadLetterBySequence moves specific active messages to the dead-letter queue.
func (m *Manager) DeadLetterBySequence(ctx context.Context, ref EntityRef, sequenceNumbers []int64, scanLimit int, reason, description string) (*TargetedResult, error) {
	if ref.DeadLetter {
		return nil, errors.New("these messages are already in the dead-letter queue")
	}
	return m.settleBySequence(ctx, ref, sequenceNumbers, scanLimit, ActionDeadLetter, reason, description)
}

func (m *Manager) settleBySequence(ctx context.Context, ref EntityRef, sequenceNumbers []int64, scanLimit int, action SettleAction, reason, description string) (*TargetedResult, error) {
	if err := ref.validate(); err != nil {
		return nil, err
	}
	if len(sequenceNumbers) == 0 {
		return nil, errors.New("no messages selected")
	}
	if scanLimit <= 0 {
		scanLimit = 500
	}

	targets := make(map[int64]bool, len(sequenceNumbers))
	for _, s := range sequenceNumbers {
		targets[s] = true
	}

	receiver, err := m.newReceiver(ref, azservicebus.ReceiveModePeekLock)
	if err != nil {
		return nil, friendlyErr(err)
	}
	defer func() { _ = receiver.Close(context.WithoutCancel(ctx)) }()

	started := time.Now()
	result := &TargetedResult{
		OpResult: OpResult{Succeeded: []int64{}, Failed: map[string]string{}},
		Scan:     ScanReport{TargetsRequested: len(sequenceNumbers)},
	}

	remaining := len(targets)
	for result.Scan.Scanned < scanLimit && remaining > 0 {
		batchSize := min(remaining*4+10, maxScanBatch)

		recvCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		batch, err := receiver.ReceiveMessages(recvCtx, batchSize, nil)
		cancel()

		if err != nil && len(batch) == 0 {
			if errors.Is(err, context.DeadlineExceeded) {
				break // entity drained of visible messages
			}
			return nil, friendlyErr(err)
		}
		if len(batch) == 0 {
			break
		}

		for _, msg := range batch {
			result.Scan.Scanned++
			seq := derefInt64(msg.SequenceNumber)

			if !targets[seq] {
				if abandonErr := receiver.AbandonMessage(ctx, msg, nil); abandonErr == nil {
					result.Scan.Abandoned++
				}
				continue
			}

			var settleErr error
			switch action {
			case ActionComplete:
				settleErr = receiver.CompleteMessage(ctx, msg, nil)
			case ActionDeadLetter:
				opts := &azservicebus.DeadLetterOptions{}
				if reason != "" {
					opts.Reason = &reason
				}
				if description != "" {
					opts.ErrorDescription = &description
				}
				settleErr = receiver.DeadLetterMessage(ctx, msg, opts)
			default:
				settleErr = fmt.Errorf("unsupported targeted action %q", action)
			}

			delete(targets, seq)
			remaining--

			if settleErr != nil {
				result.Failed[strconv.FormatInt(seq, 10)] = friendlyErr(settleErr).Error()
				continue
			}
			result.Succeeded = append(result.Succeeded, seq)
			result.Scan.TargetsFound++
		}
	}

	result.Scan.HitScanLimit = result.Scan.Scanned >= scanLimit && remaining > 0
	result.Scan.ElapsedMS = time.Since(started).Milliseconds()

	for seq := range targets {
		result.Failed[strconv.FormatInt(seq, 10)] = "not found within the scan window - it may have been consumed already"
	}

	verb := map[SettleAction]string{ActionComplete: "deleted", ActionDeadLetter: "dead-lettered"}[action]
	result.Message = fmt.Sprintf("%s %d of %d messages (scanned %d, abandoned %d)",
		verb, len(result.Succeeded), len(sequenceNumbers), result.Scan.Scanned, result.Scan.Abandoned)
	return result, nil
}

// Purge drains an entity using ReceiveAndDelete, which settles server-side as
// messages arrive and is far faster than receive-then-complete. There is no
// undo: this is why the UI demands a typed confirmation.
//
// max caps the drain; pass 0 to drain until empty.
func (m *Manager) Purge(ctx context.Context, ref EntityRef, max int64) (*PurgeResult, error) {
	if err := ref.validate(); err != nil {
		return nil, err
	}

	receiver, err := m.newReceiver(ref, azservicebus.ReceiveModeReceiveAndDelete)
	if err != nil {
		return nil, friendlyErr(err)
	}
	defer func() { _ = receiver.Close(context.WithoutCancel(ctx)) }()

	started := time.Now()
	result := &PurgeResult{}

	for {
		if max > 0 && result.Deleted >= max {
			result.Truncated = true
			break
		}

		batchSize := maxScanBatch
		if max > 0 {
			if left := max - result.Deleted; left < int64(batchSize) {
				batchSize = int(left)
			}
		}

		recvCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		batch, err := receiver.ReceiveMessages(recvCtx, batchSize, nil)
		cancel()

		if err != nil && len(batch) == 0 {
			if errors.Is(err, context.DeadlineExceeded) {
				break // nothing left to take
			}
			return nil, friendlyErr(err)
		}
		if len(batch) == 0 {
			break
		}
		result.Deleted += int64(len(batch))

		if ctx.Err() != nil {
			result.Truncated = true
			break
		}
	}

	result.Elapsed = time.Since(started).Round(time.Millisecond).String()
	result.Message = fmt.Sprintf("purged %d messages from %s in %s", result.Deleted, ref.Path(), result.Elapsed)
	return result, nil
}

// ResubmitOptions controls where a replayed message goes and what happens to
// the original.
type ResubmitOptions struct {
	// TargetEntity is the queue or topic to send to. Empty means send back to
	// the entity the message came from, which is the usual dead-letter replay.
	TargetEntity string `json:"targetEntity"`
	// RemoveOriginal completes the source message after a successful send.
	// Leaving it false copies rather than moves.
	RemoveOriginal bool `json:"removeOriginal"`
	// ScanLimit bounds how deep the search for the source messages goes.
	ScanLimit int `json:"scanLimit"`
}

// Resubmit replays messages - the operation that makes a dead-letter queue
// useful. It receives each target under lock, sends a fresh copy to the target
// entity, and only then settles the original, so a failed send never loses the
// message.
func (m *Manager) Resubmit(ctx context.Context, ref EntityRef, sequenceNumbers []int64, opts ResubmitOptions) (*TargetedResult, error) {
	if err := ref.validate(); err != nil {
		return nil, err
	}
	if len(sequenceNumbers) == 0 {
		return nil, errors.New("no messages selected")
	}

	client, err := m.conn()
	if err != nil {
		return nil, err
	}

	target := opts.TargetEntity
	if target == "" {
		// Replaying a dead-lettered message means sending it back to the topic
		// or queue it originally arrived on, not to the dead-letter path.
		if ref.Kind == KindQueue {
			target = ref.Name
		} else {
			target = ref.Topic
		}
	}

	sender, err := client.NewSender(target, nil)
	if err != nil {
		return nil, fmt.Errorf("cannot send to %q: %w", target, friendlyErr(err))
	}
	defer func() { _ = sender.Close(context.WithoutCancel(ctx)) }()

	scanLimit := opts.ScanLimit
	if scanLimit <= 0 {
		scanLimit = 500
	}

	targets := make(map[int64]bool, len(sequenceNumbers))
	for _, s := range sequenceNumbers {
		targets[s] = true
	}

	receiver, err := m.newReceiver(ref, azservicebus.ReceiveModePeekLock)
	if err != nil {
		return nil, friendlyErr(err)
	}
	defer func() { _ = receiver.Close(context.WithoutCancel(ctx)) }()

	started := time.Now()
	result := &TargetedResult{
		OpResult: OpResult{Succeeded: []int64{}, Failed: map[string]string{}},
		Scan:     ScanReport{TargetsRequested: len(sequenceNumbers)},
	}
	remaining := len(targets)

	for result.Scan.Scanned < scanLimit && remaining > 0 {
		recvCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		batch, err := receiver.ReceiveMessages(recvCtx, min(remaining*4+10, maxScanBatch), nil)
		cancel()

		if err != nil && len(batch) == 0 {
			if errors.Is(err, context.DeadlineExceeded) {
				break
			}
			return nil, friendlyErr(err)
		}
		if len(batch) == 0 {
			break
		}

		for _, msg := range batch {
			result.Scan.Scanned++
			seq := derefInt64(msg.SequenceNumber)

			if !targets[seq] {
				if abandonErr := receiver.AbandonMessage(ctx, msg, nil); abandonErr == nil {
					result.Scan.Abandoned++
				}
				continue
			}

			delete(targets, seq)
			remaining--

			if err := sender.SendMessage(ctx, replayCopy(msg), nil); err != nil {
				// Put it back untouched rather than losing it to a failed send.
				_ = receiver.AbandonMessage(ctx, msg, nil)
				result.Failed[strconv.FormatInt(seq, 10)] = fmt.Sprintf("send to %s failed: %s", target, friendlyErr(err))
				continue
			}

			if opts.RemoveOriginal {
				if err := receiver.CompleteMessage(ctx, msg, nil); err != nil {
					result.Failed[strconv.FormatInt(seq, 10)] = fmt.Sprintf("resent, but removing the original failed: %s - it may now be duplicated", friendlyErr(err))
					continue
				}
			} else {
				_ = receiver.AbandonMessage(ctx, msg, nil)
			}

			result.Succeeded = append(result.Succeeded, seq)
			result.Scan.TargetsFound++
		}
	}

	result.Scan.HitScanLimit = result.Scan.Scanned >= scanLimit && remaining > 0
	result.Scan.ElapsedMS = time.Since(started).Milliseconds()
	for seq := range targets {
		result.Failed[strconv.FormatInt(seq, 10)] = "not found within the scan window"
	}

	mode := "copied"
	if opts.RemoveOriginal {
		mode = "moved"
	}
	result.Message = fmt.Sprintf("%s %d of %d messages to %s", mode, len(result.Succeeded), len(sequenceNumbers), target)
	return result, nil
}

// replayCopy builds a fresh message from a received one. Broker-assigned fields
// (sequence number, delivery count, dead-letter provenance) are deliberately
// dropped: the copy is a new message, and carrying them would be a lie. The
// original's identity is preserved in application properties so a replayed
// message can still be traced back.
func replayCopy(src *azservicebus.ReceivedMessage) *azservicebus.Message {
	out := &azservicebus.Message{
		Body:                  src.Body,
		ContentType:           src.ContentType,
		CorrelationID:         src.CorrelationID,
		Subject:               src.Subject,
		ReplyTo:               src.ReplyTo,
		ReplyToSessionID:      src.ReplyToSessionID,
		To:                    src.To,
		TimeToLive:            src.TimeToLive,
		ApplicationProperties: map[string]any{},
	}

	if src.MessageID != "" {
		id := src.MessageID
		out.MessageID = &id
	}
	if src.SessionID != nil {
		out.SessionID = src.SessionID
	}
	if src.PartitionKey != nil {
		out.PartitionKey = src.PartitionKey
	}

	for k, v := range src.ApplicationProperties {
		out.ApplicationProperties[k] = v
	}
	if src.SequenceNumber != nil {
		out.ApplicationProperties["asbpro.replayedFromSequence"] = *src.SequenceNumber
	}
	if src.DeadLetterReason != nil {
		out.ApplicationProperties["asbpro.originalDeadLetterReason"] = *src.DeadLetterReason
	}

	return out
}

// SendOptions describes a message composed in the UI.
type SendOptions struct {
	Namespace     string         `json:"namespace"`
	Entity        string         `json:"entity"`
	Body          string         `json:"body"`
	ContentType   string         `json:"contentType"`
	Subject       string         `json:"subject"`
	MessageID     string         `json:"messageId"`
	CorrelationID string         `json:"correlationId"`
	SessionID     string         `json:"sessionId"`
	PartitionKey  string         `json:"partitionKey"`
	Properties    map[string]any `json:"applicationProperties"`
	ScheduleFor   string         `json:"scheduleFor"` // RFC3339, empty for immediate
}

// Send publishes a message, which is what makes the app usable for reproducing
// a bug rather than only inspecting one.
func (m *Manager) Send(ctx context.Context, opts SendOptions) (string, error) {
	if opts.Namespace == "" {
		return "", errors.New("no namespace given")
	}
	if opts.Entity == "" {
		return "", errors.New("no target queue or topic given")
	}

	client, err := m.conn()
	if err != nil {
		return "", err
	}

	sender, err := client.NewSender(opts.Entity, nil)
	if err != nil {
		return "", fmt.Errorf("cannot send to %q: %w", opts.Entity, friendlyErr(err))
	}
	defer func() { _ = sender.Close(context.WithoutCancel(ctx)) }()

	msg := &azservicebus.Message{
		Body:                  []byte(opts.Body),
		ApplicationProperties: opts.Properties,
	}
	if msg.ApplicationProperties == nil {
		msg.ApplicationProperties = map[string]any{}
	}
	setIfPresent(&msg.ContentType, opts.ContentType)
	setIfPresent(&msg.Subject, opts.Subject)
	setIfPresent(&msg.MessageID, opts.MessageID)
	setIfPresent(&msg.CorrelationID, opts.CorrelationID)
	setIfPresent(&msg.SessionID, opts.SessionID)
	setIfPresent(&msg.PartitionKey, opts.PartitionKey)

	if opts.ScheduleFor != "" {
		when, err := time.Parse(time.RFC3339, opts.ScheduleFor)
		if err != nil {
			return "", fmt.Errorf("invalid schedule time %q: %w", opts.ScheduleFor, err)
		}
		msg.ScheduledEnqueueTime = &when
	}

	if err := sender.SendMessage(ctx, msg, nil); err != nil {
		return "", friendlyErr(err)
	}

	if msg.ScheduledEnqueueTime != nil {
		return fmt.Sprintf("scheduled for %s on %s", msg.ScheduledEnqueueTime.Format(time.RFC3339), opts.Entity), nil
	}
	return fmt.Sprintf("sent to %s", opts.Entity), nil
}

func setIfPresent(dst **string, value string) {
	if value == "" {
		return
	}
	v := value
	*dst = &v
}
