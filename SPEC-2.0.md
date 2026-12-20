# Šťastný čas 2.0 – specifikace

Rozšíření hry popsané v [MAIN.md](MAIN.md). Bez osobních údajů: nové vrstvy vycházejí jen z veřejného času a kalendáře a z náhodného čísla, které hráči přidělí server. Stav: **implementováno v pracovním stromu (kroky 1–5), nevydáno**.

## 1. Cíle a rozsah

1. **Sekundy**: přesné klepnutí v šťastné sekundě násobí body.
2. **Šťastné dny**: podle data (kalendáře) se násobí všechna zachycení ten den.
3. **Osobní čísla**: každý hráč má 3 náhodné časy (sloty). Zachycení osobní minuty dává body navíc a násobek roste s tím, jak dlouho hráč slot drží.
4. **Právní minimum**: zásady ochrany osobních údajů a smazání účtu (podmínka vydání).

### Mimo rozsah

- Jakékoli zadávání osobních údajů (datum narození, svátek, telefon, volný text). **Nesmí vzniknout** ani v budoucnu bez nové právní analýzy.
- Pohyblivé svátky (Velikonoce), ceny a výhry, změna velikosti denního limitu zachycení.
- Ověření zařízení (Play Integrity).

### Zásady

- Zachycení zůstává **jedno za minutu a den**. Vrstvy mění jen násobek, ne počet zachycení.
- Bonusy se nikdy nestávají podmínkou. Hráč bez sekund a bez osobních čísel hraje jako dnes.
- Pravidla a body jsou na jednom místě v `backend/internal/game`, bez závislosti na HTTP a DB.

## 2. Slovník

| Pojem | Význam |
|---|---|
| Šťastná minuta | jedna ze 143 minut dne podle `game.Classify` (MAIN.md §8) |
| Šťastná sekunda | okamžik `HH:MM:SS` uvnitř šťastné minuty splňující pravidla v §3 |
| Šťastný den | datum splňující pravidla v §4 |
| Slot | osobní čas přidělený hráči (`HH:MM:SS`), 3 na hráče, číslovány 1–3 |
| Osobní minuta | minuta `HH:MM` slotu |
| Stáří slotu | doba od přidělení (nebo posledního nového vylosování) slotu |

## 3. Sekundy

### 3.1 Šťastná sekunda

Sekundová vrstva platí jen uvnitř šťastné minuty (osobní minuta má vlastní pravidlo, §5). Okamžik `HH:MM:SS` je šťastný, splňuje-li některé pravidlo nad šesti číslicemi `d1…d6`:

| Vzor | Pravidlo | Příklady | Počet za den |
|---|---|---|---|
| `repeating` | všech 6 číslic stejných | 00:00:00, 11:11:11, 22:22:22 | 3 |
| `twin` | `HH = MM = SS` | 07:07:07, 13:13:13 | 24 |
| `palindrome` | `d1d2d3 = d6d5d4` | 01:11:10 | 50 |
| `pairs` | `aabbcc` | 11:22:33, 00:11:22 | 108 |
| `round` | `MM = SS = 00` | 15:00:00 | 24 |
| `sequence` | souvislá řada o kroku +1 | 01:23:45, 12:34:56 | 2 |

Souhrn: **184 různých šťastných sekund denně** (některé splňují víc pravidel), všechny uvnitř šťastných minut. Součet 184 potvrzuje test `TestLuckySecondsCount` (počty ve sloupci jsou před sloučením překryvů a bez omezení na šťastné minuty, proto se nesčítají). Sekunda je šťastná, jen když leží ve šťastné minutě: 12:33:21 je sice palindrom, ale 12:33 šťastná minuta není.

### 3.2 Násobek

| Vzor | Násobek |
|---|---|
| `repeating` | ×3 |
| `twin`, `palindrome`, `pairs`, `round`, `sequence` | ×2 |
| jinak | ×1 |

Při shodě víc pravidel platí nejvyšší násobek. Hodnoty jsou výchozí a ladí se v jedné tabulce v `game`.

### 3.3 Určení sekundy

