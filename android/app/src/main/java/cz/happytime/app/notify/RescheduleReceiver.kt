package cz.happytime.app.notify

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import cz.happytime.app.HappyTimeApp
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch

/** A-6: BOOT_COMPLETED, TIME_SET, TIMEZONE_CHANGED, aktualizace aplikace -> nový offset a přeplánování. */
class RescheduleReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        val app = context.applicationContext as HappyTimeApp
        if (!app.prefs.isRegistered) return
        val pending = goAsync()
        CoroutineScope(Dispatchers.IO).launch {
            try {
                // Při změně času je starý offset nesmyslný; zkusit nový, jinak plánovat se starým.
                app.repository.syncTime()
                app.repository.syncTimeZone() // TIMEZONE_CHANGED: oznámit novou zónu serveru
                if (app.prefs.luckyMinutes.isEmpty()) app.repository.refreshLuckyMinutes()
                app.scheduler.scheduleNext()
            } finally {
                pending.finish()
            }
        }
    }
}
