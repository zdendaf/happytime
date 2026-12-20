package cz.happytime.app.domain

/**
 * Čistá logika plánování, bez závislosti na Androidu.
 *
 * Všechny časy jsou Unix ms v UTC. "Serverový čas" = lokální hodiny + clockOffsetMs.
 * Šťastná minuta se počítá v pevném offsetu hráče (tzOffset z registrace), stejně jako na serveru.
 */
object Schedule {
    const val MINUTE_MS = 60_000L
    private const val DAY_MS = 24 * 60 * MINUTE_MS

    /** Offset hodin: server - lokální, z jednoho měření (střed doby požadavku). */
    fun clockOffsetMs(localBeforeMs: Long, localAfterMs: Long, serverMs: Long): Long =
        serverMs - (localBeforeMs + (localAfterMs - localBeforeMs) / 2)

    /** Začátek (serverové UTC ms) nejbližší minuty [minute] ("HH:MM") striktně po [afterServerMs]. */
    fun nextStartMs(afterServerMs: Long, tzOffsetMin: Int, minute: String): Long {
        val minuteOfDay = parseMinuteOfDay(minute)
        val tzMs = tzOffsetMin * MINUTE_MS
        val localAfter = afterServerMs + tzMs
        val dayStart = Math.floorDiv(localAfter, DAY_MS) * DAY_MS
        var start = dayStart + minuteOfDay * MINUTE_MS
        if (start <= localAfter) start += DAY_MS
        return start - tzMs
    }

    data class Next(val minute: String, val startServerMs: Long)

    /** Nejbližší šťastná minuta ze seznamu, nebo null při prázdném seznamu. */
    fun next(afterServerMs: Long, tzOffsetMin: Int, minutes: List<String>): Next? =
        minutes.map { Next(it, nextStartMs(afterServerMs, tzOffsetMin, it)) }
            .minByOrNull { it.startServerMs }

    /** Za jak dlouho má notifikace zmizet; <= 0 znamená, že minuta už skončila. */
    fun timeoutMs(startServerMs: Long, nowServerMs: Long): Long =
        startServerMs + MINUTE_MS - nowServerMs

    private fun parseMinuteOfDay(minute: String): Long {
        val m = Regex("^([01][0-9]|2[0-3]):([0-5][0-9])$").matchEntire(minute)
            ?: throw IllegalArgumentException("Neplatná minuta: $minute")
        return m.groupValues[1].toLong() * 60 + m.groupValues[2].toLong()
    }
}
