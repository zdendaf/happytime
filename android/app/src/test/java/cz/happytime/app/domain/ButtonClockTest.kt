package cz.happytime.app.domain

import org.junit.Assert.assertEquals
import org.junit.Test
import java.time.ZoneId

class ButtonClockTest {
    private val prague = ZoneId.of("Europe/Prague")
    // 2026-12-21T19:26:05Z = 20:26:05 v Praze (zima, UTC+1)
    private val ms = java.time.Instant.parse("2026-12-21T19:26:05Z").toEpochMilli()

    @Test fun formatsTimeAndDateInZone() {
        assertEquals("20:26:05", ButtonClock.time(ms, 0, prague))
        assertEquals("21. 12. 2026", ButtonClock.date(ms, 0, prague))
    }

    @Test fun appliesServerOffset() {
        assertEquals("20:26:10", ButtonClock.time(ms, 5000, prague))
    }

    @Test fun offsetCanCrossMidnight() {
        val late = java.time.Instant.parse("2026-12-21T22:59:58Z").toEpochMilli()
        assertEquals("23:59:58", ButtonClock.time(late, 0, prague))
        assertEquals("22. 12. 2026", ButtonClock.date(late, 3000, prague))
    }
}
