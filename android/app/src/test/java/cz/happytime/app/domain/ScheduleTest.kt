package cz.happytime.app.domain

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertThrows
import org.junit.Test
import java.time.LocalDateTime
import java.time.ZoneId
import java.time.ZoneOffset

class ScheduleTest {
    private fun utc(s: String) = LocalDateTime.parse(s).toInstant(ZoneOffset.UTC).toEpochMilli()
    private fun off(minutes: Int): ZoneId = ZoneOffset.ofTotalSeconds(minutes * 60)
    private val prague = ZoneId.of("Europe/Prague")

    @Test fun nextSameDay() {
        // 10:00 UTC, zóna +60 -> lokálně 11:00; 11:11 lokálně = 10:11 UTC
        assertEquals(utc("2026-12-19T10:11:00"), Schedule.nextStartMs(utc("2026-12-19T10:00:00"), off(60), "11:11"))
    }

    @Test fun nextRollsToTomorrowAfterMinuteStart() {
        assertEquals(utc("2026-12-20T11:11:00"), Schedule.nextStartMs(utc("2026-12-19T11:11:01"), off(0), "11:11"))
    }

    @Test fun strictlyAfterStartInstant() {
        // přesně v začátku minuty se počítá až další den (alarm se tím nezacyklí)
        assertEquals(utc("2026-12-20T11:11:00"), Schedule.nextStartMs(utc("2026-12-19T11:11:00"), off(0), "11:11"))
    }

    @Test fun midnightAcrossDayWithOffset() {
        // 23:30 UTC, zóna +120 -> lokálně 01:30 dalšího dne; 00:00 lokálně = 22:00 UTC následujícího dne
        assertEquals(utc("2026-12-20T22:00:00"), Schedule.nextStartMs(utc("2026-12-19T23:30:00"), off(120), "00:00"))
    }

    @Test fun negativeOffset() {
        // zóna -300: 11:11 lokálně = 16:11 UTC
        assertEquals(utc("2026-12-19T16:11:00"), Schedule.nextStartMs(utc("2026-12-19T12:00:00"), off(-300), "11:11"))
    }

    @Test fun nextPicksEarliest() {
        val n = Schedule.next(utc("2026-12-19T11:30:00"), off(0), listOf("11:11", "12:34", "22:22"))!!
        assertEquals("12:34", n.minute)
        assertEquals(utc("2026-12-19T12:34:00"), n.startServerMs)
    }

    @Test fun nextEmptyList() = assertNull(Schedule.next(0, off(0), emptyList()))

    @Test fun invalidMinute() {
        assertThrows(IllegalArgumentException::class.java) { Schedule.nextStartMs(0, off(0), "24:00") }
    }

    @Test fun ianaZoneFollowsDstSpring() {
        // zima (UTC+1): 11:11 místně = 10:11 UTC; po přechodu 28. 3. 2027 (UTC+2) = 09:11 UTC
        assertEquals(utc("2027-03-27T10:11:00"), Schedule.nextStartMs(utc("2027-03-27T00:00:00"), prague, "11:11"))
        assertEquals(utc("2027-03-28T09:11:00"), Schedule.nextStartMs(utc("2027-03-27T10:12:00"), prague, "11:11"))
    }

    @Test fun ianaZoneFollowsDstAutumn() {
        // 31. 10. 2027 se vrací zimní čas (UTC+1): 11:11 místně = 10:11 UTC
        assertEquals(utc("2027-10-31T10:11:00"), Schedule.nextStartMs(utc("2027-10-30T09:12:00"), prague, "11:11"))
    }

    @Test fun midnightBeforeDstUsesNewOffset() {
        // 00:00 dne 28. 3. 2027 je ještě zimní (UTC+1) = 27. 3. 23:00 UTC
        assertEquals(utc("2027-03-27T23:00:00"), Schedule.nextStartMs(utc("2027-03-27T12:00:00"), prague, "00:00"))
    }

    @Test fun clockOffsetUsesMidpoint() {
        // požadavek trval 200 ms, server odpověděl v 10_100 ms serverového času -> střed lokálně 1_100
        assertEquals(9_000L, Schedule.clockOffsetMs(1_000, 1_200, 10_100))
    }

    @Test fun timeout() {
        assertEquals(40_000L, Schedule.timeoutMs(1_000_000, 1_020_000))
        assertEquals(0L, Schedule.timeoutMs(1_000_000, 1_060_000))
    }
}
