package azure

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"time"

	"ja-service-bus-ui/internal/sb"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/arm"
	"github.com/Azure/azure-sdk-for-go/sdk/resourcemanager/resources/armsubscriptions"
	"github.com/Azure/azure-sdk-for-go/sdk/resourcemanager/servicebus/armservicebus"
)

type Subscription struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	TenantID string `json:"tenantId"`
}

type NamespaceInfo struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	FQDN          string `json:"fqdn"`
	ResourceGroup string `json:"resourceGroup"`
	Location      string `json:"location"`
	SKU           string `json:"sku"`
}

type EntityNode struct {
	Name   string `json:"name"`
	Kind   string `json:"kind"`
	Topic  string `json:"topic"`
	Status string `json:"status"`
}

type Entities struct {
	Queues []EntityNode `json:"queues"`
	Topics []EntityNode `json:"topics"`
}

// ARM lists the tree and reads counts through Azure Resource Manager, which
// needs only the Reader role.
type ARM struct {
	cred  azcore.TokenCredential
	cache *Cache
}

func NewARM(cred azcore.TokenCredential, cache *Cache) *ARM {
	return &ARM{cred: cred, cache: cache}
}

// Cached is cached for callers outside this package.
func Cached[T any](c *Cache, kind, key string, load func() (T, error)) (T, error) {
	return cached(c, kind, key, load)
}

// cached returns the cached value for key or loads and stores it.
func cached[T any](c *Cache, kind, key string, load func() (T, error)) (T, error) {
	start := time.Now()
	var v T
	if c.Get(key, &v) {
		slog.Info("arm list", "kind", kind, "count", count(v), "cache", "hit", "duration_ms", time.Since(start).Milliseconds())
		return v, nil
	}
	v, err := load()
	if err != nil {
		slog.Error("arm list failed", "kind", kind, "error", err)
		return v, err
	}
	if err := c.Set(key, v); err != nil {
		slog.Warn("tree cache write failed", "error", err)
	}
	slog.Info("arm list", "kind", kind, "count", count(v), "cache", "miss", "duration_ms", time.Since(start).Milliseconds())
	return v, nil
}

func count(v any) int {
	switch x := v.(type) {
	case []Subscription:
		return len(x)
	case []NamespaceInfo:
		return len(x)
	case []EntityNode:
		return len(x)
	case []string:
		return len(x)
	case *Entities:
		return len(x.Queues) + len(x.Topics)
	}
	return 0
}

func (a *ARM) ListSubscriptions(ctx context.Context) ([]Subscription, error) {
	return cached(a.cache, "subscriptions", "subs", func() ([]Subscription, error) {
		client, err := armsubscriptions.NewClient(a.cred, nil)
		if err != nil {
			return nil, err
		}
		out := []Subscription{}
		pager := client.NewListPager(nil)
		for pager.More() {
			page, err := pager.NextPage(ctx)
			if err != nil {
				return nil, err
			}
			for _, s := range page.Value {
				out = append(out, Subscription{ID: str(s.SubscriptionID), Name: str(s.DisplayName), TenantID: str(s.TenantID)})
			}
		}
		return out, nil
	})
}

func (a *ARM) ListNamespaces(ctx context.Context, subscriptionID string) ([]NamespaceInfo, error) {
	return cached(a.cache, "namespaces", "ns:"+subscriptionID, func() ([]NamespaceInfo, error) {
		client, err := armservicebus.NewNamespacesClient(subscriptionID, a.cred, nil)
		if err != nil {
			return nil, err
		}
		out := []NamespaceInfo{}
		pager := client.NewListPager(nil)
		for pager.More() {
			page, err := pager.NextPage(ctx)
			if err != nil {
				return nil, err
			}
			for _, n := range page.Value {
				info := NamespaceInfo{ID: str(n.ID), Name: str(n.Name), Location: str(n.Location), FQDN: fqdn(n)}
				if n.SKU != nil && n.SKU.Name != nil {
					info.SKU = string(*n.SKU.Name)
				}
				if id, err := arm.ParseResourceID(info.ID); err == nil {
					info.ResourceGroup = id.ResourceGroupName
				}
				out = append(out, info)
			}
		}
		return out, nil
	})
}

