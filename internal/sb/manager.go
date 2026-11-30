package sb

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/messaging/azservicebus"
)

// ErrNotConnected is returned by every operation that needs a live namespace
// before Connect has succeeded.
var ErrNotConnected = errors.New("not connected to a Service Bus namespace")

// Manager owns the data-plane connection to one namespace and every AMQP link
// opened against it. It is safe for concurrent use: the Wails runtime calls
// bound methods from arbitrary goroutines.
type Manager struct {
	mu sync.RWMutex

	namespace string
	client    *azservicebus.Client

	// locks holds one open PeekLock receiver per entity. Lock tokens are only
	// valid on the link that issued them, so these receivers must outlive the
	// call that created them for settlement to be possible at all.
	locks map[string]*lockSession
}

func NewManager() *Manager {
	return &Manager{locks: map[string]*lockSession{}}
}

// Connect opens the namespace with an Azure AD credential. Connections are
// lazy, so auth problems surface on the first real operation.
func (m *Manager) Connect(ctx context.Context, fqdn string, cred azcore.TokenCredential) error {
	fqdn = strings.TrimSpace(fqdn)
	if fqdn == "" {
		return errors.New("namespace is empty")
	}
	client, err := azservicebus.NewClient(fqdn, cred, nil)
	if err != nil {
		return fmt.Errorf("opening %s: %w", fqdn, err)
	}
	m.install(ctx, fqdn, client)
	return nil
}

// ConnectWithConnectionString is the shared-key fallback for namespaces where
// the token path is rejected. The string is passed straight to the SDK and
// never stored.
func (m *Manager) ConnectWithConnectionString(ctx context.Context, fqdn, connString string) error {
	client, err := azservicebus.NewClientFromConnectionString(connString, nil)
	if err != nil {
		return fmt.Errorf("opening %s with keys: %w", fqdn, err)
	}
	m.install(ctx, fqdn, client)
	return nil
}

func (m *Manager) install(ctx context.Context, fqdn string, client *azservicebus.Client) {
	m.closeExisting(ctx)
	m.mu.Lock()
	m.namespace = fqdn
	m.client = client
	m.locks = map[string]*lockSession{}
	m.mu.Unlock()
}

// Disconnect releases every held lock and tears down the connection. Messages
// under lock become visible to other consumers again immediately.
func (m *Manager) Disconnect(ctx context.Context) {
	m.closeExisting(ctx)
	m.mu.Lock()
	m.namespace = ""
	m.mu.Unlock()
}

func (m *Manager) closeExisting(ctx context.Context) {
	m.mu.Lock()
	sessions := m.locks
	client := m.client
	m.locks = map[string]*lockSession{}
	m.client = nil
	m.mu.Unlock()

	for _, s := range sessions {
		s.close(ctx)
	}
	if client != nil {
		_ = client.Close(ctx)
	}
}

func (m *Manager) conn() (*azservicebus.Client, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.client == nil {
		return nil, ErrNotConnected
	}
	return m.client, nil
}
