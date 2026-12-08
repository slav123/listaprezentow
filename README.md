# Lista prezentów

Rodzinna lista życzeń. Każda osoba ma własną listę chronioną 4-cyfrowym PIN-em. Wklejasz link do produktu, a aplikacja sama pobiera tytuł, cenę i zdjęcie. Interfejs jest po polsku.

**Produkcja:** https://lista.yak.monster (dom: TrueNAS, Cloudflare Tunnel)

Stos: Go (stdlib `net/http`) · HTMX · vanilla JS · SQLite (`modernc.org/sqlite`, bez cgo).

## Jak to działa dla użytkownika
- Na stronie głównej widać listy wszystkich osób (pasek z imionami, aktywna osoba jest podświetlona).
- **Nowa lista:** imię + PIN (dwa razy). Po utworzeniu jesteś zalogowany na tej liście.
- **Dodawanie prezentu:** zaloguj się PIN-em, wklej URL, sprawdź podgląd (tytuł/cena/zdjęcie da się poprawić ręcznie), zapisz.
- **Usuwanie:** ✕ na karcie (wymaga PIN-u właściciela).
- PIN zapamiętuje podpisane ciasteczko (30 dni, można być zalogowanym na kilku listach). 5 błędnych PIN-ów blokuje próby na 10 minut.
- **Tryb admina:** przycisk 🔑 → specjalny kod (`ADMIN_CODE`) → przycisk „Uzupełnij brakujące” albo ↻ przy pojedynczym prezencie. Pobiera ponownie brakujące zdjęcia i ceny.

## Uruchomienie lokalne
```
cp .env.example .env     # uzupełnij klucze
make start               # http://localhost:8080
make test                # go vet + testy
```

## Konfiguracja (zmienne środowiskowe / `.env`)
| Zmienna | Znaczenie |
|---|---|
| `ADDR` | adres nasłuchu (domyślnie `:8080`) |
| `DB_PATH` | plik SQLite (domyślnie `data/prezenty.db`) |
| `SESSION_SECRET` | klucz podpisu ciasteczek; puste = generowany do `secret.key` obok bazy |
| `SECURE_COOKIE` | `1` za HTTPS |
| `ADMIN_CODE` | kod trybu admina; puste = tryb wyłączony. Użyj długiego kodu |
| `FIRECRAWL_API_KEY` | opcjonalny fallback pobierania stron (np. Allegro) |
| `JINA_API_KEY` | opcjonalny klucz Jina Reader |
| `RESIZE_URL_BASE` | stary fallback miniatur (resize.xyz); puste = wyłączony |

## Architektura
```
cmd/server/            start, kopie zapasowe, graceful shutdown
internal/config/       konfiguracja (.env + env)
internal/store/        interfejs Store + SQLite (listy, prezenty)
internal/auth/         sesje (HMAC), PIN (bcrypt), limiter prób
internal/meta/         pobieranie danych produktu (patrz niżej), cache zdjęć
internal/web/          handlery, szablony, statyki (embed), tryb admina
```
**Pobieranie danych produktu** (pierwszy kompletny wynik wygrywa, pola scalane):
direct fetch (OG / meta / JSON-LD) → Jina Reader → Firecrawl → ręczne uzupełnienie.
Zabezpieczenia: blokada adresów prywatnych (SSRF), limit rozmiaru i czasu, filtr „śmieciowych” tytułów (np. captcha Allegro), rozpoznawanie ceny aktualnej (pomija ceny promocyjne/przesyłki).

**Zdjęcia** są pobierane przy dodaniu prezentu, kadrowane do 480×480 (JPEG) i serwowane lokalnie z `/img/{nazwa}` (katalog `img/` obok bazy). Dzięki temu nie zależą od sklepów.

## Wdrożenie (TrueNAS) i CI/CD
Opis operacyjny, backupy, przywracanie i rozwiązywanie problemów: [docs/OPERACJE.md](docs/OPERACJE.md).

Skrót: push do `main` → GitHub Actions (`test` → `image` → `deploy`) → obraz `ghcr.io/slav123/listaprezentow` (amd64+arm64). Krok `deploy` (pull + redeploy aplikacji przez API TrueNAS) uruchamia się tylko, gdy ustawione są sekrety `TRUENAS_URL` i `TRUENAS_API_KEY`.
