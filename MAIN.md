# Šťastný čas – specifikace (MVP / walking skeleton)

Stav: návrh k odsouhlasení · Verze: 0.1 · Navazuje na PLAN.md

Rozšíření hry (šťastné sekundy, šťastné dny, osobní čísla, zásady ochrany osobních údajů a smazání účtu) je popsáno v [SPEC-2.0.md](SPEC-2.0.md).

## 1. Účel a rozsah

Šťastný čas je hra o všímavosti. Některé minuty dne mají zajímavé číslice (11:11, 12:34, 20:22, 15:00…; za den jich je 143). Aplikace hráče **neupozorňuje**: musí si šťastného času sám všimnout a v tu chvíli klepnout na tlačítko v aplikaci. Server z vlastních hodin zjistí, jaká je u hráče minuta, a pokud je šťastná, připíše body podle vzácnosti vzoru číslic. Kdo povolil přístup k využití telefonu, dostane navíc bonus za to, že telefon před tím nepoužíval.

MVP je tenká kostra přes všechny vrstvy:

| Vrstva | Obsah |
|---|---|
| Android app (Kotlin) | Registrace, synchronizace časové zóny, tlačítko „Chytit“ a zobrazení výsledku. Žádné notifikace ani alarmy. |
| Backend (Go) | Registrace, serverový čas, validace zachycení, skóre, leaderboard. |
| Web | Veřejný žebříček a sdílitelná stránka hráče s OG tagy. |
| Hosting | Docker Compose, hotová image z Docker Hubu; TLS řeší panel/proxy před kontejnerem. |

### Mimo rozsah MVP
- Generovaný OG obrázek se skóre (zatím statický).
- iOS a jakékoli notifikace (šťastného času si hráč musí všimnout sám).
- Účty s e-mailem/heslem, sociální přihlášení.
- Přátelé, skupiny, chat, moderace přezdívek (kromě základní validace).
- Automatický deploy, Litestream, horizontální škálování.

## 2. Slovník

- **Šťastná minuta** – minuta lokálního času hráče ve tvaru HH:MM, jejíž číslice splňují některý ze vzorů v sekci 8 (např. `11:11`). Server je odvozuje pravidly, klient seznam nezná.
- **Usage** – dobrovolně hlášený agregát: počet minut používání telefonu za posledních 60 minut (bez detailů o aplikacích).
- **Zachycení (catch)** – hráčovo klepnutí na tlačítko v aplikaci v šťastné minutě, přijaté serverem.
- **Okno minuty** – interval `[HH:MM:00, HH:MM:59]` v časové zóně hráče plus tolerance na latenci.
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
| B-14 | Přenos účtu na jiné zařízení: přihlášený hráč vytvoří jednorázový 6místný kód (`POST /v1/players/me/link-code`, platí 5 min, nový kód ruší předchozí, max 5 žádostí/min). Na novém zařízení `POST /v1/players/link` (bez auth) kód vymění za nový token téhož hráče: v jedné transakci se spotřebuje kód, hráči se přepíše `device_hash` i token a starý token přestane platit (staré zařízení se odhlásí). Zařízení, které už má vlastní účet, dostane 409 `device_registered` (kód zůstává platný). Špatný, prošlý i použitý kód vrací stejné 400 `invalid_code`. |
| B-3 | `GET /v1/time` vrací serverový UTC čas v ms. Nevyžaduje autentizaci. |
| B-4 | Šťastné minuty server odvozuje pravidly z číslic času (sekce 8); seznam se klientům neprozrazuje. |
| B-5 | `POST /v1/catches` určí podle serverového času a zóny hráče aktuální minutu; je-li šťastná, uloží zachycení se skóre podle vzoru (a volitelného bonusu za `usageMinutes` z těla), jinak vrátí 422 `not_lucky_minute`. Záporné `usageMinutes` je 400, hodnota nad 60 se omezí na 60. |
| B-6 | Zachycení je unikátní na `(player_id, local_date, lucky_minute)`; duplicitu odmítne s 409. |
| B-7 | Čas klienta se nepoužívá, o minutě rozhoduje pouze serverový čas přijetí. Do tolerance 5 s po skončení minuty se bere v úvahu i předchozí minuta; vyhrává ta s vyšším skóre. |
| B-8 | `POST /v1/catches` má in-memory rate limit per token (výchozí 10 požadavků/min), při překročení 429 `rate_limited`. Navíc trest za chybná klepnutí (B-13). |
| B-9 | `GET /v1/leaderboard` vrací JSON žebříček (stránkování, období `all`/`week`/`day`). |
| B-10 | `GET /healthz` vrací 200, pokud běží proces a odpovídá DB. |
| B-11 | Konfigurace pouze z ENV: `DB_PATH`, `LISTEN_ADDR`, `PUBLIC_URL`; volitelně `BACKGROUND_URL` (zdroj fotky na pozadí webu, výchozí Picsum, `off` vypne) a `BACKGROUND_INTERVAL` (jak často měnit, výchozí `1h`). Server fotku stahuje sám, ukládá vedle databáze a servíruje na `/bg.jpg`; prohlížeč cizí server nekontaktuje. Volitelně `DISCORD_WEBHOOK_URL`: každé úspěšné zachycení se (na pozadí, bez opakování při selhání) oznámí na Discord; prázdné = nic se neposílá. Zpráva nese GIF (embed s patičkou „Powered by GIPHY“) podle vzoru zachycené minuty: server hledá přes Giphy API (`GIPHY_API_KEY`, rating `g`, jen hledaná slova vzoru, limit 3 s, na pozadí) a při selhání nebo bez klíče použije ručně vybraný záložní GIF. Volitelně správa hry (viz [SPEC-admin.md](SPEC-admin.md)): `ADMIN_ADDR` (adresa samostatného admin listeneru, např. `:8081`; prázdné = admin API vypnuto, port se nepublikuje) a `ADMIN_TOKENS` (`jmeno:role:sha256hex` oddělené čárkou, role `read`/`write`; při neplatné hodnotě se admin API nespustí a hlavní server běží dál). Veřejný server blokuje účty (403 `account_banned`), IP adresy a zařízení (403 `blocked`) podle admin API. |
| B-12 | Graceful shutdown na SIGTERM/SIGINT, strukturované logy (`log/slog`). |
| B-13 | Klepnutí mimo šťastnou minutu je chyba (422 `not_lucky_minute`). Tři chyby za lokální den jsou zdarma, každá další stojí 5 bodů a spustí cooldown 1, 2, 4 … nejvýše 60 min; během cooldownu server odmítne každé klepnutí s 429 `cooldown` a `retryAfterSec`. Počítadlo i cooldown se nulují o půlnoci v zóně hráče; duplicita (409) chyba není. |

