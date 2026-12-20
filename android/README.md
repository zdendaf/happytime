# Šťastný čas – Android

Kotlin, Jetpack Compose, minSdk 26, Retrofit. Specifikace: [../MAIN.md](../MAIN.md) (sekce 5.3), kontrakt: [../api/openapi.yaml](../api/openapi.yaml).

Klient API ([Api.kt](app/src/main/java/cz/happytime/app/data/Api.kt)) je napsaný ručně podle kontraktu, ne generovaný.
Při změně `openapi.yaml` je potřeba ho upravit.

## Požadavky

- JDK 17
- Android SDK 35 (`platforms;android-35`, `build-tools;35.0.0`, `platform-tools`)
- Gradle 8.9 (Gradle wrapper zatím v repu není; vytvoří se příkazem `gradle wrapper` v této složce nebo otevřením projektu v Android Studiu)

```bash
export JAVA_HOME=~/tools/jdk
export ANDROID_HOME=~/tools/android-sdk
export PATH=$JAVA_HOME/bin:$ANDROID_HOME/cmdline-tools/latest/bin:$ANDROID_HOME/platform-tools:$ANDROID_HOME/emulator:$PATH
```

`local.properties` s `sdk.dir=...` vytvoří Android Studio; při práci z příkazové řádky ho vytvořte ručně (`echo "sdk.dir=$ANDROID_HOME" > local.properties`). V gitu není.

## Build a unit testy

```bash
gradle :app:testDebugUnitTest :app:assembleDebug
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
gradle :app:installDebug -PdebugApiBaseUrl=http://10.0.2.2:8089/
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
gradle :app:installDebug
adb shell am start -n cz.happytime.app/.ui.MainActivity
```

## Telefon

1. Zapněte Možnosti pro vývojáře (7× klepnout na číslo sestavení) a Ladění přes USB, připojte kabelem a potvrďte na telefonu. Zkontrolujte `adb devices`.
2. Zpřístupněte backend telefonu přes USB:
   ```bash
   adb reverse tcp:8080 tcp:8080
   gradle :app:installDebug -PdebugApiBaseUrl=http://localhost:8080/
   ```
   Alternativa bez `adb reverse`: adresa počítače v LAN, např. `-PdebugApiBaseUrl=http://192.168.1.20:8080/` (backend musí poslouchat na `0.0.0.0`).

## Co ověřit ručně (akceptační kritéria, MAIN.md sekce 14)

1. Nová instalace se zaregistruje a dostane `shareId`; stránka `/p/{shareId}` se otevře.
2. Povolte notifikace a přesné alarmy. V šťastnou minutu (11:11, 22:22, 12:34, 23:45, 13:31, 21:12, 00:00) přijde tichá notifikace a po minutě sama zmizí. Čekání ušetříte nastavením hodin telefonu těsně před minutu (aplikace počítá s offsetem vůči serveru).
3. Klepnutí v minutě ukáže skóre; klepnutí po skončení se zamítne. Druhé klepnutí téže minuty ve stejný den je odmítnuto.
4. Hráč je vidět na `/` a v `GET /v1/leaderboard`.
5. Po rebootu a po změně časové zóny se alarm přeplánuje (`adb shell dumpsys alarm | grep happytime`).
6. Bez oprávnění „Přístup k používání“ je hra použitelná, jen bez bonusu za nízké používání.

Na reálném telefonu navíc zkontrolujte chování v Doze a optimalizaci baterie u výrobců (Xiaomi, Samsung, Huawei), která může alarmy odkládat.

## Známá omezení

- Aplikace posílá IANA zónu zařízení (`Europe/Prague`); server ji mění nejvýše jednou za 24 hodin. Do té doby (nebo při chybě) se alarmy plánují podle zóny, kterou server zná. Zóny, které nejsou IANA názvem (např. vlastní `GMT+01:00`), se neposílají a platí offset z registrace.
- Obnova účtu po přeinstalaci není (stejné zařízení → 409 `device_registered`).
- Zpožděný alarm (po konci minuty) notifikaci nezobrazí.
