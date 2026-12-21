# Šťastný čas 2.1 – specifikace

Rozšíření [SPEC-2.0.md](SPEC-2.0.md). Dvě změny: **datová minuta** (datum jako čas) a **ruční nastavení osobních čísel**. Stav: **implementováno v pracovním stromu (kroky 1–4), nevydáno** (krok 5 Vydání zbývá). Odchylky od návrhu jsou v sekci „Odchylky“. Cílové vydání: backend + Android **0.8.0** (versionCode 8).

Tato specifikace **mění** dvě pravidla z 2.0: §5.1 („hráč si čas nevybírá“) a §9 bod 3 („nesmí vzniknout zadávané číslo“). Hráč smí od 2.1 zadat výhradně **čas dne**; dál platí zákaz volného textu, data narození, telefonu a jiných údajů (§4).

## 1. Cíle

1. **Datová minuta**: datum dne se stane časem. Dnes je 21.12., takže se dá chytit 21:12.
2. **Ruční osobní čísla**: hráč si čas slotu může zadat sám. Náhodné losování zůstává jako alternativa.

## 2. Datová minuta

### 2.1 Které minuty to jsou

Pro lokální datum hráče `DD.MM.` jsou datovými minutami:

- `DD:MM`, pokud `DD ≤ 23` (např. 21.12. → 21:12),
- `MM:DD`, vždy (např. 24.12. → 12:24; 21.12. → 12:21).

Jsou-li oba tvary stejné (12.12. → 12:12), je datová minuta jedna. Za den tedy jsou **1 nebo 2** datové minuty: dvě ve dnech 1.–23. s `DD ≠ MM`, jedna ve dnech s `DD = MM` a ve dnech 24.–31. (jen `MM:DD`).

### 2.2 Zachycení a body

- Datová minuta, která je zároveň **šťastná** (`game.Classify`, např. 21:12 palindrom, 11:11), se chová jako šťastná minuta se stávajícím základem. Pravidlo „shoda data a času“ (×3, `date_time_match`, SPEC-2.0 §4) se **rozšiřuje** i na tvar `MM:DD`: platí, rovná-li se minuta `DD:MM` nebo `MM:DD` data.
- Datová minuta, která šťastná **není** (např. 15:03 dne 15.3.), je samostatné zachycení se `pattern = "date"`. Není to chyba.
  - `baseScore = 30`
  - `score = round( 30 × dayMultiplier × usageMultiplier )`
  - `dayMultiplier` podle SPEC-2.0 §4 (na obyčejný den ×1, na šťastný den ×2). Shoda data a času (×3) se na ni nevztahuje, ta platí jen pro šťastné minuty.
  - Sekundová vrstva se na datovou minutu nevztahuje (`secondsMultiplier = 1`, `exactSecond` se vyplní jako u ostatních).
- Platí jedno zachycení za minutu a den (stávající unikátní klíč `(player_id, local_date, lucky_minute)`). Tolerance 5 s po konci minuty jako u ostatních.
- **Přednost při shodě minut** (jedno zachycení na minutu): šťastná minuta > osobní minuta (slot) > datová minuta. Je-li dnešní datová minuta zároveň minutou některého slotu, počítá se jako osobní zachycení a datové se ten den neuděluje.
- Datová minuta není šťastná minuta pro účely `Classify`; tabulka 143 minut zůstává beze změny.

### 2.3 Losování slotů

Losování slotů (SPEC-2.0 §5.1) se **neomezuje** podle dnešního data (datum se mění každý den, slot zůstává). Kolize řeší přednost v §2.2.

### 2.4 Soukromí

Datová minuta je veřejný kalendář, žádný osobní údaj.

## 3. Ruční osobní čísla

### 3.1 Pravidla

- Hráč nastaví čas slotu: `HH:MM` nebo `HH:MM:SS`. Bez sekund server **vylosuje** sekundu 0–59 (`crypto/rand`).
- Podmínky (stejné jako u losování): čas leží v **6:00–23:59**, minuta **není šťastná** podle `Classify`, minuta se **neshoduje** s jiným slotem téhož hráče a **není minutou, kterou hráč dnes zachytil**.
- Změna **vynuluje stáří** slotu (násobek se vrací na ×1,0), jako nové vylosování.
- Limit: **jedna změna za lokální den pro celého hráče**, sdílený s „nové vylosování“ (§5.4 SPEC-2.0). Druhá změna ten den dostane 429 `reroll_limit`.
- Nastavit stejný čas, jaký slot už má, je chyba (400 `invalid_slot`), aby si hráč nemohl „vynulovat“ stáří bez změny, ani spálit denní limit.
- Nové vylosování slotu (`reroll`) slot vrátí do stavu „náhodný“.

### 3.2 Soukromí (rozhodnutí)

