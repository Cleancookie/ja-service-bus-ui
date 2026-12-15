package sb

import (
	"encoding/base64"
	"strings"
	"testing"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/messaging/azservicebus"
)

func TestDecodeBody(t *testing.T) {
	tests := []struct {
		name     string
		body     []byte
		wantKind string
		wantBody string
	}{
		{
			name:     "empty",
			body:     nil,
			wantKind: "text",
			wantBody: "",
		},
		{
			name:     "plain text",
			body:     []byte("hello"),
			wantKind: "text",
			wantBody: "hello",
		},
		{
			name:     "json object is pretty printed",
			body:     []byte(`{"a":1}`),
			wantKind: "json",
			wantBody: "{\n  \"a\": 1\n}",
		},
		{
			name:     "json array is pretty printed",
			body:     []byte(`[1,2]`),
			wantKind: "json",
			wantBody: "[\n  1,\n  2\n]",
		},
		{
			// A poison message is a real thing to look at, so broken JSON must
			// stay readable as text rather than being hidden behind an error.
			name:     "malformed json stays text",
			body:     []byte(`{"a":`),
			wantKind: "text",
			wantBody: `{"a":`,
		},
		{
			name:     "invalid utf8 is binary",
			body:     []byte{0xff, 0xfe, 0x00},
			wantKind: "binary",
			wantBody: "",
		},
		{
			// A bare number is valid JSON but rendering it as a JSON document
			// gains nothing, so only objects and arrays get the treatment.
			name:     "scalar json stays text",
			body:     []byte(`42`),
			wantKind: "text",
			wantBody: "42",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			body, kind := decodeBody(tc.body)
			if kind != tc.wantKind {
				t.Errorf("kind = %q, want %q", kind, tc.wantKind)
			}
			if body != tc.wantBody {
				t.Errorf("body = %q, want %q", body, tc.wantBody)
			}
		})
	}
}

func TestSanitiseProperties(t *testing.T) {
	got := sanitiseProperties(map[string]any{
		"text":   []byte("hello"),
		"binary": []byte{0xff, 0xfe},
		"num":    42,
		"null":   nil,
	})

	if got["text"] != "hello" {
		t.Errorf("utf8 []byte should decode to a string, got %#v", got["text"])
	}
	if got["binary"] != base64.StdEncoding.EncodeToString([]byte{0xff, 0xfe}) {
		t.Errorf("non-utf8 []byte should base64 encode, got %#v", got["binary"])
	}
	if got["num"] != 42 {
		t.Errorf("num changed: %#v", got["num"])
	}
	if v, ok := got["null"]; !ok || v != nil {
		t.Errorf("null key should survive as nil, got %#v ok=%v", v, ok)
	}
}

func TestSanitisePropertiesNilBecomesEmptyMap(t *testing.T) {
	// The frontend iterates this directly; a nil map would serialise as null
	// and force a null check at every call site.
	if got := sanitiseProperties(nil); got == nil {
		t.Fatal("expected an empty map, got nil")
	}
}

func TestToMessageUnlockedHasNoLockToken(t *testing.T) {
	seq := int64(7)
	now := time.Now()
	raw := &azservicebus.ReceivedMessage{
		MessageID:      "abc",
		SequenceNumber: &seq,
		Body:           []byte(`{"k":"v"}`),
		EnqueuedTime:   &now,
		LockToken:      [16]byte{1, 2, 3},
	}

	peeked := toMessage(raw, false)
	if peeked.Locked {
		t.Error("a peeked message must not report as locked")
	}
	if peeked.LockToken != "" {
		t.Error("a peeked message must not carry a lock token: it cannot be settled")
	}
	if peeked.SequenceNumber != 7 {
		t.Errorf("sequence number = %d, want 7", peeked.SequenceNumber)
	}
	if peeked.BodyKind != "json" {
		t.Errorf("body kind = %q, want json", peeked.BodyKind)
	}

	locked := toMessage(raw, true)
	if !locked.Locked || locked.LockToken == "" {
		t.Error("a locked message should report as locked and carry its token")
	}
}

func TestToMessageBinaryBodyKeepsBase64(t *testing.T) {
	seq := int64(1)
	raw := &azservicebus.ReceivedMessage{
		SequenceNumber: &seq,
		Body:           []byte{0xff, 0xfe, 0x01},
	}

	msg := toMessage(raw, false)
	if msg.BodyKind != "binary" {
		t.Fatalf("body kind = %q, want binary", msg.BodyKind)
	}
	if msg.BodyBase64 == "" {
		t.Error("binary bodies must keep their bytes in BodyBase64")
	}
	if msg.BodySize != 3 {
		t.Errorf("body size = %d, want 3", msg.BodySize)
	}
}

func TestToMessageRawKeepsSymbolKeyedAnnotations(t *testing.T) {
	seq := int64(1)
	msg := toMessage(&azservicebus.ReceivedMessage{
		SequenceNumber: &seq,
		RawAMQPMessage: &azservicebus.AMQPAnnotatedMessage{
			MessageAnnotations: map[any]any{"x-opt-enqueued-time": "t"},
		},
	}, false)
	if !strings.Contains(msg.Raw, `"x-opt-enqueued-time": "t"`) {
		t.Errorf("raw = %s", msg.Raw)
	}
}