func fqdn(n *armservicebus.SBNamespace) string {
	if n.Properties != nil && n.Properties.ServiceBusEndpoint != nil {
		if u, err := url.Parse(*n.Properties.ServiceBusEndpoint); err == nil && u.Hostname() != "" {
			return u.Hostname()
		}
	}
	return strings.ToLower(str(n.Name)) + ".servicebus.windows.net"
}

// FindNamespace resolves an FQDN to its ARM resource from the cached lists.
func (a *ARM) FindNamespace(fqdn string) (NamespaceInfo, bool) {
	for _, key := range a.cache.Keys("ns:") {
		var list []NamespaceInfo
		if !a.cache.Get(key, &list) {
			continue
		}
		for _, n := range list {
			if strings.EqualFold(n.FQDN, fqdn) {
				return n, true
			}
		}
	}
	return NamespaceInfo{}, false
}

func parseNS(namespaceID string) (sub, rg, name string, err error) {
	id, err := arm.ParseResourceID(namespaceID)
	if err != nil {
		return "", "", "", fmt.Errorf("bad namespace id: %w", err)
	}
	return id.SubscriptionID, id.ResourceGroupName, id.Name, nil
}

func (a *ARM) ListEntities(ctx context.Context, namespaceID string) (*Entities, error) {
	return cached(a.cache, "entities", "ent:"+namespaceID, func() (*Entities, error) {
		sub, rg, ns, err := parseNS(namespaceID)
		if err != nil {
			return nil, err
		}
		qc, err := armservicebus.NewQueuesClient(sub, a.cred, nil)
		if err != nil {
			return nil, err
		}
		tc, err := armservicebus.NewTopicsClient(sub, a.cred, nil)
		if err != nil {
			return nil, err
		}
		out := &Entities{Queues: []EntityNode{}, Topics: []EntityNode{}}
		qp := qc.NewListByNamespacePager(rg, ns, nil)
		for qp.More() {
			page, err := qp.NextPage(ctx)
			if err != nil {
				return nil, err
			}
			for _, q := range page.Value {
				status := ""
				if q.Properties != nil && q.Properties.Status != nil {
					status = string(*q.Properties.Status)
				}
				out.Queues = append(out.Queues, EntityNode{Name: str(q.Name), Kind: "queue", Status: status})
			}
		}
		tp := tc.NewListByNamespacePager(rg, ns, nil)
		for tp.More() {
			page, err := tp.NextPage(ctx)
			if err != nil {
				return nil, err
			}
			for _, t := range page.Value {
				status := ""
				if t.Properties != nil && t.Properties.Status != nil {
					status = string(*t.Properties.Status)
				}
				out.Topics = append(out.Topics, EntityNode{Name: str(t.Name), Kind: "topic", Status: status})
			}
		}
		return out, nil
	})
}

func (a *ARM) ListTopicSubscriptions(ctx context.Context, namespaceID, topic string) ([]EntityNode, error) {
	return cached(a.cache, "topic-subscriptions", "sub:"+namespaceID+"/"+topic, func() ([]EntityNode, error) {
		sub, rg, ns, err := parseNS(namespaceID)
		if err != nil {
			return nil, err
		}
		client, err := armservicebus.NewSubscriptionsClient(sub, a.cred, nil)
		if err != nil {
			return nil, err
		}
		out := []EntityNode{}
		pager := client.NewListByTopicPager(rg, ns, topic, nil)
		for pager.More() {
			page, err := pager.NextPage(ctx)
			if err != nil {
				return nil, err
			}
			for _, s := range page.Value {
				status := ""
				if s.Properties != nil && s.Properties.Status != nil {
					status = string(*s.Properties.Status)
				}
				out = append(out, EntityNode{Name: str(s.Name), Kind: "subscription", Topic: topic, Status: status})
			}
		}
		return out, nil
	})
}

