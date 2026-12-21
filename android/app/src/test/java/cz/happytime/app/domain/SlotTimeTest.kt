package cz.happytime.app.domain

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class SlotTimeTest {
    private fun ok(h: String, m: String, s: String = "") = SlotTime.build(h, m, s)

    @Test
    fun buildsTimeWithAndWithoutSeconds() {
        assertEquals(SlotTime.Result.Ok("07:42"), ok("7", "42"))
        assertEquals(SlotTime.Result.Ok("07:42:18"), ok("7", "42", "18"))
        assertEquals(SlotTime.Result.Ok("07:05:03"), ok("07", "5", "3"))
        assertEquals(SlotTime.Result.Ok("23:59:59"), ok("23", "59", "59"))
        assertEquals(SlotTime.Result.Ok("06:01"), ok(" 6 ", " 1 "))
        assertEquals(SlotTime.Result.Ok("07:42:00"), ok("7", "42", "0"))
    }

    @Test
    fun rejectsTimesOutsideTheSixToMidnightWindow() {
        for ((h, m) in listOf("5" to "59", "0" to "0", "3" to "30")) {
            assertEquals("$h:$m", SlotTime.Result.Error("Čas musí být mezi 6:00 a 23:59."), ok(h, m))
        }
    }

    @Test
    fun rejectsMissingFields() {
        assertEquals(SlotTime.Result.Error("Zadej hodiny a minuty."), ok("", "42"))
        assertEquals(SlotTime.Result.Error("Zadej hodiny a minuty."), ok("7", ""))
        assertEquals(SlotTime.Result.Error("Zadej hodiny a minuty."), ok("", ""))
    }

    @Test
    fun rejectsOutOfRangeAndNonDigits() {
        val range = SlotTime.Result.Error("Hodiny jsou 0 až 23, minuty a sekundy 0 až 59.")
        assertEquals(range, ok("24", "0"))
        assertEquals(range, ok("12", "60"))
        assertEquals(range, ok("12", "30", "60"))
        val digits = SlotTime.Result.Error("Čas smí obsahovat jen číslice.")
        assertEquals(digits, ok("1a", "30"))
        assertEquals(digits, ok("12", "-1"))
        assertEquals(digits, ok("12", "30", "x"))
        assertEquals(digits, ok("123", "30"))
        assertTrue(ok("+7", "30") is SlotTime.Result.Error)
    }

    @Test
    fun splitsSlotTimeForPrefill() {
        assertEquals("07" to "42", SlotTime.hourAndMinute("07:42:18"))
        assertEquals("07" to "42", SlotTime.hourAndMinute("07:42"))
        assertEquals("" to "", SlotTime.hourAndMinute("nesmysl"))
    }
}
