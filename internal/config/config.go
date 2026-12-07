package config

import (
	"crypto/rand"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
)

type Config struct {
	Addr          string
	DBPath        string
	Secret        []byte
	SecureCookie  bool
	AdminCode     string // pusty = tryb admina wyłączony
	FirecrawlKey  string
	JinaKey       string
	ResizeURLBase string // np. https://app.resize.xyz/crop ; puste = bez resize
}

func env(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
}

// loadDotEnv wczytuje KEY=VALUE z pliku .env (nie nadpisuje zmiennych już ustawionych).
func loadDotEnv(path string) {
	b, err := os.ReadFile(path)
	if err != nil {
		return
	}
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k, v = strings.TrimSpace(k), strings.Trim(strings.TrimSpace(v), `"'`)
		if _, set := os.LookupEnv(k); !set {
			os.Setenv(k, v)
		}
	}
}

func Load() (*Config, error) {
	loadDotEnv(".env")
	c := &Config{
		Addr:          env("ADDR", ":8080"),
		DBPath:        env("DB_PATH", "data/prezenty.db"),
		SecureCookie:  env("SECURE_COOKIE", "") == "1",
		AdminCode:     env("ADMIN_CODE", ""),
		FirecrawlKey:  env("FIRECRAWL_API_KEY", ""),
		JinaKey:       env("JINA_API_KEY", ""),
		ResizeURLBase: env("RESIZE_URL_BASE", "https://app.resize.xyz/crop"),
	}
	if s := env("SESSION_SECRET", ""); s != "" {
		c.Secret = []byte(s)
		return c, nil
	}
	path := filepath.Join(filepath.Dir(c.DBPath), "secret.key")
	if b, err := os.ReadFile(path); err == nil && len(b) >= 32 {
		c.Secret = b
		return c, nil
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return nil, err
	}
	key := []byte(hex.EncodeToString(raw))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	if err := os.WriteFile(path, key, 0o600); err != nil {
		return nil, err
	}
	c.Secret = key
	return c, nil
}