// getEntity reads a queue or subscription from ARM, returning the raw model
// and its count details.
func (a *ARM) getEntity(ctx context.Context, namespaceID string, ref sb.EntityRef) (any, *armservicebus.MessageCountDetails, error) {
	sub, rg, ns, err := parseNS(namespaceID)
	if err != nil {
		return nil, nil, err
	}
	switch ref.Kind {
	case sb.KindQueue:
		client, err := armservicebus.NewQueuesClient(sub, a.cred, nil)
		if err != nil {
			return nil, nil, err
		}
		res, err := client.Get(ctx, rg, ns, ref.Name, nil)
		if err != nil {
			return nil, nil, err
		}
		var d *armservicebus.MessageCountDetails
		if res.Properties != nil {
			d = res.Properties.CountDetails
		}
		return res.SBQueue, d, nil
	case sb.KindSubscription:
		client, err := armservicebus.NewSubscriptionsClient(sub, a.cred, nil)
		if err != nil {
			return nil, nil, err
		}
		res, err := client.Get(ctx, rg, ns, ref.Topic, ref.Name, nil)
		if err != nil {
			return nil, nil, err
		}
		var d *armservicebus.MessageCountDetails
		if res.Properties != nil {
			d = res.Properties.CountDetails
		}
		return res.SBSubscription, d, nil
	default:
		return nil, nil, fmt.Errorf("unknown entity kind %q", ref.Kind)
	}
}

// Counts reads live message counts. They are deliberately never cached.
func (a *ARM) Counts(ctx context.Context, namespaceID string, ref sb.EntityRef) (*sb.Counts, error) {
	start := time.Now()
	_, d, err := a.getEntity(ctx, namespaceID, ref)
	if err != nil {
		return nil, err
	}
	out := &sb.Counts{}
	if d != nil {
		out.Active = num(d.ActiveMessageCount)
		out.DeadLetter = num(d.DeadLetterMessageCount)
		out.Scheduled = num(d.ScheduledMessageCount)
		out.Transferred = num(d.TransferMessageCount)
		out.TransferDL = num(d.TransferDeadLetterMessageCount)
		out.Total = out.Active + out.DeadLetter + out.Scheduled
	}
	slog.Info("arm counts", "namespace", ref.Namespace, "entity", ref.Path(), "active", out.Active, "dead_letter", out.DeadLetter, "duration_ms", time.Since(start).Milliseconds())
	return out, nil
}

// PropsTarget names any ARM resource the UI can show properties for. Kind is
// namespace, topic, queue or subscription; Topic is set for a subscription.
type PropsTarget struct {
	NamespaceID string `json:"nsId"`
	Kind        string `json:"kind"`
	Topic       string `json:"topic"`
	Name        string `json:"name"`
}

// PropsSection is one ARM resource exactly as the service returns it.
type PropsSection struct {
	Title    string         `json:"title"`
	Resource map[string]any `json:"resource"`
}

// Properties reads the target's ARM resource. A subscription also returns its
// parent topic, since that is where defaults such as TTL come from. Never cached.
func (a *ARM) Properties(ctx context.Context, t PropsTarget) ([]PropsSection, error) {
	start := time.Now()
	sub, rg, ns, err := parseNS(t.NamespaceID)
	if err != nil {
		return nil, err
	}
	var out []PropsSection
	add := func(title string, v any) error {
		m, err := toMap(v)
		if err == nil {
			out = append(out, PropsSection{Title: title, Resource: m})
		}
		return err
	}
	topic := func(name string) error {
		client, err := armservicebus.NewTopicsClient(sub, a.cred, nil)
		if err != nil {
			return err
		}
		res, err := client.Get(ctx, rg, ns, name, nil)
		if err != nil {
			return err
		}
		return add("Topic "+name, res.SBTopic)
	}

	switch t.Kind {
	case "namespace":
		client, err := armservicebus.NewNamespacesClient(sub, a.cred, nil)
		if err == nil {
			var res armservicebus.NamespacesClientGetResponse
			if res, err = client.Get(ctx, rg, ns, nil); err == nil {
				err = add("Namespace "+ns, res.SBNamespace)
			}
		}
	case "topic":
		err = topic(t.Name)
	case "queue", "subscription":
		var v any
		v, _, err = a.getEntity(ctx, t.NamespaceID, sb.EntityRef{Kind: sb.EntityKind(t.Kind), Topic: t.Topic, Name: t.Name})
		if err == nil {
			title := "Queue " + t.Name
			if t.Kind == "subscription" {
				title = "Subscription " + t.Name
			}
			if err = add(title, v); err == nil && t.Kind == "subscription" {
				err = topic(t.Topic)
			}
		}
	default:
		err = fmt.Errorf("unknown kind %q", t.Kind)
	}
	if err != nil {
		return nil, err
	}
	slog.Info("arm properties", "namespace", ns, "kind", t.Kind, "topic", t.Topic, "name", t.Name, "sections", len(out), "duration_ms", time.Since(start).Milliseconds())
	return out, nil
}

