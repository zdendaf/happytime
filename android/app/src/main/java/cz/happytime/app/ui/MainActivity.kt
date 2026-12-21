package cz.happytime.app.ui

import android.content.Intent
import android.net.Uri
import android.os.Bundle
import android.os.SystemClock
import android.provider.Settings
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.TextButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import cz.happytime.app.BuildConfig
import cz.happytime.app.HappyTimeApp
import cz.happytime.app.data.CatchResult
import cz.happytime.app.data.Outcome
import cz.happytime.app.data.LinkCode
import cz.happytime.app.data.DateMinute
import cz.happytime.app.data.LuckyDay
import cz.happytime.app.data.PlayerSlot
import cz.happytime.app.data.PlayerSlots
import cz.happytime.app.domain.AccessMessages
import cz.happytime.app.domain.ButtonClock
import cz.happytime.app.domain.CatchMessages
import cz.happytime.app.domain.LinkMessages
import cz.happytime.app.domain.PartyMessages
import cz.happytime.app.domain.PartyRules
import cz.happytime.app.domain.PatternLabel
import cz.happytime.app.data.Party
import cz.happytime.app.domain.SlotMessages
import cz.happytime.app.domain.SlotTime
import cz.happytime.app.usage.UsageReader
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.time.LocalDate
import java.time.LocalTime

class MainActivity : ComponentActivity() {
    /** Zvýší se v onResume, aby se po návratu do aplikace znovu ověřila časová zóna. */
    private var resumeTick by mutableIntStateOf(0)

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()
        val app = application as HappyTimeApp
        setContent {
            HappyTheme {
                var registered by remember { mutableStateOf(app.prefs.isRegistered) }
                var notice by remember { mutableStateOf<String?>(null) }
                if (registered) {
                    HomeScreen(
                        app, resumeTick,
                        onAccountDeleted = {
                            // Repository.deleteAccount už zapomnělo účet na zařízení.
                            notice = "Účet byl smazán."
                            registered = false
                        },
                    ) {
                        // Token přestal platit (typicky: účet se přenesl na jiné zařízení).
                        app.prefs.clear()
                        notice = "Účet byl přenesen na jiné zařízení nebo přestal platit. Zaregistruj se znovu nebo zadej propojovací kód."
                        registered = false
                    }
                } else {
                    RegisterScreen(app, notice) { notice = null; registered = true }
                }
            }
        }
    }

    override fun onResume() {
        super.onResume()
        resumeTick++
    }
}

/** Fotka na pozadí, na ní vycentrovaný sloupec o maximální šířce (mobil i tablet). */
@Composable
internal fun Screen(content: @Composable ColumnScope.() -> Unit) {
    Box(Modifier.fillMaxSize()) {
        PhotoBackground(Modifier.fillMaxSize())
        Box(Modifier.fillMaxSize().safeDrawingPadding(), contentAlignment = Alignment.TopCenter) {
            Column(
                Modifier.widthIn(max = 480.dp).fillMaxWidth()
                    .verticalScroll(rememberScrollState()).padding(horizontal = 16.dp, vertical = 24.dp),
                verticalArrangement = Arrangement.spacedBy(16.dp),
                content = content,
            )
        }
    }
}

@Composable
internal fun Brand(subtitle: String) {
    Column(Modifier.fillMaxWidth().padding(top = 16.dp, bottom = 8.dp), horizontalAlignment = Alignment.CenterHorizontally) {
        Text(
            buildAnnotatedString {
                withStyle(SpanStyle(fontWeight = FontWeight.SemiBold)) { append("Šťastný ") }
                append("čas")
            },
            style = MaterialTheme.typography.headlineMedium.merge(OnPhotoShadow),
            color = Color.White,
        )
        Text(subtitle, style = MaterialTheme.typography.bodyMedium.merge(OnPhotoShadow), color = Color.White.copy(alpha = 0.9f))
    }
}

