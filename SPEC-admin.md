# Šťastný čas – admin API, CLI a skill pro agenta (specifikace)

Doplněk k [MAIN.md](MAIN.md) a [SPEC-2.0.md](SPEC-2.0.md). Stav: **fáze 1 implementována, nevydáno** (fáze 2 a 3 jsou návrh). Odchylky implementace od návrhu jsou v §14.

## 1. Cíle a rozsah

Správce hry potřebuje zasahovat proti zneužití a nevhodnému obsahu:

1. **Účty**: najít, prohlédnout, zablokovat a odblokovat, smazat.
2. **Přezdívky**: přejmenovat urážlivou (je veřejná a odesílá se na Discord).
3. **Zachycení**: zneplatnit podvodná zachycení.
4. **IP adresy**: blokovat adresu nebo rozsah, zjistit, kolik účtů vzniklo z jedné adresy.
5. **Přehledy a dohled**: statistiky, podezřelé účty, audit všech zásahů.

Ovládání je přes **CLI `htadmin`** nad **admin API** na samostatném portu. K CLI patří **skill pro Claude Code**, aby agent mohl vyšetřovat a zásahy navrhovat.

### Mimo rozsah

- Webové rozhraní správce, více správců s uživatelskými účty, vlastní OAuth.
- Automatické bany bez člověka (agent a pravidla jen navrhují).
- Geolokace podle vlastní GeoIP databáze (viz §12, fáze 3).
- Opravy bodů úpravou čísla (jen zneplatnění zachycení).

### Zásady

- **Admin API není na veřejné doméně.** Jiná síť, jiný port, žádná cesta `/admin` na veřejném.
- **Každá změna má důvod a záznam v auditu**, zapsaný ve stejné transakci jako změna.
- **Blokace je vratná.** Data hráče se nemažou, dokud to nepožaduje smazání účtu.
- Agent **nikdy nezasahuje sám**: čte, navrhuje a čeká na potvrzení v chatu (§10).

## 2. Slovník

| Pojem | Význam |
|---|---|
| Ban | zablokovaný účet: nemůže hrát ani se přihlásit, je skrytý na webu, data zůstávají |
| Blokace IP | zakázaný přístup z adresy nebo rozsahu (CIDR), volitelně s datem vypršení |
| Blokace zařízení | zakázaná registrace zařízení podle otisku (`device_hash`) |
| Zneplatněné zachycení | zachycení s `voided_at`; nepočítá se do bodů ani žebříčku; je-li v partě (SPEC-2.2.md), hráč z ní odejde a ostatním členům se přepočítá násobek |
| Token správce | tajný řetězec pro admin API; v prostředí serveru je jen jeho hash |

## 3. Přístup a bezpečnost

### 3.1 Síť

- Admin API poslouchá na **vlastním listeneru** (`ADMIN_ADDR`). **Výchozí je prázdné = admin API vypnuto.**
- V `deploy/docker-compose.yml` se port **nepublikuje**. Dvě cesty k ovládání:
  1. **`docker compose exec backend /htadmin …`**: CLI uvnitř kontejneru volá `127.0.0.1:8081` (výchozí `HT_ADMIN_URL`). Nic dalšího nenastavuješ.
  2. **SSH tunel** z vlastního stroje: v compose odkomentovat `127.0.0.1:8081:8081` (jen loopback hostitele), `ADMIN_ADDR=:8081` a `ssh -L 8081:127.0.0.1:8081 server`.
- Admin handler **není připojený** k veřejnému `Handler()`; jiný `http.Server`, jiný mux.

### 3.2 Tokeny

- Formát `htadm_` + 32 náhodných bajtů (base64url). Generuje `htadmin token new --name zdenek --role write`, který vypíše **token** (pro uživatele, jednou) a **řádek pro `.env`** s hashem.
- `ADMIN_TOKENS` v prostředí serveru: `jmeno:role:sha256hex` oddělené čárkou, např. `zdenek:write:ab12…,agent:read:cd34…`.
- Role:

| Role | Smí |
|---|---|
| `read` | `GET` (hledání, detail, přehledy, audit, kontrola IP) |
| `write` | vše z `read` + změny (ban, mazání, blokace IP, zneplatnění, přejmenování) |

