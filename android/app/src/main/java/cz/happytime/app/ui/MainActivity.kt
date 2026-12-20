package cz.happytime.app.ui

import android.Manifest
import android.content.Intent
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.provider.Settings
import androidx.activity.ComponentActivity
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.compose.setContent
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import androidx.core.content.ContextCompat
import cz.happytime.app.BuildConfig
import cz.happytime.app.HappyTimeApp
import cz.happytime.app.data.Outcome
import cz.happytime.app.notify.UsageReader
import kotlinx.coroutines.launch
import java.time.Instant
import java.time.format.DateTimeFormatter
import java.util.Locale

class MainActivity : ComponentActivity() {
    /** Zvýší se v onResume, aby se po návratu z nastavení znovu přečetla oprávnění. */
    private var resumeTick by mutableIntStateOf(0)

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val app = application as HappyTimeApp
        setContent {
            MaterialTheme {
                Surface(Modifier.fillMaxSize()) {
                    var registered by remember { mutableStateOf(app.prefs.isRegistered) }
                    if (registered) HomeScreen(app, resumeTick) else RegisterScreen(app) { registered = true }
                }
            }
        }
    }

    override fun onResume() {
        super.onResume()
        resumeTick++
    }
}

@Composable
private fun RegisterScreen(app: HappyTimeApp, onDone: () -> Unit) {
    val context = androidx.compose.ui.platform.LocalContext.current
    val scope = rememberCoroutineScope()
    var nickname by remember { mutableStateOf("") }
    var busy by remember { mutableStateOf(false) }
    var error by remember { mutableStateOf<String?>(null) }
    val valid = nickname.trim().length in 2..24

    Column(Modifier.padding(24.dp), verticalArrangement = Arrangement.spacedBy(16.dp)) {
        Text("Šťastný čas", style = MaterialTheme.typography.headlineMedium)
        Text("V šťastnou minutu (11:11, 22:22…) ti přijde tichá notifikace. Klepni, než minuta skončí, a získáš body.")
        OutlinedTextField(
            value = nickname,
            onValueChange = { nickname = it.take(24) },
            label = { Text("Přezdívka (2–24 znaků)") },
            singleLine = true,
            modifier = Modifier.fillMaxWidth(),
        )
        error?.let { Text(it, color = MaterialTheme.colorScheme.error) }
        Button(
            enabled = valid && !busy,
            onClick = {
                busy = true
                error = null
                scope.launch {
                    val deviceId = Settings.Secure.getString(context.contentResolver, Settings.Secure.ANDROID_ID) ?: ""
                    when (val r = app.repository.register(nickname.trim(), deviceId)) {
                        is Outcome.Ok -> {
                            app.repository.syncTime()
                            app.repository.refreshLuckyMinutes()
                            app.scheduler.scheduleNext()
                            onDone()
                        }
                        is Outcome.Fail -> error = when (r.code) {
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
    }
}

@Composable
private fun HomeScreen(app: HappyTimeApp, resumeTick: Int) {
    val context = androidx.compose.ui.platform.LocalContext.current
    val scope = rememberCoroutineScope()
    var status by remember { mutableStateOf<String?>(null) }
    var nextText by remember { mutableStateOf("") }

    // Pozadí: nový offset času, seznam minut a plán alarmu při každém návratu do popředí (A-2).
    LaunchedEffect(resumeTick) {
        val sync = app.repository.syncTime()
        app.repository.refreshLuckyMinutes()
        val zone = app.repository.syncTimeZone()
        status = when {
            sync is Outcome.Fail -> "Server nedostupný, používám poslední známý čas."
            zone is Outcome.Fail && zone.code == "rate_limited" ->
                "Časovou zónu lze změnit jednou za 24 hodin; šťastné minuty zatím platí pro předchozí zónu."
            else -> null
        }
        val next = app.scheduler.scheduleNext()
        nextText = next?.let {
            val fmt = DateTimeFormatter.ofPattern("EEEE d. M. HH:mm", Locale("cs"))
            val local = Instant.ofEpochMilli(it.startServerMs).atZone(app.prefs.serverZone())
            "${it.minute} (${fmt.format(local)})"
        } ?: "—"
    }

    val notifLauncher = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) {}
    val notifGranted = Build.VERSION.SDK_INT < 33 ||
        ContextCompat.checkSelfPermission(context, Manifest.permission.POST_NOTIFICATIONS) ==
        android.content.pm.PackageManager.PERMISSION_GRANTED
    val exactGranted = app.scheduler.canScheduleExact()
    val usageGranted = UsageReader.hasAccess(context)

    Column(
        Modifier.verticalScroll(rememberScrollState()).padding(24.dp),
        verticalArrangement = Arrangement.spacedBy(16.dp),
    ) {
        Text("Ahoj, ${app.prefs.nickname}", style = MaterialTheme.typography.headlineMedium)
        status?.let { Text(it, color = MaterialTheme.colorScheme.error) }

        Card(Modifier.fillMaxWidth()) {
            Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Text("Další šťastná minuta", style = MaterialTheme.typography.labelLarge)
                Text(nextText, style = MaterialTheme.typography.titleLarge)
                app.prefs.lastResult?.let { Text("Naposledy: $it") }
            }
        }

        Text("Oprávnění", style = MaterialTheme.typography.titleMedium)
        PermissionRow(
            "Notifikace", "Bez nich se šťastná minuta nezobrazí.", notifGranted,
        ) {
            if (Build.VERSION.SDK_INT >= 33) notifLauncher.launch(Manifest.permission.POST_NOTIFICATIONS)
        }
        PermissionRow(
            "Přesné alarmy", "Aby notifikace přišla přesně na začátku minuty.", exactGranted,
        ) {
            if (Build.VERSION.SDK_INT >= 31) {
                context.startActivity(
                    Intent(Settings.ACTION_REQUEST_SCHEDULE_EXACT_ALARM, Uri.parse("package:${context.packageName}")),
                )
            }
        }
        PermissionRow(
            "Přístup k používání (volitelné)",
            "Čím méně telefon používáš, tím víc bodů. Odesílá se jen počet minut, nikdy seznam aplikací.",
            usageGranted,
        ) { context.startActivity(Intent(Settings.ACTION_USAGE_ACCESS_SETTINGS)) }

        val shareUrl = BuildConfig.API_BASE_URL + "p/" + app.prefs.shareId
        Text("Tvoje veřejná stránka", style = MaterialTheme.typography.titleMedium)
        Text(shareUrl, style = MaterialTheme.typography.bodySmall)
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            OutlinedButton(onClick = {
                context.startActivity(Intent(Intent.ACTION_VIEW, Uri.parse(shareUrl)))
            }) { Text("Otevřít") }
            OutlinedButton(onClick = {
                val send = Intent(Intent.ACTION_SEND).setType("text/plain").putExtra(Intent.EXTRA_TEXT, shareUrl)
                context.startActivity(Intent.createChooser(send, null))
            }) { Text("Sdílet") }
        }
        OutlinedButton(onClick = {
            scope.launch {
                app.repository.syncTime()
                app.scheduler.scheduleNext()
            }
        }) { Text("Znovu synchronizovat čas") }
    }
}

@Composable
private fun PermissionRow(title: String, desc: String, granted: Boolean, onRequest: () -> Unit) {
    Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
        Column(Modifier.weight(1f)) {
            Text(title, style = MaterialTheme.typography.bodyLarge)
            Text(desc, style = MaterialTheme.typography.bodySmall)
        }
        if (granted) Text("✓") else Button(onClick = onRequest) { Text("Povolit") }
    }
}
