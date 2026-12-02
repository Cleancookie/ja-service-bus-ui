package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"ja-service-bus-ui/internal/audit"
	"ja-service-bus-ui/internal/azure"
	"ja-service-bus-ui/internal/config"
	"ja-service-bus-ui/internal/sb"
	"ja-service-bus-ui/internal/selfupdate"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// nsConn is the data-plane connection for one namespace and how it
// authenticates.
type nsConn struct {
	m        *sb.Manager
	mode     string // "token" or "keys"
	fellBack bool
}

// App is the bound surface the frontend calls. It is a thin adapter: policy and
// protocol live in internal/sb and internal/azure, and this layer only handles
// wiring, contexts and turning Go errors into something the UI can show.
type App struct {
	ctx context.Context

	auth      *azure.Auth
	arm       *azure.ARM
	cache     *azure.Cache
	logPath   string
	templates *config.TemplateStore
	settings  *config.SettingsStore
	audit     *audit.Client

	// storeErr records a failure to open the template store. It is reported to
	// the UI rather than fataled, because browsing works without templates.
	storeErr string

	connMu sync.Mutex
	conns  map[string]*nsConn

	// opMu guards the cancel func for the one long-running operation the UI
	// permits at a time (purge, or a deep scan).
	opMu     sync.Mutex
	opCancel context.CancelFunc

	updates *selfupdate.Checker
	// relaunch is the exe to start once the window has closed, after an update.
	relaunch string
}

func NewApp(dir, logPath string) (*App, error) {
	auth, err := azure.NewAuth(dir, "")
	if err != nil {
		return nil, err
	}
	cache := azure.NewCache(filepath.Join(dir, "tree-cache.json"))
	app := &App{
		auth:    auth,
		arm:     azure.NewARM(auth, cache),
		cache:   cache,
		logPath: logPath,
		conns:   map[string]*nsConn{},
		updates: selfupdate.GitHub(),
	}
	if exe, err := executable(); err == nil {
		selfupdate.Cleanup(exe)
	} else {
		slog.Warn("update cleanup skipped", "error", err)
	}

	templates, err := config.NewTemplateStore()
	if err != nil {
		app.storeErr = err.Error()
	} else {
		app.templates = templates
	}
	settings, err := config.OpenSettings(dir)
	if err != nil {
		// A corrupt file must not block the app: keep it aside and start fresh.
		bad := filepath.Join(dir, "settings.json")
		slog.Warn("settings unreadable, moved aside", "error", err, "file", bad+".bad")
		_ = os.Rename(bad, bad+".bad")
		settings, _ = config.OpenSettings(dir)
	}
	app.settings = settings
	app.audit = audit.New(auth, func() string { return settings.Get().AuditCosmosEndpoint })
	return app, nil
}

func (a *App) startup(ctx context.Context) { a.ctx = ctx }

// shutdown releases every held message lock before the process exits. Without
// this, locked messages stay invisible to other consumers until the broker
// times the locks out.
func (a *App) shutdown(ctx context.Context) {
	a.closeAll(ctx)
}

func (a *App) context() context.Context {
	if a.ctx == nil {
		return context.Background()
	}
	return a.ctx
}

// opContext returns a cancellable context for a long operation and registers it
// so CancelOperation can stop it. Only one such operation runs at a time.
func (a *App) opContext(timeout time.Duration) (context.Context, func()) {
	ctx, cancel := context.WithTimeout(a.context(), timeout)

	a.opMu.Lock()
	if a.opCancel != nil {
		a.opCancel()
	}
	a.opCancel = cancel
	a.opMu.Unlock()

	return ctx, func() {
		cancel()
		a.opMu.Lock()
		if a.opCancel != nil {
			a.opCancel = nil
		}
		a.opMu.Unlock()
	}
}

// CancelOperation stops the running long operation. A cancelled purge keeps
// whatever it already deleted - there is no rollback in Service Bus.
func (a *App) CancelOperation() {
	a.opMu.Lock()
	defer a.opMu.Unlock()
	if a.opCancel != nil {
		a.opCancel()
		a.opCancel = nil
	}
}

// --- auth -----------------------------------------------------------------

