# Šťastný čas 2.2 – Parta (společné chycení) – specifikace

Rozšíření [SPEC-2.0.md](SPEC-2.0.md) a [SPEC-2.1.md](SPEC-2.1.md). Hráči, kteří stojí vedle sebe a chytí tutéž šťastnou minutu, si body vynásobí. Důkazem blízkosti je **signál přenesený mezi telefony: NFC (hlavní) a QR kód (záloha)**. Stav: **implementováno (kroky 1 až 4: backend, OpenAPI, Android); ruční test s dvěma telefony (krok 5) a vydání (krok 6) zbývají**. Cílové vydání: backend + Android **0.9.0** (versionCode 9).

## 1. Cíle a rozsah

1. Hráč, který chytil šťastnou minutu nebo datovou minutu, může **založit partu** a vyslat signál.
2. Další hráči signál **zachytí** (NFC přiložením, nebo QR kódem) a **sami chytí tutéž minutu**. Do partie se připojí v krátkém okně po vzniku signálu.
3. **Násobek roste s počtem lidí v partě** a platí pro všechny včetně zakladatele, i zpětně.
4. Funguje pro libovolný počet účastníků (limit v §6).

### Rozhodnutí uživatele (2026-12-21)

- Důkaz blízkosti je **samotný signál, bez polohy**. Nesbírá se GPS ani jiná poloha.
- Násobek **roste s počtem lidí**.
- Podmínka: **stejná minuta + krátké okno po signálu**.
- Přenos: **NFC hlavní, QR záloha** pro telefony bez NFC.

### Mimo rozsah

- Poloha, Bluetooth, zvuk a světelné/vibrační signály.
- Parta pro **osobní minutu** (sloty se mezi hráči téměř nikdy neshodují).
- Pozvánka mezi vzdálenými hráči, chat, seznam přátel, trvalé skupiny.
- Ověření zařízení (Play Integrity).

### Zásady

- Zachycení zůstává **jedno za minutu a den**. Parta jen **násobí** body už existujícího zachycení, nevytváří nové.
- Bonus není podmínkou. Hráč bez NFC, bez kamery a bez party hraje jako dnes.
- Pravidla násobku jsou v jednom místě v `backend/internal/game`, bez závislosti na HTTP a DB.
- Žádný nový osobní údaj: nic se nezadává ručně, žádná poloha. Server si pamatuje jen, kdo byl s kým v partě (§9).

## 2. Slovník

| Pojem | Význam |
|---|---|
| Parta | skupina hráčů se společným zachycením jedné minuty jednoho dne |
| Zakladatel | hráč, který partu vytvořil; je jejím prvním členem |
| Člen | zakladatel nebo hráč, který se připojil |
| Kód partie (`token`) | náhodný řetězec, který přenáší signál; platí jen krátce |
| Okno připojení | doba, po kterou se lze k partě připojit (§4.2) |
| Skupinový násobek | násobek bodů podle počtu členů (§5) |

## 3. Tok hry

1. Zakladatel úspěšně chytí šťastnou minutu nebo datovou minutu (běžné zachycení, `pattern` ≠ `personal`).
2. V aplikaci klepne na **„Pozvat partu“**. Server vytvoří partu a vrátí kód. Aplikace začne **vysílat**: telefon se tváří jako NFC karta a zároveň ukáže QR kód s odpočtem okna.
3. Příjemce otevře **„Připojit se k partě“**: aplikace zapne čtečku NFC a nabídne „Skenovat QR“.
4. Příjemce kód přečte (přiloží telefon k zakladateli, nebo naskenuje QR). Aplikace si kód zapamatuje.
   - Pokud příjemce tuto minutu **už chytil**, aplikace odešle připojení hned.
   - Pokud **ještě ne**, aplikace čeká, až klepne „Chytit!“ a zachycení uspěje, a pak odešle připojení automaticky, dokud okno trvá.
5. Server ověří podmínky (§4) a přidá příjemce do party. **Všem členům se přepočítají body** podle nového počtu členů.
6. Zakladatel i příjemci vidí aktualizovaný stav: kdo je v partě a jaký je násobek.

## 4. Pravidla

### 4.1 Založení