- Ověření: hlavička `Authorization: Bearer <token>`, porovnání hashe `crypto/subtle.ConstantTimeCompare`. Neplatný token 401, role bez práva 403.
- Server **nikdy** token ani hash nelogue ani nevrací. Selhání ověření se loguje (bez tokenu) a limituje na 10/min na zdrojovou adresu.
- Jméno tokenu jde do auditu jako `actor`.

### 3.3 Povinný důvod a suchý běh

- Každý `POST`/`DELETE` vyžaduje pole `reason` (3–300 znaků), jinak 400 `invalid_request`.
- Audit se zapíše **v téže transakci** jako změna.
- Suchý běh řeší **CLI** (§9): bez `--yes` vypíše, co by udělal, a server nevolá. Server samotný suchý běh nezná.

## 4. Chování hry při blokacích

### 4.1 Blokovaný účet

- **Efektivní ban**: `banned_at IS NOT NULL` a (`banned_until IS NULL` nebo `banned_until > now`). Vypršení se vyhodnocuje při každém dotazu, žádná úloha na pozadí.
- Autentizace (`authMiddleware`) vrací **403 `account_banned`**; platí pro všechny chráněné endpointy včetně `POST /v1/catches`, propojení zařízení a `DELETE /v1/players/me` (mazat si účet zablokovaný hráč smí: právo na výmaz).
- **Skrytí**: žebříček (`store.Leaderboard`) a stránka hráče `/p/{shareId}` ignorují zablokované hráče (stránka 404). `PlayerHistory` a data zůstávají.
- Discord se po zablokovaném hráči nic neposílá (zachycení se nepřijme).

### 4.2 Blokace IP

- Middleware **hned za `withClientIP`** (IP = poslední hodnota `X-Forwarded-For`, beze změny). Blokovaná adresa dostane **403 `blocked`** na všechno kromě `GET /healthz`, `GET /privacy`.
- Seznam blokací se drží v paměti jako `[]netip.Prefix` (`atomic.Pointer`), obnovuje se **po každé změně** přes admin API a navíc **každých 60 s**. Vypršelé záznamy se přeskočí při porovnání a smažou denní úlohou.
- Platí i pro registraci a propojení (`/v1/players/link`).

### 4.3 Blokace zařízení

- Tabulka `device_blocks`. Registrace i propojení zařízení s blokovaným otiskem končí **403 `blocked`**.
- Otisk se přidává (a) při `htadmin players delete --block-device`, (b) volitelně při banu (`--block-device`).

### 4.4 Zneplatněné zachycení

- `catches.voided_at` + `void_reason`. Zneplatněné se **nezapočítává** do žebříčku, součtů ani souhrnu hráče a v historii je označeno „zneplatněno“.
- Klíč `(player_id, local_date, lucky_minute)` zůstává obsazený: hráč tutéž minutu ten den nezachytí znovu.

### 4.5 Klienti

- Android: kódy `account_banned` a `blocked` zobrazí srozumitelný text a **nezkouší znovu**. Starší klienti zobrazí obecnou chybu; funkčně se nic nerozbije.
- OpenAPI veřejného API se rozšíří o kódy `account_banned` a `blocked` v seznamu chyb.

## 5. Datový model (migrace `backend/migrations/00007_admin.sql`)