### 5.2 Web

| ID | Požadavek |
|---|---|
| W-1 | `GET /` – HTML žebříček za posledních 7 dnů (klouzavé okno, [SPEC-2.3.md](SPEC-2.3.md)), serverově renderovaný, bez JS frameworku. |
| W-2 | `GET /p/{shareId}` – stránka hráče (přezdívka, body za 7 dnů a celkem, týdenní pořadí, poslední zachycení) s tagy `og:title`, `og:description`, `og:image`, `og:url`. |
| W-3 | Neexistující `shareId` vrací 404 se stejnou odpovědí bez ohledu na důvod (anti-enumerace). |
| W-4 | Veškerý vložený text je escapován (`html/template`), přezdívky se nikdy nevkládají jako HTML. |

### 5.3 Android

| ID | Požadavek |
|---|---|
| A-1 | Při prvním spuštění registrace (přezdívka, hash device ID, časová zóna); token a `shareId` se uloží lokálně. |
| A-2 | Hlavní obrazovka má tlačítko „Chytit!“; klepnutí zavolá `POST /v1/catches` a zobrazí minutu, vzor a body, nebo důvod zamítnutí (`not_lucky_minute`, `already_caught`, `rate_limited`, `cooldown`). |
| A-5 | Po chybě s cooldownem je tlačítko neaktivní a ukazuje odpočet; zpráva uvádí penalizaci a kolik chyb zdarma zbývá. |
| A-3 | Aplikace nezobrazuje seznam šťastných minut ani vlastní hodiny a neposílá notifikace; nepotřebuje žádná povinná oprávnění (jen `INTERNET`). |
| A-6 | Volitelně hráč povolí `PACKAGE_USAGE_STATS` (deep link do nastavení); při klepnutí aplikace pošle `usageMinutes` za posledních 60 min včetně vlastní aplikace. Bez povolení se neposílá nic a násobitel je ×1,0. Posílá se jen agregát, nikdy seznam aplikací. |
| A-4 | Po návratu do popředí aplikace oznámí serveru aktuální IANA zónu zařízení (`PUT /v1/players/me/timezone`, nejvýše jednou za 24 h). |

Parametry: minSdk 26, Compose, Retrofit klient generovaný `openapi-generator`.