- Zakladatel musí mít **zachycení dnešní lokální minuty** typu šťastná nebo datová (`kind` = `lucky` nebo `date`).
- Partu lze založit **jen v okně té minuty** (do konce minuty + tolerance 5 s jako u zachycení). Později 409 `party_closed`.
- Jedna parta na hráče a minutu. Opakované založení téže minuty vrátí tutéž partu (idempotentní) a **nový kód nevydá**.
- Hráč smí denně založit nebo se připojit nejvýš ke **třem partám**. Čtvrtá dostane 409 `party_limit`.

### 4.2 Okno připojení

- Okno trvá **20 s od vzniku party** a nikdy nepřesáhne konec minuty + tolerance. Připojení po okně dostane 409 `party_closed`.
- Server měří čas příjmu požadavku (ne čas z telefonu).
- Okno 20 s je výchozí hodnota v konstantě `game.PartyJoinWindow`, ladí se podle reálného průběhu.

### 4.3 Připojení

Hráč se může připojit, jen když platí vše:

1. Kód existuje (jinak 404 `party_not_found`) a okno ještě trvá.
2. Hráč **má dnes zachycení stejné minuty** a stejného lokálního data jako parta (typ šťastná nebo datová). Jinak 409 `no_catch`.
3. Hráč není zakladatelem (409 `own_party`) a ještě v partě není.
4. **Dvojice se v partě uplatní jednou za den:** hráč se nepřipojí k zakladateli, s nímž už dnes sdílel partu (409 `pair_limit`).
5. Parta nemá víc než **10 členů** (jinak 409 `party_full`).
6. Zakladatel a příchozí nemají **stejný otisk zařízení** (jinak 409 `same_device`).
7. Platí denní limit tří part pro hráče (jinak 409 `party_limit`).

Zablokovaní hráči (ban, blokace IP) partu nezaloží ani se nepřipojí (stávající 403).

## 5. Skupinový násobek

Pro `n` členů (zakladatel + připojení):

```
groupMultiplier(n) = min(3,0; 1,0 + 0,5 × (n − 1))
```

| n | 1 | 2 | 3 | 4 | 5 a víc |
|---|---|---|---|---|---|
| násobek | ×1,0 | ×1,5 | ×2,0 | ×2,5 | ×3,0 |

Násobek je v desetinách (10, 15, 20, 25, 30). Skóre:

```
raw   = baseScore(pattern) × secondsMultiplier × dayMultiplier × usageMultiplier
score = round( raw × groupMultiplier )
```

- **Zaokrouhluje se až jednou** na konci. K tomu se u zachycení ukládá nezaokrouhlené `raw_score`.
- Násobek se **násobí s ostatními** a vztahuje se na šťastné i datové minuty (SPEC-2.1 §2.2).
- Při každém novém členovi se přepočítají body **všech** členů (zpětně i zakladatele).
- Příklad: 11:11, základ 100, bez sekundového bonusu, obyčejný den: sám 100 b., ve třech 200 b., v pěti 300 b.

Maximální možný násobek se skládá se sekundovým (×3) a denním (×3) bonusem. Hodnoty ladit po zkušenostech (§12).

## 6. Limity a ochrana proti zneužití

Bez polohy nejde zabránit **vzdálenému sdílení kódu** (fotka QR přes chat). NFC to prakticky vylučuje (dosah pár centimetrů), QR záloha slabinu má. Omezení škody:

- okno 20 s po vzniku kódu a nutnost mít **vlastní zachycení téže minuty**,
- strop násobku ×3 a strop 10 členů,
- dvojice se uplatní jednou denně, maximum 3 party denně na hráče,
- zákaz stejného otisku zařízení v jedné partě,
- stávající blokace IP a zařízení, ban, `htadmin` (zneplatnění zachycení),
- rate limit na založení a připojení: 10 požadavků za minutu na hráče.

Farmení vlastních účtů na dvou zařízeních zůstává možné; zvyšuje se tím motivace, proto strop ×3 a limity výše.

## 7. API (OpenAPI, `api/openapi.yaml`)

Všechny změny jsou zpětně kompatibilní (`ignoreUnknownKeys` na klientu).

| Endpoint | Auth | Popis |
|---|---|---|
| `POST /v1/parties` | ano | založí partu pro dnešní zachycení; tělo `{minute}`; 201 `{partyId, token, minute, joinUntilMs, members, multiplier}`; opakované založení vrací 200 bez nového `token` |
| `GET /v1/parties/{id}` | ano, jen člen | `{partyId, minute, open, joinUntilMs, members:[{nickname, founder}], multiplier}` |
| `POST /v1/parties/join` | ano | tělo `{token}`; 200 `{partyId, founder, members, multiplier, score, myBonus}` |

