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
	p := d.Properties
	m := sb.Message{
		SequenceNumber: num(p["sequenceNumber"]),
		MessageID:      str(p["messageId"]),
		CorrelationID:  str(p["correlationId"]),
		Subject:        str(p["subject"]),
		ContentType:    str(p["contentType"]),
		SessionID:      str(p["sessionId"]),
		PartitionKey:   str(p["partitionKey"]),
		ReplyTo:        str(p["replyTo"]),
		ReplyToSession: str(p["replyToSessionId"]),
		To:             str(p["to"]),
		DeliveryCount:  uint32(num(p["deliveryCount"])),
		EnqueuedTime:   when(p["enqueuedTimeUtc"]),
		ExpiresAt:      when(p["expiresAtUtc"]),
		ScheduledFor:   when(p["scheduledEnqueueTimeUtc"]),
		TimeToLive:     str(p["timeToLive"]),
		Properties:     d.ApplicationProperties,
		BodySize:       d.BodySize,
		AuditID:        d.ID,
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

func str(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	}
	return ""
}

func num(v any) int64 {
	switch x := v.(type) {
	case float64:
		return int64(x)
	case string:
		n, _ := strconv.ParseInt(x, 10, 64)
		return n
	}
	return 0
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
