package meta

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

func fetchFirecrawl(ctx context.Context, u *url.URL, key string) (Result, error) {
	body, _ := json.Marshal(map[string]any{"url": u.String(), "formats": []string{"markdown"}, "onlyMainContent": false})
	req, _ := http.NewRequestWithContext(ctx, "POST", "https://api.firecrawl.dev/v1/scrape", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+key)
	resp, err := (&http.Client{Timeout: 35 * time.Second}).Do(req)
	if err != nil {
		return Result{}, err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 3<<20))
	if resp.StatusCode >= 400 {
		return Result{}, fmt.Errorf("firecrawl status %d", resp.StatusCode)
	}
	var out struct {
		Data struct {
			Markdown string         `json:"markdown"`
			Metadata map[string]any `json:"metadata"`
		} `json:"data"`
	}
	if err := json.Unmarshal(b, &out); err != nil {
		return Result{}, err
	}
	m := out.Data.Metadata
	s := func(k string) string { v, _ := m[k].(string); return strings.TrimSpace(v) }
	r := Result{Title: s("ogTitle"), Image: s("ogImage")}
	if r.Title == "" {
		r.Title = s("title")
	}
	if r.Image == "" {
		r.Image = bestImage(out.Data.Markdown)
	}
	r.Amount, r.Currency = FindPrice(out.Data.Markdown)
	return r, nil
}
