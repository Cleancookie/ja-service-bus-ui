package sb

import (
	"errors"
	"testing"
)

func TestEntityRefPath(t *testing.T) {
	tests := []struct {
		name string
		ref  EntityRef
		want string
	}{
		{
			name: "queue",
			ref:  EntityRef{Kind: KindQueue, Name: "orders"},
			want: "orders",
		},
		{
			name: "queue dead letter",
			ref:  EntityRef{Kind: KindQueue, Name: "orders", DeadLetter: true},
			want: "orders/$DeadLetterQueue",
		},
		{
			name: "subscription",
			ref:  EntityRef{Kind: KindSubscription, Topic: "events", Name: "billing"},
			want: "events/Subscriptions/billing",
		},
		{
			name: "subscription dead letter",
			ref:  EntityRef{Kind: KindSubscription, Topic: "events", Name: "billing", DeadLetter: true},
			want: "events/Subscriptions/billing/$DeadLetterQueue",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.ref.Path(); got != tc.want {
				t.Errorf("Path() = %q, want %q", got, tc.want)
			}
		})
	}
}

// The dead-letter flag must be part of the key: a subscription and its
// dead-letter queue are separate stores, and sharing a lock session between
// them would settle messages on the wrong entity.
func TestEntityRefKeyDistinguishesDeadLetter(t *testing.T) {
	main := EntityRef{Kind: KindSubscription, Topic: "events", Name: "billing"}
	dead := EntityRef{Kind: KindSubscription, Topic: "events", Name: "billing", DeadLetter: true}

	if main.key() == dead.key() {
		t.Fatalf("main and dead-letter refs share key %q", main.key())
	}
}

func TestEntityRefKeyDistinguishesTopics(t *testing.T) {
	a := EntityRef{Kind: KindSubscription, Topic: "events", Name: "billing"}
	b := EntityRef{Kind: KindSubscription, Topic: "audit", Name: "billing"}

	if a.key() == b.key() {
		t.Fatalf("subscriptions on different topics share key %q", a.key())
	}
}

func TestEntityRefValidate(t *testing.T) {
	if err := (EntityRef{Namespace: "n", Kind: KindQueue}).validate(); err == nil {
		t.Error("expected an error for a queue ref with no name")
	}
	if err := (EntityRef{Namespace: "n", Kind: KindSubscription, Name: "sub"}).validate(); err == nil {
		t.Error("expected an error for a subscription ref with no topic")
	}
	if err := (EntityRef{Kind: KindQueue, Name: "q"}).validate(); err == nil {
		t.Error("expected an error for a ref with no namespace")
	}
	if err := (EntityRef{Namespace: "n", Kind: KindQueue, Name: "q"}).validate(); err != nil {
		t.Errorf("valid queue ref rejected: %v", err)
	}
}

func TestEntityRefKeyDistinguishesNamespaces(t *testing.T) {
	a := EntityRef{Namespace: "a.servicebus.windows.net", Kind: KindQueue, Name: "q"}
	b := EntityRef{Namespace: "b.servicebus.windows.net", Kind: KindQueue, Name: "q"}
	if a.key() == b.key() {
		t.Fatalf("same queue name in two namespaces shares key %q", a.key())
	}
}

func TestIsAuthError(t *testing.T) {
	cases := map[string]bool{
		"unauthorized - access was rejected": true,
		"forbidden - nope":                   true,
		"claims challenge required":          true,
		"timeout":                            false,
	}
	for msg, want := range cases {
		if got := IsAuthError(errors.New(msg)); got != want {
			t.Errorf("%q: got %v want %v", msg, got, want)
		}
	}
	if IsAuthError(nil) {
		t.Error("nil is not an auth error")
	}
}
