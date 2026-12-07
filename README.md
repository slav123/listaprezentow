# Lista prezentów

Rodzinna lista życzeń: Go + HTMX + odrobina vanilla JS. Interfejs po polsku.

## Uruchomienie
    go run ./cmd/server        # http://localhost:8080
    go test ./...

## Zmienne środowiskowe
ADDR (:8080), DB_PATH (data/prezenty.db), SESSION_SECRET (domyślnie generowany do data/secret.key),
SECURE_COOKIE=1 (za HTTPS), FIRECRAWL_API_KEY i JINA_API_KEY (opcjonalne),
RESIZE_URL_BASE (domyślnie https://app.resize.xyz/crop; puste = bez resize).

Pobieranie danych: direct fetch (OG/meta/JSON-LD) → Jina Reader → Firecrawl → ręczne uzupełnienie.
