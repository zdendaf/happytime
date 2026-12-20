package cz.happytime.app.notify

import android.app.AlarmManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.os.Build
import cz.happytime.app.data.Prefs
import cz.happytime.app.domain.Schedule

/** A-3: plánuje vždy jen nejbližší šťastnou minutu; po jejím spuštění se naplánuje další. */
class AlarmScheduler(private val context: Context, private val prefs: Prefs) {
    private val alarmManager = context.getSystemService(Context.ALARM_SERVICE) as AlarmManager

    fun canScheduleExact(): Boolean =
        Build.VERSION.SDK_INT < Build.VERSION_CODES.S || alarmManager.canScheduleExactAlarms()

    /**
     * @param minAfterServerMs nejdřív po tomto serverovém čase (alarm mohl přijít těsně před začátkem minuty,
     * bez toho by se naplánovala znovu stejná minuta).
     * @return naplánovaná minuta, nebo null (není seznam minut / hráč není registrován).
     */
    fun scheduleNext(minAfterServerMs: Long = 0L): Schedule.Next? {
        if (!prefs.isRegistered) return null
        val nowServer = System.currentTimeMillis() + prefs.clockOffsetMs
        val next = Schedule.next(maxOf(nowServer, minAfterServerMs), prefs.serverZone(), prefs.luckyMinutes)
            ?: return null
        val triggerLocal = next.startServerMs - prefs.clockOffsetMs

        val intent = Intent(context, AlarmReceiver::class.java)
            .putExtra(AlarmReceiver.EXTRA_MINUTE, next.minute)
            .putExtra(AlarmReceiver.EXTRA_START_SERVER_MS, next.startServerMs)
        val pi = PendingIntent.getBroadcast(
            context, REQUEST_CODE, intent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )
        if (canScheduleExact()) {
            alarmManager.setExactAndAllowWhileIdle(AlarmManager.RTC_WAKEUP, triggerLocal, pi)
        } else {
            // Bez oprávnění na přesné alarmy nelze dodržet minutu; best effort.
            alarmManager.setAndAllowWhileIdle(AlarmManager.RTC_WAKEUP, triggerLocal, pi)
        }
        return next
    }

    private companion object {
        const val REQUEST_CODE = 1
    }
}