- Sekunda se určuje **stejným mechanismem jako minuta** (`timesync`, serverový čas příjmu opravený o změřené zpoždění), v lokální zóně hráče.
- **Tolerance ±1 s**: bonus získá klepnutí, jehož určený okamžik leží v `[S-1, S+1]` šťastné sekundy `S`. Hranice minuty zůstávají beze změny (tolerance 5 s po konci minuty).
- Překrývají-li se okna dvou šťastných sekund, platí ta s vyšším násobkem.
- Implementace: sekunda se počítá od začátku minuty kandidáta (0–59, v toleranci po konci minuty 60–64); bonus dá šťastná sekunda `S` téže minuty s `|sekunda − S| ≤ 1`. Klepnutí těsně před minutou (např. :59) se do následující minuty nepřipočítává.
- Údaj o sekundě v `CatchResult` je vždy ten, který určil server; klientovi se nevěří.

**Riziko:** přesnost určení sekundy na mobilní síti. Před nasazením se změří rozdělení chyby (viz §11), a pokud je chyba větší než ±1 s, rozšíří se tolerance nebo se bonus sekundy zruší. Hra bez sekundového bonusu zůstává plně funkční.

## 4. Šťastné dny

Datum se bere v lokálním čase hráče (`local_date`). Násobek platí pro všechna zachycení toho dne včetně osobních. Platí **nejvyšší jeden násobek**, žádné sčítání.

| Pravidlo | Příklad | Dní ročně | Násobek |
|---|---|---|---|
| `DD = MM` | 1.1., 2.2., …, 12.12. | 12 | ×2 |
| `DDMM` je palindrom (platné datum) | 10.1., 20.2., 11.11., 30.3. | do 6 | ×2 |
| státní svátek a Štědrý den | 1.1., 1.5., 8.5., 5.7., 6.7., 28.9., 28.10., 17.11., 24.–26.12. | 11 | ×2 |
| **shoda data a času**: `HH:MM` zachycené minuty = `DD:MM` data | 12.12. v 12:12 | max 12 | ×3 |

Shoda data a času nahrazuje násobek ×2 (nesčítá se s ním) a týká se jen minuty, která je zároveň šťastná (osobní minuta šťastná není, takže se jí netýká). Platí pro každý den, kdy se `HH:MM` šťastné minuty rovná `DD:MM` data (např. i 22.11. v 22:11), takže dní je víc než 12; v `GET /v1/lucky-days` nejsou, protože závisejí na minutě.

Přesný seznam dnů v roce vrací `GET /v1/lucky-days` (§7), aby klient nemusel pravidla opisovat. Seznam svátků je konstanta v `game`; změny platí od dalšího nasazení.

## 5. Osobní čísla

### 5.1 Přidělení

- Každý hráč má **3 sloty**. Slot je čas `HH:MM:SS` v lokální zóně hráče.
- Sloty se vylosují **líně** při prvním `GET /v1/players/me/slots` nebo prvním zachycení; u stávajících hráčů tedy stáří začíná tímto okamžikem. Nové hráče se losují při registraci.
- Losování je rovnoměrné náhodné (`crypto/rand`) s podmínkami:
  - čas leží v **6:00:00–23:59:59** lokálního času,
  - minuta slotu **není šťastná** podle `Classify` (osobní a běžná minuta se nikdy nekryjí),
  - sloty hráče leží v **různých minutách**.
- Hráč si čas nevybírá a nemůže ho zadat.

### 5.2 Zachycení osobní minuty

- Klepnutí v osobní minutě (kdykoli v ní, tolerance 5 s po konci jako u běžných minut) se **nepočítá jako chyba**, ale jako zachycení se `pattern = "personal"`.
- Každý slot lze zachytit **jednou za lokální den**. Ukládá se do `catches` s unikátním klíčem `(player_id, local_date, lucky_minute)` jako dosud.

### 5.3 Body

```
personalScore = round( 30 × personalMultiplier × secondsMultiplier × dayMultiplier × usageMultiplier )
```

- **Základ 30 b.**
- `personalMultiplier = min(3.0, 1.0 + 0.1 × týdnů)`, kde `týdnů = floor(stáří / 7 dní)`. Strop ×3,0 je po 20 týdnech.
- `secondsMultiplier = 2`, pokud určený okamžik leží v ±1 s od přesné sekundy slotu, jinak 1.
- `dayMultiplier` podle §4, `usageMultiplier` podle MAIN.md §8.
- Zaokrouhlení: nejbližší celé číslo, 0,5 nahoru. Vyjde tak vždy celé číslo i při neceločíselném násobku.

