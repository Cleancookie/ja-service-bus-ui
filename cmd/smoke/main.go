// Command smoke exercises the whole Service Bus layer against a real namespace.
// It is the check the GUI cannot do for itself: send, browse, settle, and prove
// the message actually went away.
//
// It authenticates with azidentity.DefaultAzureCredential (az login, env vars,
// managed identity) and reads the namespace FQDN from ASB_NAMESPACE, optionally
// via a .env file in the repo root:
//
//	ASB_NAMESPACE=foo.servicebus.windows.net
//
//	go run ./cmd/smoke -topic alex-test-topic1 -subscription <name>
//
// Without -write it only reads, which is safe against any namespace.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"ja-service-bus-ui/internal/sb"

	"github.com/Azure/azure-sdk-for-go/sdk/azidentity"
	"github.com/joho/godotenv"
)

var failures int

func main() {
	topic := flag.String("topic", "", "topic to test against")
	subscription := flag.String("subscription", "", "subscription to browse (required with -topic)")
	queue := flag.String("queue", "", "queue to test against instead of a topic")
	write := flag.Bool("write", false, "send and then delete a test message")
	flag.Parse()

	// A real environment variable wins over the file, so a one-off run can
	// override whatever is in .env without editing it.
	if os.Getenv("ASB_NAMESPACE") == "" {
		for _, candidate := range []string{".env", "../.env", "../../.env"} {
			if err := godotenv.Load(candidate); err == nil {
				fmt.Printf("  (loaded %s)\n", candidate)
				break
			}
		}
	}

	fqdn := os.Getenv("ASB_NAMESPACE")
	if fqdn == "" {
		fmt.Fprintln(os.Stderr, "ASB_NAMESPACE is not set, and no .env file provided it.")
		fmt.Fprintln(os.Stderr, "Set it to the namespace FQDN, e.g. foo.servicebus.windows.net, and run `az login`.")
		os.Exit(2)
	}

	ref, err := targetRef(fqdn, *topic, *subscription, *queue)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	cred, err := azidentity.NewDefaultAzureCredential(nil)
	if err != nil {
		fatal("credential failed: %v", err)
	}

	m := sb.NewManager()
	defer m.Disconnect(context.Background())

	step("connect")
	if err := m.Connect(ctx, fqdn, cred); err != nil {
		fatal("connect failed: %v", err)
	}
	ok("connected to %s", fqdn)
	fmt.Printf("\n  target: %s\n\n", ref.Path())

	step("peek (non-destructive)")
	page, err := m.Peek(ctx, ref, 0, 10)
	if err != nil {
		fatal("peek failed: %v", err)
	}
	ok("%d message(s), exhausted=%v next=%d", len(page.Messages), page.Exhausted, page.NextSequence)
	for _, msg := range page.Messages {
		fmt.Printf("    seq=%-8d id=%-24s kind=%-6s dlv=%d body=%s\n",
			msg.SequenceNumber, truncate(msg.MessageID, 24), msg.BodyKind, msg.DeliveryCount, truncate(oneLine(msg.Body), 50))
	}

	step("peek is repeatable")
	again, err := m.Peek(ctx, ref, 0, 10)
	if err != nil {
		fatal("second peek failed: %v", err)
	}
	if len(again.Messages) != len(page.Messages) {
		bad("peek changed the entity: %d then %d messages", len(page.Messages), len(again.Messages))
	} else {
		ok("still %d message(s) - peek did not consume anything", len(again.Messages))
	}

	step("dead-letter queue is reachable")
	dlRef := ref
	dlRef.DeadLetter = true
	dlPage, err := m.Peek(ctx, dlRef, 0, 5)
	if err != nil {
		bad("peeking the dead-letter queue failed: %v", err)
	} else {
		ok("%d dead-lettered message(s)", len(dlPage.Messages))
	}

	if *write {
		runWriteChecks(ctx, m, ref)
	} else {
		fmt.Println("\n  (skipping send/delete checks - pass -write to run them)")
	}

	fmt.Println()
	if failures > 0 {
		fmt.Printf("FAILED: %d check(s) did not pass\n", failures)
		os.Exit(1)
	}
	fmt.Println("All checks passed.")
}