```sql
ALTER TABLE players ADD COLUMN banned_at    INTEGER;   -- unix ms, NULL = nezablokován
ALTER TABLE players ADD COLUMN banned_until INTEGER;   -- unix ms, NULL = natrvalo (je-li banned_at)
ALTER TABLE players ADD COLUMN ban_reason   TEXT;      -- jen pro správce, nikdy veřejně

ALTER TABLE catches ADD COLUMN voided_at   INTEGER;
ALTER TABLE catches ADD COLUMN void_reason TEXT;

CREATE TABLE ip_blocks (
    id         INTEGER PRIMARY KEY,
    cidr       TEXT    NOT NULL,                  -- "203.0.113.7/32", "198.51.100.0/24", "2001:db8::/32"
    reason     TEXT    NOT NULL,
    created_at INTEGER NOT NULL,
    created_by TEXT    NOT NULL,
    expires_at INTEGER                            -- NULL = bez vypršení
);
CREATE INDEX ip_blocks_expires ON ip_blocks (expires_at);

CREATE TABLE device_blocks (
    device_hash TEXT    PRIMARY KEY,
    reason      TEXT    NOT NULL,
    created_at  INTEGER NOT NULL,
    created_by  TEXT    NOT NULL
);

CREATE TABLE admin_audit (
    id         INTEGER PRIMARY KEY,
    at         INTEGER NOT NULL,
    actor      TEXT    NOT NULL,
    action     TEXT    NOT NULL,        -- player.ban, player.unban, player.delete, player.rename, catch.void,
                                        -- ip.block, ip.unblock, device.block
    target     TEXT    NOT NULL,        -- "player:42", "catch:1001", "ip:198.51.100.0/24"
    reason     TEXT    NOT NULL,
    detail     TEXT                     -- JSON s podrobnostmi (např. dřívější přezdívka)
);
CREATE INDEX admin_audit_at ON admin_audit (at);

-- Fáze 2 (viz §12): adresy hráčů pro vyšetřování; maže se po 30 dnech.
CREATE TABLE player_ips (
    player_id  INTEGER NOT NULL REFERENCES players(id) ON DELETE CASCADE,
    ip         TEXT    NOT NULL,
    first_seen INTEGER NOT NULL,
    last_seen  INTEGER NOT NULL,
    PRIMARY KEY (player_id, ip)
);
CREATE INDEX player_ips_ip ON player_ips (ip);
CREATE INDEX player_ips_last_seen ON player_ips (last_seen);
```

- `player_ips` vznikne až s fází 2 (vlastní migrace 00008); zde je uvedena kvůli úplnosti.
- Staré řádky zůstávají platné (nové sloupce jsou NULL).
- Smazání účtu (`store.DeletePlayer`) se rozšíří o mazání `player_ips`; **audit se nemaže**, zůstává s označením `player:<id>`.

## 6. Admin API (`api/admin.yaml`)

Samostatný OpenAPI soubor, vlastní konfigurace generátoru (`oapi-codegen-admin.yaml`, balíček `adminapi`, strict server), kontrola v CI stejným `redocly lint`. Všechny cesty začínají `/admin/v1`.

| Metoda a cesta | Role | Účel |
|---|---|---|
| `GET /players?q=&banned=&limit=&offset=` | read | hledání podle přezdívky (obsahuje), čísla, `shareId` |
| `GET /players/{id}` | read | detail (viz níže) |
| `POST /players/{id}/ban` | write | `{reason, until?, blockDevice?}` |
| `DELETE /players/{id}/ban` | write | odblokování, `{reason}` v těle |
| `POST /players/{id}/rename` | write | `{reason, nickname?}`; bez jména se přidělí neutrální `Hráč-<4 znaky shareId>` |
| `DELETE /players/{id}` | write | `{reason, blockDevice?}`; úplné smazání jako `DELETE /v1/players/me` |
| `POST /players/{id}/void-catches` | write | `{reason, since?}`: zneplatní všechna nezneplatněná zachycení (od data) |
| `POST /catches/{id}/void` | write | `{reason}` |
| `GET /ip-blocks` | read | seznam aktivních |
| `POST /ip-blocks` | write | `{cidr, reason, expiresInSec?}` |
| `DELETE /ip-blocks/{id}` | write | `{reason}` |
| `GET /ip-blocks/check?ip=` | read | je adresa blokovaná a kterým záznamem |
| `GET /audit?limit=&target=&actor=` | read | auditní záznamy od nejnovějších |
| `GET /stats` | read | přehled (fáze 2) |
| `GET /suspicious` | read | podezřelé účty (fáze 2) |

### 6.1 Detail hráče

