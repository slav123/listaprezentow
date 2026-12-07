package meta

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

var mdImgRe = regexp.MustCompile(`!\[[^\]]*\]\((https?://[^)\s]+)`)

func bestImage(text string) string {
	for _, m := range mdImgRe.FindAllStringSubmatch(text, 30) {
		l := strings.ToLower(m[1])
		if strings.Contains(l, ".svg") || strings.Contains(l, "logo") || strings.Contains(l, "icon") || strings.Contains(l, "sprite") {
			continue
		}
		return m[1]
	}
	return ""
}

func fetchJina(ctx context.Context, u *url.URL, key string) (Result, error) {
	req, _ := http.NewRequestWithContext(ctx, "GET", "https://r.jina.ai/"+u.String(), nil)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-Return-Format", "markdown")
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	resp, err := (&http.Client{Timeout: 25 * time.Second}).Do(req)
	if err != nil {
		return Result{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return Result{}, fmt.Errorf("jina status %d", resp.StatusCode)
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 3<<20))
	var out struct {
		Data struct {
			Title   string            `json:"title"`
			Content string            `json:"content"`
			Images  map[string]string `json:"images"`
		} `json:"data"`
	}
	if err := json.Unmarshal(b, &out); err != nil {
		return Result{}, err
	}
	r := Result{Title: strings.TrimSpace(out.Data.Title), Image: bestImage(out.Data.Content)}
	r.Amount, r.Currency = FindPrice(out.Data.Content)
	return r, nil
}
