package cz.happytime.app.notify

import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import androidx.core.app.NotificationCompat
import androidx.core.app.NotificationManagerCompat
import cz.happytime.app.R

object Notifier {
    private const val CHANNEL_ID = "lucky_minute"
    private const val LUCKY_ID = 1001
    private const val RESULT_ID = 1002

    fun ensureChannel(context: Context) {
        // IMPORTANCE_LOW = bez zvuku a vibrací ("tichá" notifikace).
        val channel = NotificationChannel(
            CHANNEL_ID, context.getString(R.string.channel_name), NotificationManager.IMPORTANCE_LOW,
        ).apply { description = context.getString(R.string.channel_desc) }
        context.getSystemService(NotificationManager::class.java).createNotificationChannel(channel)
    }

    /** A-4: notifikace sama zmizí po [timeoutMs] (konec minuty). Klepnutí odešle zachycení. */
    fun showLucky(context: Context, minute: String, timeoutMs: Long) {
        val tap = Intent(context, CatchReceiver::class.java).putExtra(CatchReceiver.EXTRA_MINUTE, minute)
        val pi = PendingIntent.getBroadcast(
            context, 0, tap, PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )
        val n = NotificationCompat.Builder(context, CHANNEL_ID)
            .setSmallIcon(android.R.drawable.ic_lock_idle_alarm)
            .setContentTitle(context.getString(R.string.notif_title, minute))
            .setContentText(context.getString(R.string.notif_text))
            .setCategory(NotificationCompat.CATEGORY_REMINDER)
            .setPriority(NotificationCompat.PRIORITY_LOW)
            .setContentIntent(pi)
            .setAutoCancel(true)
            .setTimeoutAfter(timeoutMs)
            .build()
        notify(context, LUCKY_ID, n)
    }

    fun showResult(context: Context, title: String, text: String) {
        val n = NotificationCompat.Builder(context, CHANNEL_ID)
            .setSmallIcon(android.R.drawable.ic_lock_idle_alarm)
            .setContentTitle(title)
            .setContentText(text)
            .setPriority(NotificationCompat.PRIORITY_LOW)
            .setAutoCancel(true)
            .build()
        notify(context, RESULT_ID, n)
    }

    private fun notify(context: Context, id: Int, n: android.app.Notification) {
        val nm = NotificationManagerCompat.from(context)
        if (!nm.areNotificationsEnabled()) return // chybí POST_NOTIFICATIONS
        @Suppress("MissingPermission")
        nm.notify(id, n)
    }
}