func (a *App) AuthStatus() azure.AuthInfo {
	ctx, cancel := context.WithTimeout(a.context(), 20*time.Second)
	defer cancel()
	a.auth.Verify(ctx)
	info := a.auth.Info()
	info.LogPath = a.logPath
	return info
}

func (a *App) SignIn() (azure.AuthInfo, error) {
	slog.Info("sign-in started")
	ctx, cancel := context.WithTimeout(a.context(), 5*time.Minute)
	defer cancel()

	info, err := a.auth.SignIn(ctx)
	info.LogPath = a.logPath
	if err != nil {
		slog.Error("sign-in failed", "error", err)
		return info, err
	}
	slog.Info("sign-in succeeded", "account", info.Account, "tenant", info.TenantID)
	return info, nil
}

// SignOut drops every connection, the saved account and the tree cache.
func (a *App) SignOut() azure.AuthInfo {
	ctx, cancel := context.WithTimeout(a.context(), 15*time.Second)
	defer cancel()
	a.closeAll(ctx)
	info := a.auth.SignOut()
	if err := a.cache.Clear(); err != nil {
		slog.Warn("clearing tree cache on sign-out", "error", err)
	}
	info.LogPath = a.logPath
	slog.Info("signed out")
	return info
}

// --- tree -----------------------------------------------------------------

func (a *App) ListSubscriptions() ([]azure.Subscription, error) {
	ctx, done := context.WithTimeout(a.context(), 60*time.Second)
	defer done()
	return a.arm.ListSubscriptions(ctx)
}

func (a *App) ListNamespaces(subscriptionID string) ([]azure.NamespaceInfo, error) {
	ctx, done := context.WithTimeout(a.context(), 60*time.Second)
	defer done()
	return a.arm.ListNamespaces(ctx, subscriptionID)
}

func (a *App) ListEntities(namespaceID string) (*azure.Entities, error) {
	ctx, done := context.WithTimeout(a.context(), 60*time.Second)
	defer done()
	return a.arm.ListEntities(ctx, namespaceID)
}

func (a *App) ListTopicSubscriptions(namespaceID, topic string) ([]azure.EntityNode, error) {
	ctx, done := context.WithTimeout(a.context(), 60*time.Second)
	defer done()
	return a.arm.ListTopicSubscriptions(ctx, namespaceID, topic)
}

func (a *App) ClearCache() error {
	slog.Info("tree cache cleared")
	return a.cache.Clear()
}

// AuditDatabases lists the audited namespaces (one Cosmos database each). It
// is cached with the tree, so a reload is the only thing that re-queries it.
func (a *App) AuditDatabases() ([]string, error) {
	if !a.audit.Enabled() {
		return []string{}, nil
	}
	ctx, cancel := context.WithTimeout(a.context(), 30*time.Second)
	defer cancel()
	key := "audit:" + a.settings.Get().AuditCosmosEndpoint
	return azure.Cached(a.cache, "audit-databases", key, func() ([]string, error) {
		return a.audit.Databases(ctx)
	})
}

// AuditList reads one page of a topic's history from Cosmos. db is the
// namespace's short name.
func (a *App) AuditList(db, topic, cursor string, pageSize int) (*audit.Page, error) {
	ctx, cancel := context.WithTimeout(a.context(), 30*time.Second)
	defer cancel()
	return a.audit.List(ctx, db, topic, cursor, pageSize)
}

// GetCounts reads live counts from ARM; they are never cached.
func (a *App) GetCounts(ref sb.EntityRef) (*sb.Counts, error) {
	ns, err := a.findNamespace(ref.Namespace)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(a.context(), 30*time.Second)
	defer cancel()
	return a.arm.Counts(ctx, ns.ID, ref)
}

// GetProperties reads a resource's ARM configuration; never cached.
func (a *App) GetProperties(t azure.PropsTarget) ([]azure.PropsSection, error) {
	ctx, cancel := context.WithTimeout(a.context(), 30*time.Second)
	defer cancel()
	return a.arm.Properties(ctx, t)
}

func (a *App) ListRules(namespace, topic, subscription string) ([]sb.Rule, error) {
	ns, err := a.findNamespace(namespace)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(a.context(), 30*time.Second)
	defer cancel()
	return a.arm.ListRules(ctx, ns.ID, topic, subscription)
}