Chyby: `party_not_found` (404), `party_closed`, `no_catch`, `own_party`, `pair_limit`, `party_full`, `same_device`, `party_limit` (vše 409), `rate_limited` (429).

Nová pole:

- `CatchResult` a historie: `partyId` (nullable), `groupMultiplier` (number, 1 když není parta).
- `CatchResult.score` je skóre v okamžiku odpovědi; po připojení k partě se změní, proto klient po připojení načte aktualizaci z odpovědi `join` nebo z historie.

### 7.1 Formát kódu

Kód je 8 náhodných bytů z `crypto/rand` v base64url (11 znaků). Přenáší se jako řetězec **`ht1:<token>`** (NFC i QR), aby se verze dala později změnit. Server ukládá jen **SHA-256 hash** kódu.

## 8. Datový model (migrace `backend/migrations/00009_parties.sql`)

```sql
CREATE TABLE parties (
    id          INTEGER PRIMARY KEY,
    founder_id  INTEGER NOT NULL REFERENCES players(id) ON DELETE CASCADE,
    local_date  TEXT    NOT NULL,
    minute      TEXT    NOT NULL,          -- HH:MM
    token_hash  TEXT    NOT NULL UNIQUE,
    created_ms  INTEGER NOT NULL,
    join_until_ms INTEGER NOT NULL,
    UNIQUE (founder_id, local_date, minute)
);

CREATE TABLE party_members (
    party_id   INTEGER NOT NULL REFERENCES parties(id) ON DELETE CASCADE,
    player_id  INTEGER NOT NULL REFERENCES players(id) ON DELETE CASCADE,
    joined_ms  INTEGER NOT NULL,
    PRIMARY KEY (party_id, player_id)
);
CREATE INDEX party_members_player ON party_members (player_id);

ALTER TABLE catches ADD COLUMN party_id INTEGER;               -- NULL = bez party
ALTER TABLE catches ADD COLUMN group_mult REAL NOT NULL DEFAULT 1;
ALTER TABLE catches ADD COLUMN raw_score REAL;                 -- NULL u starých řádků (pak raw = score)
```

- Zakladatel je zapsán i v `party_members` (člen č. 1).
- Připojení probíhá **v jedné transakci**: vložit člena, zkontrolovat podmínky, přepočítat `group_mult` a `score` všech členových zachycení dané minuty, kde `score = round(coalesce(raw_score, score) × group_mult)`.
- `raw_score` se ukládá při každém novém zachycení (od 2.2); u starších řádků se bere `score`.
- Žebříček (`SUM(score)`), historie a webová stránka využijí uložené `score`.
- Smazání účtu smaže členství (kaskáda). Skóre zbylých členů se **nepřepočítá zpětně**.
- `htadmin catches void` zneplatněného člena **odebere z party a přepočítá** skupinový násobek ostatních (doplnit do `admin`).

## 9. Soukromí a právní požadavky

- **Žádná poloha, žádné kontakty.** Důkaz blízkosti je jen přenesený kód.
- Server si pamatuje, **kdo byl s kým v partě** (datum, minuta). Je to nový vztahový údaj, proto: doplnit zásady `/privacy` (účel: výpočet bonusu a ochrana proti zneužití; uložení do smazání účtu; viditelnost: členové party vidí přezdívky ostatních členů, které jsou veřejné i v žebříčku).
- **Kamera** (QR) se vyžádá až při prvním skenování. Obraz se zpracovává v telefonu a nikam se neposílá ani neukládá.
- NFC nevyžaduje oprávnění vyžádané za běhu (normální oprávnění), nic se nesnímá mimo naše vlastní výměnu kódu.
- Discord: zpráva o zachycení se nemění. Po zavření okna party se pošle **jedna doplňující zpráva** (≥ 2 členové): přezdívky a násobek (§10.3). Žádný údaj zadaný hráčem.
- Hra zůstává bez vkladu a cen.

## 10. Klient

### 10.1 NFC (Android)

