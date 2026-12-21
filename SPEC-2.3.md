# Šťastný čas 2.3 – týdenní žebříček – specifikace

Změna veřejného žebříčku a stránky hráče z [MAIN.md](MAIN.md) (W-1, W-2). Hráči se porovnávají podle bodů z **posledních 7 dnů**; celkové body zůstávají v detailu hráče. Stav: **implementováno (kroky 1–3), nevydáno**. Jen backend a web, bez migrace, bez změny API a bez nové verze aplikace.

## 1. Cíle

1. Webový žebříček (`GET /`) řadí hráče podle bodů za **posledních 7 dnů** (klouzavé okno 7 × 24 h).
2. Detail hráče (`GET /p/{shareId}`) ukazuje body a počet zachycení **za 7 dnů i celkem** a **aktuální týdenní pořadí**.
3. Pravidla výpočtu (penalizace, zablokovaní hráči, zneplatněná zachycení) se nemění; mění se jen okno.

### Rozhodnutí uživatele (2026-12-21)

- Okno: **klouzavé 7 × 24 h** podle serverového času příjmu (`received_at`).
- Na webu zůstává **jediný pohled: týden**. Odkazy na Dnes a Celkem se nezobrazují.
- V žebříčku je **jen hráč se zachycením v okně**.
- Detail hráče: body za 7 dnů **a** celkem, počet zachycení za 7 dnů **a** celkem, aktuální pořadí v týdenním žebříčku.

### Mimo rozsah

- Změna API `GET /v1/leaderboard` (období `all`, `day`, `week` zůstávají beze změny, výchozí zůstává `all`).
- Změna aplikace (Android žebříček nepoužívá).
- Kalendářní týden s resetem, odměny a historie dřívějších týdnů.
- Obrázek pro sdílení (OG obrázek je jeden společný pro všechny stránky, zůstává).

## 2. Pravidla

### 2.1 Okno

- Konstanta `game.LeaderboardWindow = 7 * 24 * time.Hour`. Hranice okna je `since = now − LeaderboardWindow` a platí `received_at >= since` (zachycení přesně na hranici se počítá).
- Okno se vztahuje na zachycení (`catches.received_at`) i na penalizace za chyby (`misses.received_at`), jako dnes pro období `week`.
- API období `week` používá tutéž konstantu, takže web a API se nerozejdou.

### 2.2 Kdo je v žebříčku

- Hráč s **alespoň jedním platným zachycením v okně** (zneplatněná zachycení se nepočítají).
- Zablokovaní hráči (ban v čase `now`) se nezobrazují (beze změny).
- Skóre = `max(0, součet skóre zachycení v okně − součet penalizací v okně)` (beze změny).
- Řazení: skóre sestupně, při shodě **více zachycení v okně**, pak **dřívější registrace** (nižší `id`). Pořadí je deterministické (beze změny).
- Velikost stránky `webLeaderboardSize = 50` (beze změny).

### 2.3 Týdenní pořadí hráče

- `WeekRank` je pořadí hráče ve stejném řazení jako v §2.2: `1 + počet hráčů`, kteří jsou před ním (vyšší skóre, nebo shodné skóre a víc zachycení, nebo shoda obou a nižší `id`).
- Hráč **bez zachycení v okně** pořadí nemá (`WeekRank = 0`). Zablokovaný hráč stránku nemá (404, beze změny).
- Pořadí se počítá **nad všemi hráči**, i mimo prvních 50. Musí vždy sedět s pozicí v `Leaderboard()` (test §6).

## 3. Změny kódu

### 3.1 `game`

`LeaderboardWindow` (§2.1).

### 3.2 `store`

- `Leaderboard(ctx, sinceMs, nowMs, limit, offset)` zůstává; společné řazení a výpočet skóre se **vyčlení do jednoho SQL** (CTE `ranked`), aby `Leaderboard` a `WeekRank` nemohly dát různé pořadí.
- Nová funkce `WeekStats(ctx, playerID, sinceMs, nowMs) (WeekStats, error)` s polem `Score`, `Catches`, `Rank` (0 = nemá).
- `PlayerSummary` dostane pole `WeekScore`, `WeekCatches`, `WeekRank`. `PlayerSummaryByShareID` je naplní (parametr `sinceMs`).
- Žádná migrace; stačí stávající indexy `catches_received_at` a `misses_received_at`.

### 3.3 `http` a šablony

- `GetLeaderboardPage`: `since = now − LeaderboardWindow` místo `nil`.
- `leaderboard.html`:
  - nadpis nad seznamem **„Posledních 7 dnů“** a krátká věta „Žebříček počítá body za posledních 7 dnů. Celkové body najdeš v detailu hráče.“,
  - u řádku „N zachycení“ je počet **v okně**, body jsou **v okně**,
  - prázdný stav: **„Za posledních 7 dnů zatím nikdo nechytil.“**
