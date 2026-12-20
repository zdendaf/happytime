package cz.happytime.app.notify

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import cz.happytime.app.HappyTimeApp
import cz.happytime.app.R
import cz.happytime.app.data.Outcome
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch

/** A-5: klepnutí na notifikaci odešle zachycení a ukáže skóre nebo důvod zamítnutí. */
class CatchReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        val minute = intent.getStringExtra(EXTRA_MINUTE) ?: return
        val app = context.applicationContext as HappyTimeApp
        val pending = goAsync()
        CoroutineScope(Dispatchers.IO).launch {
            try {
                // A-8/A-9: bez oprávnění je usage null a server skóre počítá bez bonusu.
                val usage = UsageReader.minutesInLastHour(context)
                val title: String
                val text: String
                when (val res = app.repository.catchMinute(minute, usage)) {
                    is Outcome.Ok -> {
                        title = context.getString(R.string.result_title, res.value.luckyMinute)
                        text = context.getString(R.string.result_score, res.value.score)
                    }
                    is Outcome.Fail -> {
                        title = minute
                        text = context.getString(
                            when (res.code) {
                                "outside_window" -> R.string.err_outside_window
                                "already_caught" -> R.string.err_already_caught
                                "rate_limited" -> R.string.err_rate_limited
                                "unauthorized" -> R.string.err_unauthorized
                                "network" -> R.string.err_network
                                else -> R.string.err_generic
                            },
                        )
                    }
                }
                app.prefs.lastResult = "$title – $text"
                Notifier.showResult(context, title, text)
            } finally {
                pending.finish()
            }
        }
    }

    companion object {
        const val EXTRA_MINUTE = "minute"
    }
}