- Ukládá se **jen čas dne**, žádný popisek, žádný volný text. Zadat jde jen platný čas.
- U ručně nastaveného slotu se **čas na veřejné stránce hráče (`/p/{shareId}`) nezobrazuje**: zobrazí se „vlastní čas“ a násobek. Důvod: hráč si může zvolit čas s osobním významem. Čas vidí vlastník v aplikaci. Náhodně přidělené sloty se zobrazují jako dosud.
- Oznámení v Discordu se nemění (čas slotu v nich není, jen označení „osobní číslo“).
- Zásady ochrany osobních údajů (`/privacy`) se doplní: osobní čísla mohou být vybrána hráčem (jen čas dne), hráč nemá zadávat čas s osobním významem, ručně zadaný čas se nezveřejňuje.
- Smazání účtu maže sloty jako dosud (kaskáda).

### 3.3 Anti-cheat

Hráč může nastavit libovolnou povolenou minutu, takže si může zvolit minutu s nejmenší konkurencí nebo „oblíbenou“. Hodnota slotu ale roste jen stářím (strop ×3,0 po 20 týdnech) a změna stáří maže. Kdo čas často mění, nic nezíská. Maximum za slot a den (bez speciálních dnů) zůstává 180 b., takže hráč při ruční volbě **nezíská víc než dnes při náhodné**.

## 4. API (`api/openapi.yaml`)

Všechny změny jsou **zpětně kompatibilní**: Android klient má `ignoreUnknownKeys`.

| Změna | Popis |
|---|---|
| `PUT /v1/players/me/slots/{slot}` | tělo `{time: "HH:MM" \| "HH:MM:SS"}`; 200 vrací `PlayerSlot`; 400 `invalid_slot`; 404 neexistující slot; 429 `reroll_limit` (sdílený denní limit) |
| `GET /v1/date-minutes?date=YYYY-MM-DD` | veřejné, cachovatelné (`max-age=86400`); `{date, minutes:[{time, pattern}]}`, kde `pattern` je `date` nebo vzor šťastné minuty (např. `palindrome`), pokud je datová minuta zároveň šťastná; `date` je povinné, neplatné datum 400 |
| `PlayerSlot` | nové pole `custom` (boolean): `true`, byl-li čas nastaven ručně |
| `CatchResult.pattern` | nová hodnota `date`; klient ji bere jako text (ne uzavřený výčet) |
| chybový kód | nový `invalid_slot` (400); sdílený denní limit dál vrací `reroll_limit` |

`PUT` má stejný rate limit (`actionLimiter`) jako `reroll`.

## 5. Datový model (migrace `backend/migrations/00008_custom_slots.sql`)

```sql
ALTER TABLE player_slots ADD COLUMN custom INTEGER NOT NULL DEFAULT 0;   -- 1 = čas zadal hráč
```

- `reroll` nastaví `custom = 0`, `PUT` nastaví `custom = 1`.
- `catches.kind` dostane novou hodnotu `date` (sloupec je volný text, bez migrace). Staré řádky beze změny.
- Žebříček, historie a souhrn využívají uložené `score`; nic se zpětně nepřepočítává.

## 6. Klient

### 6.1 Android 0.8.0 (versionCode 8)

- **Karta „Moje čísla“**: u každého slotu tlačítko „Změnit“ s výběrem času (hodiny, minuty, volitelně sekundy; mimo 6:00–23:59 a šťastné minuty se zobrazí srozumitelná chyba) a potvrzením („Přijdeš o násobek ×1,8“). Stav „změna dnes není k dispozici“ podle `rerollAvailable`. Označení „vlastní“ u ručně nastavených.
- **Dnešní datové minuty**: řádek na hlavní obrazovce „Dnes také: 21:12, 12:21 (datum)“ podle `GET /v1/date-minutes` pro lokální datum zařízení.
- Tlačítko „Chytit!“ v datové minutě funguje jako v šťastné (výsledek ze serveru).
- Výsledek zachycení: u `date` rozpis „datum 30 × den × telefon“.
- Texty chyb `invalid_slot` a `reroll_limit` česky.

### 6.2 Web

- Stránka hráče: ručně nastavené sloty bez času („vlastní čas ×1,8“), historie rozlišuje „Datum“.
- Zásady ochrany osobních údajů podle §3.2.

### 6.3 Discord a GIFy

Vzor `date` dostane hledané slovo a záložní GIF v `notify/gif.go` (odpovídá tomu, co je u ostatních vzorů); oznámení nic dalšího nepřidává.

## 7. Testy