`id`, `shareId`, `nickname`, `createdAt`, `timeZone`, `bannedAt`, `bannedUntil`, `banReason`, `deviceHashPrefix` (prvních 8 znaků; celý otisk server nevrací), `totals {catches, voided, misses, score}`, `recentCatches` (posledních 20 s `id`, minutou, vzorem, body, `voidedAt`), `recentMisses` (posledních 20), `slots`, `ips` (fáze 2), `auditTrail` (poslední zásahy proti tomuto hráči).

### 6.2 Chyby

Formát jako ve veřejném API (`{code, message}`). Kódy: `invalid_request` 400, `unauthorized` 401, `forbidden` 403 (role), `not_found` 404, `conflict` 409 (už zablokován, nic ke zneplatnění), `rate_limited` 429. Neplatný CIDR nebo příliš široký rozsah (IPv4 `/8` a širší, IPv6 `/32` a širší) je 400 `invalid_request`: chrání před blokací poloviny internetu.

### 6.3 Idempotence

Opakovaný ban téhož hráče vrací 409 `conflict` a **nezapisuje audit**. Odblokování nezablokovaného také 409. `DELETE /players/{id}` na neexistujícího je 404.

## 7. Implementace v backendu

- `backend/internal/admin/`: server (handlery, ověření tokenů, role), mapování chyb.
- `store`: `SearchPlayers`, `PlayerDetail`, `BanPlayer`, `UnbanPlayer`, `RenamePlayer`, `VoidCatch`, `VoidPlayerCatches`, `AddIPBlock`, `ListIPBlocks`, `RemoveIPBlock`, `AddDeviceBlock`, `IsDeviceBlocked`, `Audit`, `ListAudit`. **Každá změna a její audit v jedné transakci**.
- `internal/http`: `blocklist` (paměťový seznam prefixů, `Contains(ip)`), middleware blokace IP, kontrola banu v `authMiddleware`, kontrola `device_blocks` při registraci a propojení.
- `internal/store/leaderboard.go`, `PlayerSummaryByShareID`, `PlayerHistory`: vynechat zablokované hráče a zneplatněná zachycení.
- `cmd/server/main.go`: konfigurace `ADMIN_ADDR`, `ADMIN_TOKENS`; druhý `http.Server` se stejným řádným ukončením jako hlavní. **Při neplatném `ADMIN_TOKENS` se admin port nespustí a server zaloguje chybu** (nevypadne).
- `Dockerfile`: druhá binárka `/htadmin` vedle `/server`.

## 8. IP adresy hráčů a soukromí (fáze 2)

- Dnes se IP adresy **neukládají**. Pro vyšetřování (kolik účtů z jedné adresy) se začnou ukládat do `player_ips`: při registraci a při ověřeném požadavku nejvýš **jednou za hodinu na dvojici (hráč, adresa)** (paměťová mezipaměť, ne zápis při každém požadavku).
- **Retence 30 dní**: denní úloha maže `last_seen < now - 30 dní`.
- IP je osobní údaj. Základ: **oprávněný zájem** (ochrana hry před zneužitím). Podmínka vydání fáze 2: doplnit **zásady ochrany osobních údajů** (`templates/privacy.html`) o účel, 30 dní, příjemce (jen správce) a právo na výmaz (smazání účtu IP smaže).
- Fáze 1 žádné IP o hráčích neukládá. Blokace IP funguje jen na živé požadavky.
- **Země (geolokace)** není ve fázích 1–2. Ve fázi 3 se zvažuje jen z hlavičky reverzní proxy (např. `CF-IPCountry`), pokud ji panel předává.

## 9. CLI `htadmin`

Samostatná binárka `backend/cmd/htadmin`, součást image (`/htadmin`) i release artefakt pro vývojářský stroj.

### 9.1 Konfigurace

| Proměnná | Výchozí | Význam |
|---|---|---|
| `HT_ADMIN_URL` | `http://127.0.0.1:8081` | adresa admin API |
| `HT_ADMIN_TOKEN` | – | token (nebo `--token-file`); **nikdy** se nevypisuje ani nezadává jako argument |

### 9.2 Příkazy

