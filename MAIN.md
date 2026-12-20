# Šťastný čas – specifikace (MVP / walking skeleton)

Stav: návrh k odsouhlasení · Verze: 0.1 · Navazuje na PLAN.md

## 1. Účel a rozsah

Šťastný čas je hra, ve které hráč dostává tichou notifikaci v „šťastnou“ minutu (např. 11:11, 12:34, 22:22). Notifikace zmizí s koncem minuty. Pokud hráč v dané minutě zareaguje, získá body. Čím méně v okolí minuty používal telefon, tím víc bodů dostane.

MVP je tenká kostra přes všechny vrstvy:

| Vrstva | Obsah |
|---|---|
| Android app (Kotlin) | Registrace, synchronizace času, plánování alarmů, notifikace s timeoutem, odeslání zachycení. |
| Backend (Go) | Registrace, serverový čas, validace zachycení, skóre, leaderboard. |
| Web | Veřejný žebříček a sdílitelná stránka hráče s OG tagy. |
| Hosting | Docker Compose, hotová image z Docker Hubu; TLS řeší panel/proxy před kontejnerem. |

### Mimo rozsah MVP
- Generovaný OG obrázek se skóre (zatím statický).
- iOS, push notifikace přes FCM (používají se lokální alarmy).
- Účty s e-mailem/heslem, sociální přihlášení.
- Přátelé, skupiny, chat, moderace přezdívek (kromě základní validace).
- Automatický deploy, Litestream, horizontální škálování.

## 2. Slovník

- **Šťastná minuta** – minuta lokálního času hráče ve tvaru HH:MM, kterou definuje server (např. `11:11`).
- **Zachycení (catch)** – hráčova reakce na notifikaci v okně šťastné minuty, přijatá serverem.
- **Okno minuty** – interval `[HH:MM:00, HH:MM:59]` v časové zóně hráče plus tolerance na latenci.
- **Usage** – agregovaný počet minut používání telefonu (bez detailů o aplikacích).
- **shareId** – náhodný veřejný identifikátor hráče pro URL, nezávislý na interním ID.

## 3. Klíčová rozhodnutí

| Oblast | Rozhodnutí | Zdůvodnění |
|---|---|---|
| Repozitář | Monorepo | Sdílený kontrakt, jedna změna API = jeden PR, jedna CI. |
| API | OpenAPI 3 jako single source of truth | Generuje se Go server i Kotlin klient. |
| Backend | Go, `chi`, `oapi-codegen` | Minimum závislostí, typově bezpečné handlery. |
| DB | SQLite (`modernc.org/sqlite`, bez cgo) | Nulová provozní režie, jedna statická binárka. |
| Migrace | `goose` + `go:embed` | Spouští se při startu, žádný externí krok. |
| Web | SSR přes `html/template` ve stejné binárce | Crawlery nespouští JS, OG tagy musí být ve statickém HTML. |
| Android | Compose, Retrofit klient z OpenAPI | Klient vždy odpovídá kontraktu. |
| Deploy | Docker Compose: jen backend, image z Docker Hubu | Server nebuilduje; TLS a doménu řeší hosting. |
| Image | Multi-arch `linux/amd64` + `linux/arm64` | Nezávislost na cílovém stroji. |

## 4. Struktura repozitáře

```
happytime/
├── api/openapi.yaml
├── backend/
│   ├── cmd/server/main.go
│   ├── internal/
│   │   ├── http/        # handlery (implementace vygenerovaného rozhraní)
│   │   ├── game/        # lucky minutes, Score()
│   │   ├── store/       # SQLite repository
│   │   ├── timesync/    # serverový čas, validace okna minuty
│   │   └── web/         # HTML stránky + templates/
│   ├── migrations/      # *.sql (goose), embed
│   ├── go.mod
│   └── Dockerfile
├── android/app/src/main/java/.../{data,domain,notify,ui}
├── deploy/{docker-compose.yml,deploy.sh}
├── .github/workflows/ci.yml
├── PLAN.md
└── MAIN.md
```

