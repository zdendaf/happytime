package cz.happytime.app.ui

import android.app.Activity
import android.content.Intent
import android.os.Handler
import android.os.Looper
import android.os.SystemClock
import android.provider.Settings
import androidx.activity.compose.BackHandler
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.Button
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import cz.happytime.app.HappyTimeApp
import cz.happytime.app.data.Outcome
import cz.happytime.app.data.Party
import cz.happytime.app.domain.NfcStatus
import cz.happytime.app.domain.PartyCode
import cz.happytime.app.domain.PartyJoinState
import cz.happytime.app.domain.PartyMessages
import cz.happytime.app.domain.PartyOffer
import cz.happytime.app.domain.PartyOfferHolder
import cz.happytime.app.domain.PartyRules
import cz.happytime.app.domain.QrMatrix
import cz.happytime.app.nfc.PartyNfcReader
import cz.happytime.app.party.QrScanner
import kotlinx.coroutines.delay

/** Obrazovka „Parta“ zakladatele: QR + NFC vysílání, odpočet okna, členové a násobek (SPEC-2.2.md §10.3). */
@Composable
fun PartyHostScreen(app: HappyTimeApp, created: Party, onSignedOut: () -> Unit, onClose: () -> Unit) {
    val token = created.token
    var party by remember { mutableStateOf(created) }
    var remaining by remember { mutableLongStateOf(PartyRules.JOIN_WINDOW_MS) }
    var offsetMs by remember { mutableLongStateOf(0L) }
    BackHandler(onBack = onClose)

    // Okno se odpočítává podle serverového času (offset z /v1/time), nespoléhá na hodiny telefonu.
    LaunchedEffect(created.partyId) {
        offsetMs = app.repository.serverOffsetMs()
        val untilMs = SystemClock.elapsedRealtime() +
            PartyRules.remainingMs(created.joinUntilMs, System.currentTimeMillis(), offsetMs)
        if (token != null) {
            PartyOfferHolder.set(PartyOffer(created.partyId, created.minute, token, untilMs))
        }
        while (true) {
            remaining = (untilMs - SystemClock.elapsedRealtime()).coerceAtLeast(0)
            if (remaining == 0L) break
            delay(250)
        }
        PartyOfferHolder.clear()
    }
    DisposableEffect(Unit) { onDispose { PartyOfferHolder.clear() } }

    // Stav party každé 2 s, ještě pár sekund po konci okna kvůli posledním připojením.
    LaunchedEffect(created.partyId) {
        var after = 0
        while (after < 3) {
            when (val r = app.repository.party(created.partyId)) {
                is Outcome.Ok -> party = r.value.copy(token = token)
                is Outcome.Fail -> if (r.code == "unauthorized") {
                    onSignedOut()
                    return@LaunchedEffect
                }
            }
            if (remaining == 0L) after++
            delay(2000)
        }
    }

    Screen {
        Brand("Parta ${created.minute}")
        GlassCard(Modifier.fillMaxWidth()) {
            if (token != null && remaining > 0) {
                Text(PartyMessages.TOUCH_PHONES, style = MaterialTheme.typography.titleMedium)
                Text(PartyMessages.DISPLAYS_ON, style = MaterialTheme.typography.bodySmall, color = Soft)
                Spacer(Modifier.height(12.dp))
                QrCode(PartyCode.format(token))
                Text(
                    "Nebo nech ostatní naskenovat tenhle QR kód.",
                    style = MaterialTheme.typography.bodySmall, color = Soft, modifier = Modifier.padding(top = 8.dp),
                )
            }
            Text(
                PartyMessages.windowCountdown(remaining),
                style = MaterialTheme.typography.titleLarge,
                modifier = Modifier.padding(top = 12.dp),
            )
        }
        GlassCard(Modifier.fillMaxWidth()) {
            Text("V partě: ${party.members.size}", style = MaterialTheme.typography.titleMedium)
            party.members.forEach { Text(it.nickname + if (it.founder) " (zakladatel)" else "") }
            Text(
                "Násobek: ${PartyMessages.multiplier(party.multiplier)}",
                style = MaterialTheme.typography.titleLarge, modifier = Modifier.padding(top = 8.dp),
            )
        }
        OutlinedButton(onClick = onClose, modifier = Modifier.fillMaxWidth()) { Text("Zpět") }
    }
}

/** QR kód z matice ZXing, kreslený jako čtverečky na bílém podkladě (tichá zóna je součástí matice). */
@Composable
private fun QrCode(text: String) {
    val matrix = remember(text) { QrMatrix.of(text) }
    Canvas(Modifier.fillMaxWidth().aspectRatio(1f)) {
        drawRect(Color.White, size = size)
        val cell = size.width / matrix.size
        for (y in 0 until matrix.size) for (x in 0 until matrix.size) {
            if (matrix[x, y]) drawRect(Color.Black, Offset(x * cell, y * cell), Size(cell + 0.5f, cell + 0.5f))
        }
    }
}