```
htadmin players find <q> [--banned] [--limit N]
htadmin players show <id>
htadmin players ban <id> --reason TEXT [--until 7d|2026-12-31] [--block-device] [--yes]
htadmin players unban <id> --reason TEXT [--yes]
htadmin players rename <id> --reason TEXT [--nickname TEXT] [--yes]
htadmin players delete <id> --reason TEXT [--block-device] [--yes]
htadmin catches void <catch-id> --reason TEXT [--yes]
htadmin players void-catches <id> --reason TEXT [--since DATE] [--yes]
htadmin ip block <cidr> --reason TEXT [--expires 30d] [--yes]
htadmin ip unblock <id> --reason TEXT [--yes]
htadmin ip list | ip check <ip>
htadmin audit [--target player:42] [--actor NAME] [--limit N]
htadmin stats | suspicious            # fáze 2
htadmin token new --name NAME --role read|write
```

### 9.3 Chování

- **Bez `--yes` je každá změna suchý běh**: CLI načte stav (`GET`), vypíše „by zablokoval hráče 42 ‚Alice‘ (1 240 b., 312 zachycení), důvod …“ a skončí kódem 0, aniž by změnu provedl.
- `--json` přepíná na strojový výstup (stejný pro suchý běh i skutečný zásah). Výchozí je čitelný text.
- **Výstupní kódy**: 0 v pořádku, 1 obecná chyba, 2 chybné argumenty, 3 nic nenalezeno, 4 odmítnuto serverem (401/403/409), 5 server nedostupný.
- Doba `--until`/`--expires` se zadává jako `30m`, `12h`, `7d` nebo datum `YYYY-MM-DD`.
- `token new` pracuje lokálně, bez serveru.
- Token se nevypisuje do výstupu, chyb ani logů.

## 10. Skill pro agenta (`.claude/skills/happytime-admin/SKILL.md`)

Skill je součástí repa, aby ho měl každý agent pracující s projektem. Obsah (návrh):

```markdown
---
name: happytime-admin
description: Správa hry Šťastný čas přes htadmin CLI – vyšetřit podezřelý účet nebo IP, navrhnout ban, blokaci nebo zneplatnění zachycení. Použij, když správce chce zasáhnout proti zneužití nebo nevhodné přezdívce.
---

## Jak se k API dostanu
- `docker compose exec backend /htadmin …` na serveru, nebo `htadmin` přes SSH tunel (`HT_ADMIN_URL`).
- Token je v `HT_ADMIN_TOKEN`; nikdy ho nevypisuj, nezapisuj do souborů ani do commitů.

## Pravidla (závazná)
1. Začínáš jen čtením: `players find`, `players show`, `audit`, `ip check`, `suspicious`.
2. Každou změnu **nejdřív ukaž jako suchý běh** (bez `--yes`) a napiš uživateli: kdo/co, proč, co to způsobí a že je vratné.
3. `--yes` přidej **teprve po výslovném „ano“ uživatele v chatu** k této konkrétní změně. Souhlas k jedné změně neplatí pro další.
4. Vždy `--reason` s konkrétním důvodem (ne „podezřelé“, ale „7 účtů z 203.0.113.0/24 za 10 minut“).
5. Mazání účtu a blokace rozsahů širších než /24 (IPv4) jen na výslovné přání uživatele; jinak navrhni ban nebo kratší blokaci s vypršením.
6. Neposílej přezdívky, adresy ani důvody mimo tuto relaci (žádné externí služby).
7. Po zásahu ověř výsledek (`players show`, `ip check`) a stručně ohlas, co se změnilo.

## Postupy
- **Podezřelý účet**: `players find` → `players show` → zkontroluj zachycení, chyby, IP → navrhni zneplatnění nebo ban.
- **Farma účtů z jedné IP**: `suspicious` → `ip check` → navrhni blokaci rozsahu s vypršením a ban účtů.
- **Urážlivá přezdívka**: `players rename` (bez `--nickname` = neutrální jméno).
- **Vrácení omylu**: `players unban`, `ip unblock`; zneplatněné zachycení jde obnovit jen úpravou v databázi (zeptej se uživatele).
```

Skill používá **read token** agenta. Zásahy se provádějí buď tokenem `write` s výslovným potvrzením uživatele, nebo je uživatel spustí sám z vypsaných příkazů (§13, otázka 2).

