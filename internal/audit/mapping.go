package audit

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"ja-service-bus-ui/internal/sb"
)

// doc is an audit document. Properties and applicationProperties are written
// from trigger metadata, so any key may be missing or oddly typed.
type doc struct {
	ID                    string         `json:"id"`
	Topic                 string         `json:"topic"`
	Month                 string         `json:"month"`
	Properties            map[string]any `json:"properties"`
	ApplicationProperties map[string]any `json:"applicationProperties"`
	BodyRaw               string         `json:"bodyRaw"`
	BodyEncoding          string         `json:"bodyEncoding"`
	BodySize              int            `json:"bodySize"`
}

func toMessage(d doc) sb.Message {
	r := reader{props: d.Properties, unparsed: map[string]any{}}
	m := sb.Message{
		SequenceNumber: r.num("sequenceNumber", "sequenceNumber"),
		MessageID:      r.str("messageId", "messageId"),
		CorrelationID:  r.str("correlationId", "correlationId"),
		Subject:        r.str("subject", "subject"),
		ContentType:    r.str("contentType", "contentType"),
		SessionID:      r.str("sessionId", "sessionId"),
		PartitionKey:   r.str("partitionKey", "partitionKey"),
		ReplyTo:        r.str("replyTo", "replyTo"),
		ReplyToSession: r.str("replyToSessionId", "replyToSessionId"),
		To:             r.str("to", "to"),
		DeliveryCount:  uint32(r.num("deliveryCount", "deliveryCount")),
		EnqueuedTime:   r.when("enqueuedTime", "enqueuedTimeUtc"),
		ExpiresAt:      r.when("expiresAt", "expiresAtUtc"),
		ScheduledFor:   r.when("scheduledEnqueueTime", "scheduledEnqueueTimeUtc"),
		TimeToLive:     r.str("timeToLive", "timeToLive"),
		Properties:     d.ApplicationProperties,
		BodySize:       d.BodySize,
		AuditID:        d.ID,
	}
	if len(r.unparsed) > 0 {
		m.Unparsed = r.unparsed
	}
	if m.SequenceNumber == 0 {
		// Ids are <sequenceNumber>-<enqueued ms>.
		m.SequenceNumber, _ = strconv.ParseInt(strings.SplitN(d.ID, "-", 2)[0], 10, 64)
	}
	switch {
	case d.BodyEncoding == "base64":
		m.BodyKind = "binary"
	case json.Valid([]byte(d.BodyRaw)):
		m.BodyKind = "json"
	default:
		m.BodyKind = "text"
	}
	if d.BodyEncoding == "base64" {
		m.BodyBase64 = d.BodyRaw
	} else {
		m.Body = d.BodyRaw
	}
	return m
}

// reader reads document properties into Message fields, keeping any present
// value it cannot read under the Message field's JSON name.
type reader struct {
	props    map[string]any
	unparsed map[string]any
}

func (r reader) keep(field, key string, ok bool) {
	if v := r.props[key]; !ok && v != nil && v != "" {
		r.unparsed[field] = v
	}
}

func (r reader) str(field, key string) string {
	s, ok := str(r.props[key])
	r.keep(field, key, ok)
	return s
}

func (r reader) num(field, key string) int64 {
	n, ok := num(r.props[key])
	r.keep(field, key, ok)
	return n
}

func (r reader) when(field, key string) *time.Time {
	t := when(r.props[key])
	r.keep(field, key, t != nil)
	return t
}

func str(v any) (string, bool) {
	switch x := v.(type) {
	case string:
		return x, true
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64), true
	}
	return "", false
}

func num(v any) (int64, bool) {
	switch x := v.(type) {
	case float64:
		return int64(x), true
	case string:
		n, err := strconv.ParseInt(x, 10, 64)
		return n, err == nil
	}
	return 0, false
}

func when(v any) *time.Time {
	s, ok := v.(string)
	if !ok || s == "" {
		return nil
	}
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		// The Functions host writes *Utc properties without a zone.
		if t, err = time.Parse("2006-01-02T15:04:05.999999999", s); err != nil {
			return nil
		}
	}
	return &t
}
