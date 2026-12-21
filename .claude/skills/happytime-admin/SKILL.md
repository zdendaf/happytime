---
name: happytime-admin
description: Správa hry Šťastný čas přes htadmin CLI – vyšetřit podezřelý účet nebo IP, navrhnout ban, blokaci nebo zneplatnění zachycení. Použij, když správce chce zasáhnout proti zneužití nebo nevhodné přezdívce.
---

Specifikace: `SPEC-admin.md` v kořeni repa. CLI `htadmin` volá admin API, které běží na samostatném
portu serveru (není na veřejné doméně).

## Jak se k API dostanu
- `docker compose exec backend /htadmin …` na serveru, nebo `htadmin` přes SSH tunel (`HT_ADMIN_URL`).
- Token je v `HT_ADMIN_TOKEN`; nikdy ho nevypisuj, nezapisuj do souborů ani do commitů.
- Nikdy nespouštěj `htadmin token new` (token se vypíše na obrazovku); vytváření tokenů je věc správce.

## Příkazy
```
htadmin players find <q> [--banned] [--limit N]      # přezdívka (obsahuje), číslo nebo shareId
htadmin players show <id>
htadmin players ban <id> --reason TEXT [--until 7d|2026-12-31] [--block-device] [--yes]
htadmin players unban <id> --reason TEXT [--yes]
htadmin players rename <id> --reason TEXT [--nickname TEXT] [--yes]
htadmin players delete <id> --reason TEXT [--block-device] [--yes]
htadmin players void-catches <id> --reason TEXT [--since YYYY-MM-DD] [--yes]
htadmin catches void <catch-id> --reason TEXT [--yes]
htadmin ip block <cidr> --reason TEXT [--expires 30d] [--yes]
htadmin ip unblock <id> --reason TEXT [--yes]
htadmin ip list | ip check <ip>
htadmin audit [--target player:42] [--actor NAME] [--limit N]
```
Zneplatnění zachycení, které bylo v partě (SPEC-2.2), hráče z party odebere a ostatním členům přepočítá skupinový násobek.
Všechny berou `--json`. Bez `--yes` je každá změna jen suchý běh. Výstupní kódy: 0 v pořádku,
1 chyba, 2 chybné argumenty, 3 nenalezeno, 4 odmítnuto serverem (401/403/409/429), 5 server nedostupný.
Příkazy `stats` a `suspicious` zatím neexistují (fáze 2): podezřelé účty hledej přes
`players find` a `players show` (zachycení, chyby, osobní čísla) a `audit`.

## Pravidla (závazná)
1. Začínáš jen čtením: `players find`, `players show`, `audit`, `ip list`, `ip check`.
2. Každou změnu **nejdřív ukaž jako suchý běh** (bez `--yes`) a napiš uživateli: kdo/co, proč, co to způsobí a že je vratné.
3. `--yes` přidej **teprve po výslovném „ano“ uživatele v chatu** k této konkrétní změně. Souhlas k jedné změně neplatí pro další.
4. Vždy `--reason` s konkrétním důvodem (ne „podezřelé“, ale „7 účtů z 203.0.113.0/24 za 10 minut“).
5. Mazání účtu a blokace rozsahů širších než /24 (IPv4) jen na výslovné přání uživatele; jinak navrhni ban nebo kratší blokaci s vypršením (`--expires`).
6. Neposílej přezdívky, adresy ani důvody mimo tuto relaci (žádné externí služby).
7. Po zásahu ověř výsledek (`players show`, `ip check`) a stručně ohlas, co se změnilo.

## Postupy
- **Podezřelý účet**: `players find` → `players show` → zkontroluj zachycení, chyby a osobní čísla → navrhni zneplatnění nebo ban.
- **Farma účtů z jedné IP**: IP adresy hráčů se ve fázi 1 neukládají; adresu dodá uživatel (z logu proxy). `ip check` → navrhni blokaci rozsahu s vypršením a ban účtů.
- **Urážlivá přezdívka**: `players rename` (bez `--nickname` = neutrální jméno).
- **Vrácení omylu**: `players unban`, `ip unblock`; zneplatněné zachycení jde obnovit jen úpravou v databázi (zeptej se uživatele).