## 11. Testy

- **Store**: ban a odban (včetně `banned_until`), skrytí v žebříčku a souhrnu, zneplatnění (součty, žebříček, opětovné zachycení téže minuty), blokace zařízení, audit v jedné transakci (při chybě změny se audit nezapíše), `DeletePlayer` zachová audit.
- **Admin API**: bez tokenu 401, špatný token 401, `read` token na zápis 403, chybějící `reason` 400, příliš široký CIDR 400, idempotence (409), audit po každé změně, limit pokusů o přihlášení.
- **Veřejné API**: zablokovaný hráč dostane 403 `account_banned` na `catches`, `slots`, `link-code`, ale `DELETE /v1/players/me` projde; zablokovaná IP dostane 403 `blocked` (včetně registrace), `/healthz` a `/privacy` projdou; vypršená blokace přestane platit; zablokované zařízení se nezaregistruje ani nepropojí; `X-Forwarded-For` se zpracuje stejně jako dnes.
- **Admin server**: vypnutý při prázdném `ADMIN_ADDR`; nespustí se při neplatném `ADMIN_TOKENS`, hlavní server běží dál; není dosažitelný přes veřejný port.
- **CLI**: parsování argumentů, suchý běh nevolá změnu, `--yes` ji zavolá, výstupní kódy, `--json`, token se nikdy neobjeví ve výstupu (test proti `httptest` serveru).
- **Migrace**: `00007` nad databází ve verzi 00006 se starými daty; staré řádky platné.
- **Android**: jednotkový test mapování kódů `account_banned` a `blocked` na texty.

## 12. Postup a Definition of Done

| Fáze | Obsah | Hotovo, když |
|---|---|---|
| 1 | migrace 00007, store, `blocklist` a enforcement (ban, blokace IP a zařízení), skrytí v žebříčku, admin API bez `stats`/`suspicious`/IP hráčů, `htadmin`, image s `/htadmin`, skill, Android text pro 403, aktualizace README a MAIN.md | testy z §11 zelené, ruční průchod: ban → hráč dostane 403 → unban → hraje, blokace IP → 403 → vypršení |
| 2 | `player_ips` (migrace 00008) s retencí, `stats`, `suspicious`, zneplatnění zachycení a přejmenování v CLI (pokud nebylo ve fázi 1), doplnění zásad soukromí | zásady zveřejněny před nasazením, test retence |
| 3 | země podle hlavičky proxy, seznam nevhodných slov pro přezdívky | podle potřeby |

Zneplatnění zachycení a přejmenování jsou podle tabulky §6 součástí API od fáze 1; do `suspicious` je zapojí fáze 2.

**Vydání fáze 1** vyžaduje: nový image (včetně `/htadmin`), nasazení uživatelem, nastavení `ADMIN_ADDR` a `ADMIN_TOKENS` v `.env` a Android s kódy 403 (minor verze).

## 13. Otevřené otázky

| # | Otázka | Výchozí volba v tomto návrhu |
|---|---|---|
| 1 | Přístup k admin API | oddělený port, jen z loopbacku serveru (`docker exec` nebo SSH tunel) |
| 2 | Token agenta | `read`; zásahy tokenem `write` po výslovném potvrzení v chatu |
| 3 | Ukládání IP hráčů | ano od fáze 2, 30 dní; ve fázi 1 se neukládá |
| 4 | Země (geolokace) | až fáze 3, jen z hlavičky proxy |
| 5 | Po banu smazat účet, nebo ponechat | ponechat (vratné); mazání jen na žádost hráče nebo při závažném porušení |
| 6 | Obnovení zneplatněného zachycení | mimo rozsah (ručně v databázi) |
| 7 | Retence auditu | neomezeně (objem je malý) |

## 14. Poznámky k implementaci fáze 1 (odchylky od návrhu)