Maximum za jeden osobní slot: 30 × 3,0 × 2 × 3 × 2 = 1 080 b., ale reálné maximum bez speciálních dní a usage bonusu je 30 × 3,0 × 2 = 180 b. Tři sloty bez sekundového jackpotu: nejvýš 270 b. denně (pro srovnání: všech 143 běžných minut dohromady dává zhruba 5 550 b.).

### 5.4 Nové vylosování

- `POST /v1/players/me/slots/{slot}/reroll` vylosuje slotu nový čas a **vynuluje jeho stáří**. Ostatní sloty se nemění.
- Limit: **jedno nové vylosování za lokální den** pro celého hráče (jinak 429 `reroll_limit`).
- Nový čas se losuje podle §5.1 a nesmí se rovnat dosavadnímu času ani minutě jiného slotu.
- Zachycený slot už dnes nelze znovu zachytit ani po novém vylosování: server drží zachycení podle čísla slotu a dne (`catches.slot`), takže druhé zachycení téhož slotu dostane 409. Nový čas se navíc nikdy nelosuje do minuty, kterou hráč dnes zachytil (vyjde-li taková, losuje se znovu).

### 5.5 Časové pásmo

Sloty se vztahují k aktuální zóně hráče. Změna zóny (už omezená na 1× za 24 h) posune čas slotu spolu s ní a stáří **zůstává**. Hráč tím nic nezíská: změna zóny je omezená a nemění počet zachycení.

### 5.6 Viditelnost

Slot je náhodné číslo, ne osobní údaj, takže se smí zobrazit veřejně: na stránce hráče (`/p/{shareId}`) jako „Osobní čísla: 07:42:18 ×1,8 …“ a v historii jako zachycení s označením „Osobní číslo“.

## 6. Výpočet bodů celkem

Běžné zachycení šťastné minuty:

```
score = round( baseScore(pattern) × secondsMultiplier × dayMultiplier × usageMultiplier )
```

Osobní zachycení: vzorec v §5.3. Všechny násobky se násobí (nesčítají). Zaokrouhluje se až jednou na konci.

`CatchResult` vrací i jednotlivé složky, aby klient mohl rozpis zobrazit (§7).

## 7. API (OpenAPI, `api/openapi.yaml`)

Všechny změny jsou **zpětně kompatibilní**: Android klient má `ignoreUnknownKeys = true`, takže přidaná pole nevadí. Hodnota `personal` v `pattern` musí být na klientu ošetřena jako text (ne uzavřený výčet) – ověřit v testu.

### 7.1 Změny

`CatchResult` (`POST /v1/catches`) – nová pole:

| Pole | Typ | Význam |
|---|---|---|
| `secondsMultiplier` | number | 1, 2 nebo 3 |
| `exactSecond` | string `HH:MM:SS` | sekunda, kterou určil server |
| `dayMultiplier` | number | 1, 2 nebo 3 |
| `dayReason` | string, nullable | `same_digits`, `palindrome`, `holiday`, `date_time_match` |
| `personalMultiplier` | number, nullable | jen u `pattern = personal` |
| `slot` | integer, nullable | 1–3, jen u osobní minuty |

`pattern` se rozšiřuje o hodnotu `personal`. `baseScore` u osobního zachycení je 30. `score` je celkový výsledek podle §6.

### 7.2 Nové endpointy

| Endpoint | Auth | Odpověď |
|---|---|---|
| `GET /v1/players/me/slots` | ano | `{slots:[{slot, time, sinceMs, multiplier, claimedToday}], rerollAvailable}` |
| `POST /v1/players/me/slots/{slot}/reroll` | ano | 200 nový slot; 404 neexistující slot; 429 `reroll_limit` |
| `GET /v1/lucky-days?year=YYYY` | ne | `[{date, multiplier, reason}]` (výchozí aktuální rok) |
| `DELETE /v1/players/me` | ano | 204; smaže hráče a všechna jeho data (§9) |

