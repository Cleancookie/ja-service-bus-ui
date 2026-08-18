package main

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"asb-pro/internal/config"
	"asb-pro/internal/sb"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// App is the bound surface the frontend calls. It is a thin adapter: policy and
// protocol live in internal/sb, and this layer only handles wiring, contexts
// and turning Go errors into something the UI can show.
type App struct {
	ctx context.Context

	manager   *sb.Manager
	profiles  *config.Store
	templates *config.TemplateStore

	// storeErr records a failure to open the on-disk stores. It is reported to
	// the UI rather than fataled, because browsing works fine without saved
	// profiles and losing that is not worth refusing to start.
	storeErr string

	// opMu guards the cancel func for the one long-running operation the UI
	// permits at a time (purge, or a deep scan).
	opMu     sync.Mutex
	opCancel context.CancelFunc
}

// ConnectionInfo is what the UI shows in the title bar and connection panel.
type ConnectionInfo struct {
	Connected        bool   `json:"connected"`
	Namespace        string `json:"namespace"`
	KeyringAvailable bool   `json:"keyringAvailable"`
	KeyringReason    string `json:"keyringReason"`
	ProfilePath      string `json:"profilePath"`
	TemplatePath     string `json:"templatePath"`
	StoreError       string `json:"storeError"`
}

func NewApp() *App {
	app := &App{manager: sb.NewManager()}

	profiles, err := config.NewStore()
	if err != nil {
		app.storeErr = err.Error()
	} else {
		app.profiles = profiles
	}

	templates, err := config.NewTemplateStore()
	if err != nil && app.storeErr == "" {
		app.storeErr = err.Error()
	} else if err == nil {
		app.templates = templates
	}

	return app
}

func (a *App) startup(ctx context.Context) { a.ctx = ctx }