## 5. Funkční požadavky

### 5.1 Backend

| ID | Požadavek |
|---|---|
| B-1 | `POST /v1/players` vytvoří anonymního hráče, vrátí `playerId`, `token`, `shareId`. Opakovaná registrace se stejným `deviceHash` vrací chybu 409 (token se znovu nevydává). |
| B-2 | Token je náhodný (min. 256 bitů), v DB je pouze jeho hash. Autentizace hlavičkou `Authorization: Bearer <token>`. |
| B-3 | `GET /v1/time` vrací serverový UTC čas v ms. Nevyžaduje autentizaci. |
| B-4 | `GET /v1/lucky-minutes` vrací seznam šťastných minut definovaný serverem (včetně případných vah/vzorů). |
| B-5 | `POST /v1/catches` přijme zachycení, ověří časové okno podle serverového času a uloží zachycení se spočteným skóre. |
| B-6 | Zachycení je unikátní na `(player_id, local_date, lucky_minute)`; duplicitu odmítne s 409. |
| B-7 | Čas klienta se při validaci nepoužívá, rozhoduje pouze `received_at` na serveru. |
| B-8 | `POST /v1/catches` má in-memory rate limit per token (výchozí 10 požadavků/min), při překročení 429. |
| B-9 | `GET /v1/leaderboard` vrací JSON žebříček (stránkování, období `all`/`week`/`day`). |
| B-10 | `GET /healthz` vrací 200, pokud běží proces a odpovídá DB. |
| B-11 | Konfigurace pouze z ENV: `DB_PATH`, `LISTEN_ADDR`, `PUBLIC_URL`. |
| B-12 | Graceful shutdown na SIGTERM/SIGINT, strukturované logy (`log/slog`). |

### 5.2 Web

| ID | Požadavek |
|---|---|
| W-1 | `GET /` – HTML globální žebříček, serverově renderovaný, bez JS frameworku. |
| W-2 | `GET /p/{shareId}` – stránka hráče (přezdívka, celkové skóre, poslední zachycení) s tagy `og:title`, `og:description`, `og:image`, `og:url`. |
| W-3 | Neexistující `shareId` vrací 404 se stejnou odpovědí bez ohledu na důvod (anti-enumerace). |
| W-4 | Veškerý vložený text je escapován (`html/template`), přezdívky se nikdy nevkládají jako HTML. |

### 5.3 Android

| ID | Požadavek |
|---|---|
| A-1 | Při prvním spuštění registrace (přezdívka, hash device ID, časová zóna); token a `shareId` se uloží lokálně. |
| A-2 | Při startu a po návratu do popředí se načte `/v1/time` a spočítá offset vůči lokálním hodinám. |
| A-3 | Alarmy se plánují přes `AlarmManager.setExactAndAllowWhileIdle` podle šťastných minut a offsetu. |
| A-4 | Receiver zobrazí tichou notifikaci s `setTimeoutAfter` do konce minuty; po vypršení zmizí. |
| A-5 | Klepnutí na notifikaci odešle zachycení na server a zobrazí výsledné skóre nebo důvod zamítnutí. |
| A-6 | Alarmy se přeplánují po `BOOT_COMPLETED`, `TIME_SET`, `TIMEZONE_CHANGED`. |
| A-7 | Onboarding obrazovka vysvětlí a vyžádá oprávnění: `POST_NOTIFICATIONS` (13+), `SCHEDULE_EXACT_ALARM`/`USE_EXACT_ALARM` (12+), `PACKAGE_USAGE_STATS` (deep link do nastavení). |
| A-8 | Bez povolení `PACKAGE_USAGE_STATS` je hra použitelná, ale usage se neodesílá a skóre se počítá bez bonusu za nízké používání (viz 8). |
| A-9 | Odesílá se pouze agregát usage (minuty), nikdy seznam aplikací. |

Parametry: minSdk 26, Compose, Retrofit klient generovaný `openapi-generator`.

## 6. API kontrakt

Zdroj pravdy: `api/openapi.yaml`. Přehled:

