package sb

import (
	"testing"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/messaging/azservicebus"
)

func strptr(s string) *string { return &s }

func TestReplayCopyPreservesPayloadAndRouting(t *testing.T) {
	seq := int64(99)
	ttl := 5 * time.Minute
	src := &azservicebus.ReceivedMessage{
		MessageID:             "msg-1",
		SequenceNumber:        &seq,
		Body:                  []byte(`{"order":1}`),
		ContentType:           strptr("application/json"),
		CorrelationID:         strptr("corr-1"),
		Subject:               strptr("order.created"),
		ReplyTo:               strptr("replies"),
		To:                    strptr("dest"),
		SessionID:             strptr("sess-1"),
		PartitionKey:          strptr("pk-1"),
		TimeToLive:            &ttl,
		ApplicationProperties: map[string]any{"region": "uk-south"},
	}

	out := replayCopy(src)

	if string(out.Body) != `{"order":1}` {
		t.Errorf("body changed: %s", out.Body)
	}
	if out.MessageID == nil || *out.MessageID != "msg-1" {
		t.Error("message id should carry over")
	}
	if out.Subject == nil || *out.Subject != "order.created" {
		t.Error("subject should carry over")
	}
	if out.SessionID == nil || *out.SessionID != "sess-1" {
		t.Error("session id should carry over: a sessionful entity rejects a message without one")
	}
	if out.PartitionKey == nil || *out.PartitionKey != "pk-1" {
		t.Error("partition key should carry over")
	}
	if out.ApplicationProperties["region"] != "uk-south" {
		t.Error("application properties should carry over")
	}
}

// The replayed message is genuinely new. Carrying the original's broker fields
// would misrepresent it, so the only trace kept is an explicit breadcrumb.
func TestReplayCopyRecordsProvenance(t *testing.T) {
	seq := int64(1234)
	src := &azservicebus.ReceivedMessage{
		SequenceNumber:   &seq,
		Body:             []byte("x"),
		DeadLetterReason: strptr("MaxDeliveryCountExceeded"),
		DeliveryCount:    9,
	}

	out := replayCopy(src)

	if got := out.ApplicationProperties["asbpro.replayedFromSequence"]; got != int64(1234) {
		t.Errorf("replayedFromSequence = %#v, want 1234", got)
	}
	if got := out.ApplicationProperties["asbpro.originalDeadLetterReason"]; got != "MaxDeliveryCountExceeded" {
		t.Errorf("originalDeadLetterReason = %#v", got)
	}
}

func TestReplayCopyDoesNotMutateSourceProperties(t *testing.T) {
	seq := int64(5)
	src := &azservicebus.ReceivedMessage{
		SequenceNumber:        &seq,
		Body:                  []byte("x"),
		ApplicationProperties: map[string]any{"a": 1},
	}

	replayCopy(src)

	if _, leaked := src.ApplicationProperties["asbpro.replayedFromSequence"]; leaked {
		t.Error("replayCopy must not write provenance back into the source message")
	}
	if len(src.ApplicationProperties) != 1 {
		t.Errorf("source properties were mutated: %#v", src.ApplicationProperties)
	}
}

func TestReplayCopyHandlesEmptyOptionals(t *testing.T) {
	src := &azservicebus.ReceivedMessage{Body: []byte("x")}

	out := replayCopy(src)

	if out.MessageID != nil {
		t.Error("an empty message id should stay unset so the broker assigns one")
	}
	if out.ApplicationProperties == nil {
		t.Error("application properties should always be a usable map")
	}
}

func TestSetIfPresent(t *testing.T) {
	var dst *string

	setIfPresent(&dst, "")
	if dst != nil {
		t.Error("an empty value must leave the field unset, not set it to an empty string")
	}

	setIfPresent(&dst, "value")
	if dst == nil || *dst != "value" {
		t.Errorf("dst = %#v, want \"value\"", dst)
	}
}