@Composable
private fun RegisterScreen(app: HappyTimeApp, notice: String?, onDone: () -> Unit) {
    val context = androidx.compose.ui.platform.LocalContext.current
    val scope = rememberCoroutineScope()
    var nickname by remember { mutableStateOf("") }
    var busy by remember { mutableStateOf(false) }
    var error by remember { mutableStateOf<String?>(null) }
    val valid = nickname.trim().length in 2..24
    var linking by remember { mutableStateOf(false) }
    var code by remember { mutableStateOf("") }

    Screen {
        Brand("Chyť šťastnou minutu, odlož telefon.")
        notice?.let { GlassCard(Modifier.fillMaxWidth()) { Text(it) } }
        GlassCard(Modifier.fillMaxWidth()) {
        Text(
            "Některé minuty dne mají zajímavé číslice. Nikdo tě na ně neupozorní: všimni si sám, " +
                "že nastal šťastný čas, a hned v tu chvíli klepni na tlačítko. " +
                "Čím vzácnější číslice, tím víc bodů; kdo před tím nepoužíval telefon, dostane bonus. " +
                "Klepnutí mimo šťastný čas se trestá: " +
                "tři chyby denně jsou zdarma, každá další stojí body a na chvíli zamkne tlačítko.",
            style = MaterialTheme.typography.bodyMedium,
        )
        Spacer(Modifier.height(16.dp))
        OutlinedTextField(
            value = nickname,
            onValueChange = { nickname = it.take(24) },
            label = { Text("Přezdívka (2–24 znaků)") },
            singleLine = true,
            modifier = Modifier.fillMaxWidth(),
        )
        error?.let { Text(it, color = MaterialTheme.colorScheme.error, modifier = Modifier.padding(top = 8.dp)) }
        Spacer(Modifier.height(16.dp))
        Button(
            enabled = valid && !busy,
            modifier = Modifier.fillMaxWidth().height(52.dp),
            colors = accentButton(),
            onClick = {
                busy = true
                error = null
                scope.launch {
                    val deviceId = Settings.Secure.getString(context.contentResolver, Settings.Secure.ANDROID_ID) ?: ""
                    when (val r = app.repository.register(nickname.trim(), deviceId)) {
                        is Outcome.Ok -> onDone()
                        is Outcome.Fail -> error = AccessMessages.message(r.code) ?: when (r.code) {
                            "device_registered" -> "Toto zařízení už je registrované (obnova účtu zatím není)."
                            "invalid_request" -> "Neplatná přezdívka."
                            "network" -> "Nepodařilo se spojit se serverem."
                            else -> "Registrace se nepovedla."
                        }
                    }
                    busy = false
                }
            },
        ) { Text(if (busy) "Registruji…" else "Začít hrát") }
        PrivacyLink()
        }

        GlassCard(Modifier.fillMaxWidth()) {
            if (!linking) {
                Text("Už hraješ na jiném zařízení?", style = MaterialTheme.typography.titleMedium)
                TextButton(onClick = { linking = true }) { Text("Mám propojovací kód") }
            } else {
                Text("Propojení s existujícím účtem", style = MaterialTheme.typography.titleMedium)
                Text("Ve staré aplikaci vytvoř propojovací kód a opiš ho sem.", color = Soft, style = MaterialTheme.typography.bodySmall)
                Spacer(Modifier.height(12.dp))
                OutlinedTextField(
                    value = LinkMessages.format(code),
                    onValueChange = { code = LinkMessages.normalize(it) },
                    label = { Text("Kód (6 číslic)") },
                    singleLine = true,
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.NumberPassword),
                    modifier = Modifier.fillMaxWidth(),
                )
                error?.let { Text(it, color = MaterialTheme.colorScheme.error, modifier = Modifier.padding(top = 8.dp)) }
                Spacer(Modifier.height(12.dp))
                Button(
                    enabled = code.length == 6 && !busy,
                    modifier = Modifier.fillMaxWidth().height(52.dp),
                    colors = accentButton(),
                    onClick = {
                        busy = true
                        error = null
                        scope.launch {
                            val deviceId = Settings.Secure.getString(context.contentResolver, Settings.Secure.ANDROID_ID) ?: ""
                            when (val r = app.repository.link(code, deviceId)) {
                                is Outcome.Ok -> onDone()
                                is Outcome.Fail -> error = LinkMessages.failure(r.code, r.retryAfterSec)
                            }
                            busy = false
                        }
                    },
                ) { Text(if (busy) "Propojuji…" else "Propojit") }
            }
        }
    }
}

@Composable
internal fun accentButton() = ButtonDefaults.buttonColors(
    containerColor = Accent,
    contentColor = Ink,
    disabledContainerColor = Color.White.copy(alpha = 0.6f),
    disabledContentColor = Soft,
)

