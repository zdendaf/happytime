# Šťastný čas – Android

Kotlin, Jetpack Compose, minSdk 26, Retrofit. Specifikace: [../MAIN.md](../MAIN.md) (sekce 5.3), kontrakt: [../api/openapi.yaml](../api/openapi.yaml).

Klient API ([Api.kt](app/src/main/java/cz/happytime/app/data/Api.kt)) je napsaný ručně podle kontraktu, ne generovaný.
Při změně `openapi.yaml` je potřeba ho upravit.

## Požadavky

- JDK 17
- Android SDK 35 (`platforms;android-35`, `build-tools;35.0.0`, `platform-tools`)
- Gradle se stahuje samo přes wrapper (`./gradlew`, verze 8.9); nic dalšího instalovat nemusíte

```bash
export JAVA_HOME=~/tools/jdk
export ANDROID_HOME=~/tools/android-sdk
export PATH=$JAVA_HOME/bin:$ANDROID_HOME/cmdline-tools/latest/bin:$ANDROID_HOME/platform-tools:$ANDROID_HOME/emulator:$PATH
```

`local.properties` s `sdk.dir=...` vytvoří Android Studio; při práci z příkazové řádky ho vytvořte ručně (`echo "sdk.dir=$ANDROID_HOME" > local.properties`). V gitu není.

## Build a unit testy

```bash
./gradlew :app:testDebugUnitTest :app:assembleDebug
```

APK je v `app/build/outputs/apk/debug/`.

## Adresa API

| Build | Výchozí adresa | Přepsání |
|---|---|---|
| debug | `http://10.0.2.2:8080/` (emulátor → backend na hostiteli) | `-PdebugApiBaseUrl=http://...:8080/` |
| release | `https://example.invalid/` (placeholder, doména zatím není) | `-PapiBaseUrl=https://.../` nebo `gradle.properties` |

Adresa musí končit lomítkem. Cleartext HTTP je povolen jen v debug buildu.

## Backend pro testování

### V Dockeru (doporučeno, nevyžaduje Go)

Příkazy se spouštějí z kořene repa.

```bash
cd backend && docker build -t happytime-backend .
docker run --rm -p 8080:8080 -e PUBLIC_URL=http://localhost:8080 -v happytime-data:/data happytime-backend
```

Volume `happytime-data` drží databázi mezi starty; čistou databázi dostanete přes `docker volume rm happytime-data`.

Pokud je port 8080 obsazený (`port is already allocated`), publikujte jiný a stejný použijte při buildu aplikace:

```bash
docker run --rm -p 8089:8080 -e PUBLIC_URL=http://localhost:8089 -v happytime-data:/data happytime-backend
./gradlew :app:installDebug -PdebugApiBaseUrl=http://10.0.2.2:8089/
```

(U telefonu s `adb reverse tcp:8089 tcp:8089` a `-PdebugApiBaseUrl=http://localhost:8089/`.)

### Lokálně s Go

```bash
cd backend && DB_PATH=/tmp/happytime.db LISTEN_ADDR=:8080 PUBLIC_URL=http://localhost:8080 go run ./cmd/server
```

Proměnné `DB_PATH`, `LISTEN_ADDR`, `PUBLIC_URL` viz [../backend/cmd/server/main.go](../backend/cmd/server/main.go).

Ověření: `curl localhost:8080/healthz` (resp. použitý port).

## Emulátor

Vyžaduje přístup k `/dev/kvm` (skupina `kvm`), jinak je emulátor nepoužitelně pomalý.

```bash
sdkmanager "emulator" "system-images;android-35;google_apis;x86_64"
avdmanager create avd -n happy -k "system-images;android-35;google_apis;x86_64" -d pixel_6
emulator -avd happy &
./gradlew :app:installDebug
adb shell am start -n cz.happytime.app/.ui.MainActivity
```

## Telefon

1. Zapněte Možnosti pro vývojáře (7× klepnout na číslo sestavení) a Ladění přes USB, připojte kabelem a potvrďte na telefonu. Zkontrolujte `adb devices`.
2. Zpřístupněte backend telefonu přes USB:
   ```bash
   adb reverse tcp:8080 tcp:8080
   ./gradlew :app:installDebug -PdebugApiBaseUrl=http://localhost:8080/
   ```
   Alternativa bez `adb reverse`: adresa počítače v LAN, např. `-PdebugApiBaseUrl=http://192.168.1.20:8080/` (backend musí poslouchat na `0.0.0.0`).

## Co ověřit ručně (akceptační kritéria, MAIN.md sekce 14)

1. Nová instalace se zaregistruje a dostane `shareId`; stránka `/p/{shareId}` se otevře.
2. Aplikace nepošle žádnou notifikaci a nežádá žádná povinná oprávnění (volitelně „Přístup k používání“ kvůli bonusu). Šťastného času (např. 11:11, 12:34, 15:00, 20:22) si musíte všimnout sami a v tu chvíli klepnout na „Chytit!“. Čekání ušetříte nastavením hodin telefonu těsně před šťastnou minutu; rozhoduje ale serverový čas, takže posunuté hodiny nepomohou.
3. Klepnutí ve šťastné minutě ukáže minutu, vzor a body (11:11 = 100, 15:00 = 20). S povoleným přístupem k využití se body násobí podle klidu (×2 až ×0,5), bez něj ×1. V jiné minutě se zamítne („Teď není šťastná minuta“). Druhé klepnutí téže minuty ve stejný den je odmítnuto.
4. Chybné klepnutí: tři za den jsou zdarma, čtvrté stojí 5 bodů a zamkne tlačítko na 1 minutu (odpočet), další zdvojnásobují cooldown až na hodinu. Během cooldownu server odmítne i šťastnou minutu. Po půlnoci se počítadlo vynuluje.
5. Hráč je vidět na `/` a v `GET /v1/leaderboard`.
6. Po změně časové zóny telefonu a návratu do aplikace server počítá minutu v nové zóně (nejvýše jedna změna za 24 hodin).

## Známá omezení

- Aplikace posílá IANA zónu zařízení (`Europe/Prague`); server ji mění nejvýše jednou za 24 hodin. Do té doby (nebo při chybě) server počítá minutu v zóně, kterou zná. Zóny, které nejsou IANA názvem (např. vlastní `GMT+01:00`), se neposílají a platí offset z registrace.
- Obnova účtu po přeinstalaci není (stejné zařízení → 409 `device_registered`).
- Server tolerance po konci minuty je 5 s; pomalé spojení může klepnutí na hraně minuty zmeškat.
