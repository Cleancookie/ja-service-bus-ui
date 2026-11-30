package azure

import (
	"context"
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

// Counts reads live message counts. They are deliberately never cached.
func (a *ARM) Counts(ctx context.Context, namespaceID string, ref sb.EntityRef) (*sb.Counts, error) {
	start := time.Now()
	sub, rg, ns, err := parseNS(namespaceID)
	if err != nil {
		return nil, err
	}
	var d *armservicebus.MessageCountDetails
	switch ref.Kind {
	case sb.KindQueue:
		client, err := armservicebus.NewQueuesClient(sub, a.cred, nil)
		if err != nil {
			return nil, err
		}
		res, err := client.Get(ctx, rg, ns, ref.Name, nil)
		if err != nil {
			return nil, err
		}
		if res.Properties != nil {
			d = res.Properties.CountDetails
		}
	case sb.KindSubscription:
		client, err := armservicebus.NewSubscriptionsClient(sub, a.cred, nil)
		if err != nil {
			return nil, err
		}
		res, err := client.Get(ctx, rg, ns, ref.Topic, ref.Name, nil)
		if err != nil {
			return nil, err
		}
		if res.Properties != nil {
			d = res.Properties.CountDetails
		}
	default:
		return nil, fmt.Errorf("unknown entity kind %q", ref.Kind)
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
