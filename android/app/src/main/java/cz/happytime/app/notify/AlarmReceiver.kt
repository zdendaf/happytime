package cz.happytime.app.notify

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import cz.happytime.app.HappyTimeApp
import cz.happytime.app.domain.Schedule

class AlarmReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        val app = context.applicationContext as HappyTimeApp
        val minute = intent.getStringExtra(EXTRA_MINUTE) ?: return
        val start = intent.getLongExtra(EXTRA_START_SERVER_MS, 0L)

        val nowServer = System.currentTimeMillis() + app.prefs.clockOffsetMs
        val timeout = Schedule.timeoutMs(start, nowServer)
        // Zpožděný alarm (doze, vypnutý telefon): minuta už skončila, nic neukazovat.
        if (timeout > 0) Notifier.showLucky(context, minute, timeout)

        app.scheduler.scheduleNext(minAfterServerMs = start + 1)
    }

    companion object {
        const val EXTRA_MINUTE = "minute"
        const val EXTRA_START_SERVER_MS = "startServerMs"
    }
}