- Manifest: `<uses-permission android:name="android.permission.NFC"/>`, `<uses-feature android:name="android.hardware.nfc" android:required="false"/>`, `<uses-feature android:name="android.hardware.nfc.hce" android:required="false"/>`.
- **Vysílač:** `HostApduService` s vlastním AID **`F048415050595449`** (proprietární, začíná `F0`). Na příkaz `SELECT AID` (`00A4040008<AID>`) vrátí tělo `ht1:<token>` (UTF-8) a stavové slovo `9000`. Není-li otevřená parta, vrátí `6A82`. Služba čte stav z procesního držitele s platností (`joinUntilMs`), nic neposílá po síti.
- **Čtečka:** `NfcAdapter.enableReaderMode` s příznaky `FLAG_READER_NFC_A | FLAG_READER_NFC_B | FLAG_READER_SKIP_NDEF_CHECK` jen na obrazovce „Připojit se k partě“. Přes `IsoDep` pošle `SELECT AID` a přečte odpověď. Při odchodu z obrazovky čtečku vypne.
- Čisté funkce pro sestavení a rozbor APDU (`NfcApdu.kt`) jsou jednotkově testované.
- Obrazovky vyžadují zapnutý displej obou telefonů; aplikace to uživateli napíše.
- Telefon bez NFC nebo s vypnutým NFC: nabídka přejde na QR a u vypnutého NFC odkáže do nastavení.

### 10.2 QR (záloha)

- **Vysílač:** QR z `ht1:<token>` vykreslený knihovnou ZXing core (bitmap), s odpočtem okna.
- **Čtečka:** CameraX + ML Kit Barcode Scanning (omezeno na QR). Oprávnění `CAMERA` až při prvním skenování. Sken platného `ht1:` kódu hned předá aplikaci, ostatní kódy ignoruje.

### 10.3 Obrazovky a texty (česky)

- Po úspěšném zachycení šťastné/datové minuty: tlačítko **„Pozvat partu“** → obrazovka „Parta“: QR, text „Přilož telefony k sobě“, odpočet okna, seznam členů a násobek.
- Hlavní obrazovka: **„Připojit se k partě“** → čtečka NFC + „Skenovat QR“. Po přečtení: „Čekám na tvé zachycení“ (pokud ještě nechytil), nebo výsledek „Parta ×2,0: +N b.“.
- Výsledek zachycení a historie: u zachycení v partě „Parta ×2,0“.
- Texty chyb: `party_closed` „Okno pro připojení už skončilo“, `no_catch` „Nejdřív chyť stejnou minutu“, `pair_limit` „S tímhle hráčem jste dnes už partu měli“, `party_full`, `same_device`, `party_limit`, `own_party`, `party_not_found`.
- Zakladatel zjišťuje členy dotazem `GET /v1/parties/{id}` každé 2 s, dokud karta Parta běží.

### 10.4 Web a Discord

- Stránka hráče: u zachycení v partě „Parta ×N“ (bez jmen partnerů).
- Discord: doplňující zpráva po zavření okna party s ≥ 2 členy, text typu „Parta Zdenda F., Pepa a Lenka chytili 11:11 společně (×2)“. Časovač je v paměti serveru; při restartu se zpráva neodešle (přijatelné). Embed bez GIFu, jen text.

## 11. Testování

- `game`: `GroupMultiplierTenths` (n = 1…12, strop), zaokrouhlení `round(raw × group)`, kombinace s násobky sekund a dne.
- `store`: založení (podmínky §4.1, idempotence), připojení (každá podmínka z §4.3), přepočet všech členů v jedné transakci, `pair_limit`, `party_limit`, kaskáda při smazání účtu, migrace 8 → 9 se starými řádky.
- `http`: tři endpointy, všechny chybové kódy, okno 20 s (hodiny v testu), rate limit, ban nemůže založit ani se připojit, `GET /v1/parties/{id}` jen pro člena.
- Android: rozbor a sestavení APDU, parser `ht1:`, texty chyb, logika „čekám na zachycení, pak odešli připojení“.
- **Ruční test na dvou telefonech s NFC** (a QR na telefonu bez NFC): přenos kódu, okno 20 s, vypnuté NFC, odmítnuté oprávnění kamery.

## 12. Postup a Definition of Done

