package sb

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/messaging/azservicebus"
	"github.com/Azure/azure-sdk-for-go/sdk/messaging/azservicebus/admin"
)

// ErrNotConnected is returned by every operation that needs a live namespace
// before Connect has succeeded.
var ErrNotConnected = errors.New("not connected to a Service Bus namespace")

// Manager owns the connection to one namespace and every AMQP link opened
// against it. It is safe for concurrent use: the Wails runtime calls bound
// methods from arbitrary goroutines.
type Manager struct {
	mu sync.RWMutex

	connString string
	namespace  string
	client     *azservicebus.Client
	admin      *admin.Client

	// locks holds one open PeekLock receiver per entity. Lock tokens are only
	// valid on the link that issued them, so these receivers must outlive the
	// call that created them for settlement to be possible at all.
	locks map[string]*lockSession
}

func NewManager() *Manager {
	return &Manager{locks: map[string]*lockSession{}}
}

// Connect validates the connection string by performing a real management call
// and, on success, replaces any existing connection.
func (m *Manager) Connect(ctx context.Context, connString string) (string, error) {
	connString = strings.TrimSpace(connString)
	if connString == "" {
		return "", errors.New("connection string is empty")
	}

	ns, err := namespaceFromConnString(connString)
	if err != nil {
		return "", err
	}

	client, err := azservicebus.NewClientFromConnectionString(connString, nil)
	if err != nil {
		return "", fmt.Errorf("invalid connection string: %w", err)
	}

	adminClient, err := admin.NewClientFromConnectionString(connString, nil)
	if err != nil {
		_ = client.Close(ctx)
		return "", fmt.Errorf("invalid connection string: %w", err)
	}

	// Prove the credential actually works before we report success, otherwise
	// the first failure surfaces much later and looks like a browsing bug.
	probeCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	if _, err := adminClient.GetNamespaceProperties(probeCtx, nil); err != nil {
		_ = client.Close(ctx)
		return "", fmt.Errorf("could not reach namespace %s: %w", ns, friendlyErr(err))
	}

	m.closeExisting(ctx)

	m.mu.Lock()
	m.connString = connString
	m.namespace = ns
	m.client = client
	m.admin = adminClient
	m.locks = map[string]*lockSession{}
	m.mu.Unlock()

	return ns, nil
}

// Disconnect releases every held lock and tears down the connection. Messages
// under lock become visible to other consumers again immediately.
func (m *Manager) Disconnect(ctx context.Context) {
	m.closeExisting(ctx)
	m.mu.Lock()
	m.connString, m.namespace = "", ""
	m.mu.Unlock()
}

func (m *Manager) closeExisting(ctx context.Context) {
	m.mu.Lock()
	sessions := m.locks
	client := m.client
	m.locks = map[string]*lockSession{}
	m.client, m.admin = nil, nil
	m.mu.Unlock()

	for _, s := range sessions {
		s.close(ctx)
	}
	if client != nil {
		_ = client.Close(ctx)
	}
}

func (m *Manager) Connected() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.client != nil
}

func (m *Manager) NamespaceName() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.namespace
}

func (m *Manager) clients() (*azservicebus.Client, *admin.Client, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.client == nil || m.admin == nil {
		return nil, nil, ErrNotConnected
	}
	return m.client, m.admin, nil
}

// ListNamespace walks the whole namespace: queues, topics, subscriptions, and
// the runtime counts for each. Counts come from separate "runtime properties"
// pagers, so the two sets are zipped by name.
func (m *Manager) ListNamespace(ctx context.Context) (*Namespace, error) {
	_, ac, err := m.clients()
	if err != nil {
		return nil, err
	}

	out := &Namespace{Name: m.NamespaceName(), RetrievedAt: time.Now()}

	if props, err := ac.GetNamespaceProperties(ctx, nil); err == nil {
		out.SKU = string(props.SKU)
	}

	queues, err := m.listQueues(ctx, ac)
	if err != nil {
		return nil, err
	}
	out.Queues = queues

	topics, err := m.listTopics(ctx, ac)
	if err != nil {
		return nil, err
	}
	out.Topics = topics

	return out, nil
}

