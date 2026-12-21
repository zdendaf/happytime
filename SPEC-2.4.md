# Šťastný čas 2.4 – minuta z roku – specifikace

Rozšíření datové minuty ze [SPEC-2.1.md](SPEC-2.1.md) §2. Rok se rozdělí na čas: **2026 → 20:26**. Stav: **implementováno (kroky 1–3), nevydáno**. Cílové vydání: backend a Android (nový text vzoru), verze podle dalšího vydání.

## 1. Cíl a rozhodnutí uživatele (2026-12-21)

- Do datových minut přibývá **minuta z roku**: `HH:MM` = první dvě a poslední dvě číslice roku.
- Platí **každý den celého roku** a zároveň se vyhodnocuje shoda s datem (viz §2.3).
- Body jsou **menší než u datové minuty: 15 b.** (datová minuta má 30 b.).

### Mimo rozsah

- Jiné části roku (např. `YY:MM`), pohyblivé svátky, minuty z jiných údajů.
- Změna základu ostatních minut a násobků.

## 2. Pravidla

### 2.1 Která minuta je minutou z roku

Pro rok `Y` (z lokálního data zachycení) je minutou z roku `HH:MM`, kde `HH = Y / 100`, `MM = Y % 100`, pokud `HH ≤ 23` a `MM ≤ 59`. Jinak se pro ten rok minuta z roku **nevytvoří**.

| Rok | Minuta z roku |
|---|---|
| 2026 | 20:26 |
| 2031 | 20:31 |
| 2059 | 20:59 |
| 2060–2099 | žádná (MM ≥ 60) |
| 2100–2159 | 21:00–21:59 |

### 2.2 Zachycení a body

- Klepnutí v minutě z roku (tolerance 5 s po konci minuty jako u ostatních) **není chyba**, ale zachycení se `pattern = "year"` (nová hodnota, klient ji bere jako text).
- `baseScore = 15` (konstanta `game.YearBase`).
- `score = round( 15 × dayMultiplier × usageMultiplier × groupMultiplier )`. Sekundová vrstva se nepoužije (`secondsMultiplier = 1`). `dayMultiplier` podle SPEC-2.0 §4, `groupMultiplier` podle SPEC-2.2 §5.
- Jedno zachycení za minutu a den (stávající unikátní klíč).
- V `catches.kind` se ukládá **`date`** (minuta z roku je druh datové minuty), takže části, které rozlišují `lucky`, `personal` a `date` (parta, historie, web), se nemění. Vzor `year` se ukládá do `pattern` / odvozuje se z minuty a data jako u `date`.

### 2.3 Shoda s datem

- Pokud minuta z roku **je zároveň datovou minutou** daného dne (`DD:MM` nebo `MM:DD`), je to jedna minuta a platí **datová minuta** (30 b.). Dvojí zachycení ani součet se nedělá.
- V praxi to nastane jen pro roky, kde `HH:MM` je platné datum: např. 2012 → 20:12 je 20. 12. (jen ten den). Pro rok 2026 se to nestane (20:26 není platné datum), takže „shoda s datem“ pro 2026 žádný extra bonus nepřidává. Pravidlo je zapsané kvůli správnosti u jiných let.

### 2.4 Přednost při shodě minut

Jedno zachycení na minutu, přednost: šťastná minuta > osobní minuta (slot) > datová minuta > **minuta z roku**.

- Je-li minuta z roku zároveň **šťastná** (např. rok 2020 → 20:20, rok 2000 → 20:00), platí šťastná minuta se svým základem.
- Je-li zároveň minutou **slotu** hráče, platí osobní zachycení.

### 2.5 Soukromí

Rok je veřejný kalendářní údaj, žádný osobní údaj.

## 3. Změny kódu

### 3.1 `game`

- `const Year Pattern = "year"`, `const YearBase = 15`.
- `YearMinute(year int) (string, bool)` (§2.1).
- `DateMinutes(date)` zůstává beze změny (jen datové minuty). Nová funkce `YearMinuteOf(date string) (string, bool)` bere rok z lokálního data.
- `IsYearMinute(date, minute string) bool`: pravda, jen když je minuta minutou z roku a **není** datovou ani šťastnou minutou (přednost §2.4).
- Pořadí vyhodnocení v klasifikaci zachycení (`catches.go`): šťastná > osobní > datová > rok.