// toMap round-trips an SDK model through its JSON form so the UI sees every
// field the service returns without this code naming them.
func toMap(v any) (map[string]any, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var m map[string]any
	return m, json.Unmarshal(b, &m)
}

// ListKeys returns a connection string for a Listen+Send namespace policy,
// preferring RootManageSharedAccessKey. The result is for memory only: it must
// never be logged, cached to disk or returned to the UI.
func (a *ARM) ListKeys(ctx context.Context, namespaceID string) (string, error) {
	sub, rg, ns, err := parseNS(namespaceID)
	if err != nil {
		return "", err
	}
	client, err := armservicebus.NewNamespacesClient(sub, a.cred, nil)
	if err != nil {
		return "", err
	}

	var chosen string
	pager := client.NewListAuthorizationRulesPager(rg, ns, nil)
	for pager.More() {
		page, err := pager.NextPage(ctx)
		if err != nil {
			return "", err
		}
		for _, r := range page.Value {
			if r.Name == nil || r.Properties == nil || !hasRights(r.Properties.Rights, armservicebus.AccessRightsListen, armservicebus.AccessRightsSend) {
				continue
			}
			if *r.Name == "RootManageSharedAccessKey" || chosen == "" {
				chosen = *r.Name
			}
		}
	}
	if chosen == "" {
		return "", errors.New("no shared access policy with Listen and Send rights")
	}

	keys, err := client.ListKeys(ctx, rg, ns, chosen, nil)
	if err != nil {
		return "", err
	}
	if keys.PrimaryConnectionString == nil || *keys.PrimaryConnectionString == "" {
		return "", errors.New("policy returned no connection string")
	}
	slog.Info("keys fallback policy selected", "namespace", ns, "policy", chosen)
	return *keys.PrimaryConnectionString, nil
}

func hasRights(have []*armservicebus.AccessRights, want ...armservicebus.AccessRights) bool {
	for _, w := range want {
		found := false
		for _, h := range have {
			if h != nil && *h == w {
				found = true
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func (a *ARM) ListRules(ctx context.Context, namespaceID, topic, subscription string) ([]sb.Rule, error) {
	sub, rg, ns, err := parseNS(namespaceID)
	if err != nil {
		return nil, err
	}
	client, err := armservicebus.NewRulesClient(sub, a.cred, nil)
	if err != nil {
		return nil, err
	}
	out := []sb.Rule{}
	pager := client.NewListBySubscriptionsPager(rg, ns, topic, subscription, nil)
	for pager.More() {
		page, err := pager.NextPage(ctx)
		if err != nil {
			return nil, err
		}
		for _, r := range page.Value {
			out = append(out, toRule(r))
		}
	}
	return out, nil
}

func toRule(r *armservicebus.Rule) sb.Rule {
	rule := sb.Rule{Name: str(r.Name)}
	p := r.Properties
	if p == nil {
		return rule
	}
	if p.Action != nil {
		rule.Action = str(p.Action.SQLExpression)
	}
	if p.FilterType != nil && *p.FilterType == armservicebus.FilterTypeCorrelationFilter && p.CorrelationFilter != nil {
		cf := p.CorrelationFilter
		rule.FilterType = "correlation"
		rule.CorrelationID = str(cf.CorrelationID)
		rule.CorrelationProps = map[string]string{}
		for k, v := range cf.Properties {
			rule.CorrelationProps[k] = str(v)
		}
		for k, v := range map[string]*string{"$label": cf.Label, "$messageId": cf.MessageID, "$to": cf.To, "$replyTo": cf.ReplyTo, "$sessionId": cf.SessionID, "$contentType": cf.ContentType} {
			if v != nil && *v != "" {
				rule.CorrelationProps[k] = *v
			}
		}
		return rule
	}
	rule.FilterType = "sql"
	if p.SQLFilter != nil {
		rule.SQLExpression = str(p.SQLFilter.SQLExpression)
	}
	switch rule.SQLExpression {
	case "1=1":
		rule.FilterType = "true"
	case "1=0":
		rule.FilterType = "false"
	}
	return rule
}

func str(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func num(n *int64) int64 {
	if n == nil {
		return 0
	}
	return *n
}