func (m *Manager) listQueues(ctx context.Context, ac *admin.Client) ([]Queue, error) {
	runtime := map[string]Counts{}
	sizes := map[string]int64{}
	rp := ac.NewListQueuesRuntimePropertiesPager(nil)
	for rp.More() {
		page, err := rp.NextPage(ctx)
		if err != nil {
			return nil, fmt.Errorf("listing queue counts: %w", friendlyErr(err))
		}
		for _, q := range page.QueueRuntimeProperties {
			runtime[q.QueueName] = Counts{
				Active:      int64(q.ActiveMessageCount),
				DeadLetter:  int64(q.DeadLetterMessageCount),
				Scheduled:   int64(q.ScheduledMessageCount),
				Transferred: int64(q.TransferMessageCount),
				TransferDL:  int64(q.TransferDeadLetterMessageCount),
				Total:       q.TotalMessageCount,
			}
			sizes[q.QueueName] = q.SizeInBytes
		}
	}

	var out []Queue
	qp := ac.NewListQueuesPager(nil)
	for qp.More() {
		page, err := qp.NextPage(ctx)
		if err != nil {
			return nil, fmt.Errorf("listing queues: %w", friendlyErr(err))
		}
		for _, q := range page.Queues {
			out = append(out, Queue{
				Name:        q.QueueName,
				Status:      derefStatus(q.Status),
				Counts:      runtime[q.QueueName],
				SizeBytes:   sizes[q.QueueName],
				MaxSizeMB:   int64(derefInt32(q.MaxSizeInMegabytes)),
				Sessions:    derefBool(q.RequiresSession),
				Partition:   derefBool(q.EnablePartitioning),
				LockDur:     derefDuration(q.LockDuration),
				TTL:         derefDuration(q.DefaultMessageTimeToLive),
				MaxDelivery: derefInt32(q.MaxDeliveryCount),
			})
		}
	}
	return out, nil
}

func (m *Manager) listTopics(ctx context.Context, ac *admin.Client) ([]Topic, error) {
	topicRuntime := map[string]int64{}
	topicSize := map[string]int64{}
	trp := ac.NewListTopicsRuntimePropertiesPager(nil)
	for trp.More() {
		page, err := trp.NextPage(ctx)
		if err != nil {
			return nil, fmt.Errorf("listing topic counts: %w", friendlyErr(err))
		}
		for _, t := range page.TopicRuntimeProperties {
			topicRuntime[t.TopicName] = int64(t.ScheduledMessageCount)
			topicSize[t.TopicName] = t.SizeInBytes
		}
	}

	var out []Topic
	tp := ac.NewListTopicsPager(nil)
	for tp.More() {
		page, err := tp.NextPage(ctx)
		if err != nil {
			return nil, fmt.Errorf("listing topics: %w", friendlyErr(err))
		}
		for _, t := range page.Topics {
			topic := Topic{
				Name:           t.TopicName,
				Status:         derefStatus(t.Status),
				SizeBytes:      topicSize[t.TopicName],
				MaxSizeMB:      int64(derefInt32(t.MaxSizeInMegabytes)),
				Partition:      derefBool(t.EnablePartitioning),
				TTL:            derefDuration(t.DefaultMessageTimeToLive),
				ScheduledCount: topicRuntime[t.TopicName],
			}
			subs, err := m.listSubscriptions(ctx, ac, t.TopicName)
			if err != nil {
				return nil, err
			}
			topic.Subscriptions = subs
			out = append(out, topic)
		}
	}
	return out, nil
}

