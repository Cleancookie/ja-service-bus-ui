// Package audit reads the Cosmos DB audit log of Service Bus messages. It is
// read-only and cost-aware: every query targets one topic+month partition.
package audit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/data/azcosmos"

	"ja-service-bus-ui/internal/sb"
)

const container = "messages"

// listQuery includes the body: RU is driven by documents loaded, not fields
// returned (measured +9%), and it saves a point read per selected message.
const listQuery = "SELECT c.id, c.topic, c.month, c.properties, c.applicationProperties, c.bodyRaw, c.bodySize, c.bodyEncoding " +
	"FROM c WHERE c.topic=@topic AND c.month=@month ORDER BY c.properties.enqueuedTimeUtc DESC"

// Page is one window of history. Cursor is empty once Exhausted.
type Page struct {
	Messages  []sb.Message `json:"messages"`
	Cursor    string       `json:"cursor"`
	Exhausted bool         `json:"exhausted"`
}

// AccessError means the signed-in user lacks the Cosmos data-reader role.
type AccessError struct{ Account string }

func (e *AccessError) Error() string {
	return "You need the Cosmos DB Built-in Data Reader role on " + e.Account
}

var (
	ErrDisabled   = errors.New("audit history is disabled: no Cosmos endpoint in Settings")
	ErrNotAudited = errors.New("this namespace has no audit database")
)

// Client talks to one Cosmos account, taken from settings on every call so a
// changed endpoint applies without a restart.
type Client struct {
	cred     azcore.TokenCredential
	endpoint func() string
	now      func() time.Time

	mu        sync.Mutex
	cosmos    *azcosmos.Client
	cosmosFor string
}

func New(cred azcore.TokenCredential, endpoint func() string) *Client {
	return &Client{cred: cred, endpoint: endpoint, now: time.Now}
}

// Enabled reports whether an endpoint is configured.
func (c *Client) Enabled() bool { return strings.TrimSpace(c.endpoint()) != "" }

func (c *Client) client() (*azcosmos.Client, string, error) {
	ep := strings.TrimSpace(c.endpoint())
	if ep == "" {
		return nil, "", ErrDisabled
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cosmos == nil || c.cosmosFor != ep {
		cl, err := azcosmos.NewClient(ep, c.cred, nil)
		if err != nil {
			return nil, "", fmt.Errorf("audit endpoint %q: %w", ep, err)
		}
		c.cosmos, c.cosmosFor = cl, ep
	}
	return c.cosmos, account(ep), nil
}

// account is the Cosmos account name, the first host label of the endpoint.
func account(endpoint string) string {
	u, err := url.Parse(endpoint)
	if err != nil || u.Hostname() == "" {
		return endpoint
	}
	return strings.SplitN(u.Hostname(), ".", 2)[0]
}

// translate maps Cosmos HTTP failures to errors the UI can show as they are.
func translate(err error, acct string, notFound error) error {
	var re *azcore.ResponseError
	if !errors.As(err, &re) {
		return err
	}
	switch re.StatusCode {
	case http.StatusForbidden:
		return &AccessError{Account: acct}
	case http.StatusNotFound:
		return notFound
	}
	return err
}

// Databases lists the databases on the account: one per audited namespace.
func (c *Client) Databases(ctx context.Context) ([]string, error) {
	cl, acct, err := c.client()
	if err != nil {
		return nil, err
	}
	start := time.Now()
	var names []string
	var ru float32
	pager := cl.NewQueryDatabasesPager("SELECT * FROM d", nil)
	for pager.More() {
		resp, err := pager.NextPage(ctx)
		if err != nil {
			slog.Error("audit databases failed", "error", err, "ms", time.Since(start).Milliseconds())
			return nil, translate(err, acct, ErrNotAudited)
		}
		ru += resp.RequestCharge
		for _, d := range resp.Databases {
			names = append(names, d.ID)
		}
	}
	slog.Info("audit databases", "items", len(names), "ru", ru, "ms", time.Since(start).Milliseconds())
	return names, nil
}

// List reads one page of a topic's history, newest first. An empty cursor
// starts at the current month.
func (c *Client) List(ctx context.Context, db, topic, cur string, pageSize int) (*Page, error) {
	cl, acct, err := c.client()
	if err != nil {
		return nil, err
	}
	pos := cursor{Month: monthOf(c.now())}
	if cur != "" {
		if pos, err = decodeCursor(cur); err != nil {
			return nil, err
		}
	}
	ctr, err := cl.NewContainer(db, container)
	if err != nil {
		return nil, err
	}
	pageSize = min(max(pageSize, 1), maxPageSize)

	// Empty months are skipped so "Load more" always lands on data; each
	// empty partition costs ~3 RU and the retention floor bounds the walk.
	for {
		page, err := c.listMonth(ctx, ctr, acct, db, topic, pos, pageSize)
		if err != nil {
			return nil, err
		}
		if len(page.Messages) > 0 || page.Exhausted || page.next.Token != "" {
			return &page.Page, nil
		}
		pos = page.next
	}
}

const maxPageSize = 100

type monthPage struct {
	Page
	next cursor
}

func (c *Client) listMonth(ctx context.Context, ctr *azcosmos.ContainerClient, acct, db, topic string, pos cursor, pageSize int) (*monthPage, error) {
	opts := &azcosmos.QueryOptions{
		PageSizeHint: int32(pageSize),
		QueryParameters: []azcosmos.QueryParameter{
			{Name: "@topic", Value: topic},
			{Name: "@month", Value: pos.Month},
		},
	}
	if pos.Token != "" {
		opts.ContinuationToken = &pos.Token
	}
	pk := azcosmos.NewPartitionKey().AppendString(topic).AppendString(pos.Month)

	start := time.Now()
	resp, err := ctr.NewQueryItemsPager(listQuery, pk, opts).NextPage(ctx)
	if err != nil {
		slog.Error("audit query failed", "db", db, "topic", topic, "month", pos.Month, "error", err)
		return nil, translate(err, acct, ErrNotAudited)
	}
	msgs := make([]sb.Message, 0, len(resp.Items))
	for _, raw := range resp.Items {
		var d doc
		if err := json.Unmarshal(raw, &d); err != nil {
			slog.Warn("audit document skipped", "db", db, "topic", topic, "month", pos.Month, "error", err)
			continue
		}
		m := toMessage(d)
		m.Raw = string(raw)
		if len(m.Unparsed) > 0 {
			slog.Warn("audit document has unreadable properties", "db", db, "topic", topic, "id", d.ID, "fields", slices.Sorted(maps.Keys(m.Unparsed)))
		}
		msgs = append(msgs, m)
	}
	slog.Info("audit query", "db", db, "topic", topic, "month", pos.Month,
		"items", len(msgs), "ru", resp.RequestCharge, "ms", time.Since(start).Milliseconds())

	page := &monthPage{Page: Page{Messages: msgs}}
	if resp.ContinuationToken != nil && *resp.ContinuationToken != "" {
		page.next = cursor{Month: pos.Month, Token: *resp.ContinuationToken}
		page.Cursor = page.next.encode()
		return page, nil
	}
	next, ok, err := nextMonth(pos.Month, c.now())
	if err != nil {
		return nil, err
	}
	if !ok {
		page.Exhausted = true
		return page, nil
	}
	page.next = cursor{Month: next}
	page.Cursor = page.next.encode()
	return page, nil
}