/** Výsledek posledního klepnutí: buď chycená minuta, nebo důvod, proč nevyšla. */
private sealed interface TapResult {
    data class Caught(val result: CatchResult) : TapResult
    data class Missed(val message: String) : TapResult
}

private fun describeFailure(r: Outcome.Fail): String = AccessMessages.message(r.code) ?: when (r.code) {
    "not_lucky_minute" -> CatchMessages.missed(r.penalty ?: 0, r.freeMissesLeft ?: 0, r.retryAfterSec ?: 0)
    "cooldown" -> CatchMessages.cooldown(r.retryAfterSec ?: 0)
    "already_caught" -> "Tuhle minutu už dnes máš."
    "rate_limited" -> "Příliš mnoho pokusů, zkus to za chvíli."
    "unauthorized" -> "Přihlášení vypršelo."
    "network" -> "Nepodařilo se spojit se serverem."
    else -> "Zachycení se nepovedlo."
}

@Composable
private fun HomeScreen(app: HappyTimeApp, resumeTick: Int, onAccountDeleted: () -> Unit, onSignedOut: () -> Unit) {
    val context = androidx.compose.ui.platform.LocalContext.current
    val scope = rememberCoroutineScope()
    var status by remember { mutableStateOf<String?>(null) }
    var busy by remember { mutableStateOf(false) }
    var last by remember { mutableStateOf<TapResult?>(null) }
    // Cooldown po chybných klepnutích: konec v elapsedRealtime, aby ho nerozhodilo přestavení hodin.
    var lockedUntil by remember { mutableLongStateOf(0L) }
    var remainingSec by remember { mutableIntStateOf(0) }
    // Zvýší se po zachycení, aby se karta osobních čísel načetla znovu (stav „zachyceno dnes“).
    var catchTick by remember { mutableIntStateOf(0) }
    // Parta (SPEC-2.2.md): založená parta (obrazovka zakladatele) a obrazovka „Připojit se“.
    var hosting by remember { mutableStateOf<Party?>(null) }
    var joining by remember { mutableStateOf(false) }
    var inviteError by remember { mutableStateOf<String?>(null) }
    var caughtAt by remember { mutableLongStateOf(0L) }

    hosting?.let { PartyHostScreen(app, it, onSignedOut) { hosting = null }; return }
    if (joining) {
        PartyJoinScreen(app, resumeTick) { joining = false }
        return
    }

    // Živé hodiny na tlačítku: čas serveru (offset z /v1/time) v zóně zařízení.
    var clockOffsetMs by remember { mutableLongStateOf(0L) }
    var clockNow by remember { mutableLongStateOf(System.currentTimeMillis()) }
    LaunchedEffect(resumeTick) { clockOffsetMs = app.repository.serverOffsetMs() }
    LaunchedEffect(Unit) {
        while (true) {
            clockNow = System.currentTimeMillis()
            delay(1000 - clockNow % 1000)
        }
    }

    LaunchedEffect(lockedUntil) {
        while (true) {
            val ms = lockedUntil - SystemClock.elapsedRealtime()
            remainingSec = if (ms > 0) ((ms + 999) / 1000).toInt() else 0
            if (remainingSec == 0) break
            delay(250)
        }
    }

    // Při každém návratu do popředí server dostane aktuální časovou zónu zařízení:
    // podle ní určuje, jaká je u hráče minuta.
    LaunchedEffect(resumeTick) {
        val zone = app.repository.syncTimeZone()
        if (zone is Outcome.Fail && zone.code == "unauthorized") onSignedOut()
        status = when {
            zone is Outcome.Fail && zone.code == "rate_limited" ->
                "Časovou zónu lze změnit jednou za 24 hodin; server zatím počítá čas podle předchozí zóny."
            // Zablokovaný účet nebo adresa: srozumitelný text, nic se samo neopakuje.
            zone is Outcome.Fail -> AccessMessages.message(zone.code)
            else -> null
        }
    }

    Screen {
        Brand("Ahoj, ${app.prefs.nickname}")
        status?.let {
            GlassCard(Modifier.fillMaxWidth()) { Text(it, color = MaterialTheme.colorScheme.error) }
        }

        LuckyDayBanner(app, resumeTick)
        DateMinutesCard(app, resumeTick)
        PartyJoinCard(app)

        GlassCard(Modifier.fillMaxWidth()) {
            Text("Všimni si šťastného času a klepni. Nápověda nebude.", color = Soft)
            Spacer(Modifier.height(16.dp))
            Button(
                enabled = !busy && remainingSec == 0,
                modifier = Modifier.fillMaxWidth().height(132.dp),
                shape = MaterialTheme.shapes.large,
                colors = accentButton(),
                onClick = {
                    busy = true
                    scope.launch {
                        // Volitelný bonus: počet minut používání telefonu za poslední hodinu (bez oprávnění null).
                        val usage = withContext(Dispatchers.Default) { UsageReader.minutesInLastHour(context) }
                        last = when (val r = app.repository.catchNow(usage)) {
                            is Outcome.Ok -> {
                                catchTick++
                                caughtAt = SystemClock.elapsedRealtime()
                                inviteError = null
                                // Čeká-li se na tohle zachycení kvůli připojení k partě, odešle se samo.
                                app.partyJoin.catchSucceeded()
                                TapResult.Caught(r.value)
                            }
                            is Outcome.Fail -> {
                                if (r.code == "unauthorized") onSignedOut()
                                val wait = r.retryAfterSec ?: 0
                                if (wait > 0) lockedUntil = SystemClock.elapsedRealtime() + wait * 1000L
                                TapResult.Missed(describeFailure(r))
                            }
                        }
                        busy = false
                    }
                },
            ) {
                val label = when {
                    busy -> "…"
                    remainingSec > 0 -> "Zkus to za ${CatchMessages.countdown(remainingSec)}"
                    else -> "Chytit!"
                }
                val zone = remember { java.time.ZoneId.systemDefault() }
                Column(horizontalAlignment = Alignment.CenterHorizontally) {
                    Text(
                        ButtonClock.time(clockNow, clockOffsetMs, zone),
                        style = MaterialTheme.typography.displaySmall.merge(
                            TextStyle(fontWeight = FontWeight.SemiBold, fontFeatureSettings = "tnum"),
                        ),
                    )
                    Text(ButtonClock.date(clockNow, clockOffsetMs, zone), style = MaterialTheme.typography.titleMedium)
                    Spacer(Modifier.height(4.dp))
                    Text(label, style = MaterialTheme.typography.titleMedium.merge(TextStyle(fontWeight = FontWeight.SemiBold)))
                }
            }

            when (val l = last) {
                is TapResult.Caught -> {
                    val r = l.result
                    Spacer(Modifier.height(16.dp))
                    Text("Chyceno! ${r.luckyMinute}", style = MaterialTheme.typography.titleLarge)
                    val label = PatternLabel.of(r.pattern) + (r.slot?.let { " $it" } ?: "")
                    Text(
                        "$label: ${CatchMessages.points(r.baseScore, r.usageMultiplier, r.score, r.secondsMultiplier, r.dayMultiplier, r.personalMultiplier, r.groupMultiplier)}",
                        color = Soft,
                    )
                    if (r.secondsMultiplier > 1.0 && r.exactSecond != null) {
                        Text("Šťastná sekunda ${r.exactSecond} ${CatchMessages.factor(r.secondsMultiplier)}", color = Soft)
                    }
                    PartyMessages.badge(r.groupMultiplier)?.let { Text(it, color = Soft) }
                    // Parta jen pro šťastnou a datovou minutu, ne pro osobní číslo; nabídka platí jen krátce po chycení.
                    var sinceCatch by remember(caughtAt) { mutableLongStateOf(0L) }
                    LaunchedEffect(caughtAt) {
                        while (true) {
                            sinceCatch = SystemClock.elapsedRealtime() - caughtAt
                            if (sinceCatch > PartyRules.INVITE_WINDOW_MS) break
                            delay(1000)
                        }
                    }
                    if (PartyRules.canInvite(r.pattern, sinceCatch)) {
                        Spacer(Modifier.height(8.dp))
                        OutlinedButton(enabled = !busy, onClick = {
                            busy = true
                            inviteError = null
                            scope.launch {
                                when (val p = app.repository.createParty(r.luckyMinute)) {
                                    is Outcome.Ok -> hosting = p.value
                                    is Outcome.Fail -> {
                                        if (p.code == "unauthorized") onSignedOut()
                                        inviteError = PartyMessages.createFailure(p.code)
                                    }
                                }
                                busy = false
                            }
                        }) { Text("Pozvat partu") }
                        inviteError?.let { Text(it, color = MaterialTheme.colorScheme.error) }
                    }
                }
                is TapResult.Missed -> {
                    Spacer(Modifier.height(16.dp))
                    Text(l.message, color = MaterialTheme.colorScheme.error)
                }
                null -> {}
            }
        }

        GlassCard(Modifier.fillMaxWidth()) {
            Text("Parta", style = MaterialTheme.typography.titleMedium)
            Text(
                "Chytíte-li stejnou šťastnou nebo datovou minutu společně, body všem rostou. Parta se zakládá po chycení minuty.",
                style = MaterialTheme.typography.bodySmall, color = Soft,
            )
            Spacer(Modifier.height(8.dp))
            OutlinedButton(onClick = { joining = true }) { Text("Připojit se k partě") }
        }

        SlotsCard(app, resumeTick + catchTick, onSignedOut)

        // Dobrovolný bonus za nepoužívání telefonu; stav oprávnění se čte znovu po návratu z nastavení.
        val usageGranted = remember(resumeTick) { UsageReader.hasAccess(context) }
        GlassCard(Modifier.fillMaxWidth()) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                    Text("Bonus za klid (volitelné)", style = MaterialTheme.typography.titleMedium)
                    Text(
                        "Čím méně jsi za poslední hodinu telefon používal, tím víc bodů (až ×2). " +
                            "Posílá se jen počet minut, nikdy seznam aplikací.",
                        style = MaterialTheme.typography.bodySmall,
                        color = Soft,
                    )
                }
                Spacer(Modifier.width(12.dp))
                if (usageGranted) {
                    Text("✓", style = MaterialTheme.typography.titleLarge, color = Accent)
                } else {
                    OutlinedButton(onClick = { context.startActivity(Intent(Settings.ACTION_USAGE_ACCESS_SETTINGS)) }) {
                        Text("Povolit")
                    }
                }
            }
        }

        LinkDeviceCard(app, onSignedOut)

        SettingsCard(app, onAccountDeleted, onSignedOut)

        val shareUrl = BuildConfig.API_BASE_URL + "p/" + app.prefs.shareId
        GlassCard(Modifier.fillMaxWidth()) {
            Text("Tvoje veřejná stránka", style = MaterialTheme.typography.titleMedium)
            Text(shareUrl, style = MaterialTheme.typography.bodySmall, color = Soft)
            Spacer(Modifier.height(12.dp))
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                OutlinedButton(onClick = {
                    context.startActivity(Intent(Intent.ACTION_VIEW, Uri.parse(shareUrl)))
                }) { Text("Otevřít") }
                OutlinedButton(onClick = {
                    val send = Intent(Intent.ACTION_SEND).setType("text/plain").putExtra(Intent.EXTRA_TEXT, shareUrl)
                    context.startActivity(Intent.createChooser(send, null))
                }) { Text("Sdílet") }
            }
        }
    }
}

