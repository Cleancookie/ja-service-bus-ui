package sb

import "testing"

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
	if err := (EntityRef{Kind: KindQueue}).validate(); err == nil {
		t.Error("expected an error for a queue ref with no name")
	}
	if err := (EntityRef{Kind: KindSubscription, Name: "sub"}).validate(); err == nil {
		t.Error("expected an error for a subscription ref with no topic")
	}
	if err := (EntityRef{Kind: KindQueue, Name: "q"}).validate(); err != nil {
		t.Errorf("valid queue ref rejected: %v", err)
	}
}

func TestNamespaceFromConnString(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{
			name:  "standard",
			input: "Endpoint=sb://alex-test-sb1.servicebus.windows.net/;SharedAccessKeyName=Root;SharedAccessKey=abc=",
			want:  "alex-test-sb1.servicebus.windows.net",
		},
		{
			name:  "no trailing slash",
			input: "Endpoint=sb://ns.servicebus.windows.net;SharedAccessKeyName=Root;SharedAccessKey=abc=",
			want:  "ns.servicebus.windows.net",
		},
		{
			name:  "endpoint not first and lowercase key",
			input: "SharedAccessKeyName=Root;endpoint=sb://ns2.servicebus.windows.net/;SharedAccessKey=abc=",
			want:  "ns2.servicebus.windows.net",
		},
		{
			name:  "entity path suffix is preserved as host only",
			input: "Endpoint=sb://ns3.servicebus.windows.net/;SharedAccessKey=k;EntityPath=topic1",
			want:  "ns3.servicebus.windows.net",
		},
		{
			name:    "missing endpoint",
			input:   "SharedAccessKeyName=Root;SharedAccessKey=abc=",
			wantErr: true,
		},
		{
			name:    "empty",
			input:   "",
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := namespaceFromConnString(tc.input)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected an error, got %q", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}