- `game`: `DateMinutes` (dny 1–31, měsíce 1–12, `DD = MM`, `DD > 23`, přestupný rok), rozšíření `date_time_match` o `MM:DD`, skóre datové minuty (obyčejný a šťastný den), přednost šťastná > osobní > datová.
- `store`: `SetSlot` (podmínky §3.1, reset stáří, `custom`, sdílený denní limit s `reroll`, stejný čas = chyba, minuta zachycená dnes), `reroll` nuluje `custom`.
- `http`: `PUT` (200, 400 `invalid_slot` pro šťastnou minutu / mimo okno / duplicitní minutu, 404, 429), `GET /v1/date-minutes` (běžný den, 24.12., neplatné datum, cache hlavička), zachycení datové minuty (není chyba, body, `pattern = date`, jedno za den), shoda minuty slotu a data, veřejná stránka neukazuje čas ručního slotu.
- Android: formátování a validace času, texty chyb, jednotkové testy `AccessMessages`/`SlotMessages`.

## 8. Postup a Definition of Done

| Krok | Obsah | Hotovo, když |
|---|---|---|
| 1 | `game`: `DateMinutes`, skóre, přednost; OpenAPI; testy | `go test ./...` zelené |
| 2 | Migrace 00008, `PUT` slotu, `date-minutes`, zachycení datové minuty, web | testy `store` a `http` zelené; smoke test migrace 7 → 8 |
| 3 | Zásady soukromí, README, GIF vzor `date` | stránka a README aktualizované |
| 4 | Android 0.8.0 | `testDebugUnitTest` zelené, release APK podepsaný stejným klíčem |
| 5 | Vydání | image na Docker Hub, GitHub Release, nasazení uživatelem |

Rozhodnutí uživatele (2026-12-21): datová minuta `DD:MM` i `MM:DD`; základ datové minuty 30 b. × násobek dne; ruční čísla jen jako čas, změna maže stáří, jedna změna za den.

## 9. Odchylky

Stav implementace (2026-12-21): kroky 1–4 hotové, krok 5 (Vydání: image, GitHub Release, nasazení) neproveden.

1. **Čas ručního slotu unikal i jinak, než spec popisuje.** §3.2 předpokládá, že v Discordu čas slotu není, jenže oznámení o osobním zachycení dosud uvádělo minutu zachycení, a také historie na stránce hráče (název řádku, čas události) a „Poslední“ ukazují minutu. Proto migrace `00008_custom_slots.sql` kromě `player_slots.custom` přidává `catches.custom_slot INTEGER NOT NULL DEFAULT 0` (1 = osobní zachycení slotu s ručně zadaným časem). U takových zachycení se na veřejné stránce hráče místo minuty píše „Osobní číslo (vlastní čas)“ a u události jen datum (bez hodiny), „Poslední“ ukazuje „vlastní čas“ a oznámení na Discord se posílá bez minuty („Osobní číslo (osobní ×1,8): …“). Vlastník vidí minutu dál ve výsledku zachycení v aplikaci. Starým řádkům zůstává `custom_slot = 0`. Zbývající stopa, kterou nelze odstranit: samotný okamžik odeslání zprávy na Discord prozrazuje čas zachycení (komunitní kanál); rozhodnutí, zda oznámení ručních slotů na Discord vůbec posílat, je na správci.
2. **Oznámení datové minuty** na Discord má text „Datová minuta **15:03** (den ×2): …“ (nadpis podle `pattern = date`, ne „Šťastná minuta (Datum)“).
3. **Záložní GIF pro `date`**: hledaná slova „calendar“, „time flies“; záložní GIFy jsou zatím stejné hodiny jako u `round` (nové Giphy ID nešlo bez sítě ověřit). Lze později vyměnit za kalendářový GIF.
4. **`GET /v1/date-minutes`** přijímá jen data z let 1970–2200 (jako `lucky-days`), jiná dávají 400; chybějící nebo prázdné `date` také 400.
5. **Pořadí kontrol u `PUT /v1/players/me/slots/{slot}`**: 404 (slot) → 400 `invalid_slot` pro tvar a okno 6:00–23:59 a šťastnou minutu → 429 `reroll_limit` → 400 `invalid_slot` pro kolizi s jiným slotem, dnes zachycenou minutu a shodný čas. Chyba nikdy nespotřebuje denní limit.
6. **Stejný čas**: bez zadaných sekund je chybou i stejná minuta jako dosavadní (sekunda se losuje); se zadanými sekundami je chybou jen shodná sekunda dne, jiná sekunda téže minuty projde jako změna.
7. **Texty Androidu**: stav „Změna čísla dnes není k dispozici.“ nahradil „Nové vylosování je dnes využito.“ a `reroll_limit` se hlásí jako „Dnes už bylo číslo změněno, zkus to zítra.“ (limit je společný). Klient před odesláním hlídá jen tvar a okno 6:00–23:59; šťastné minuty zná jen server (seznam se klientům neprozrazuje) a vrací `invalid_slot`.