// runWriteChecks proves the full mutation path: a message that is sent must
// become visible to a peek, and must be gone after a targeted delete.
func runWriteChecks(ctx context.Context, m *sb.Manager, ref sb.EntityRef) {
	marker := fmt.Sprintf("ja-service-bus-ui-smoke-%d", time.Now().UnixNano())
	target := ref.Name
	if ref.Kind == sb.KindSubscription {
		target = ref.Topic
	}

	step("send a test message")
	msg, err := m.Send(ctx, sb.SendOptions{
		Namespace:   ref.Namespace,
		Entity:      target,
		Body:        fmt.Sprintf(`{"marker":%q,"source":"ja-service-bus-ui smoke test"}`, marker),
		ContentType: "application/json",
		Subject:     "ja-service-bus-ui.smoke",
		MessageID:   marker,
		Properties: map[string]any{
			"marker":    marker,
			"smokeTest": true,
			"attempt":   1,
		},
	})
	if err != nil {
		fatal("send failed: %v", err)
	}
	ok("%s", msg)

	step("find it by peeking")
	var found *sb.Message
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) && found == nil {
		page, err := m.Peek(ctx, ref, 0, 250)
		if err != nil {
			fatal("peek failed: %v", err)
		}
		for i := range page.Messages {
			if page.Messages[i].MessageID == marker {
				found = &page.Messages[i]
				break
			}
		}
		if found == nil {
			time.Sleep(time.Second)
		}
	}
	if found == nil {
		fatal("the sent message never appeared - if this is a topic, check the subscription has a matching filter")
	}
	ok("seq=%d body=%s", found.SequenceNumber, truncate(oneLine(found.Body), 60))

	step("application properties survived the round trip")
	checkProp(found, "marker", marker)
	checkProp(found, "smokeTest", true)
	if found.BodyKind != "json" {
		bad("body kind = %q, want json", found.BodyKind)
	} else {
		ok("body decoded as JSON and properties match")
	}

	step("delete it by sequence number")
	result, err := m.DeleteBySequence(ctx, ref, []int64{found.SequenceNumber}, 500)
	if err != nil {
		fatal("delete failed: %v", err)
	}
	if len(result.Succeeded) != 1 {
		bad("%s (failures: %v)", result.Message, result.Failed)
	} else {
		ok("%s", result.Message)
	}

	step("confirm it is gone")
	page, err := m.Peek(ctx, ref, 0, 250)
	if err != nil {
		fatal("peek failed: %v", err)
	}
	for _, msg := range page.Messages {
		if msg.MessageID == marker {
			fatal("the message is still present after delete (seq=%d)", msg.SequenceNumber)
		}
	}
	ok("the test message is no longer in the entity")

	if result.Scan.Abandoned > 0 {
		fmt.Printf("    note: %d other message(s) were abandoned to reach it, so their delivery count went up by one\n", result.Scan.Abandoned)
	}
}

func checkProp(m *sb.Message, key string, want any) {
	got, present := m.Properties[key]
	if !present {
		bad("application property %q is missing", key)
		return
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		bad("application property %q = %v, want %v", key, got, want)
	}
}

func targetRef(fqdn, topic, subscription, queue string) (sb.EntityRef, error) {
	switch {
	case queue != "":
		return sb.EntityRef{Namespace: fqdn, Kind: sb.KindQueue, Name: queue}, nil
	case topic != "" && subscription != "":
		return sb.EntityRef{Namespace: fqdn, Kind: sb.KindSubscription, Topic: topic, Name: subscription}, nil
	}
	return sb.EntityRef{}, fmt.Errorf("pass -queue, or both -topic and -subscription")
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n-1] + "…"
}

func step(name string)              { fmt.Printf("\n▸ %s\n", name) }
func ok(format string, a ...any)    { fmt.Printf("  ✓ "+format+"\n", a...) }
func bad(format string, a ...any)   { failures++; fmt.Printf("  ✗ "+format+"\n", a...) }
func fatal(format string, a ...any) { fmt.Printf("  ✗ "+format+"\n", a...); os.Exit(1) }