- `player.html` (hlavní karta):
  - velké číslo = **body za 7 dnů**, popisek „za posledních 7 dnů“,
  - řádek „Celkem: {{.TotalScore}} b.“,
  - řádek „Zachycení: {{.WeekCatches}} za 7 dnů, {{.Catches}} celkem“,
  - řádek **„{{.WeekRank}}. místo tento týden“**, jen když `WeekRank > 0`; jinak „Tento týden zatím bez zachycení.“.
- `playerPage` dostane `WeekScore`, `WeekCatches`, `WeekRank`.
- Popis pro sdílení (`og:description`, `description`): `„%s má %d b. za posledních 7 dnů (celkem %d b.). Dokážeš ho porazit?“`.
- CSP, bezskriptovost a vzhled beze změny.

### 3.4 API a dokumentace

- `api/openapi.yaml`: v popisu `LeaderboardPeriod` zpřesnit „`week` = posledních 7 × 24 h“ (jen text, bez změny schématu).
- `MAIN.md` (W-1, W-2) a README: popsat týdenní žebříček.

## 4. Soukromí

Beze změny. Zobrazují se jen dosud veřejné údaje (přezdívka, body, počet zachycení); přibývá jen jejich rozdělení na týden a celkem.

## 5. Důsledky

- Hráč, který nechytil 7 dnů, z hlavní stránky zmizí (jeho detail zůstává a ukazuje „bez zachycení“).
- Klouzavé okno plynule shazuje nejstarší body, pořadí se mění během dne, ne najednou.
- V klidných týdnech může být seznam krátký nebo prázdný (§3.3).

## 6. Testy

- `store`:
  - hranice okna (zachycení v `since` se počítá, o ms dříve ne), penalizace jen z okna, zneplatněná zachycení a zablokovaní hráči,
  - hráč jen se starými zachyceními není v žebříčku a nemá pořadí,
  - shoda bodů: více zachycení, pak nižší `id`,
  - **`WeekRank` hráče vždy odpovídá jeho pozici v `Leaderboard()`** (včetně hráče mimo prvních 50, dosažitelné menším limitem v testu),
  - `PlayerSummary`: `WeekScore`, `WeekCatches`, `WeekRank`, `TotalScore` nezávislé.
- `http` (web):
  - žebříček řadí podle týdenních bodů a hráč s vysokým celkem, ale bez zachycení v týdnu, tam není,
  - prázdný stav, nadpis „Posledních 7 dnů“,
  - detail hráče ukazuje týden i celkem, pořadí, jinak řádek „bez zachycení“,
  - popis pro sdílení obsahuje týdenní i celkové číslo,
  - API `period=all` a `period=week` beze změny (regrese).
- Hodiny v testech přes testovací `clock`.

## 7. Postup a Definition of Done

| Krok | Obsah | Hotovo, když |
|---|---|---|
| 1 | `game.LeaderboardWindow`, sdílený SQL, `WeekStats`, `PlayerSummary`; testy | `go test ./...` zelené |
| 2 | Web: žebříček a detail hráče, popis pro sdílení | testy `http` zelené, vizuální kontrola |
| 3 | Dokumentace (OpenAPI popis, MAIN.md, README) | CI zelené, lint 0 issues |
| 4 | Vydání (jen backend image, bez nové aplikace) | image na Docker Hub, nasazení uživatelem, kontrola produkce |

## 8. Otevřené otázky

| # | Otázka | Výchozí volba |
|---|---|---|
| 1 | Délka okna | 7 dnů, konstanta `game.LeaderboardWindow` |
| 2 | Velikost webového žebříčku | 50 řádků, beze změny |
| 3 | Odkaz na Celkem/Dnes z webu | žádný (rozhodnutí uživatele); lze doplnit později |
| 4 | Shoda bodů | více zachycení v okně, pak dřívější registrace |

## 9. Odchylky od návrhu

- Místo rozšíření `PlayerSummary` je samostatná funkce `Store.PlayerWindowStats(playerID, sinceMs, nowMs)` (výsledek `WeekStats{Score, Catches, Rank}`). `PlayerSummaryByShareID` se nemění a stránka hráče obě volání skládá v `GetPlayerPage`. Důvod: nesahat na signaturu používanou v mnoha testech.
- Sdílený SQL je konstanta `rankedCTE` v `store/leaderboard.go`; `Leaderboard` i `PlayerWindowStats` ji používají, takže pořadí nemůže divergovat. Test `TestWindowLeaderboardAndRank` ověřuje shodu pořadí pro všechny hráče a pro pořadí mimo zobrazenou stránku.
- Stávající testy (`TestPlayerPageOGTags`, `TestLeaderboardPage`, `TestVoidedCatchLeavesLeaderboard`, `TestPartyFlow`) se upravily na nové texty; přibyl webový test `TestWeeklyLeaderboardAndPlayerPage` (posun hodin o 8 dní).
- Hlavní stránka měla v CSS už styl pro `h2` uvnitř `.card`; nadpis „Posledních 7 dnů“ používá inline `margin:0` jako ostatní prvky. Vzhled zatím jen ověřen testem textu, ne vizuálně v prohlížeči.