- **Podpis funkcí store**: `Leaderboard(ctx, since, nowMs, limit, offset)` a `PlayerSummaryByShareID(ctx, shareID, nowMs)` berou čas, aby se vypršení banu vyhodnocovalo deterministicky (test s hodinami). `Player` z `PlayerByTokenHash` nese `BanAt`/`BanUntil` a metodu `Banned(nowMs)`.
- **Historie a zneplatněná zachycení**: §7 říká „vynechat“, §4.4 „označit“. Platí §4.4: `PlayerHistory` zneplatněná zachycení vrací s příznakem `Voided`, stránka `/p/{shareId}` je ukáže jako „zneplatněno“ s 0 body. Zablokovaný hráč má stránku 404, takže jeho historie veřejně vidět není. Žebříček, souhrn a „poslední zachycení“ zneplatněná zachycení nepočítají.
- **Balíčky**: tokeny (formát, generování, hash, ověření) jsou v `internal/admin/token`, aby CLI `htadmin` nemuselo táhnout databázi. Generovaný kód admin API je v `internal/adminapi` (`go generate ./internal/adminapi`), CI kontroluje i ten.
- **Ověření na admin portu** obaluje celý router: každý požadavek (i na neexistující cestu) bez platného tokenu dostane 401. Chyby handlerů (`400`, `404`, `409`) se mapují společně v `ResponseErrorHandlerFunc`, `reason` se kontroluje v kódu (OpenAPI schéma validaci neprovádí).
- **Limit pokusů o přihlášení**: po 10 neúspěšných ověřeních za minutu z jedné zdrojové adresy (`RemoteAddr`, bez `X-Forwarded-For`) dostane další požadavek 429 `rate_limited`, i s platným tokenem, dokud okno neuplyne. Při `docker exec` je zdroj vždy `127.0.0.1`.
- **Odpovědi**: `ban`, `unban` a `rename` vrací detail hráče (`200`), `void` a `void-catches` `{voided}`, `DELETE /players/{id}` a `DELETE /ip-blocks/{id}` `204`. Detail zatím nemá pole `ips` (fáze 2). Zneplatnění lze volat i přes `players void-catches`.
- **Idempotence**: vypršelý ban se chová jako žádný (nový ban projde, odban dává 409). Totéž platí pro vypršelou blokaci IP (zrušení = 404).
- **Blokace zařízení** nemá vlastní endpoint; vzniká jen přes `--block-device` u `ban` a `delete`. Zápis v auditu: `device.block` s cílem `player:<id>`. `store.AddDeviceBlock` existuje pro budoucí použití.
- **Blokace IP**: holá adresa se bere jako `/32` resp. `/128`, rozsah se normalizuje (`203.0.113.77/24` → `203.0.113.0/24`), IPv4 zapsané jako IPv6 (`::ffff:a.b.c.d`) se převede na IPv4. Seznam se načte před startem serveru, obnovuje se po každé změně přes admin API a každých 60 s; vypršelé záznamy maže denní úloha, ale `Contains` je přeskakuje i bez ní.
- **Spuštění**: neplatný `ADMIN_TOKENS` (i prázdný při nastaveném `ADMIN_ADDR`) i chyba při naslouchání jen zalogují chybu, admin API se nespustí a hlavní server běží dál.
- **CLI**: HTTP 400 ze serveru (např. příliš široký rozsah) končí kódem 2 (chybné argumenty), 429 kódem 4. `--until`/`--expires` zadané jako datum znamená půlnoc UTC toho dne. Suchý běh `catches void` nemá stav ke čtení (neexistuje endpoint detailu zachycení); suchý běh `ip block` jen upozorní, že adresa už je blokovaná. `token new` vypisuje token na standardní výstup (jak žádá §3.2); skill agentovi jeho spuštění zakazuje.
- **Skill**: příkazy `suspicious` a `stats` v něm zatím nejsou (fáze 2); upozorňuje, že IP adresy hráčů se neukládají, takže adresu dodá uživatel.
- **Android**: `account_banned` a `blocked` mají vlastní texty (`AccessMessages`) na všech obrazovkách s chybou; klient nikdy nic automaticky neopakuje. Verze 0.7.0 (versionCode 7).
- **Veřejné OpenAPI**: `account_banned` a `blocked` jsou v enum `Error.code`, `403` je doplněno k chráněným operacím a k registraci a propojení (aditivní změna).
