package audit

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"
)

func parseDoc(t *testing.T, s string) doc {
	t.Helper()
	var d doc
	if err := json.Unmarshal([]byte(s), &d); err != nil {
		t.Fatal(err)
	}
	return d
}

func TestToMessageUTF8JSON(t *testing.T) {
	m := toMessage(parseDoc(t, `{"id":"1234567-1764700000000","topic":"ordercompleted","month":"2026-12",
		"properties":{"messageId":"abc","correlationId":"xyz","enqueuedTimeUtc":"2026-12-02T18:26:40.000Z",
		"sequenceNumber":1234567,"contentType":"application/json","subject":"s","deliveryCount":2,"sessionId":"sess"},
		"applicationProperties":{"k":"v"},"bodyRaw":"{\"a\":1}","bodyEncoding":"utf8","bodySize":7}`))
	if m.MessageID != "abc" || m.CorrelationID != "xyz" || m.Subject != "s" || m.ContentType != "application/json" {
		t.Errorf("properties not mapped: %+v", m)
	}
	if m.SequenceNumber != 1234567 || m.DeliveryCount != 2 || m.SessionID != "sess" {
		t.Errorf("numbers not mapped: %+v", m)
	}
	if m.EnqueuedTime == nil || !m.EnqueuedTime.Equal(time.Date(2026, 12, 2, 18, 26, 40, 0, time.UTC)) {
		t.Errorf("enqueued = %v", m.EnqueuedTime)
	}
	if m.BodyKind != "json" || m.Body != `{"a":1}` || m.BodyBase64 != "" || m.BodySize != 7 {
		t.Errorf("body not mapped: %+v", m)
	}
	if m.Properties["k"] != "v" || m.AuditID != "1234567-1764700000000" {
		t.Errorf("props/audit ids not mapped: %+v", m)
	}
}

func TestToMessageUTF8Text(t *testing.T) {
	m := toMessage(parseDoc(t, `{"id":"1-2","properties":{},"bodyRaw":"hello","bodyEncoding":"utf8","bodySize":5}`))
	if m.BodyKind != "text" || m.Body != "hello" {
		t.Errorf("got %+v", m)
	}
}

func TestToMessageBase64(t *testing.T) {
	m := toMessage(parseDoc(t, `{"id":"1-2","properties":{},"bodyRaw":"AAEC","bodyEncoding":"base64","bodySize":3}`))
	if m.BodyKind != "binary" || m.BodyBase64 != "AAEC" || m.Body != "" {
		t.Errorf("got %+v", m)
	}
}

func TestToMessageMissingProperties(t *testing.T) {
	m := toMessage(parseDoc(t, `{"id":"987-1764700000000","bodyEncoding":"utf8"}`))
	if m.SequenceNumber != 987 {
		t.Errorf("sequence should fall back to the id prefix, got %d", m.SequenceNumber)
	}
	if m.MessageID != "" || m.EnqueuedTime != nil || m.Properties != nil {
		t.Errorf("missing fields should stay zero: %+v", m)
	}
}

func TestToMessageOddlyTypedProperties(t *testing.T) {
	m := toMessage(parseDoc(t, `{"id":"1-2","properties":{"sequenceNumber":"42","messageId":7,"enqueuedTimeUtc":"nope","subject":true,"to":""}}`))
	if m.SequenceNumber != 42 || m.MessageID != "7" || m.EnqueuedTime != nil {
		t.Errorf("got %+v", m)
	}
	want := map[string]any{"enqueuedTime": "nope", "subject": true}
	if !reflect.DeepEqual(m.Unparsed, want) {
		t.Errorf("unparsed = %v, want %v", m.Unparsed, want)
	}
}

func TestToMessageZonelessUtcTimes(t *testing.T) {
	m := toMessage(parseDoc(t, `{"id":"1-2","properties":{"enqueuedTimeUtc":"2026-12-15T11:17:45.763","expiresAtUtc":"2026-12-29T11:17:45.763"}}`))
	want := time.Date(2026, 12, 15, 11, 17, 45, 763e6, time.UTC)
	if m.EnqueuedTime == nil || !m.EnqueuedTime.Equal(want) {
		t.Errorf("enqueued: got %v, want %v", m.EnqueuedTime, want)
	}
	if m.ExpiresAt == nil {
		t.Error("expiresAt should parse")
	}
}

func TestCursorRoundTrip(t *testing.T) {
	in := cursor{Month: "2026-12", Token: `{"token":"a+b/c=="}`}
	out, err := decodeCursor(in.encode())
	if err != nil || out != in {
		t.Fatalf("got %+v, %v", out, err)
	}
	out, err = decodeCursor(cursor{Month: "2026-11"}.encode())
	if err != nil || out.Token != "" || out.Month != "2026-11" {
		t.Fatalf("got %+v, %v", out, err)
	}
}

func TestDecodeCursorRejectsGarbage(t *testing.T) {
	for _, s := range []string{"!!!", "e30", "bm90LWpzb24"} {
		if _, err := decodeCursor(s); err == nil {
			t.Errorf("%q should fail", s)
		}
	}
}

func TestPrevMonth(t *testing.T) {
	for in, want := range map[string]string{"2026-12": "2026-11", "2026-01": "2025-12", "2026-03": "2026-02"} {
		got, err := prevMonth(in)
		if err != nil || got != want {
			t.Errorf("prevMonth(%s) = %s, %v; want %s", in, got, err, want)
		}
	}
	if _, err := prevMonth("garbage"); err == nil {
		t.Error("expected error")
	}
}

func TestMonthOfUsesUTC(t *testing.T) {
	loc := time.FixedZone("x", 2*3600)
	if got := monthOf(time.Date(2026, 1, 1, 1, 0, 0, 0, loc)); got != "2025-12" {
		t.Errorf("got %s", got)
	}
}

func TestOldestMonth(t *testing.T) {
	for now, want := range map[time.Time]string{
		time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC): "2026-05",
		time.Date(2026, 3, 31, 0, 0, 0, 0, time.UTC): "2025-08",
		time.Date(2026, 7, 31, 0, 0, 0, 0, time.UTC): "2025-12",
	} {
		if got := oldestMonth(now); got != want {
			t.Errorf("oldestMonth(%s) = %s; want %s", now.Format("2006-01-02"), got, want)
		}
	}
}

func TestNextMonthFloor(t *testing.T) {
	now := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC) // floor 2026-05
	cases := []struct {
		from, next string
		ok         bool
	}{
		{"2026-12", "2026-11", true},
		{"2026-06", "2026-05", true},
		{"2026-05", "2026-04", false},
	}
	for _, c := range cases {
		next, ok, err := nextMonth(c.from, now)
		if err != nil || next != c.next || ok != c.ok {
			t.Errorf("nextMonth(%s) = %s, %v, %v; want %s, %v", c.from, next, ok, err, c.next, c.ok)
		}
	}
}

func TestNextMonthYearBoundary(t *testing.T) {
	now := time.Date(2027, 2, 10, 0, 0, 0, 0, time.UTC) // floor 2026-07
	next, ok, _ := nextMonth("2027-01", now)
	if next != "2026-12" || !ok {
		t.Errorf("got %s, %v", next, ok)
	}
	next, ok, _ = nextMonth("2026-07", now)
	if next != "2026-06" || ok {
		t.Errorf("got %s, %v", next, ok)
	}
}