/** Propojovací kód pro přenos účtu na jiné zařízení: 6 číslic s odpočtem platnosti. */
@Composable
private fun LinkDeviceCard(app: HappyTimeApp, onSignedOut: () -> Unit) {
    val scope = rememberCoroutineScope()
    var code by remember { mutableStateOf<LinkCode?>(null) }
    var busy by remember { mutableStateOf(false) }
    var error by remember { mutableStateOf<String?>(null) }
    var expiresAt by remember { mutableLongStateOf(0L) }
    var remainingSec by remember { mutableIntStateOf(0) }

    LaunchedEffect(expiresAt) {
        while (expiresAt > 0) {
            val ms = expiresAt - SystemClock.elapsedRealtime()
            remainingSec = if (ms > 0) ((ms + 999) / 1000).toInt() else 0
            if (remainingSec == 0) {
                code = null
                break
            }
            delay(250)
        }
    }

    GlassCard(Modifier.fillMaxWidth()) {
        Text("Hrát na jiném zařízení", style = MaterialTheme.typography.titleMedium)
        val c = code
        if (c == null) {
            Text(
                "Vytvoř propojovací kód a zadej ho v aplikaci na novém zařízení. Účet se přenese a tato aplikace se odhlásí.",
                style = MaterialTheme.typography.bodySmall,
                color = Soft,
            )
            error?.let { Text(it, color = MaterialTheme.colorScheme.error, modifier = Modifier.padding(top = 8.dp)) }
            Spacer(Modifier.height(12.dp))
            OutlinedButton(
                enabled = !busy,
                onClick = {
                    busy = true
                    error = null
                    scope.launch {
                        when (val r = app.repository.createLinkCode()) {
                            is Outcome.Ok -> {
                                code = r.value
                                expiresAt = SystemClock.elapsedRealtime() + r.value.expiresInSec * 1000L
                            }
                            is Outcome.Fail -> {
                                if (r.code == "unauthorized") onSignedOut()
                                error = LinkMessages.failure(r.code, r.retryAfterSec)
                            }
                        }
                        busy = false
                    }
                },
            ) { Text(if (busy) "…" else "Propojovací kód") }
        } else {
            Spacer(Modifier.height(8.dp))
            Text(
                LinkMessages.format(c.code),
                style = MaterialTheme.typography.headlineMedium.merge(TextStyle(fontWeight = FontWeight.SemiBold, letterSpacing = 4.sp)),
            )
            Text(
                "Platí ještě ${CatchMessages.countdown(remainingSec)} a lze ho použít jen jednou. Nikomu ho neposílej.",
                style = MaterialTheme.typography.bodySmall,
                color = Soft,
            )
        }
    }
}