// shutdown releases every held message lock before the process exits. Without
// this, locked messages stay invisible to other consumers until the broker
// times the locks out.
func (a *App) shutdown(ctx context.Context) {
	a.manager.Disconnect(ctx)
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

// --- connection -----------------------------------------------------------

func (a *App) Status() ConnectionInfo {
	info := ConnectionInfo{
		Connected:  a.manager.Connected(),
		Namespace:  a.manager.NamespaceName(),
		StoreError: a.storeErr,
	}
	if a.profiles != nil {
		info.KeyringAvailable, info.KeyringReason = a.profiles.KeyringAvailable()
		info.ProfilePath = a.profiles.Path()
	}
	if a.templates != nil {
		info.TemplatePath = a.templates.Path()
	}
	return info
}

// Connect opens a namespace from a raw connection string.
func (a *App) Connect(connString string) (ConnectionInfo, error) {
	ctx, done := a.opContext(45 * time.Second)
	defer done()

	if _, err := a.manager.Connect(ctx, connString); err != nil {
		return a.Status(), err
	}
	return a.Status(), nil
}

// ConnectProfile opens a namespace from a saved profile.
func (a *App) ConnectProfile(name string) (ConnectionInfo, error) {
	if a.profiles == nil {
		return a.Status(), errors.New("profile storage is unavailable: " + a.storeErr)
	}

	secret, err := a.profiles.Secret(name)
	if err != nil {
		return a.Status(), err
	}
	return a.Connect(secret)
}

func (a *App) Disconnect() ConnectionInfo {
	ctx, cancel := context.WithTimeout(a.context(), 15*time.Second)
	defer cancel()
	a.manager.Disconnect(ctx)
	return a.Status()
}

// --- namespace browsing ---------------------------------------------------

func (a *App) ListNamespace() (*sb.Namespace, error) {
	ctx, done := a.opContext(60 * time.Second)
	defer done()
	return a.manager.ListNamespace(ctx)
}

func (a *App) ListRules(topic, subscription string) ([]sb.Rule, error) {
	ctx, cancel := context.WithTimeout(a.context(), 30*time.Second)
	defer cancel()
	return a.manager.ListRules(ctx, topic, subscription)
}

// --- message browsing -----------------------------------------------------

// Peek reads messages without locking or removing them.
func (a *App) Peek(ref sb.EntityRef, fromSequence int64, count int) (*sb.PeekPage, error) {
	ctx, cancel := context.WithTimeout(a.context(), 45*time.Second)
	defer cancel()
	return a.manager.Peek(ctx, ref, fromSequence, count)
}

// Lock pulls messages into a held lock so they can be settled individually.
func (a *App) Lock(ref sb.EntityRef, count int, waitSeconds int) (*sb.LockedBatch, error) {
	ctx, cancel := context.WithTimeout(a.context(), time.Duration(waitSeconds+15)*time.Second)
	defer cancel()
	return a.manager.Lock(ctx, ref, count, waitSeconds)
}

func (a *App) HeldMessages(ref sb.EntityRef) []sb.Message {
	return a.manager.HeldMessages(ref)
}

func (a *App) Settle(ref sb.EntityRef, sequenceNumbers []int64, action string, reason, description string) (*sb.OpResult, error) {
	ctx, cancel := context.WithTimeout(a.context(), 60*time.Second)
	defer cancel()
	return a.manager.Settle(ctx, ref, sequenceNumbers, sb.SettleAction(action), reason, description)
}

func (a *App) RenewLocks(ref sb.EntityRef, sequenceNumbers []int64) (*sb.OpResult, error) {
	ctx, cancel := context.WithTimeout(a.context(), 30*time.Second)
	defer cancel()
	return a.manager.RenewLocks(ctx, ref, sequenceNumbers)
}

func (a *App) ReleaseLocks(ref sb.EntityRef) error {
	ctx, cancel := context.WithTimeout(a.context(), 30*time.Second)
	defer cancel()
	return a.manager.ReleaseLocks(ctx, ref)
}

// --- destructive operations ----------------------------------------------

func (a *App) DeleteMessages(ref sb.EntityRef, sequenceNumbers []int64, scanLimit int) (*sb.TargetedResult, error) {
	ctx, done := a.opContext(5 * time.Minute)
	defer done()

	result, err := a.manager.DeleteBySequence(ctx, ref, sequenceNumbers, scanLimit)
	a.emitRefresh(err)
	return result, err
}

func (a *App) DeadLetterMessages(ref sb.EntityRef, sequenceNumbers []int64, scanLimit int, reason, description string) (*sb.TargetedResult, error) {
	ctx, done := a.opContext(5 * time.Minute)
	defer done()

	result, err := a.manager.DeadLetterBySequence(ctx, ref, sequenceNumbers, scanLimit, reason, description)
	a.emitRefresh(err)
	return result, err
}

func (a *App) ResubmitMessages(ref sb.EntityRef, sequenceNumbers []int64, opts sb.ResubmitOptions) (*sb.TargetedResult, error) {
	ctx, done := a.opContext(5 * time.Minute)
	defer done()

	result, err := a.manager.Resubmit(ctx, ref, sequenceNumbers, opts)
	a.emitRefresh(err)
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

	result, err := a.manager.Purge(ctx, ref, max)
	a.emitRefresh(err)
	return result, err
}

// --- sending --------------------------------------------------------------

func (a *App) SendMessage(opts sb.SendOptions) (string, error) {
	ctx, cancel := context.WithTimeout(a.context(), 60*time.Second)
	defer cancel()

	msg, err := a.manager.Send(ctx, opts)
	a.emitRefresh(err)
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

		if _, err := a.manager.Send(ctx, msg); err != nil {
			a.emitRefresh(nil)
			return "", fmt.Errorf("sent %d of %d before failing: %w", sent, count, err)
		}
		sent++
	}

	a.emitRefresh(nil)
	return fmt.Sprintf("sent %d messages to %s", sent, opts.Entity), nil
}

// --- profiles and templates ----------------------------------------------

func (a *App) ListProfiles() ([]config.Profile, error) {
	if a.profiles == nil {
		return nil, errors.New("profile storage is unavailable: " + a.storeErr)
	}
	return a.profiles.List()
}

func (a *App) SaveProfile(name, namespace, connString string, allowPlaintext bool) error {
	if a.profiles == nil {
		return errors.New("profile storage is unavailable: " + a.storeErr)
	}
	return a.profiles.Save(name, namespace, connString, allowPlaintext)
}

func (a *App) DeleteProfile(name string) error {
	if a.profiles == nil {
		return errors.New("profile storage is unavailable: " + a.storeErr)
	}
	return a.profiles.Delete(name)
}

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

// emitRefresh tells the UI that entity counts are now stale. It fires only on
// success, because a failed operation changed nothing worth re-fetching.
func (a *App) emitRefresh(err error) {
	if err != nil || a.ctx == nil {
		return
	}
	runtime.EventsEmit(a.ctx, "entities:stale")
}
