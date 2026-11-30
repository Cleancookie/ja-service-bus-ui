package azure

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/policy"
	"github.com/Azure/azure-sdk-for-go/sdk/azidentity"
	azcache "github.com/Azure/azure-sdk-for-go/sdk/azidentity/cache"
)

const (
	armScope = "https://management.azure.com/.default"
	// DefaultTenant lets any work or school account sign in.
	DefaultTenant = "organizations"
)

// AuthInfo is what the UI shows about the signed-in account.
type AuthInfo struct {
	SignedIn bool   `json:"signedIn"`
	Account  string `json:"account"`
	TenantID string `json:"tenantId"`
	LogPath  string `json:"logPath"`
}

// Dir is the per-user config directory shared by the record, cache and log.
func Dir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "ja-service-bus-ui"), nil
}

// Auth owns the interactive credential. It implements azcore.TokenCredential
// by delegating, so sign-out can swap the credential under live clients.
type Auth struct {
	mu         sync.RWMutex
	recordPath string
	tenant     string
	cache      azidentity.Cache
	cred       *azidentity.InteractiveBrowserCredential
	record     azidentity.AuthenticationRecord
	signedIn   bool
}

// NewAuth restores a saved session if one exists. The token cache is the OS
// protected store (DPAPI on Windows); if it cannot be opened the cache stays in
// memory only and the user signs in again next launch. Tokens are never
// written to a plain file.
func NewAuth(dir, tenant string) (*Auth, error) {
	if tenant == "" {
		tenant = DefaultTenant
	}
	a := &Auth{recordPath: filepath.Join(dir, "auth-record.json"), tenant: tenant}

	c, err := azcache.New(&azcache.Options{Name: "ja-service-bus-ui"})
	if err != nil {
		slog.Warn("persistent token cache unavailable, using in-memory cache", "error", err)
	} else {
		a.cache = c
	}

	if rec, ok := a.loadRecord(); ok {
		a.record, a.signedIn = rec, true
	}
	if err := a.build(); err != nil {
		return nil, err
	}
	return a, nil
}

func (a *Auth) build() error {
	cred, err := azidentity.NewInteractiveBrowserCredential(&azidentity.InteractiveBrowserCredentialOptions{
		TenantID:                       a.tenant,
		AuthenticationRecord:           a.record,
		Cache:                          a.cache,
		DisableAutomaticAuthentication: true,
	})
	if err != nil {
		return fmt.Errorf("creating credential: %w", err)
	}
	a.cred = cred
	return nil
}

// GetToken implements azcore.TokenCredential.
func (a *Auth) GetToken(ctx context.Context, opts policy.TokenRequestOptions) (azcore.AccessToken, error) {
	a.mu.RLock()
	cred := a.cred
	a.mu.RUnlock()
	// azidentity keeps CAE tokens in a separate cache partition that
	// Authenticate never fills, so ARM's CAE requests would always need a
	// browser. Route everything through the partition sign-in populated.
	opts.EnableCAE = false
	return cred.GetToken(ctx, opts)
}

// SignIn opens the system browser and persists the resulting record.
func (a *Auth) SignIn(ctx context.Context) (AuthInfo, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	rec, err := a.cred.Authenticate(ctx, &policy.TokenRequestOptions{Scopes: []string{armScope}})
	if err != nil {
		return a.infoLocked(), err
	}
	// Keep a.cred: it now holds the signed-in account. A rebuilt credential
	// could only find it through the persistent cache.
	a.record, a.signedIn = rec, true
	if err := a.saveRecord(); err != nil {
		slog.Warn("could not save auth record; you will be asked to sign in again next launch", "error", err)
	}
	return a.infoLocked(), nil
}

// Verify checks a restored session can still get a token without a browser.
// If not, the session is dropped so the UI shows sign-in instead of failing.
func (a *Auth) Verify(ctx context.Context) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.signedIn {
		return
	}
	if _, err := a.cred.GetToken(ctx, policy.TokenRequestOptions{Scopes: []string{armScope}}); err != nil {
		slog.Warn("saved session needs sign-in again", "account", a.record.Username, "error", err)
		a.signedIn = false
		return
	}
	slog.Info("saved session restored", "account", a.record.Username)
}

// SignOut forgets the account. Cached tokens belong to the removed record and
// are no longer reachable.
func (a *Auth) SignOut() AuthInfo {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := os.Remove(a.recordPath); err != nil && !os.IsNotExist(err) {
		slog.Warn("could not delete auth record", "error", err)
	}
	a.record, a.signedIn = azidentity.AuthenticationRecord{}, false
	if err := a.build(); err != nil {
		slog.Error("rebuilding credential after sign-out", "error", err)
	}
	return a.infoLocked()
}

func (a *Auth) Info() AuthInfo {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.infoLocked()
}

func (a *Auth) infoLocked() AuthInfo {
	if !a.signedIn {
		return AuthInfo{}
	}
	return AuthInfo{SignedIn: true, Account: a.record.Username, TenantID: a.record.TenantID}
}

// The record holds account, tenant and home-account ids only. It contains no
// token or secret, so plain JSON is fine.
func (a *Auth) saveRecord() error {
	data, err := json.Marshal(a.record)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(a.recordPath), 0o700); err != nil {
		return err
	}
	return os.WriteFile(a.recordPath, data, 0o600)
}

func (a *Auth) loadRecord() (azidentity.AuthenticationRecord, bool) {
	var rec azidentity.AuthenticationRecord
	data, err := os.ReadFile(a.recordPath)
	if err != nil {
		return rec, false
	}
	if err := json.Unmarshal(data, &rec); err != nil || rec.Username == "" {
		slog.Warn("ignoring unreadable auth record", "error", err)
		return azidentity.AuthenticationRecord{}, false
	}
	return rec, true
}