## 6. API kontrakt

Zdroj pravdy: `api/openapi.yaml`. Přehled:

| Metoda | Cesta | Auth | Účel |
|---|---|---|---|
| GET | `/healthz` | ne | Liveness. |
| POST | `/v1/players` | ne | Registrace. |
| PUT | `/v1/players/me/timezone` | ano | Oznámení IANA zóny (1 změna / 24 h). |
| GET | `/v1/time` | ne | Serverový čas (UTC ms). |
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
| 422 | `not_lucky_minute` | Aktuální minuta hráče není šťastná (chyba; těla navíc `penalty`, `retryAfterSec`, `freeMissesLeft`). |
| 429 | `cooldown` / `rate_limited` | Cooldown po chybných klepnutích / překročen limit (těla navíc `retryAfterSec`). |

### Náčrt `POST /v1/catches`

Požadavek: tělo je volitelné, minutu určuje server. Hráč s povoleným usage pošle `{ "usageMinutes": 8 }`.

Odpověď 201:
```json
{ "score": 150, "baseScore": 100, "usageMultiplier": 1.5, "luckyMinute": "11:11", "pattern": "repeating", "localDate": "2026-12-19", "receivedAtMs": 1766142660123 }
```

Odpověď 422 (mimo šťastnou minutu, 4. chyba dne):
```json
{ "code": "not_lucky_minute", "message": "not a lucky minute", "penalty": 5, "retryAfterSec": 60, "freeMissesLeft": 0 }
```

Odpověď 429 (během cooldownu):
```json
{ "code": "cooldown", "message": "cooldown after missed taps", "retryAfterSec": 40 }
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
    usage_minutes INTEGER,                 -- hlášený agregát, NULL = hráč usage nepovolil
    score         INTEGER NOT NULL,
    UNIQUE (player_id, local_date, lucky_minute)
);

CREATE INDEX catches_received_at ON catches (received_at);

-- chybná klepnutí (mimo šťastnou minutu); penalty = 0 u chyb zdarma
CREATE TABLE misses (
    id           INTEGER PRIMARY KEY,
    player_id    INTEGER NOT NULL REFERENCES players(id),
    local_date   TEXT    NOT NULL,
    received_at  INTEGER NOT NULL,
    penalty      INTEGER NOT NULL,
    locked_until INTEGER NOT NULL        -- konec cooldownu (unix ms)
);
```

PRAGMA: `journal_mode=WAL`, `busy_timeout=5000`, `foreign_keys=ON`.

Poznámky:
- `tz_name` je IANA zóna hráče (NULL = zóna ještě neoznámena); okno minuty se počítá v ní, takže letní čas řeší server. `tz_offset` je záloha pro hráče bez `tz_name`. `tz_changed_at` (unix ms) slouží k limitu jedné změny zóny za 24 h (viz otázka 8).
- Migrace jsou součástí binárky a spouští se při startu.

## 8. Šťastné minuty a skóre (`internal/game`)

Šťastné minuty se neukládají jako seznam. Funkce `game.Classify("HH:MM")` je odvodí z číslic a vrátí vzor; `game.Score(pattern)` vrátí body. Minuta, která splňuje víc pravidel, dostane vzor s nejvyšším skóre (pořadí v tabulce). Bez závislosti na HTTP a DB, pokryto table-driven testy.

| Vzor (`pattern`) | Pravidlo | Příklady | Počet za den | Body |
|---|---|---|---|---|
| `repeating` | všechny číslice stejné | 00:00, 11:11, 22:22 | 3 | 100 |
| `sequence` | postupka s krokem ±1 nebo ±2 | 12:34, 23:45, 13:57 | 5 | 80 |
| `palindrome` | abba | 12:21, 21:12 | 13 | 60 |
| `pairs` | aabb | 11:22, 22:55, 11:00 | 15 | 50 |
| `twin` | hodiny = minuty | 13:13, 07:07 | 21 | 40 |
| `triple` | tři stejné číslice | 20:22, 11:10 | 76 | 30 |
| `round` | celá hodina | 15:00, 12:00 | 10 | 20 |

Celkem **143 šťastných minut denně**, včetně noci (nikdo nenotifikuje, takže spáč nic neztrácí). Každou minutu lze zachytit nejvýše jednou za den. Žebříček je součet skóre za zvolené období. Body = `round(základ vzoru × sekunda × den × telefon)`; sekundové a denní vrstvy a osobní čísla popisuje [SPEC-2.0.md](SPEC-2.0.md) (násobky se násobí, zaokrouhluje se jednou na konci, takže výsledek je vždy celé číslo). Bez šťastné sekundy a šťastného dne jsou oba násobky ×1 a platí původní `základ × telefon`.