Limit pro `reroll` a `DELETE`: sdílený limit na hráče (5/min), `lucky-days` je cachovatelné (`Cache-Control: public, max-age=86400`).

### 7.3 Chyby

Nový chybový kód `reroll_limit`. Ostatní kódy beze změny.

## 8. Datový model (migrace `backend/migrations/00006_slots.sql`)

```sql
CREATE TABLE player_slots (
    player_id     INTEGER NOT NULL REFERENCES players(id) ON DELETE CASCADE,
    slot          INTEGER NOT NULL CHECK (slot BETWEEN 1 AND 3),
    second_of_day INTEGER NOT NULL CHECK (second_of_day BETWEEN 0 AND 86399),
    since_ms      INTEGER NOT NULL,          -- přidělení nebo poslední nové vylosování
    PRIMARY KEY (player_id, slot)
);

ALTER TABLE players ADD COLUMN slots_rerolled_on TEXT;   -- local_date posledního losování, NULL = nikdy

ALTER TABLE catches ADD COLUMN kind TEXT NOT NULL DEFAULT 'lucky';   -- 'lucky' | 'personal'
ALTER TABLE catches ADD COLUMN slot INTEGER;                          -- jen u 'personal'
ALTER TABLE catches ADD COLUMN exact_second INTEGER;                  -- sekunda v minutě 0–59, NULL u starých řádků
ALTER TABLE catches ADD COLUMN seconds_mult REAL NOT NULL DEFAULT 1;
ALTER TABLE catches ADD COLUMN day_mult REAL NOT NULL DEFAULT 1;
ALTER TABLE catches ADD COLUMN personal_mult REAL;
```

- Staré řádky zůstávají platné (výchozí hodnoty odpovídají dnešním pravidlům).
- Použití `ON DELETE CASCADE` vyžaduje `foreign_keys=ON` (už je v PRAGMA).
- Historie (`store.PlayerHistory`) a žebříček využijí uložené `score`; nic se zpětně nepřepočítává.

## 9. Soukromí a právní požadavky (podmínka vydání)

1. **Zásady ochrany osobních údajů** jako statická stránka `GET /privacy` (šablona v `internal/http/templates`, česky): správce a kontakt, jaké údaje se zpracovávají (přezdívka, zařízení v hashi, časy zachycení, časové pásmo, údaj o používání telefonu), účel, doba uložení, práva, příjemci (Discord – jen přezdívka a veřejné údaje o zachycení), odkaz ze stránky žebříčku, z aplikace a z README.
2. **Smazání účtu**: `DELETE /v1/players/me` v jedné transakci smaže `players`, `catches`, `misses`, `player_slots`, `link_codes`. Veřejná stránka hráče pak vrací 404. Aplikace má tlačítko „Smazat účet“ s potvrzením a po úspěchu se odhlásí.
3. **Žádné nové osobní údaje.** Sloty jsou náhodné a přiděluje je server. Nesmí vzniknout pole pro volný text, datum nebo číslo zadávané hráčem.
4. Discord: oznámení se nemění, jen smí obsahovat nová označení (sekunda, den, „osobní číslo“), nikdy údaj, který hráč zadal.
5. Hra zůstává bez vkladu a bez cen; po jejich případném zavedení je nutné nové posouzení podle zákona č. 186/2016 Sb.

## 10. Klient

### 10.1 Android (verze 0.6.0, versionCode 6)

- **Karta „Moje čísla“** na hlavní obrazovce: tři sloty (`07:42:18 ×1,8`), u každého stav „zachyceno dnes“ nebo čas do dalšího výskytu, tlačítko „Vylosovat nové“ s potvrzením („Přijdeš o násobek ×1,8“) a informace, zda je nové vylosování dnes k dispozici.
- Tlačítko „Chytit!“ musí v osobní minutě fungovat jako v šťastné (nesmí ji hlásit jako chybu).
- **Výsledek zachycení** zobrazí rozpis: základ × sekunda × den × osobní násobek × telefon.
- **Šťastný den**: pruh „Dnes ×2 (12.12.)“ podle `GET /v1/lucky-days`, vyhodnocený v zóně zařízení.
- Sekundy: u šťastné minuty se zobrazí šťastné sekundy a odpočet.
- **Nastavení**: „Smazat účet“, odkaz na zásady ochrany osobních údajů.
- Pozadí, vzhled a text v češtině jako dosud.

