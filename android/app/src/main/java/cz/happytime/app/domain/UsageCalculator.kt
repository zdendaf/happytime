package cz.happytime.app.domain

/**
 * Z událostí UsageStats spočítá minuty popředí v okně. Vrací jen agregát, nikdy seznam aplikací.
 */
object UsageCalculator {
    const val MINUTE_MS = 60_000L

    enum class Type { RESUMED, PAUSED }

    data class Event(val timeMs: Long, val type: Type, val pkg: String)

    /** Součet času v popředí (zaokrouhleno dolů na minuty), omezený na délku okna. */
    fun minutes(events: List<Event>, windowStartMs: Long, windowEndMs: Long, ownPackage: String): Int {
        val resumedAt = HashMap<String, Long>()
        var totalMs = 0L
        for (e in events.sortedBy { it.timeMs }) {
            if (e.pkg == ownPackage) continue
            when (e.type) {
                Type.RESUMED -> resumedAt[e.pkg] = maxOf(e.timeMs, windowStartMs)
                Type.PAUSED -> resumedAt.remove(e.pkg)?.let { totalMs += (minOf(e.timeMs, windowEndMs) - it).coerceAtLeast(0) }
            }
        }
        // Aplikace, která je v popředí ještě na konci okna.
        for ((_, start) in resumedAt) totalMs += (windowEndMs - start).coerceAtLeast(0)
        val windowMinutes = ((windowEndMs - windowStartMs) / MINUTE_MS).toInt()
        return (totalMs / MINUTE_MS).toInt().coerceIn(0, windowMinutes)
    }
}