func (a *App) findNamespace(fqdn string) (azure.NamespaceInfo, error) {
	ns, ok := a.arm.FindNamespace(fqdn)
	if !ok {
		return ns, fmt.Errorf("namespace %s is not in the tree; reload and try again", fqdn)
	}
	return ns, nil
}

// --- data-plane connections -----------------------------------------------

func (a *App) conn(ctx context.Context, fqdn string) (*sb.Manager, error) {
	a.connMu.Lock()
	defer a.connMu.Unlock()
	if c, ok := a.conns[fqdn]; ok {
		return c.m, nil
	}
	m := sb.NewManager()
	if err := m.Connect(ctx, fqdn, a.auth); err != nil {
		return nil, err
	}
	a.conns[fqdn] = &nsConn{m: m, mode: "token"}
	slog.Info("data-plane mode", "namespace", fqdn, "mode", "token")
	return m, nil
}

// fallBack switches a namespace to shared-key auth, once. The key lives only in
// the Manager's memory.
func (a *App) fallBack(ctx context.Context, fqdn string) (*sb.Manager, error) {
	a.connMu.Lock()
	c := a.conns[fqdn]
	if c == nil || c.fellBack {
		a.connMu.Unlock()
		return nil, errors.New("shared-key fallback already tried for this namespace")
	}
	c.fellBack = true
	a.connMu.Unlock()

	ns, err := a.findNamespace(fqdn)
	if err != nil {
		return nil, err
	}
	connString, err := a.arm.ListKeys(ctx, ns.ID)
	if err != nil {
		return nil, err
	}
	m := sb.NewManager()
	if err := m.ConnectWithConnectionString(ctx, fqdn, connString); err != nil {
		return nil, err
	}

	a.connMu.Lock()
	old := c.m
	c.m, c.mode = m, "keys"
	a.connMu.Unlock()
	old.Disconnect(ctx)
	slog.Info("data-plane mode", "namespace", fqdn, "mode", "keys")
	return m, nil
}

func (a *App) closeAll(ctx context.Context) {
	a.connMu.Lock()
	conns := a.conns
	a.conns = map[string]*nsConn{}
	a.connMu.Unlock()
	for _, c := range conns {
		c.m.Disconnect(ctx)
	}
}

// onManager runs op against the namespace's manager. A token rejection triggers
// the one-time key fallback and a retry.
func onManager[T any](a *App, ctx context.Context, opName string, ref sb.EntityRef, op func(*sb.Manager) (T, error)) (T, error) {
	var zero T
	start := time.Now()

	m, err := a.conn(ctx, ref.Namespace)
	if err != nil {
		return zero, err
	}
	res, err := op(m)
	if err != nil && sb.IsAuthError(err) {
		slog.Warn("data-plane auth rejected, trying keys fallback", "namespace", ref.Namespace, "op", opName)
		fm, ferr := a.fallBack(ctx, ref.Namespace)
		if ferr != nil {
			slog.Error("keys fallback failed", "namespace", ref.Namespace, "error", ferr)
			return zero, fmt.Errorf("%w (shared-key fallback failed: %v)", err, ferr)
		}
		res, err = op(fm)
	}

	attrs := []any{"op", opName, "namespace", ref.Namespace, "entity", ref.Path(), "duration_ms", time.Since(start).Milliseconds()}
	if n, ok := resultCount(res); ok {
		attrs = append(attrs, "count", n)
	}
	if err != nil {
		slog.Error("data-plane op failed", append(attrs, "error", err)...)
		return zero, err
	}
	slog.Info("data-plane op", attrs...)
	return res, nil
}

func resultCount(res any) (int, bool) {
	switch r := res.(type) {
	case *sb.PeekPage:
		return len(r.Messages), true
	case *sb.LockedBatch:
		return len(r.Messages), true
	case *sb.OpResult:
		return len(r.Succeeded), true
	case *sb.TargetedResult:
		return len(r.Succeeded), true
	case *sb.PurgeResult:
		return int(r.Deleted), true
	}
	return 0, false
}

// --- message browsing -----------------------------------------------------