/** Pruh šťastného dne („Dnes ×2 (12.12.)“), vyhodnocený v zóně zařízení podle seznamu ze serveru. */
@Composable
private fun LuckyDayBanner(app: HappyTimeApp, resumeTick: Int) {
    var banner by remember { mutableStateOf<String?>(null) }
    LaunchedEffect(resumeTick) {
        val today = LocalDate.now()
        val days: List<LuckyDay> = (app.repository.luckyDays(today.year) as? Outcome.Ok)?.value ?: emptyList()
        banner = SlotMessages.luckyDayBanner(days, today)
    }
    banner?.let {
        GlassCard(Modifier.fillMaxWidth()) {
            Text(it, style = MaterialTheme.typography.titleMedium, color = Ink)
            Text("Šťastný den násobí všechna zachycení.", style = MaterialTheme.typography.bodySmall, color = Soft)
        }
    }
}

/** Řádek „Dnes také: 21:12, 12:21 (datum)“: datové minuty lokálního data zařízení podle serveru. */
@Composable
private fun DateMinutesCard(app: HappyTimeApp, resumeTick: Int) {
    var minutes by remember { mutableStateOf<List<DateMinute>>(emptyList()) }
    LaunchedEffect(resumeTick) {
        val today = LocalDate.now().toString()
        minutes = (app.repository.dateMinutes(today) as? Outcome.Ok)?.value?.minutes ?: emptyList()
    }
    SlotMessages.dateMinutesLine(minutes)?.let {
        GlassCard(Modifier.fillMaxWidth()) {
            Text(it, style = MaterialTheme.typography.titleMedium, color = Ink)
            Text("Datum dne je také čas: klepni v něm jako v šťastné minutě.", style = MaterialTheme.typography.bodySmall, color = Soft)
        }
    }
}