/** Obrazovka „Připojit se k partě“: NFC čtečka (jen tady) a volitelně QR; po přečtení kódu se vrací domů. */
@Composable
fun PartyJoinScreen(app: HappyTimeApp, resumeTick: Int, onClose: () -> Unit) {
    val context = LocalContext.current
    val activity = context as Activity
    val reader = remember { PartyNfcReader(activity) }
    var nfc by remember(resumeTick) { mutableStateOf(reader.status()) }
    var scanning by remember { mutableStateOf(false) }
    val state = app.partyJoin.state
    BackHandler(onBack = onClose)

    // Kód přečtený čtečkou (vlákno NFC) se předá hlavnímu vláknu.
    val main = remember { Handler(Looper.getMainLooper()) }
    DisposableEffect(resumeTick) {
        if (reader.status() == NfcStatus.Ready) reader.start { token -> main.post { app.partyJoin.codeScanned(token) } }
        onDispose { reader.stop() }
    }
    // Po přečtení kódu už není co na této obrazovce dělat: výsledek a čekání ukazuje hlavní obrazovka.
    LaunchedEffect(state) { if (state !is PartyJoinState.Idle) onClose() }

    Screen {
        Brand("Připojit se k partě")
        GlassCard(Modifier.fillMaxWidth()) {
            when (nfc) {
                NfcStatus.Ready -> {
                    Text(PartyMessages.TOUCH_PHONES, style = MaterialTheme.typography.titleMedium)
                    Text(PartyMessages.DISPLAYS_ON, style = MaterialTheme.typography.bodySmall, color = Soft)
                }
                NfcStatus.Disabled -> {
                    Text(PartyMessages.NFC_OFF, color = Soft)
                    OutlinedButton(onClick = { context.startActivity(Intent(Settings.ACTION_NFC_SETTINGS)) }) {
                        Text("Nastavení NFC")
                    }
                }
                NfcStatus.Unsupported -> Text(PartyMessages.NO_NFC, color = Soft)
            }
            Spacer(Modifier.height(12.dp))
            Text(
                "Můžeš chytit minutu dřív nebo až po přečtení kódu; připojení se odešle samo, dokud trvá okno.",
                style = MaterialTheme.typography.bodySmall, color = Soft,
            )
        }
        GlassCard(Modifier.fillMaxWidth()) {
            if (!scanning) {
                Text("Nefunguje NFC?", style = MaterialTheme.typography.titleMedium)
                OutlinedButton(onClick = { scanning = true }) { Text("Skenovat QR") }
            } else {
                QrScanner { token -> app.partyJoin.codeScanned(token) }
            }
        }
        OutlinedButton(onClick = onClose, modifier = Modifier.fillMaxWidth()) { Text("Zpět") }
    }
}

/** Karta na hlavní obrazovce: čekání na zachycení, odesílání a výsledek připojení k partě. */
@Composable
fun PartyJoinCard(app: HappyTimeApp) {
    val state = app.partyJoin.state
    LaunchedEffect(state is PartyJoinState.WaitingForCatch) {
        while (app.partyJoin.state is PartyJoinState.WaitingForCatch) {
            app.partyJoin.tick()
            delay(500)
        }
    }
    if (state is PartyJoinState.Idle) return
    GlassCard(Modifier.fillMaxWidth()) {
        when (state) {
            is PartyJoinState.WaitingForCatch -> {
                Text(PartyMessages.WAITING, style = MaterialTheme.typography.titleMedium)
                Text(PartyMessages.WAITING_HINT, style = MaterialTheme.typography.bodySmall, color = Soft)
            }
            is PartyJoinState.Joining -> Text("Připojuji k partě…", style = MaterialTheme.typography.titleMedium)
            is PartyJoinState.Joined -> {
                Text(PartyMessages.joined(state.multiplier, state.bonus), style = MaterialTheme.typography.titleMedium)
                Text(PartyMessages.members(state.members), style = MaterialTheme.typography.bodySmall, color = Soft)
            }
            is PartyJoinState.Failed ->
                Text(PartyMessages.joinFailure(state.code), color = MaterialTheme.colorScheme.error)
            PartyJoinState.Expired -> Text(PartyMessages.EXPIRED, color = MaterialTheme.colorScheme.error)
            PartyJoinState.Idle -> {}
        }
        if (state !is PartyJoinState.Joining) {
            Row(Modifier.padding(top = 8.dp), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                TextButton(onClick = { app.partyJoin.reset() }) {
                    Text(if (state is PartyJoinState.WaitingForCatch) "Zrušit" else "Rozumím")
                }
            }
        }
    }
}
