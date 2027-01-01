package settingsync

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/google/uuid"
)

type Client struct {
	baseURL    string
	pageLimit  int
	httpClient *http.Client
}

func NewClient(baseURL string, timeout time.Duration, pageLimit int) *Client {
	return &Client{
		baseURL:   baseURL,
		pageLimit: pageLimit,
		httpClient: &http.Client{
			Timeout:   timeout,
			Transport: &http.Transport{DisableCompression: true},
		},
	}
}

type sectionsItem struct {
	UserID string                     `json:"user_id"`
	Data   map[string]json.RawMessage `json:"data"`
}

func (c *Client) get(ctx context.Context, path string, query url.Values, dst any) error {
	u := c.baseURL + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("do request: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("settings returned %d", resp.StatusCode)
	}
	if err := json.NewDecoder(resp.Body).Decode(dst); err != nil {
		return fmt.Errorf("decode response: %w", err)
	}
	return nil
}

func (c *Client) ListSection(ctx context.Context, section string) (map[uuid.UUID]json.RawMessage, error) {
	out := make(map[uuid.UUID]json.RawMessage)
	after := ""
	for {
		q := url.Values{"section": {section}, "limit": {strconv.Itoa(c.pageLimit)}}
		if after != "" {
			q.Set("after", after)
		}
		var page struct {
			Items []sectionsItem `json:"items"`
			Next  string         `json:"next"`
		}
		if err := c.get(ctx, "/internal/v1/settings/sections", q, &page); err != nil {
			return nil, err
		}
		for _, item := range page.Items {
			id, err := uuid.Parse(item.UserID)
			if err != nil {
				return nil, fmt.Errorf("parse user id %q: %w", item.UserID, err)
			}
			if raw, ok := item.Data[section]; ok {
				out[id] = raw
			}
		}
		if page.Next == "" {
			return out, nil
		}
		after = page.Next
	}
}

func (c *Client) UserSection(ctx context.Context, userID uuid.UUID, section string) (json.RawMessage, bool, error) {
	var item sectionsItem
	if err := c.get(ctx, "/internal/v1/users/"+userID.String()+"/settings", url.Values{"section": {section}}, &item); err != nil {
		return nil, false, err
	}
	raw, ok := item.Data[section]
	return raw, ok, nil
}
