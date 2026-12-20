package cz.happytime.app.domain

import java.time.Instant
import java.time.LocalTime
import java.time.ZoneId

/**
 * Čistá logika plánování, bez závislosti na Androidu.
 *
 * Všechny časy jsou Unix ms v UTC. "Serverový čas" = lokální hodiny + clockOffsetMs.
 * Šťastná minuta se počítá v zóně, kterou zná server (IANA zóna hráče včetně letního času,
 * jinak pevný offset z registrace), aby alarm sedělo s oknem, které validuje server.
 */
object Schedule {
    const val MINUTE_MS = 60_000L

    /** Offset hodin: server - lokální, z jednoho měření (střed doby požadavku). */
    fun clockOffsetMs(localBeforeMs: Long, localAfterMs: Long, serverMs: Long): Long =
        serverMs - (localBeforeMs + (localAfterMs - localBeforeMs) / 2)

    /** Začátek (serverové UTC ms) nejbližší minuty [minute] ("HH:MM") v zóně [zone] striktně po [afterServerMs]. */
    fun nextStartMs(afterServerMs: Long, zone: ZoneId, minute: String): Long {
        val time = parseTime(minute)
        val after = Instant.ofEpochMilli(afterServerMs).atZone(zone)
        // atZone při neexistujícím lokálním čase (přeskočená hodina) posune čas dopředu.
        var start = after.toLocalDate().atTime(time).atZone(zone)
        if (!start.toInstant().isAfter(after.toInstant())) {
            start = after.toLocalDate().plusDays(1).atTime(time).atZone(zone)
        }
        return start.toInstant().toEpochMilli()
    }

    data class Next(val minute: String, val startServerMs: Long)

    /** Nejbližší šťastná minuta ze seznamu, nebo null při prázdném seznamu. */
    fun next(afterServerMs: Long, zone: ZoneId, minutes: List<String>): Next? =
        minutes.map { Next(it, nextStartMs(afterServerMs, zone, it)) }
            .minByOrNull { it.startServerMs }

    /** Za jak dlouho má notifikace zmizet; <= 0 znamená, že minuta už skončila. */
    fun timeoutMs(startServerMs: Long, nowServerMs: Long): Long =
        startServerMs + MINUTE_MS - nowServerMs

    private fun parseTime(minute: String): LocalTime {
        val m = Regex("^([01][0-9]|2[0-3]):([0-5][0-9])$").matchEntire(minute)
            ?: throw IllegalArgumentException("Neplatná minuta: $minute")
        return LocalTime.of(m.groupValues[1].toInt(), m.groupValues[2].toInt())
    }
}
