# Operacje: wdrożenie, backupy, utrzymanie

## Środowisko produkcyjne
- **Serwer:** TrueNAS (10.0.0.21, https://true.yak.monster), aplikacja custom `lista-prezentow` (Docker Compose).
- **Kontenery:** `lista` (aplikacja, port 8080 wewnątrz) oraz `tunnel` (cloudflared, tunel `lista`) → https://lista.yak.monster.
- **Dane:** dataset `/mnt/bigone/lista` zamontowany jako `/data` w kontenerze. Zawiera:
  - `prezenty.db` (+ `-wal`, `-shm`) – baza SQLite,
  - `secret.key` – klucz sesji (jeśli nie ustawiono `SESSION_SECRET`),
  - `img/` – cache zdjęć (można odtworzyć trybem admina),
  - `backups/` – dzienne kopie bazy.
- Poświadczenia tunelu Cloudflare i `ADMIN_CODE` są w konfiguracji aplikacji na TrueNAS (nie w repozytorium).

## Ochrona danych
Chroniona jest tylko baza danych:
1. **Kopia dzienna w aplikacji:** `VACUUM INTO` do `backups/`, przechowywanych jest 14 ostatnich.
2. **Snapshoty ZFS** datasetu `bigone/lista` (zadanie okresowe dzienne w TrueNAS).
Aplikacja jest bezstanowa poza tym katalogiem, więc odtworzenie = obraz + dane.

### Przywracanie bazy
1. TrueNAS → Apps → `lista-prezentow` → Stop.
2. Skopiuj wybrany plik z `backups/` (albo ze snapshotu ZFS) jako `prezenty.db`, usuń `prezenty.db-wal` i `prezenty.db-shm` (stare pliki WAL zepsują przywróconą bazę).
3. Uprawnienia: właściciel UID 65532 (użytkownik `nonroot` w obrazie).
4. Start.

## Aktualizacja aplikacji
1. `git push origin main` → Actions buduje i publikuje obraz `:latest`.
2. Gdy sekrety `TRUENAS_URL` + `TRUENAS_API_KEY` są ustawione, deploy dzieje się automatycznie.
3. Ręcznie (bez sekretów): TrueNAS → Apps → `lista-prezentow` → Update/Pull images, albo API:
   `POST /api/v2.0/app/pull_images` z ciałem `{"app_name":"lista-prezentow","options":{"redeploy":true}}`.

### Włączenie automatycznego deployu
1. W TrueNAS utwórz **osobny** klucz API (Credentials → Users → API Keys) dla CI.
2. W repo GitHub: Settings → Secrets → `TRUENAS_API_KEY` oraz `TRUENAS_URL=https://true.yak.monster`.

## Zmiana konfiguracji na NAS
Zmienne (`ADMIN_CODE`, `FIRECRAWL_API_KEY` itd.) edytuje się w definicji aplikacji (Apps → Edit, plik compose) i restartuje aplikację. Zmiana `SESSION_SECRET` wylogowuje wszystkich.

## Kod administratora
Ustaw długi, losowy `ADMIN_CODE` (zmiana w konfiguracji aplikacji + restart). Kod daje tylko możliwość odświeżania danych produktów, nie usuwania prezentów ani zmiany PIN-ów.

## Lokalny tunel (`make tunnel`)
**Nie używać**, gdy działa produkcja na NAS: rozdzieliłby ruch między NAS a lokalną (nieaktualną) bazę. Lokalny katalog `data/` jest archiwum sprzed migracji.

## Rozwiązywanie problemów
| Objaw | Co sprawdzić |
|---|---|
| Brak zdjęć/cen przy prezentach | Zaloguj się jako admin → „Uzupełnij brakujące”. Sklepy blokujące boty (Allegro) wymagają `FIRECRAWL_API_KEY`. |
| Zła cena | Edytuj ręcznie w podglądzie przy dodawaniu; admin ↻ pobiera cenę ponownie. |
| Strona nie otwiera się | TrueNAS → Apps: czy `lista` i `tunnel` są RUNNING; logi kontenera `tunnel`. |
| Po restarcie wszyscy wylogowani | Zmienił się `SESSION_SECRET` / zniknął `secret.key`. |
| „Zbyt wiele prób” przy PIN | Limit 5 błędów / 10 min; restart aplikacji czyści licznik. |
| Zapomniany PIN | Brak resetu w UI; wygeneruj hash bcrypt i wpisz w tabeli `lists.pin_hash` (po zatrzymaniu aplikacji). |

## Ograniczenia znanych decyzji
- Brak kont: bezpieczeństwo = PIN (4 cyfry) + limiter. To aplikacja rodzinna, nie system o wysokim poziomie ochrony.
- Pasek list jest sortowany alfabetycznie (stąd „Gabi” zawsze pierwsza).