| Vrstva | Pravidlo | Násobek |
|---|---|---|
| sekunda (`game.SecondsMultiplier`) | okamžik v toleranci ±1 s od šťastné sekundy `HH:MM:SS` uvnitř šťastné minuty (184 šťastných sekund denně) | ×3 samé stejné číslice, jinak ×2 (dvojice, zrcadlo, hodiny = minuty = sekundy, celá hodina, řada +1) |
| den (`game.DayMultiplier`) | `DD = MM`, `DDMM` je palindrom, státní svátek a Štědrý den; shoda `HH:MM` šťastné minuty s `DD:MM` data | ×2; shoda data a času ×3 (nesčítá se) |
| osobní číslo | každý hráč má 3 náhodné sloty od serveru; klepnutí v osobní minutě je zachycení se `pattern = personal`, základ 30 b. | `min(3,0; 1,0 + 0,1 × týdnů držení)` a ×2 za přesnou sekundu slotu |
| parta (`game.GroupMultiplierTenths`) | hráči, kteří chytí tutéž šťastnou nebo datovou minutu a potkají se (NFC, QR), viz [SPEC-2.2.md](SPEC-2.2.md); násobí se body už existujícího zachycení | `min(3,0; 1,0 + 0,5 × (n − 1))` pro `n` členů, přepočet všem členům; `score = round(raw × násobek)` |

### Bonus za nepoužívání telefonu (dobrovolný)

```
usageMultiplier(usage minut za posledních 60):
        0–5   → 2.0
        6–15  → 1.5
        16–30 → 1.0
        > 30  → 0.5
        neznámé (hráč nepovolil) → 1.0
```

Bonus je jen pro hráče, kteří povolí přístup k využití telefonu; ostatní mají ×1,0 (nejsou penalizováni, jen nezískají bonus ×2). Hráč s hodně používaným telefonem může naopak dostat ×0,5, takže povolení se nevyplatí všem. Vlastní aplikace se do používání počítá (hráč u ní sedí a sleduje čas, není to o náhodě).

### Trest za chybné klepnutí (`game.MissCost`)

Klepnutí v minutě, která není šťastná, je chyba. Počítá se za lokální den hráče:

| Chyba dne | Penalizace | Cooldown |
|---|---|---|
| 1.–3. | 0 | žádný (zdarma) |
| 4. | −5 b. | 1 min |
| 5. | −5 b. | 2 min |
| 6. | −5 b. | 4 min |
| 7.–9. | −5 b. | 8, 16, 32 min |
| 10. a další | −5 b. | 60 min |

Během cooldownu server odmítne každé klepnutí, i v šťastné minutě (429 `cooldown`), takže hráč o ni přijde. Počítadlo a cooldown se nulují o půlnoci v zóně hráče. Penalizace se odečítají od součtu bodů v žebříčku za stejné období (výsledek nejméně 0); do žebříčku se hráč dostane až po prvním zachycení. Duplicitní zachycení (409) chyba není.

## 9. Anti-cheat a bezpečnost