| Metoda | Cesta | Auth | Účel |
|---|---|---|---|
| GET | `/healthz` | ne | Liveness. |
| POST | `/v1/players` | ne | Registrace. |
| PUT | `/v1/players/me/timezone` | ano | Oznámení IANA zóny (1 změna / 24 h). |
| GET | `/v1/time` | ne | Serverový čas (UTC ms). |
| GET | `/v1/lucky-minutes` | ano | Šťastné minuty. |
| POST | `/v1/catches` | ano | Zachycení → skóre. |
| GET | `/v1/leaderboard` | ano | JSON žebříček. |
| GET | `/` | ne | HTML žebříček. |
| GET | `/p/{shareId}` | ne | HTML stránka hráče. |

### Chybový formát
Všechny chyby `application/json`: `{ "code": "<strojový_kód>", "message": "<lidsky čitelný text>" }`.

| HTTP | `code` | Situace |
|---|---|---|
| 400 | `invalid_request` | Chybná struktura/hodnoty. |
| 401 | `unauthorized` | Chybějící/neplatný token. |
| 409 | `already_caught` / `device_registered` | Duplicitní zachycení / registrace. |
| 422 | `outside_window` | Zachycení mimo okno minuty. |
| 429 | `rate_limited` | Překročen limit. |

### Náčrt `POST /v1/catches`

Požadavek:
```json
{ "luckyMinute": "11:11", "usageMinutes": 12 }
```
Odpověď 201:
```json
{ "score": 140, "luckyMinute": "11:11", "localDate": "2026-12-19", "receivedAt": 1766142660123 }
```
`localDate` a okno minuty server odvozuje z `receivedAt` a zóny hráče (`tz_name`, jinak `tz_offset`).

## 7. Datový model (SQLite)

```sql
CREATE TABLE players (
    id          INTEGER PRIMARY KEY,
    device_hash TEXT    NOT NULL UNIQUE,
    token_hash  TEXT    NOT NULL,
    nickname    TEXT    NOT NULL,
    share_id    TEXT    NOT NULL UNIQUE,   -- náhodný, ne interní ID (anti-enumerace)
    tz_offset   INTEGER NOT NULL,          -- minuty vůči UTC (záloha, dokud není tz_name)
    tz_name     TEXT,                      -- IANA zóna, např. Europe/Prague (migrace 00003)
    tz_changed_at INTEGER,                 -- poslední změna zóny (ms), limit 1 za 24 h
    created_at  INTEGER NOT NULL
);

CREATE TABLE catches (
    id            INTEGER PRIMARY KEY,
    player_id     INTEGER NOT NULL REFERENCES players(id),
    lucky_minute  TEXT    NOT NULL,        -- "11:11"
    local_date    TEXT    NOT NULL,        -- YYYY-MM-DD v čase hráče
    received_at   INTEGER NOT NULL,        -- serverový UTC čas přijetí (ms)
    usage_minutes INTEGER,                 -- agregát, NULL = hráč nepovolil usage
    score         INTEGER NOT NULL,
    UNIQUE (player_id, local_date, lucky_minute)
);

CREATE INDEX catches_received_at ON catches (received_at);
```

PRAGMA: `journal_mode=WAL`, `busy_timeout=5000`, `foreign_keys=ON`.

Poznámky:
- `tz_name` je IANA zóna hráče (NULL = zóna ještě neoznámena); okno minuty se počítá v ní, takže letní čas řeší server. `tz_offset` je záloha pro hráče bez `tz_name`. `tz_changed_at` (unix ms) slouží k limitu jedné změny zóny za 24 h (viz otázka 8).
- Migrace jsou součástí binárky a spouští se při startu.

## 8. Skóre (`game.Score`)

Čistá funkce `Score(pattern string, usage int) int`, bez závislosti na HTTP a DB, pokrytá table-driven testy.

Pravidla jsou **předmětem otevřené otázky 1**. Návrh k odsouhlasení:

```
Score = base(pattern) × usageMultiplier(usage)

base:   22:22, 11:11, 00:00 ...... 100   (opakující se číslice)
        12:34, 23:45 ............. 70    (postupka)
        ostatní vzory ............ 40

usageMultiplier(usage minut za okno):
        0–5   → 2.0
        6–15  → 1.5
        16–30 → 1.0
        > 30  → 0.5
        neznámé (bez oprávnění) → 1.0
```

Požadavky: deterministické, bez zaokrouhlovacích chyb (celočíselné výsledky), `usage < 0` odmítnout, žebříček je součet skóre za zvolené období.

## 9. Anti-cheat a bezpečnost

- Zachycení je platné jen tehdy, když serverové `received_at` spadá do okna minuty v časové zóně hráče + tolerance +5 s. Čas klienta se ignoruje.
- Usage je nedůvěryhodná klientská hodnota; server ji pouze omezí na rozumný rozsah (0 až délka okna). Plná verifikace není součástí MVP (známé omezení).
- Token a device ID se v DB ukládají jen jako hash; `shareId` je náhodný a odděluje veřejnou identitu od interního ID.
- Rate limiting per token na `POST /v1/catches`.
- Přezdívka: 2–24 znaků, escapování při renderu, základní filtr řídicích znaků.
- Veřejně se zobrazuje pouze přezdívka, skóre a datum zachycení.
- Soukromí (GDPR): neukládá se e-mail, jméno ani seznam aplikací; usage je pouze agregát minut. Je třeba doplnit stránku se zásadami zpracování dat (před veřejným vydáním).

## 10. Nefunkční požadavky

| Oblast | Požadavek |
|---|---|
| Výkon | `POST /v1/catches` p95 < 200 ms při stovkách hráčů; leaderboard p95 < 300 ms. |
| Dostupnost | Jedna instance, cíl best-effort; restart nesmí ztratit potvrzené zápisy (WAL). |
| Přesnost času | Odchylka času klienta po synchronizaci < 1 s; plánování relativně k serveru. |
| Provoz | Jedna statická binárka, non-root distroless image, konfigurace jen z ENV. |
| Zálohy | Cron `sqlite3 .backup` na volume + kopie mimo server. |
| Pozorovatelnost | Strukturované logy, `/healthz`. |
| Kompatibilita | Android 8.0+ (API 26). |

## 11. Hosting a CI

- **Dockerfile**: multi-stage, `CGO_ENABLED=0`, runtime `gcr.io/distroless/static`, non-root.
- **docker-compose.yml**: `backend` z hotové image (`BACKEND_IMAGE`), volume na `DB_PATH`, port 8080.
- **deploy.sh**: lokální build + push na Docker Hub, pull a restart na serveru přes SSH. Bez CI.
- **GitHub Actions** (`.github/workflows/ci.yml`), při pushi na `main` a v pull requestech:
  - `api`: `redocly lint` a kontrola, že vygenerovaný kód odpovídá kontraktu,
  - `backend`: `golangci-lint` a `go test ./...`,
  - `android`: unit testy a debug APK přes `./gradlew`.
  Build a push multi-arch image se zatím neprovádí (probíhá ručně přes `deploy.sh`).
- **Deploy**: `deploy/deploy.sh user@server` (image se buduje lokálně, push na Docker Hub).

## 12. Testovací strategie

| Úroveň | Pokrytí |
|---|---|
| Unit | `game.Score` (table-driven), `timesync` (okno minuty, hranice, tolerance, změna dne, zóny). |
| Integrační | HTTP handlery proti SQLite v paměti/dočasném souboru: registrace, catch (platný, mimo okno, duplicitní), rate limit, leaderboard. |
| Kontrakt | `redocly lint` na `openapi.yaml`; CI kontrola, že vygenerovaný kód odpovídá kontraktu. |
| Web | Test renderu `/p/{shareId}`: přítomnost OG tagů, escapování, 404. |
| Android | Unit testy `domain` (offset, plánování); ruční E2E proti reálnému API. |

## 13. Plán kroků a Definition of Done