/** Karta „Moje čísla“: tři osobní čísla (od serveru, nebo vlastní), jejich násobky, změna a nové vylosování. */
@Composable
private fun SlotsCard(app: HappyTimeApp, refreshKey: Int, onSignedOut: () -> Unit) {
    val scope = rememberCoroutineScope()
    var data by remember { mutableStateOf<PlayerSlots?>(null) }
    var error by remember { mutableStateOf<String?>(null) }
    var busy by remember { mutableStateOf(false) }
    var confirmSlot by remember { mutableStateOf<Int?>(null) }
    var editSlot by remember { mutableStateOf<Int?>(null) }
    var now by remember { mutableStateOf(LocalTime.now()) }

    LaunchedEffect(refreshKey) {
        when (val r = app.repository.slots()) {
            is Outcome.Ok -> data = r.value
            is Outcome.Fail -> if (r.code == "unauthorized") onSignedOut()
        }
    }
    LaunchedEffect(Unit) {
        while (true) {
            now = LocalTime.now()
            delay(1000)
        }
    }

    GlassCard(Modifier.fillMaxWidth()) {
        Text("Moje čísla", style = MaterialTheme.typography.titleMedium)
        Text(
            "Tři osobní časy: náhodné od serveru, nebo si je nastav sám. Klepni v takové minutě a dostaneš body navíc; " +
                "čím déle číslo držíš, tím větší násobek. Změna násobek vynuluje.",
            style = MaterialTheme.typography.bodySmall,
            color = Soft,
        )
        val d = data
        if (d == null) {
            Text("Načítám…", color = Soft, modifier = Modifier.padding(top = 8.dp))
        } else {
            d.slots.forEach { sl ->
                Spacer(Modifier.height(12.dp))
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Column(Modifier.weight(1f)) {
                        Text(SlotMessages.line(sl.time, sl.multiplier, sl.custom), style = MaterialTheme.typography.titleMedium)
                        Text(SlotMessages.status(sl.claimedToday, sl.time, now), style = MaterialTheme.typography.bodySmall, color = Soft)
                    }
                }
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp), modifier = Modifier.padding(top = 4.dp)) {
                    OutlinedButton(enabled = d.rerollAvailable && !busy, onClick = { editSlot = sl.slot }) { Text("Změnit") }
                    OutlinedButton(enabled = d.rerollAvailable && !busy, onClick = { confirmSlot = sl.slot }) { Text("Vylosovat nové") }
                }
            }
            Text(SlotMessages.rerollInfo(d.rerollAvailable), style = MaterialTheme.typography.bodySmall, color = Soft, modifier = Modifier.padding(top = 12.dp))
        }
        error?.let { Text(it, color = MaterialTheme.colorScheme.error, modifier = Modifier.padding(top = 8.dp)) }
    }

    val slotToEdit = editSlot
    val editing = data?.slots?.firstOrNull { it.slot == slotToEdit }
    if (slotToEdit != null && editing != null) {
        EditSlotDialog(
            slot = editing,
            onDismiss = { editSlot = null },
            onSubmit = { time ->
                when (val r = app.repository.setSlot(slotToEdit, time)) {
                    is Outcome.Ok -> {
                        editSlot = null
                        (app.repository.slots() as? Outcome.Ok)?.let { data = it.value }
                        null
                    }
                    is Outcome.Fail -> {
                        if (r.code == "unauthorized") onSignedOut()
                        SlotMessages.changeFailure(r.code)
                    }
                }
            },
        )
    }

    val slotToReroll = confirmSlot
    val current = data?.slots?.firstOrNull { it.slot == slotToReroll }
    if (slotToReroll != null && current != null) {
        AlertDialog(
            onDismissRequest = { confirmSlot = null },
            title = { Text("Vylosovat nové číslo?") },
            text = { Text(SlotMessages.rerollConfirm(current.multiplier)) },
            confirmButton = {
                TextButton(onClick = {
                    confirmSlot = null
                    busy = true
                    error = null
                    scope.launch {
                        when (val r = app.repository.reroll(slotToReroll)) {
                            is Outcome.Ok -> (app.repository.slots() as? Outcome.Ok)?.let { data = it.value }
                            is Outcome.Fail -> {
                                if (r.code == "unauthorized") onSignedOut()
                                error = SlotMessages.rerollFailure(r.code)
                            }
                        }
                        busy = false
                    }
                }) { Text("Vylosovat") }
            },
            dismissButton = { TextButton(onClick = { confirmSlot = null }) { Text("Zrušit") } },
        )
    }
}

