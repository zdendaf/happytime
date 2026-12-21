package cz.happytime.app.domain

import java.time.Instant
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.util.Locale

/** Hodiny a datum na chytacím tlačítku: serverový čas v zóně hráče (podle ní server určuje minutu). */
object ButtonClock {
    private val timeFmt = DateTimeFormatter.ofPattern("HH:mm:ss", Locale.ROOT)
    private val dateFmt = DateTimeFormatter.ofPattern("d. M. yyyy", Locale.ROOT)

    /** [deviceMs] je čas zařízení, [serverOffsetMs] rozdíl „server − zařízení“. */
    fun time(deviceMs: Long, serverOffsetMs: Long, zone: ZoneId): String =
        timeFmt.format(Instant.ofEpochMilli(deviceMs + serverOffsetMs).atZone(zone))

    fun date(deviceMs: Long, serverOffsetMs: Long, zone: ZoneId): String =
        dateFmt.format(Instant.ofEpochMilli(deviceMs + serverOffsetMs).atZone(zone))
}
