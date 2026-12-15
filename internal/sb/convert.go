package sb

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/azidentity"
	"github.com/Azure/azure-sdk-for-go/sdk/messaging/azservicebus"
)

func derefString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// IsAuthError reports whether err means the token was rejected for the data
// plane, which is the trigger for the shared-key fallback.
func IsAuthError(err error) bool {
	if err == nil {
		return false
	}
	var required *azidentity.AuthenticationRequiredError
	if errors.As(err, &required) {
		return false
	}
	var respErr *azcore.ResponseError
	if errors.As(err, &respErr) && (respErr.StatusCode == 401 || respErr.StatusCode == 403) {
		return true
	}
	var sbErr *azservicebus.Error
	if errors.As(err, &sbErr) && sbErr.Code == azservicebus.CodeUnauthorizedAccess {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "unauthorized") || strings.Contains(msg, "forbidden") || strings.Contains(msg, "claims")
}

// friendlyErr unwraps the Azure error envelopes into something worth showing a
// human. The raw errors are accurate but bury the useful line under HTTP noise.
func friendlyErr(err error) error {
	if err == nil {
		return nil
	}

	var respErr *azcore.ResponseError
	if errors.As(err, &respErr) {
		switch respErr.StatusCode {
		case 401:
			return errors.New("unauthorized - access was rejected")
		case 403:
			return errors.New("forbidden - your account lacks the required role on this namespace")
		case 404:
			return errors.New("not found - the entity does not exist in this namespace")
		}
		return fmt.Errorf("service bus returned %d %s", respErr.StatusCode, respErr.ErrorCode)
	}

	var sbErr *azservicebus.Error
	if errors.As(err, &sbErr) {
		switch sbErr.Code {
		case azservicebus.CodeUnauthorizedAccess:
			return errors.New("unauthorized - access was rejected for this entity")
		case azservicebus.CodeNotFound:
			return errors.New("not found - the queue, topic or subscription does not exist")
		case azservicebus.CodeLockLost:
			return errors.New("the lock on this message expired before the operation completed")
		case azservicebus.CodeTimeout:
			return errors.New("the operation timed out")
		}
	}

	// Auth failures against the management endpoint arrive as plain strings.
	msg := err.Error()
	if strings.Contains(msg, "401") && strings.Contains(strings.ToLower(msg), "unauthorized") {
		return errors.New("unauthorized - access was rejected")
	}
	return err
}

// toMessage flattens a received message for the UI. locked reports whether the
// caller holds a settleable lock on it, which is false for anything peeked.
func toMessage(m *azservicebus.ReceivedMessage, locked bool) Message {
	out := Message{
		SequenceNumber: derefInt64(m.SequenceNumber),
		MessageID:      m.MessageID,
		CorrelationID:  derefString(m.CorrelationID),
		Subject:        derefString(m.Subject),
		ContentType:    derefString(m.ContentType),
		SessionID:      derefString(m.SessionID),
		PartitionKey:   derefString(m.PartitionKey),
		ReplyTo:        derefString(m.ReplyTo),
		ReplyToSession: derefString(m.ReplyToSessionID),
		To:             derefString(m.To),
		DeliveryCount:  m.DeliveryCount,
		EnqueuedTime:   m.EnqueuedTime,
		ExpiresAt:      m.ExpiresAt,
		ScheduledFor:   m.ScheduledEnqueueTime,
		LockedUntil:    m.LockedUntil,
		State:          messageState(m.State),
		Properties:     sanitiseProperties(m.ApplicationProperties),

		DeadLetterReason:      derefString(m.DeadLetterReason),
		DeadLetterDescription: derefString(m.DeadLetterErrorDescription),
		DeadLetterSource:      derefString(m.DeadLetterSource),

		Locked: locked,
	}

	if m.TimeToLive != nil {
		out.TimeToLive = m.TimeToLive.String()
	}
	if locked {
		out.LockToken = base64.StdEncoding.EncodeToString(m.LockToken[:])
	}

	out.BodySize = len(m.Body)
	out.Body, out.BodyKind = decodeBody(m.Body)
	if out.BodyKind == "binary" {
		out.BodyBase64 = base64.StdEncoding.EncodeToString(m.Body)
	}
	out.Raw = rawAMQP(m.RawAMQPMessage)
	return out
}

// rawAMQP renders the AMQP message as JSON. Annotation maps are keyed by AMQP
// symbols, which encoding/json cannot marshal, so their keys are stringified.
func rawAMQP(a *azservicebus.AMQPAnnotatedMessage) string {
	if a == nil {
		return ""
	}
	raw, err := json.MarshalIndent(map[string]any{
		"header":                a.Header,
		"deliveryAnnotations":   stringKeys(a.DeliveryAnnotations),
		"messageAnnotations":    stringKeys(a.MessageAnnotations),
		"properties":            a.Properties,
		"applicationProperties": a.ApplicationProperties,
		"body":                  a.Body,
		"footer":                stringKeys(a.Footer),
	}, "", "  ")
	if err != nil {
		return fmt.Sprintf("%+v", *a)
	}
	return string(raw)
}

func stringKeys(in map[any]any) map[string]any {
	if in == nil {
		return nil
	}
	out := make(map[string]any, len(in))
	for k, v := range in {
		out[fmt.Sprint(k)] = v
	}
	return out
}

// decodeBody classifies the payload so the frontend can pick a renderer without
// re-sniffing. JSON is pretty-printed here because doing it once in Go is
// cheaper than doing it per-render in the webview.
func decodeBody(body []byte) (string, string) {
	if len(body) == 0 {
		return "", "text"
	}
	if !utf8.Valid(body) {
		return "", "binary"
	}

	trimmed := strings.TrimSpace(string(body))
	if len(trimmed) > 0 && (trimmed[0] == '{' || trimmed[0] == '[') {
		var parsed any
		if err := json.Unmarshal([]byte(trimmed), &parsed); err == nil {
			if pretty, err := json.MarshalIndent(parsed, "", "  "); err == nil {
				return string(pretty), "json"
			}
		}
	}
	return string(body), "text"
}

// sanitiseProperties converts AMQP-native values that do not survive a JSON
// round-trip into printable forms, so the properties table never shows nulls
// for values that are really there.
func sanitiseProperties(in map[string]any) map[string]any {
	if in == nil {
		return map[string]any{}
	}
	out := make(map[string]any, len(in))
	for k, v := range in {
		switch typed := v.(type) {
		case []byte:
			if utf8.Valid(typed) {
				out[k] = string(typed)
			} else {
				out[k] = base64.StdEncoding.EncodeToString(typed)
			}
		case nil:
			out[k] = nil
		default:
			out[k] = v
		}
	}
	return out
}

func messageState(s azservicebus.MessageState) string {
	switch s {
	case azservicebus.MessageStateActive:
		return "active"
	case azservicebus.MessageStateDeferred:
		return "deferred"
	case azservicebus.MessageStateScheduled:
		return "scheduled"
	}
	return "active"
}

func derefInt64(i *int64) int64 {
	if i == nil {
		return 0
	}
	return *i
}