### 3.2 `http`

- `POST /v1/catches`: nová větev pro `year` (`pattern = year`, `base = YearBase`, `secMult = 1`, `dayMult` podle dne).
- `GET /v1/date-minutes?date=YYYY-MM-DD`: výsledek obsahuje i minutu z roku se `pattern = "year"` (pokud existuje a není zároveň datová nebo šťastná; jinak se uvede jednou s vyšším vzorem). Cache a validace beze změny.
- Web (`web.go`): u zachycení se vzorem `year` v historii text „Minuta z roku“ a základ 15.
- OpenAPI: v popisu `DateMinute.pattern` a `CatchResult.pattern` doplnit hodnotu `year`; po změně **spustit `go generate`** (CI kontroluje shodu).

### 3.3 `notify`

Vzor `year` dostane hledaná slova „new year“, „calendar“ a záložní GIF v `notify/gif.go` (zatím stejný jako u `date`, bez ověřování nového Giphy ID).

### 3.4 Android

- Čistá funkce `PatternLabel`: `year` → „Minuta z roku“.
- Řádek „Dnes také: …“ bere minuty z `GET /v1/date-minutes`, takže bude automaticky obsahovat i minutu z roku (např. „20:26 (rok)“).
- Verze aplikace se může zvýšit, ale změna je zpětně kompatibilní: starší klient zobrazí neznámý vzor jako text.

### 3.5 Dokumentace

SPEC-2.1 §2 odkazuje na tento dokument; README a `/privacy` se nemění (žádný nový údaj).

## 4. Testy

- `game`: `YearMinute` (2000, 2026, 2059, 2060, 2099, 2100, 2159, 2160), `IsYearMinute` s přednostmi (šťastná, datová, slot se testuje v `http`), shoda s datem (rok 2012 → 20.12.).
- `http`: zachycení 20:26 v roce 2026 = 15 b. × den; šťastný den ×2 → 30 b.; druhé zachycení téže minuty 409; zachycení 20:26 v roce 2060 je chyba (minuta z roku neexistuje); přednost šťastné minuty (rok 2020 → 20:20) a slotu; `GET /v1/date-minutes` pro 2026-12-21 vrací 21:12, 12:21 a 20:26.
- `notify`: hledaná slova pro `year`.
- Android: popisek vzoru `year`.

## 5. Postup a Definition of Done

| Krok | Obsah | Hotovo, když |
|---|---|---|
| 1 | `game` + testy; OpenAPI a `go generate` | `go test ./...` zelené |
| 2 | `http`, web, `notify`; testy | testy zelené, lint 0 issues |
| 3 | Android popisek (volitelně nová verze) | `testDebugUnitTest` zelené |
| 4 | Vydání | image na Docker Hub, GitHub Release, nasazení uživatelem |

## 6. Otevřené otázky

| # | Otázka | Výchozí volba |
|---|---|---|
| 1 | Base 15 b. | rozhodnuto uživatelem |
| 2 | Platnost | každý den roku; shoda s datem řeší §2.3 (rozhodnutí „a + b“) |
| 3 | Parta pro minutu z roku | ano (je to druh `date`) |
| 4 | Roky 2060–2099 bez minuty z roku | přijato (minuty 60+ neexistují) |

## 7. Odchylky od návrhu

- `GET /v1/date-minutes` vrací minutu z roku vždy **na konci seznamu** (po datových minutách) a jen tehdy, když zároveň není datová. Je-li šťastná, má vzor šťastné minuty (např. rok 2020 → `20:20:twin`), jinak `year`.
- Šťastná minuta z roku se nepočítá jako „rok“, ale jako běžná šťastná minuta (základ podle vzoru, ne 15 b.); v testech rok 2020 → 20:20 = `twin`, 40 b.
- Přednost „osobní minuta > rok“ nevyžadovala novou logiku: osobní větev je v `catches.go` před datovou a ročními minutami.
- Android: jen nový popisek vzoru `year` („Minuta z roku“) v `PatternLabel`, zpětně kompatibilní, verze se nemění. Řádek „Dnes také“ bere minuty ze serveru, takže minutu z roku ukáže sám.
- Záložní GIF a hledaná slova pro `year` jsou provizorní (stejné hodiny jako u `date`; nové Giphy ID se neověřovalo).