Každý krok končí odsouhlasením a navrženou commit message.

| # | Krok | Definition of Done |
|---|---|---|
| 1 | `api/openapi.yaml` | Kontrakt odsouhlasen, validní (`redocly lint`). |
| 2 | Backend skeleton | `main.go`, chi, `/healthz`, vygenerované stuby, SQLite + první migrace, `/v1/time`, `go test` zelený. |
| 3 | Registrace + catches | `POST /v1/players`, `POST /v1/catches` s validací okna, testy. |
| 4 | `game.Score()` | Pravidla odsouhlasena, table-driven testy. |
| 5 | Leaderboard | `GET /v1/leaderboard` + HTML stránky s OG tagy. |
| 6 | Deploy | Dockerfile, compose, běžící instance s TLS. |
| 7 | CI | Workflow `api` + `backend` + `android` zelený (lint, testy, debug build). Push image zatím mimo CI. |
| 8 | Android skeleton | Registrace, time offset, alarm, notifikace s timeoutem, onboarding oprávnění, odeslání catche proti reálnému API. |

Android je až po funkčním backendu záměrně: aplikace se testuje proti reálnému API místo mocků.

## 14. Akceptační kritéria MVP

1. Nová instalace se zaregistruje a dostane `shareId`.
2. V nastavené šťastné minutě přijde tichá notifikace, která po skončení minuty sama zmizí.
3. Klepnutí v okně minuty vytvoří zachycení se skóre; klepnutí po okně server zamítne (`outside_window`) i při posunutých hodinách telefonu.
4. Druhé zachycení stejné minuty ve stejný den je odmítnuto.
5. Hráč se objeví v `GET /v1/leaderboard` i na webovém žebříčku.
6. URL `/p/{shareId}` vložená do sociální sítě zobrazí náhled z OG tagů.
7. Po rebootu a změně časové zóny se alarmy přeplánují.
8. Backend běží za TLS na cílovém serveru a přežije restart kontejneru bez ztráty dat.

## 15. Otevřené otázky

| # | Otázka | Návrh / dopad |
|---|---|---|
| 1 | Pravidla bodování: vzory číslic a váha usage. | **Rozhodnuto**: návrh z 8, implementováno v `internal/game`. |
| 2 | Cílový server: Oracle Always Free (ARM) nebo Debian VPS. | Multi-arch image, neblokuje. |
| 3 | Doména pro API a web. | Nutná pro TLS a OG URL; blokuje krok 6. |
| 4 | Šťastná minuta v lokálním čase hráče, nebo globálně v jedné zóně. | **Rozhodnuto**: lokální čas, pevný `tz_offset` z registrace. Změnu zóny řeší otázka 8. |
| 5 | Okno měření usage: den, nebo posledních N hodin před minutou. | **Rozhodnuto**: posledních 60 min; server `usageMinutes` omezí na 60. |
| 6 | Obnova účtu při přeinstalaci (device hash vs. nový hráč). | Návrh pro MVP: nový hráč, bez obnovy. |
| 7 | Frekvence šťastných minut za den a jejich seznam. | **Rozhodnuto**: pevný seznam 7 minut (00:00, 11:11, 22:22, 12:34, 23:45, 13:31, 21:12) v `internal/game`; rate limit 10/min. Seznam lze upravit na jednom místě. |
| 8 | Změna `tz_offset` po registraci (letní čas, cestování). | **Rozhodnuto a implementováno**: server ukládá IANA zónu hráče (`players.tz_name`) a okno minuty počítá v ní, takže letní čas řeší sám. Klient zónu posílá při registraci (`timeZone`) a při změně přes `PUT /v1/players/me/timezone`; jiná zóna je povolena nejvýše jednou za 24 h (jinak 429 `rate_limited`), stejná zóna je no-op. Starší hráči bez zóny dál používají pevný `tz_offset`, dokud aplikace zónu neoznámí. Android plánuje alarmy v zóně, kterou zná server, takže sedí s jeho oknem. Binárka obsahuje `time/tzdata` (distroless image nemá data zón). |
