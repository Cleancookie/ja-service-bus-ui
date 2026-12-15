package sb

import "time"

// EntityKind distinguishes the addressable message containers in a namespace.
type EntityKind string

const (
	KindQueue        EntityKind = "queue"
	KindSubscription EntityKind = "subscription"
)

// EntityRef identifies a single browsable entity. Namespace is the FQDN
// (foo.servicebus.windows.net) that routes it to a connection. For a queue, Topic is empty
// and Name holds the queue name. For a subscription, Topic holds the topic and
// Name holds the subscription name.
//
// DeadLetter selects the entity's dead-letter sub-queue instead of its main
// path. It is part of the identity rather than an option because the two are
// genuinely different entities: they have separate sequence number spaces,
// separate counts, and a message settled in one is untouched in the other.
type EntityRef struct {
	Namespace  string     `json:"namespace"`
	Kind       EntityKind `json:"kind"`
	Topic      string     `json:"topic"`
	Name       string     `json:"name"`
	DeadLetter bool       `json:"deadLetter"`
}

// Counts is the runtime message census for an entity. Every browsable entity
// reports these, which is what lets the sidebar show depth without a peek.
type Counts struct {
	Active      int64 `json:"active"`
	DeadLetter  int64 `json:"deadLetter"`
	Scheduled   int64 `json:"scheduled"`
	Transferred int64 `json:"transferred"`
	TransferDL  int64 `json:"transferDeadLetter"`
	Total       int64 `json:"total"`
}

// Rule is a subscription filter. Only one of SQLFilter / CorrelationFilter is
// populated; TrueFilter and FalseFilter surface as a SQL filter of "1=1" / "1=0"
// which is how the service itself reports them.
type Rule struct {
	Name             string            `json:"name"`
	FilterType       string            `json:"filterType"`
	SQLExpression    string            `json:"sqlExpression"`
	CorrelationID    string            `json:"correlationId"`
	CorrelationProps map[string]string `json:"correlationProperties"`
	Action           string            `json:"action"`
}

// Message is one message flattened for the UI. Body is carried as a string
// alongside a decoding hint so the frontend never has to guess how to render
// it, and BodyBase64 preserves the exact bytes for payloads that are not text.
type Message struct {
	SequenceNumber int64          `json:"sequenceNumber"`
	MessageID      string         `json:"messageId"`
	CorrelationID  string         `json:"correlationId"`
	Subject        string         `json:"subject"`
	ContentType    string         `json:"contentType"`
	SessionID      string         `json:"sessionId"`
	PartitionKey   string         `json:"partitionKey"`
	ReplyTo        string         `json:"replyTo"`
	ReplyToSession string         `json:"replyToSessionId"`
	To             string         `json:"to"`
	DeliveryCount  uint32         `json:"deliveryCount"`
	EnqueuedTime   *time.Time     `json:"enqueuedTime"`
	ExpiresAt      *time.Time     `json:"expiresAt"`
	ScheduledFor   *time.Time     `json:"scheduledEnqueueTime"`
	LockedUntil    *time.Time     `json:"lockedUntil"`
	TimeToLive     string         `json:"timeToLive"`
	State          string         `json:"state"`
	Properties     map[string]any `json:"applicationProperties"`

	// Dead-letter provenance, populated only when browsing a DLQ.
	DeadLetterReason      string `json:"deadLetterReason"`
	DeadLetterDescription string `json:"deadLetterDescription"`
	DeadLetterSource      string `json:"deadLetterSource"`

	Body       string `json:"body"`
	BodyBase64 string `json:"bodyBase64"`
	BodyKind   string `json:"bodyKind"` // json | text | binary
	BodySize   int    `json:"bodySize"`

	// Locked reports whether this app currently holds a lock on the message,
	// meaning it can be settled. Peeked messages are never locked.
	Locked    bool   `json:"locked"`
	LockToken string `json:"lockToken"`

	// AuditID is the Cosmos audit document id; empty for live messages.
	AuditID string `json:"auditId,omitempty"`

	// Raw is the source as received: the Cosmos document for audit messages,
	// the AMQP message for live ones. A string, so big numbers keep every digit.
	Raw string `json:"raw"`
	// Unparsed holds source values that could not be read, by field JSON name.
	Unparsed map[string]any `json:"unparsed,omitempty"`
}

// PeekPage is one window into an entity, plus the cursor needed to continue.
type PeekPage struct {
	Messages []Message `json:"messages"`
	// NextSequence is the sequence number to pass as From to continue paging.
	// Zero means the end of the entity was reached.
	NextSequence int64 `json:"nextSequence"`
	Exhausted    bool  `json:"exhausted"`
}

// LockedBatch is the result of pulling messages into a lock session.
type LockedBatch struct {
	Messages  []Message `json:"messages"`
	SessionID string    `json:"lockSessionId"`
}

// OpResult reports the outcome of a settlement operation over a set of
// messages. Settlement is per-message and partial failure is normal, so this
// records both sides rather than collapsing to a single error.
type OpResult struct {
	Succeeded []int64           `json:"succeeded"`
	Failed    map[string]string `json:"failed"` // sequence number -> error
	Message   string            `json:"message"`
}

// PurgeResult reports a bulk drain.
type PurgeResult struct {
	Deleted   int64  `json:"deleted"`
	Elapsed   string `json:"elapsed"`
	Truncated bool   `json:"truncated"`
	Message   string `json:"message"`
}