// Peek reads messages without locking or removing them.
func (a *App) Peek(ref sb.EntityRef, fromSequence int64, count int) (*sb.PeekPage, error) {
	ctx, cancel := context.WithTimeout(a.context(), 45*time.Second)
	defer cancel()
	return onManager(a, ctx, "peek", ref, func(m *sb.Manager) (*sb.PeekPage, error) {
		return m.Peek(ctx, ref, fromSequence, count)
	})
}

// Lock pulls messages into a held lock so they can be settled individually.
func (a *App) Lock(ref sb.EntityRef, count int, waitSeconds int) (*sb.LockedBatch, error) {
	ctx, cancel := context.WithTimeout(a.context(), time.Duration(waitSeconds+15)*time.Second)
	defer cancel()
	return onManager(a, ctx, "lock", ref, func(m *sb.Manager) (*sb.LockedBatch, error) {
		return m.Lock(ctx, ref, count, waitSeconds)
	})
}

func (a *App) HeldMessages(ref sb.EntityRef) []sb.Message {
	a.connMu.Lock()
	c := a.conns[ref.Namespace]
	var m *sb.Manager
	if c != nil {
		m = c.m
	}
	a.connMu.Unlock()
	if m == nil {
		return nil
	}
	return m.HeldMessages(ref)
}

func (a *App) Settle(ref sb.EntityRef, sequenceNumbers []int64, action string, reason, description string) (*sb.OpResult, error) {
	ctx, cancel := context.WithTimeout(a.context(), 60*time.Second)
	defer cancel()
	return onManager(a, ctx, "settle", ref, func(m *sb.Manager) (*sb.OpResult, error) {
		return m.Settle(ctx, ref, sequenceNumbers, sb.SettleAction(action), reason, description)
	})
}

func (a *App) RenewLocks(ref sb.EntityRef, sequenceNumbers []int64) (*sb.OpResult, error) {
	ctx, cancel := context.WithTimeout(a.context(), 30*time.Second)
	defer cancel()
	return onManager(a, ctx, "renew", ref, func(m *sb.Manager) (*sb.OpResult, error) {
		return m.RenewLocks(ctx, ref, sequenceNumbers)
	})
}

func (a *App) ReleaseLocks(ref sb.EntityRef) error {
	ctx, cancel := context.WithTimeout(a.context(), 30*time.Second)
	defer cancel()
	_, err := onManager(a, ctx, "release", ref, func(m *sb.Manager) (struct{}, error) {
		return struct{}{}, m.ReleaseLocks(ctx, ref)
	})
	return err
}

// --- destructive operations ----------------------------------------------

func (a *App) DeleteMessages(ref sb.EntityRef, sequenceNumbers []int64, scanLimit int) (*sb.TargetedResult, error) {
	ctx, done := a.opContext(5 * time.Minute)
	defer done()

	result, err := onManager(a, ctx, "delete", ref, func(m *sb.Manager) (*sb.TargetedResult, error) {
		return m.DeleteBySequence(ctx, ref, sequenceNumbers, scanLimit)
	})
	a.emitStale(err, ref)
	return result, err
}

func (a *App) DeadLetterMessages(ref sb.EntityRef, sequenceNumbers []int64, scanLimit int, reason, description string) (*sb.TargetedResult, error) {
	ctx, done := a.opContext(5 * time.Minute)
	defer done()

	result, err := onManager(a, ctx, "deadletter", ref, func(m *sb.Manager) (*sb.TargetedResult, error) {
		return m.DeadLetterBySequence(ctx, ref, sequenceNumbers, scanLimit, reason, description)
	})
	a.emitStale(err, ref)
	return result, err
}

func (a *App) ResubmitMessages(ref sb.EntityRef, sequenceNumbers []int64, opts sb.ResubmitOptions) (*sb.TargetedResult, error) {
	ctx, done := a.opContext(5 * time.Minute)
	defer done()

	result, err := onManager(a, ctx, "resubmit", ref, func(m *sb.Manager) (*sb.TargetedResult, error) {
		return m.Resubmit(ctx, ref, sequenceNumbers, opts)
	})
	a.emitStale(err, ref)
	return result, err
}