| Krok | Obsah | Hotovo, když |
|---|---|---|
| 1 | `game`: skupinový násobek, `raw_score`; OpenAPI; testy | `go test ./...` zelené |
| 2 | Migrace 00009, `parties`, zakladatel, připojení, přepočet, limity; web | testy `store` a `http` zelené, smoke test migrace 8 → 9 |
| 3 | Discord doplňující zpráva, `htadmin catches void` s přepočtem, zásady soukromí, README | stránka a README aktualizované |
| 4 | Android 0.9.0: NFC (vysílač + čtečka), QR (vysílač + čtečka), obrazovky | `testDebugUnitTest` zelené, build prošel |
| 5 | Ruční test na dvou telefonech | potvrzeno uživatelem |
| 6 | Vydání | image na Docker Hub, GitHub Release, nasazení uživatelem |

## 13. Otevřené otázky

| # | Otázka | Výchozí volba |
|---|---|---|
| 1 | Okno připojení | 20 s (konstanta, ladit) |
| 2 | Strop skupinového násobku a počet členů | ×3,0 při 5 členech, max 10 členů |
| 3 | Nový maximální součin násobků (sekunda ×3, den ×3, parta ×3) | ponechat, po týdnu zkontrolovat rozdělení bodů |
| 4 | Parta i pro datovou minutu | ano |
| 5 | Parta i pro osobní minutu | ne |
| 6 | Zpětné přiznání násobku zakladateli už od 2 členů | ano |
| 7 | Telefon uživatele má NFC? K testu je potřeba druhý telefon s NFC | neověřeno |
| 8 | Zakladatel ztratí kód (restart aplikace v okně): server ukládá jen hash, kód už znovu nevydá | přijatelné, okno je 20 s; případně znovu založit nelze (idempotence) |

## 14. Odchylky od návrhu

Odchylky a upřesnění zjištěné při implementaci.

**Backend a API**

- `JoinPartyResult.founder` je přezdívka zakladatele (string); `members` v odpovědi na založení i připojení je pole `PartyMember` stejně jako v `GET /v1/parties/{id}` (u založení navíc `open`).
- Opakované připojení téhož člena je idempotentní: 200 a `myBonus` 0.
- Připojení hráče, který je už v jiné partě téže minuty, vrací `own_party` (stejně jako zakladatel vlastní party).
- `pair_limit` se kontroluje oběma směry (kdokoli z dvojice byl zakladatelem dřív).
- `same_device` je prakticky nedosažitelný (`device_hash` je UNIQUE, jeden účet = jedno zařízení); kontrola je v kódu, ale netestovaná.
- `party_limit` se počítá podle `parties.local_date` zakladatele.
- Neplatný nebo špatně tvarovaný token (jiná délka než 11 znaků) vrací 404 `party_not_found`; server toleruje předponu `ht1:`.
- `catches.raw_score`: u starých řádků s NULL se při prvním přepočtu uloží odvozená hodnota `score / group_mult`, jinak by se druhý přepočet násobil dvakrát (nalezeno testem). To je odchylka od doslovného `coalesce(raw_score, score)`.
- Přidán index `catches_party`. Souběžná připojení řadí `lockWrite` (no-op UPDATE na začátku transakce) kvůli SQLite.
- Parta, která po `void` zachycení přijde o všechny členy, se maže; člen se při `void` odebere a ostatním se přepočítá násobek (`players void-catches` i `catches void`, audit `leftParty`/`leftParties`).
- Webová historie: titulek „· Parta ×N“ a „parta N“ v rozpisu bodů.
- Discord: časovač je okno + 2 s rezerva (`closeGrace`).

**Android 0.9.0**

- Závislosti: `com.google.zxing:core:3.5.3`, `androidx.camera:camera-{core,camera2,lifecycle,view}:1.4.1`, `com.google.mlkit:barcode-scanning:17.3.0` (model přibalený v aplikaci).
- Klient po přečtení kódu zkusí připojení hned; na `no_catch` čeká na zachycení do 20 s od přečtení kódu (klient nezná minutu party, rozhoduje server). Stavový automat je `PartyJoinMachine`.
- Odpočet okna zakladatele používá offset ze `GET /v1/time`, ne hodiny telefonu.
- Nabídka „Pozvat partu“ se po chycení skryje po 65 s (konec minuty + tolerance).
- Obrazovka „Připojit se k partě“ se po přečtení kódu zavře; čekání a výsledek ukazuje karta na hlavní obrazovce.
- Nevyzkoušeno: NFC (vysílač i čtečka) a kamera se skenerem QR; vyžadují dva fyzické telefony (krok 5). Ověřeny jsou jen jednotkové testy čistých funkcí a sestavení.
