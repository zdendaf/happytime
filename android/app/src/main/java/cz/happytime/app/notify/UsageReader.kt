package cz.happytime.app.notify

import android.app.AppOpsManager
import android.app.usage.UsageEvents
import android.app.usage.UsageStatsManager
import android.content.Context
import android.os.Process
import cz.happytime.app.domain.Schedule
import cz.happytime.app.domain.UsageCalculator

/** Čte agregát používání telefonu za posledních 60 min (otevřená otázka 5). Nikdy neodesílá názvy aplikací. */
object UsageReader {
    const val WINDOW_MINUTES = 60

    @Suppress("DEPRECATION")
    fun hasAccess(context: Context): Boolean {
        val ops = context.getSystemService(Context.APP_OPS_SERVICE) as AppOpsManager
        val mode = ops.checkOpNoThrow(AppOpsManager.OPSTR_GET_USAGE_STATS, Process.myUid(), context.packageName)
        return mode == AppOpsManager.MODE_ALLOWED
    }

    /** null = bez oprávnění (hráč nepovolil PACKAGE_USAGE_STATS). */
    fun minutesInLastHour(context: Context, nowMs: Long = System.currentTimeMillis()): Int? {
        if (!hasAccess(context)) return null
        val start = nowMs - WINDOW_MINUTES * Schedule.MINUTE_MS
        val usm = context.getSystemService(Context.USAGE_STATS_SERVICE) as UsageStatsManager
        val raw = usm.queryEvents(start, nowMs)
        val events = ArrayList<UsageCalculator.Event>()
        val e = UsageEvents.Event()
        while (raw.hasNextEvent()) {
            raw.getNextEvent(e)
            val type = when (e.eventType) {
                UsageEvents.Event.MOVE_TO_FOREGROUND -> UsageCalculator.Type.RESUMED
                UsageEvents.Event.MOVE_TO_BACKGROUND -> UsageCalculator.Type.PAUSED
                else -> continue
            }
            events += UsageCalculator.Event(e.timeStamp, type, e.packageName)
        }
        return UsageCalculator.minutes(events, start, nowMs, context.packageName)
    }
}
