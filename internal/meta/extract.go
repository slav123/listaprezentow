package meta

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"time"
)

type Result struct {
	Title    string
	Image    string
	Amount   string // "1299.00"
	Currency string // "PLN"
	Source   string // direct | jina | firecrawl | manual
}

func (r Result) Complete() bool { return r.Title != "" && r.Image != "" && r.Amount != "" }

var junkTitles = []string{"just a moment", "access denied", "attention required", "robot", "captcha", "403", "forbidden", "are you human", "verify you are", "cloudflare"}

// CleanTitle usuwa dopiski sklepów i zwraca "" dla tytułów będących śmieciem (blokady, sama domena).
func CleanTitle(t string) string {
	t = strings.TrimSpace(t)
	if i := strings.Index(t, " • Cena"); i > 0 { // Allegro: "... • Cena • Opinie - Allegro"
		t = t[:i]
	}
	t = strings.TrimSuffix(t, " - Allegro")
	t = strings.TrimSpace(t)
	l := strings.ToLower(t)
	if len(t) < 4 || (!strings.Contains(l, " ") && strings.Contains(l, ".") && !strings.ContainsAny(l, "0123456789")) {
		return "" // np. "allegro.pl"
	}
	for _, j := range junkTitles {
		if strings.Contains(l, j) && len(t) < 60 {
			return ""
		}
	}
	return t
}

// merge uzupełnia puste pola r wartościami z o.
func (r *Result) merge(o Result, src string) {
	used := false
	o.Title = CleanTitle(o.Title)
	if src == "jina" && o.Title == "" {
		o = Result{} // Jina trafiła na blokadę/captcha – jej obrazki i ceny też są śmieciami
	}
	if r.Title == "" && o.Title != "" {
		r.Title, used = o.Title, true
	}
	if r.Image == "" && o.Image != "" {
		r.Image, used = o.Image, true
	}
	if r.Amount == "" && o.Amount != "" {
		r.Amount, r.Currency, used = o.Amount, o.Currency, true
	}
	if used && r.Source == "" {
		r.Source = src
	}
}

type Extractor struct {
	FirecrawlKey string
	JinaKey      string
}

var ErrBadURL = errors.New("nieprawidłowy adres URL")

// NormalizeURL zwraca poprawny adres http(s).
func NormalizeURL(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, ErrBadURL
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return nil, ErrBadURL
	}
	return u, nil
}

// Extract: direct → Jina → Firecrawl. Zawsze zwraca wynik (może niepełny).
func (e *Extractor) Extract(ctx context.Context, raw string) (Result, error) {
	u, err := NormalizeURL(raw)
	if err != nil {
		return Result{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()

	var res Result
	if r, err := fetchDirect(ctx, u); err == nil {
		res.merge(r, "direct")
	}
	if !res.Complete() {
		if r, err := fetchJina(ctx, u, e.JinaKey); err == nil {
			res.merge(r, "jina")
		}
	}
	if !res.Complete() && e.FirecrawlKey != "" {
		if r, err := fetchFirecrawl(ctx, u, e.FirecrawlKey); err == nil {
			res.merge(r, "firecrawl")
		}
	}
	if res.Source == "" {
		res.Source = "manual"
	}
	return res, nil
}