/**
 * Dialog ruční změny času slotu: hodiny, minuty a volitelné sekundy (bez nich sekundu vylosuje server).
 * [onSubmit] vrací text chyby (dialog zůstane otevřený), nebo null při úspěchu.
 */
@Composable
private fun EditSlotDialog(slot: PlayerSlot, onDismiss: () -> Unit, onSubmit: suspend (String) -> String?) {
    val scope = rememberCoroutineScope()
    val (h0, m0) = SlotTime.hourAndMinute(slot.time)
    var hour by remember { mutableStateOf(h0) }
    var minute by remember { mutableStateOf(m0) }
    var second by remember { mutableStateOf("") }
    var error by remember { mutableStateOf<String?>(null) }
    var busy by remember { mutableStateOf(false) }
    val numbers = KeyboardOptions(keyboardType = KeyboardType.Number)

    AlertDialog(
        onDismissRequest = { if (!busy) onDismiss() },
        title = { Text("Změnit osobní číslo ${slot.slot}") },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Text(SlotMessages.changeConfirm(slot.multiplier), style = MaterialTheme.typography.bodySmall)
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    OutlinedTextField(
                        value = hour, onValueChange = { hour = it.filter(Char::isDigit).take(2) },
                        label = { Text("Hodiny") }, singleLine = true, keyboardOptions = numbers, modifier = Modifier.weight(1f),
                    )
                    OutlinedTextField(
                        value = minute, onValueChange = { minute = it.filter(Char::isDigit).take(2) },
                        label = { Text("Minuty") }, singleLine = true, keyboardOptions = numbers, modifier = Modifier.weight(1f),
                    )
                    OutlinedTextField(
                        value = second, onValueChange = { second = it.filter(Char::isDigit).take(2) },
                        label = { Text("Sekundy") }, singleLine = true, keyboardOptions = numbers, modifier = Modifier.weight(1f),
                    )
                }
                Text("Sekundy jsou nepovinné, bez nich je vylosuje server.", style = MaterialTheme.typography.bodySmall, color = Soft)
                error?.let { Text(it, color = MaterialTheme.colorScheme.error) }
            }
        },
        confirmButton = {
            TextButton(enabled = !busy, onClick = {
                when (val t = SlotTime.build(hour, minute, second)) {
                    is SlotTime.Result.Error -> error = t.message
                    is SlotTime.Result.Ok -> {
                        busy = true
                        error = null
                        scope.launch {
                            error = onSubmit(t.time)
                            busy = false
                        }
                    }
                }
            }) { Text(if (busy) "…" else "Nastavit") }
        },
        dismissButton = { TextButton(enabled = !busy, onClick = onDismiss) { Text("Zrušit") } },
    )
}