func (m *Manager) listSubscriptions(ctx context.Context, ac *admin.Client, topic string) ([]Subscription, error) {
	runtime := map[string]Counts{}
	srp := ac.NewListSubscriptionsRuntimePropertiesPager(topic, nil)
	for srp.More() {
		page, err := srp.NextPage(ctx)
		if err != nil {
			return nil, fmt.Errorf("listing subscription counts for %s: %w", topic, friendlyErr(err))
		}
		for _, s := range page.SubscriptionRuntimeProperties {
			runtime[s.SubscriptionName] = Counts{
				Active:      int64(s.ActiveMessageCount),
				DeadLetter:  int64(s.DeadLetterMessageCount),
				Transferred: int64(s.TransferMessageCount),
				TransferDL:  int64(s.TransferDeadLetterMessageCount),
				Total:       s.TotalMessageCount,
			}
		}
	}

	var out []Subscription
	sp := ac.NewListSubscriptionsPager(topic, nil)
	for sp.More() {
		page, err := sp.NextPage(ctx)
		if err != nil {
			return nil, fmt.Errorf("listing subscriptions for %s: %w", topic, friendlyErr(err))
		}
		for _, s := range page.Subscriptions {
			out = append(out, Subscription{
				Name:          s.SubscriptionName,
				Topic:         topic,
				Status:        derefStatus(s.Status),
				Counts:        runtime[s.SubscriptionName],
				Sessions:      derefBool(s.RequiresSession),
				LockDur:       derefDuration(s.LockDuration),
				TTL:           derefDuration(s.DefaultMessageTimeToLive),
				MaxDelivery:   derefInt32(s.MaxDeliveryCount),
				ForwardTo:     derefString(s.ForwardTo),
				DLOnExpiry:    derefBool(s.DeadLetteringOnMessageExpiration),
				DLOnFilterErr: derefBool(s.EnableDeadLetteringOnFilterEvaluationExceptions),
			})
		}
	}
	return out, nil
}

// ListRules returns the filters attached to a subscription. Understanding why a
// message did or did not arrive is usually a question about these.
func (m *Manager) ListRules(ctx context.Context, topic, subscription string) ([]Rule, error) {
	_, ac, err := m.clients()
	if err != nil {
		return nil, err
	}

	out := []Rule{}
	pager := ac.NewListRulesPager(topic, subscription, nil)
	for pager.More() {
		page, err := pager.NextPage(ctx)
		if err != nil {
			return nil, fmt.Errorf("listing rules: %w", friendlyErr(err))
		}
		for _, r := range page.Rules {
			rule := Rule{Name: r.Name}
			switch f := r.Filter.(type) {
			case *admin.SQLFilter:
				rule.FilterType = "sql"
				rule.SQLExpression = f.Expression
			case *admin.CorrelationFilter:
				rule.FilterType = "correlation"
				rule.CorrelationID = derefString(f.CorrelationID)
				rule.CorrelationProps = map[string]string{}
				for k, v := range f.ApplicationProperties {
					rule.CorrelationProps[k] = fmt.Sprint(v)
				}
				if f.Subject != nil {
					rule.CorrelationProps["$subject"] = *f.Subject
				}
			case *admin.TrueFilter:
				rule.FilterType = "true"
				rule.SQLExpression = "1=1"
			case *admin.FalseFilter:
				rule.FilterType = "false"
				rule.SQLExpression = "1=0"
			}
			if a, ok := r.Action.(*admin.SQLAction); ok && a != nil {
				rule.Action = a.Expression
			}
			out = append(out, rule)
		}
	}
	return out, nil
}

// namespaceFromConnString extracts the host portion so the UI has something to
// label the connection with before any call succeeds.
func namespaceFromConnString(cs string) (string, error) {
	for _, part := range strings.Split(cs, ";") {
		kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
		if len(kv) == 2 && strings.EqualFold(kv[0], "Endpoint") {
			host := strings.TrimSuffix(strings.TrimPrefix(kv[1], "sb://"), "/")
			if host == "" {
				break
			}
			return host, nil
		}
	}
	return "", errors.New("connection string has no Endpoint=sb://... component")
}