// PurgeEntity drains an entity. confirmation must exactly match the entity name
// as a second guard behind the UI dialog, so a mis-wired frontend cannot purge
// the wrong thing.
func (a *App) PurgeEntity(ref sb.EntityRef, max int64, confirmation string) (*sb.PurgeResult, error) {
	if confirmation != ref.Name {
		return nil, fmt.Errorf("purge not confirmed: expected the entity name %q", ref.Name)
	}

	ctx, done := a.opContext(30 * time.Minute)
	defer done()

	result, err := onManager(a, ctx, "purge", ref, func(m *sb.Manager) (*sb.PurgeResult, error) {
		return m.Purge(ctx, ref, max)
	})
	a.emitStale(err, ref)
	return result, err
}

// --- sending --------------------------------------------------------------

// sendRef is the stale-event target for a send. The target may be a topic, in
// which case no selected subscription will match it, which is correct.
func sendRef(opts sb.SendOptions) sb.EntityRef {
	return sb.EntityRef{Namespace: opts.Namespace, Kind: sb.KindQueue, Name: opts.Entity}
}

func (a *App) SendMessage(opts sb.SendOptions) (string, error) {
	ctx, cancel := context.WithTimeout(a.context(), 60*time.Second)
	defer cancel()

	ref := sendRef(opts)
	msg, err := onManager(a, ctx, "send", ref, func(m *sb.Manager) (string, error) {
		return m.Send(ctx, opts)
	})
	a.emitStale(err, ref)
	return msg, err
}

// SendBatch publishes the same body several times, which is how you get a
// subscription to a state worth testing against without clicking send fifty
// times. Each copy gets a distinct message id so duplicate detection does not
// silently swallow them.
func (a *App) SendBatch(opts sb.SendOptions, count int) (string, error) {
	if count <= 0 {
		return "", errors.New("count must be at least 1")
	}
	if count > 500 {
		return "", errors.New("count is capped at 500 per batch")
	}

	ctx, done := a.opContext(5 * time.Minute)
	defer done()

	ref := sendRef(opts)
	base := opts
	sent := 0
	for i := 0; i < count; i++ {
		if ctx.Err() != nil {
			break
		}

		msg := base
		if base.MessageID != "" {
			msg.MessageID = fmt.Sprintf("%s-%d", base.MessageID, i+1)
		}
		if msg.Properties != nil {
			copied := make(map[string]any, len(msg.Properties)+1)
			for k, v := range msg.Properties {
				copied[k] = v
			}
			copied["asbpro.batchIndex"] = i + 1
			msg.Properties = copied
		}

		if _, err := onManager(a, ctx, "send", ref, func(m *sb.Manager) (string, error) {
			return m.Send(ctx, msg)
		}); err != nil {
			a.emitStale(nil, ref)
			return "", fmt.Errorf("sent %d of %d before failing: %w", sent, count, err)
		}
		sent++
	}

	a.emitStale(nil, ref)
	return fmt.Sprintf("sent %d messages to %s", sent, opts.Entity), nil
}

// --- settings -------------------------------------------------------------

func (a *App) GetSettings() config.Settings { return a.settings.Get() }

func (a *App) SaveSettings(v config.Settings) (config.Settings, error) {
	return a.settings.Set(v)
}

// --- templates ------------------------------------------------------------

func (a *App) ListTemplates() ([]config.Template, error) {
	if a.templates == nil {
		return nil, errors.New("template storage is unavailable: " + a.storeErr)
	}
	return a.templates.List()
}

func (a *App) SaveTemplate(tpl config.Template) error {
	if a.templates == nil {
		return errors.New("template storage is unavailable: " + a.storeErr)
	}
	return a.templates.Save(tpl)
}

func (a *App) DeleteTemplate(name string) error {
	if a.templates == nil {
		return errors.New("template storage is unavailable: " + a.storeErr)
	}
	return a.templates.Delete(name)
}

// emitStale tells the UI that an entity's counts are now stale. It fires only
// on success, because a failed operation changed nothing worth re-fetching.
func (a *App) emitStale(err error, ref sb.EntityRef) {
	if err != nil || a.ctx == nil {
		return
	}
	runtime.EventsEmit(a.ctx, "entities:stale", ref)
}
