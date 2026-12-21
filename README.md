# Šťastný čas (Happytime)

Hra o šťastné minuty. Několikrát za den ukáže digitální čas zajímavou kombinaci číslic: **11:11**, **12:34**, **15:15**, **22:00**… Kdo si jí všimne a v tu chvíli klepne na tlačítko v aplikaci, získá body. Nikdo tě na šťastný čas neupozorní, notifikace ani budíky v aplikaci nejsou. Čas hlídáš sám.

Hráči se porovnávají ve veřejném žebříčku za **posledních 7 dnů**: **https://happytime.napric-webai.cz/** (celkové body jsou v detailu hráče)

## Instalace (Android 8.0+)

1. Na telefonu otevři [poslední vydání](https://github.com/zdendaf/happytime/releases/latest) a stáhni `happytime-<verze>.apk`.
2. Otevři stažený soubor. Android se zeptá, jestli povolit instalaci z tohoto zdroje (prohlížeče nebo správce souborů); povol to.
3. Spusť aplikaci, zvol si přezdívku (2–24 znaků) a můžeš chytat.

Nové verze se instalují stejným způsobem přes tu starou, účet i body zůstanou. APK jsou podepsaná jedním klíčem.

## Jak hrát

- Když si všimneš šťastné minuty, hned **klepni na „Chytit!“**. Server si čas určuje sám podle své hodiny a tvé časové zóny, hodiny telefonu nehrají roli. Klepnutí platí v celé šťastné minutě a ještě 5 sekund po jejím konci.
- Každou šťastnou minutu lze za den chytit jednou. Další den ji můžeš chytit znovu.
- Čím vzácnější vzor, tím víc bodů (viz níže). Šťastné minuty jsou i v noci, ale to už je tvoje věc.
- **Klepnutí mimo šťastnou minutu je chyba.** Tři chyby denně jsou zdarma. Každá další stojí **5 bodů** a na chvíli zamkne tlačítko: 1, 2, 4, 8, 16, 32 a nakonec 60 minut. Počítadlo se nuluje o půlnoci v tvé časové zóně. Body nikdy neklesnou pod nulu.
- **Bonus za klid (dobrovolný).** Když aplikaci povolíš přístup k využití telefonu, získáš násobek podle toho, **kolik minut jsi telefon aktivně používal za posledních 60 minut** (součet času, kdy byla v popředí nějaká aplikace, včetně naší: kdo u ní sedí a sleduje čas, telefon používá). Čím méně používání, tím vyšší bonus. Posílá se jen počet minut, nikdy seznam aplikací.

  | Minuty používání za poslední hodinu | Násobek bodů |
  |---|---|
  | 0–5 minut (téměř klid) | ×2,0 |
  | 6–15 minut | ×1,5 |
  | 16–30 minut | ×1,0 |
  | víc než 30 minut (hodně používáš) | ×0,5 |
  | bez povolení (nic se neměří) | ×1,0 |

  Bonus je dobrovolný: kdo povolení nedá, má ×1,0. Kdo telefon hodně používá, může dostat méně než bez povolení.

- **Hraní na jiném zařízení.** V aplikaci klepni na „Propojovací kód“ a opiš 6 číslic na novém zařízení (úvodní obrazovka, „Mám propojovací kód“). Kód platí 5 minut a jen jednou. Účet se přenese, staré zařízení se odhlásí.
- Každý hráč má veřejnou stránku s historií zachycení, body a penalizacemi. Odkaz najdeš v aplikaci a můžeš ho sdílet.

## Šťastné časy

Celkem **143 minut denně**. Každá minuta spadá jen do jednoho vzoru, ten vyšší vyhrává.

| Vzor | Body | Minut | Příklady |
|---|---:|---:|---|
| Samé stejné číslice | 100 | 3 | 00:00, 11:11, 22:22 |
| Postupka | 80 | 5 | 01:23, 12:34, 23:45, 02:46, 13:57 |
| Zrcadlo (palindrom) | 60 | 13 | 01:10, 10:01, 12:21, 23:32 |
| Dva páry | 50 | 15 | 00:11, 11:22, 22:55 |
| Hodiny = minuty | 40 | 21 | 01:01, 12:12, 23:23 |
| Tři stejné číslice | 30 | 76 | 11:12, 22:02, 05:00 |
| Celá hodina | 20 | 10 | 12:00, 15:00, 23:00 |

<details>
<summary>Úplný seznam všech 143 minut</summary>

- **Samé stejné číslice (100 b.):** 00:00 11:11 22:22
- **Postupka (80 b.):** 01:23 02:46 12:34 13:57 23:45
- **Zrcadlo (60 b.):** 01:10 02:20 03:30 04:40 05:50 10:01 12:21 13:31 14:41 15:51 20:02 21:12 23:32
- **Dva páry (50 b.):** 00:11 00:22 00:33 00:44 00:55 11:00 11:22 11:33 11:44 11:55 22:00 22:11 22:33 22:44 22:55
- **Hodiny = minuty (40 b.):** 01:01 02:02 03:03 04:04 05:05 06:06 07:07 08:08 09:09 10:10 12:12 13:13 14:14 15:15 16:16 17:17 18:18 19:19 20:20 21:21 23:23
- **Tři stejné číslice (30 b.):** 00:01 00:02 00:03 00:04 00:05 00:06 00:07 00:08 00:09 00:10 00:20 00:30 00:40 00:50 01:00 01:11 02:00 02:22 03:00 03:33 04:00 04:44 05:00 05:55 06:00 07:00 08:00 09:00 10:00 10:11 11:01 11:10 11:12 11:13 11:14 11:15 11:16 11:17 11:18 11:19 11:21 11:31 11:41 11:51 12:11 12:22 13:11 13:33 14:11 14:44 15:11 15:55 16:11 17:11 18:11 19:11 20:00 20:22 21:11 21:22 22:02 22:12 22:20 22:21 22:23 22:24 22:25 22:26 22:27 22:28 22:29 22:32 22:42 22:52 23:22 23:33
- **Celá hodina (20 b.):** 12:00 13:00 14:00 15:00 16:00 17:00 18:00 19:00 21:00 23:00

Některé celé hodiny patří do vyššího vzoru: 01:00 až 10:00 a 20:00 jsou „tři stejné číslice“ (30 b.), 00:00 je „samé stejné číslice“ a 11:00 s 22:00 jsou „dva páry“. Zbylých 10 celých hodin dostane 20 b.

</details>

**Příklad:** v 11:11 klepneš s bonusem za klid ×1,5 → 100 × 1,5 = **150 b.**

## Bonusové vrstvy

Body se počítají jako `základ × sekunda × den × telefon` (u osobního čísla ještě × osobní násobek; datová minuta má základ 30 a bez sekundy; v partě ještě × skupinový násobek) (násobky se násobí, zaokrouhluje se jednou na konci). Bez bonusu hraješ jako dřív.

- **Šťastná sekunda.** Uvnitř šťastné minuty násobí body i okamžik klepnutí: **×3** pro samé stejné číslice (11:11:11), **×2** pro dvojice (11:22:33), zrcadlo, „hodiny = minuty = sekundy“ (07:07:07), celou hodinu (15:00:00) a řadu (01:23:45, 12:34:56). Celkem 184 šťastných sekund denně. Sekundu určuje server a platí tolerance ±1 sekunda.
- **Šťastný den.** Celý den ×2: datum `DD = MM` (1.1., 2.2., … 12.12.), zrcadlové datum (10.1., 20.2., 30.3., 1.10., 21.12.; 11.11. už je mezi stejnými) a státní svátky a Štědrý den (1.5., 8.5., 5.7., 6.7., 28.9., 28.10., 17.11., 24.–26.12.). Když se šťastná minuta rovná datu (`DD:MM` nebo `MM:DD`, např. 12:12 dne 12.12. nebo 12:21 dne 21.12.), je násobek **×3**. Aplikace ukazuje pruh „Dnes ×2“, seznam dnů vrací `GET /v1/lucky-days`.
- **Datová minuta.** Datum dne je také čas: dnes je 21.12., takže se dá chytit **21:12** (`DD:MM`, jen pro dny 1.–23.) a **12:21** (`MM:DD`, vždy). Ve dny s `DD = MM` (12.12.) a od 24. do 31. je datová minuta jen jedna. Je-li datová minuta zároveň šťastná (21:12), počítá se jako šťastná. Jinak (15:03 dne 15.3.) je to samostatné zachycení za **30 b.** × násobek dne × telefon, bez sekundové vrstvy, jednou za minutu a den, a není to chyba. Když je datová minuta zároveň minutou tvého osobního čísla, platí osobní číslo. Aplikace ukazuje řádek „Dnes také: …“, minuty vrací `GET /v1/date-minutes?date=YYYY-MM-DD`.
- **Moje čísla.** Každý hráč má **3 osobní časy** (např. 07:42:18). Klepnutí v takové minutě se nepočítá jako chyba, ale dá **30 b.** × násobek podle toho, jak dlouho číslo držíš (+0,1 za každý týden, nejvýš ×3,0) a ×2, trefíš-li přesnou sekundu. Každé číslo lze zachytit jednou denně. Server je na začátku vylosuje, ale **čas si můžeš nastavit sám** (`HH:MM` nebo `HH:MM:SS`, bez sekund ji vylosuje server; jen čas dne, nic jiného): mezi 6:00 a 23:59, ne v šťastné minutě, ne v minutě jiného svého čísla ani minutě, kterou jsi dnes zachytil. **Jednou za den** můžeš jedno číslo změnit (ručně, nebo nové vylosování; limit je společný), ale přijdeš o nasbíraný násobek. Ručně zadaný čas se nezveřejňuje: veřejná stránka, historie ani oznámení ukáže jen „vlastní čas“. Nezadávej čas s osobním významem.
- **Parta.** Když chytíte tutéž **šťastnou nebo datovou minutu** spolu s dalšími hráči, body se vám vynásobí: **×1,5 ve dvou, ×2 ve třech, ×2,5 ve čtyřech, ×3 od pěti** (strop ×3, nejvýš 10 členů). Násobek se počítá všem členům včetně zakladatele a zpětně. Po úspěšném chycení klepni na **„Pozvat partu“**: telefon se pro dalších 20 sekund tváří jako NFC karta a ukáže QR kód. Ostatní si v **„Připojit se k partě“** přiloží telefon (NFC), nebo naskenují QR (záloha pro telefony bez NFC). Kdo minutu ještě nechytil, klepne „Chytit!“ a aplikace se k partě připojí sama, dokud okno trvá. Pravidla: parta jen pro šťastnou a datovou minutu (ne pro osobní číslo), okno připojení **20 s** od vzniku party (nejdéle do konce minuty + 5 s), musíš mít **vlastní zachycení téže minuty**, nejvýš **3 party denně** (založené i připojené), tutéž dvojici lze v partě uplatnit **jednou za den** a zakladatel i příchozí musí mít různá zařízení. Zachycení zůstává jedno za minutu a den, parta jen násobí jeho body. Žádná poloha, kontakty ani Bluetooth se nepoužívají; server si pamatuje jen, kdo byl s kým v partě (viz zásady soukromí). Stránka hráče ukáže „Parta ×N“ bez jmen partnerů; po zavření okna party s alespoň dvěma členy přijde na Discord jedna doplňující zpráva s přezdívkami. Rozhraní: `POST /v1/parties`, `POST /v1/parties/join`, `GET /v1/parties/{id}`. Podrobnosti: [SPEC-2.2.md](SPEC-2.2.md).

## Soukromí

Hra nesbírá osobní údaje: žádný e-mail ani jméno, jen přezdívku, hash zařízení, časovou zónu, časy zachycení a (u party) údaj, kdo byl s kým v partě; polohu ani kontakty nesbírá. Kamera se použije jen při skenování QR party a obraz nikam neodchází. [Zásady ochrany osobních údajů](https://happytime.napric-webai.cz/privacy) jsou i v aplikaci. Účet a všechna data smažeš v aplikaci (Nastavení, „Smazat účet“).

## Pro vývojáře

Monorepo: Go backend (`backend/`), Android aplikace v Kotlinu a Compose (`android/`), OpenAPI kontrakt (`api/openapi.yaml`) a nasazení v Dockeru (`deploy/`).

- Specifikace a pravidla hry: [MAIN.md](MAIN.md), rozšíření 2.0 (sekundy, dny, osobní čísla, soukromí): [SPEC-2.0.md](SPEC-2.0.md), rozšíření 2.1 (datová minuta, ruční osobní čísla): [SPEC-2.1.md](SPEC-2.1.md), rozšíření 2.2 (parta, NFC a QR): [SPEC-2.2.md](SPEC-2.2.md), správa hry (admin API, CLI, skill): [SPEC-admin.md](SPEC-admin.md)
- Sestavení a spuštění aplikace: [android/README.md](android/README.md)
- Backend lokálně:

  ```bash
  cd backend && docker build -t happytime-backend .
  docker run --rm -p 8080:8080 -e PUBLIC_URL=http://localhost:8080 -v happytime-data:/data happytime-backend
  ```

  Konfigurace je z proměnných prostředí (`DB_PATH`, `LISTEN_ADDR`, `PUBLIC_URL`, volitelně `BACKGROUND_URL`, `BACKGROUND_INTERVAL`, `DISCORD_WEBHOOK_URL`, `GIPHY_API_KEY`, `ADMIN_ADDR`, `ADMIN_TOKENS`), viz [MAIN.md](MAIN.md) a [deploy/](deploy/).

## Správa hry

Zásahy proti zneužití (zablokování účtu, přejmenování, zneplatnění zachycení, blokace IP adresy nebo zařízení, smazání účtu, audit) se dělají přes **admin API na samostatném portu** a CLI `htadmin`. Admin API je ve výchozím stavu vypnuté (`ADMIN_ADDR` prázdné), port se nepublikuje a na veřejné doméně žádná admin cesta neexistuje.

1. Zapnutí: do `.env` serveru dej `ADMIN_ADDR=:8081` a `ADMIN_TOKENS`. Záznam tokenu a token samotný vytvoří `docker compose exec backend /htadmin token new --name zdenek --role write` (token se zobrazí jen jednou, na serveru je jen jeho hash; role `read` smí jen číst, `write` i měnit).
2. Ovládání na serveru: `docker compose exec -e HT_ADMIN_TOKEN=… backend /htadmin players find alice`. Z vlastního stroje přes SSH tunel (`ssh -L 8081:127.0.0.1:8081 server`, v compose odkomentuj `127.0.0.1:8081:8081`) a `HT_ADMIN_URL`.
3. Každá změna vyžaduje `--reason` a bez `--yes` je jen suchý běh. Blokace je vratná (`players unban`, `ip unblock`).

Pro agenty Claude Code je v repu skill [`.claude/skills/happytime-admin`](.claude/skills/happytime-admin/SKILL.md): vyšetřuje a navrhuje, zásah provede až po výslovném „ano“ v chatu. Podrobnosti v [SPEC-admin.md](SPEC-admin.md).