- Zachycení je platné jen tehdy, když serverové `received_at` spadá do okna minuty v časové zóně hráče + tolerance +5 s. Čas klienta se ignoruje.
- Klient neposílá minutu, takže ji nelze zfalšovat. Hlášené `usageMinutes` je nedůvěryhodné (server ho jen omezí na 0–60); zfalšovat lze pouze bonus, a to jen u hráčů, kteří si ho dobrovolně zapnou. Plná verifikace není součástí MVP.
- Automatizace: rate limit 10 požadavků/min chrání jen API před zahlcením. Mačkání tlačítka naslepo a hádání šťastných minut brzdí trest za chybná klepnutí (cooldown a penalizace, B-13). **Neřeší** skript, který zná pravidla (sekce 8) a volá API jen v šťastných minutách: ten žádnou chybu neudělá. Proti tomu by pomohlo ověření, že volá skutečná aplikace na skutečném zařízení (Play Integrity); mimo rozsah MVP.
- Token a device ID se v DB ukládají jen jako hash; `shareId` je náhodný a odděluje veřejnou identitu od interního ID.
- Rate limiting per token na `POST /v1/catches`.
- Propojovací kód (B-14): 6 číslic jde zkoušet, proto platí jen 5 minut, je jednorázový, v DB je jen hash a špatné pokusy se omezují (5 / 10 min na adresu klienta, 30 / 10 min globálně; adresa = poslední hodnota `X-Forwarded-For`, kterou přidává naše proxy; 409 `device_registered` se počítá jako pokus, aby nebyl věštírnou platných kódů). Důsledek globálního limitu: útočník může propojování dočasně zablokovat všem. Po přenosu se starý `device_hash` uvolní, takže starý telefon může založit nový účet (jako by byl druhý telefon). Ztracený telefon (obnova bez starého zařízení) tím vyřešen není.
- Přezdívka: 2–24 znaků, escapování při renderu, základní filtr řídicích znaků.
- Veřejně se zobrazuje pouze přezdívka, skóre a datum zachycení.
- Soukromí (GDPR): neukládá se e-mail, jméno ani seznam aplikací; aplikace čte používání telefonu jen s výslovným svolením hráče a odesílá pouze počet minut (bez seznamu aplikací). Zásady zpracování dat jsou na `GET /privacy`; účet a všechna data hráče smaže `DELETE /v1/players/me` (viz [SPEC-2.0.md](SPEC-2.0.md) §9).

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
| 8 | Android skeleton | Registrace, synchronizace zóny, tlačítko „Chytit“, odeslání catche proti reálnému API. (Původní verze s alarmy a notifikacemi byla nahrazena.) |

Android je až po funkčním backendu záměrně: aplikace se testuje proti reálnému API místo mocků.

## 14. Akceptační kritéria MVP

1. Nová instalace se zaregistruje a dostane `shareId`.
2. Aplikace nepošle žádnou notifikaci.
3. Klepnutí na „Chytit“ v šťastné minutě vytvoří zachycení se skóre podle vzoru; klepnutí v jiné minutě server zamítne (`not_lucky_minute`) i při posunutých hodinách telefonu.
4. Druhé zachycení stejné minuty ve stejný den je odmítnuto.
5. Hráč se objeví v `GET /v1/leaderboard` i na webovém žebříčku.
6. URL `/p/{shareId}` vložená do sociální sítě zobrazí náhled z OG tagů.
7. Po změně časové zóny a návratu do aplikace server počítá minutu v nové zóně (nejvýše jedna změna za 24 h).
8. Backend běží za TLS na cílovém serveru a přežije restart kontejneru bez ztráty dat.

## 15. Otevřené otázky

| # | Otázka | Návrh / dopad |
|---|---|---|
| 1 | Pravidla bodování: vzory číslic. | **Rozhodnuto**: sedm vzorů podle vzácnosti, sekce 8, implementováno v `internal/game`. Bonus za nízké používání telefonu je dobrovolný (sekce 8). |
| 2 | Cílový server: Oracle Always Free (ARM) nebo Debian VPS. | Multi-arch image, neblokuje. |
| 3 | Doména pro API a web. | Nutná pro TLS a OG URL; blokuje krok 6. |
| 4 | Šťastná minuta v lokálním čase hráče, nebo globálně v jedné zóně. | **Rozhodnuto**: lokální čas, pevný `tz_offset` z registrace. Změnu zóny řeší otázka 8. |
| 5 | Okno měření usage. | **Rozhodnuto**: posledních 60 min před klepnutím; server `usageMinutes` omezí na 60. |
| 6 | Obnova účtu při přeinstalaci / ztraceném telefonu. | Přenos ze starého zařízení řeší B-14; obnova bez starého zařízení (trvalý záložní kód) zatím ne. |
| 7 | Frekvence šťastných minut za den a jejich seznam. | **Rozhodnuto**: 143 minut denně odvozených pravidly (sekce 8), bez notifikací; rate limit 10/min. Pravidla a body se mění na jednom místě v `internal/game`. |
| 8 | Změna `tz_offset` po registraci (letní čas, cestování). | **Rozhodnuto a implementováno**: server ukládá IANA zónu hráče (`players.tz_name`) a okno minuty počítá v ní, takže letní čas řeší sám. Klient zónu posílá při registraci (`timeZone`) a při změně přes `PUT /v1/players/me/timezone`; jiná zóna je povolena nejvýše jednou za 24 h (jinak 429 `rate_limited`), stejná zóna je no-op. Starší hráči bez zóny dál používají pevný `tz_offset`, dokud aplikace zónu neoznámí. Android zónu posílá při návratu do popředí. Binárka obsahuje `time/tzdata` (distroless image nemá data zón). |