### 10.2 Web

- Stránka hráče: sekce „Osobní čísla“ se třemi sloty a násobky; historie rozlišuje „Osobní číslo“ a ukazuje rozpis násobků (sekunda, den).
- Žebříček: pod seznamem odkaz na zásady ochrany osobních údajů.
- CSP beze změny (žádné skripty).

### 10.3 README a dokumentace

README doplnit o nové vrstvy a odkaz na zásady. `MAIN.md` doplnit o odkaz na tento dokument a upravit sekci 8 (vzorec bodů) až po implementaci.

## 11. Anti-cheat a testování

### Anti-cheat

- Hráč neovlivní svůj slot: losuje server. Nové vylosování stojí stáří a je omezené na 1 za den.
- Automatizace klepnutí do přesné sekundy je triviální. Dopad omezuje, že bonus je násobek maximálně ×3, zachycení je jedno za minutu a platí stávající rate limity. Zásadní řešení (Play Integrity) je mimo rozsah.
- Sekundu určuje server; klientovi se nevěří.
- Posun časové zóny kvůli šťastnému dni je omezen limitem 1 změny za 24 h (stejně jako dnes).

### Testy

- `game`: table-driven `ClassifySecond`, `SecondsMultiplier` (včetně překryvu oken), `DayMultiplier` (všechny kategorie, hranice roku, přestupný rok), `PersonalMultiplier` (0, 1, 19, 20, 21 týdnů), zaokrouhlení, `TestLuckySecondsCount`.
- `store`: losování slotů (podmínky z §5.1, různé minuty, žádná šťastná minuta, 6:00–23:59), nové vylosování (reset stáří, denní limit), smazání účtu (kaskáda).
- `http`: osobní zachycení (není chyba, body, `slot`), druhé zachycení téhož slotu 409, `reroll_limit`, `DELETE`, `lucky-days`, kombinace násobků, kompatibilita staré odpovědi (starý klient).
- Měření přesnosti sekundy: skript, který z logu zpoždění spočítá podíl klepnutí určených mimo ±1 s; cílem je ≥ 95 % uvnitř tolerance.
- Android: jednotkové testy formátování násobků, UI karty slotů (ručně ověřit na telefonu).

## 12. Postup a Definition of Done

| Krok | Obsah | Hotovo, když |
|---|---|---|
| 1 | `game`: sekundy, šťastné dny, osobní násobek; OpenAPI; testy | `go test ./...` zelené |
| 2 | Migrace 00006, losování slotů, osobní zachycení, `reroll`, `lucky-days` | testy `store` a `http` zelené, smoke test na kopii produkční DB |
| 3 | Zásady ochrany osobních údajů a `DELETE /v1/players/me` | stránka a mazání otestované, aplikace má tlačítko |
| 4 | Web: sloty a rozpis na stránce hráče | vizuální kontrola mobil i desktop |
| 5 | Android 0.6.0 | `testDebugUnitTest` zelené, release APK podepsaný stejným klíčem |
| 6 | Vydání | image na Docker Hub, GitHub Release, nasazení uživatelem, kontrola produkce |

Pořadí kroků 3–5 lze měnit, ale **vydání je podmíněno krokem 3**.

## 13. Otevřené otázky

| # | Otázka | Výchozí volba v tomto návrhu |
|---|---|---|
| 1 | Odemykat sloty podle stáří účtu (2. po 4 týdnech, 3. po 12), nebo mít všechny 3 hned? | Všechny 3 hned (jednodušší, inflace je omezená stropem) |
| 2 | Osobní zachycení jako samostatné body, nebo jen násobek běžné minuty? | Samostatné, základ 30 b. |
| 3 | Losovat sloty v bdělých hodinách (6:00–23:59), nebo kdykoli? | Jen 6:00–23:59 |
| 4 | Výše násobků a základu (30 b., strop ×3, ×2 za sekundu, ×2 za den) | Odhad, před vydáním ladit podle reálného rozdělení bodů |
| 5 | Pohyblivé svátky (Velikonoce) mezi šťastnými dny | Mimo rozsah první verze |