@Composable
private fun PrivacyLink() {
    val context = androidx.compose.ui.platform.LocalContext.current
    TextButton(onClick = {
        context.startActivity(Intent(Intent.ACTION_VIEW, Uri.parse(BuildConfig.API_BASE_URL + "privacy")))
    }) { Text("Zásady ochrany osobních údajů") }
}

/** Nastavení: zásady ochrany osobních údajů a smazání účtu (s potvrzením). */
@Composable
private fun SettingsCard(app: HappyTimeApp, onAccountDeleted: () -> Unit, onSignedOut: () -> Unit) {
    val scope = rememberCoroutineScope()
    var confirm by remember { mutableStateOf(false) }
    var busy by remember { mutableStateOf(false) }
    var error by remember { mutableStateOf<String?>(null) }

    GlassCard(Modifier.fillMaxWidth()) {
        Text("Nastavení", style = MaterialTheme.typography.titleMedium)
        PrivacyLink()
        error?.let { Text(it, color = MaterialTheme.colorScheme.error) }
        OutlinedButton(enabled = !busy, onClick = { confirm = true }) {
            Text("Smazat účet", color = MaterialTheme.colorScheme.error)
        }
    }

    if (confirm) {
        AlertDialog(
            onDismissRequest = { confirm = false },
            title = { Text("Smazat účet?") },
            text = { Text("Smaže se přezdívka, všechna zachycení, body a osobní čísla, veřejná stránka přestane existovat. Nelze to vrátit.") },
            confirmButton = {
                TextButton(onClick = {
                    confirm = false
                    busy = true
                    error = null
                    scope.launch {
                        when (val r = app.repository.deleteAccount()) {
                            is Outcome.Ok -> onAccountDeleted()
                            is Outcome.Fail -> {
                                if (r.code == "unauthorized") onSignedOut()
                                else error = AccessMessages.message(r.code)
                                    ?: if (r.code == "network") "Nepodařilo se spojit se serverem." else "Smazání se nepovedlo."
                            }
                        }
                        busy = false
                    }
                }) { Text("Smazat", color = MaterialTheme.colorScheme.error) }
            },
            dismissButton = { TextButton(onClick = { confirm = false }) { Text("Zrušit") } },
        )
    }
}
