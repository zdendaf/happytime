package cz.happytime.app.data

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

/** Klient 0.6.0 musí číst staré i nové odpovědi serveru; nová pole jsou aditivní. */
class ApiCompatTest {
    private val json = ApiFactory.json

    @Test
    fun oldServerResponseDecodesWithDefaults() {
        val r = json.decodeFromString(
            CatchResult.serializer(),
            """{"score":120,"baseScore":80,"usageMultiplier":1.5,"luckyMinute":"12:34","pattern":"sequence","localDate":"2026-12-19","receivedAtMs":1}""",
        )
        assertEquals(120, r.score)
        assertEquals(1.0, r.secondsMultiplier, 0.0)
        assertEquals(1.0, r.dayMultiplier, 0.0)
        assertNull(r.personalMultiplier)
        assertNull(r.slot)
        assertNull(r.exactSecond)
    }

    @Test
    fun personalCatchWithUnknownPatternAndExtraFieldsDecodes() {
        val r = json.decodeFromString(
            CatchResult.serializer(),
            """{"score":108,"baseScore":30,"usageMultiplier":1,"luckyMinute":"07:42","pattern":"personal","localDate":"2026-12-19",
               "receivedAtMs":1,"secondsMultiplier":2,"exactSecond":"07:42:18","dayMultiplier":1,"dayReason":null,
               "personalMultiplier":1.8,"slot":2,"someFutureField":{"a":1}}""",
        )
        assertEquals("personal", r.pattern)
        assertEquals(2, r.slot)
        assertEquals(1.8, r.personalMultiplier!!, 0.0)
        assertEquals("07:42:18", r.exactSecond)
        assertNull(r.dayReason)
    }

    @Test
    fun futurePatternIsJustText() {
        val r = json.decodeFromString(
            CatchResult.serializer(),
            """{"score":1,"baseScore":1,"usageMultiplier":1,"luckyMinute":"01:01","pattern":"brand-new","localDate":"2026-12-19","receivedAtMs":1}""",
        )
        assertEquals("brand-new", r.pattern)
    }

    @Test
    fun slotsAndLuckyDaysDecode() {
        val s = json.decodeFromString(
            PlayerSlots.serializer(),
            """{"slots":[{"slot":1,"time":"07:42:18","sinceMs":5,"multiplier":1.3,"claimedToday":false}],"rerollAvailable":true}""",
        )
        assertEquals("07:42:18", s.slots.single().time)
        assertEquals(true, s.rerollAvailable)
        val d = json.decodeFromString(
            kotlinx.serialization.builtins.ListSerializer(LuckyDay.serializer()),
            """[{"date":"2026-12-12","multiplier":2,"reason":"same_digits"}]""",
        )
        assertEquals(2.0, d.single().multiplier, 0.0)
    }

    @Test
    fun errorWithRerollLimitCodeDecodes() {
        val e = json.decodeFromString(ApiError.serializer(), """{"code":"reroll_limit","message":"x"}""")
        assertEquals("reroll_limit", e.code)
    }

    @Test
    fun oldServerSlotWithoutCustomDecodesAsRandom() {
        val s = json.decodeFromString(
            PlayerSlot.serializer(),
            """{"slot":1,"time":"07:42:18","sinceMs":5,"multiplier":1.3,"claimedToday":false}""",
        )
        assertEquals(false, s.custom)
        val c = json.decodeFromString(
            PlayerSlot.serializer(),
            """{"slot":2,"time":"08:05:00","sinceMs":5,"multiplier":1,"claimedToday":true,"custom":true}""",
        )
        assertEquals(true, c.custom)
    }

    @Test
    fun dateCatchAndUnknownPatternDecode() {
        val r = json.decodeFromString(
            CatchResult.serializer(),
            """{"score":60,"baseScore":30,"usageMultiplier":1,"luckyMinute":"12:24","pattern":"date","localDate":"2026-12-24",
               "receivedAtMs":1,"secondsMultiplier":1,"exactSecond":"12:24:30","dayMultiplier":2,"dayReason":"holiday",
               "personalMultiplier":null,"slot":null}""",
        )
        assertEquals("date", r.pattern)
        assertEquals(2.0, r.dayMultiplier, 0.0)
        assertNull(r.slot)
    }

    @Test
    fun dateMinutesDecode() {
        val d = json.decodeFromString(
            DateMinutes.serializer(),
            """{"date":"2026-12-21","minutes":[{"time":"21:12","pattern":"palindrome"},{"time":"12:21","pattern":"palindrome","x":1}]}""",
        )
        assertEquals(listOf("21:12", "12:21"), d.minutes.map { it.time })
        val one = json.decodeFromString(
            DateMinutes.serializer(),
            """{"date":"2026-12-24","minutes":[{"time":"12:24","pattern":"date"}]}""",
        )
        assertEquals("date", one.minutes.single().pattern)
    }

    @Test
    fun setSlotRequestEncodesOnlyTime() {
        assertEquals("""{"time":"07:42"}""", json.encodeToString(SetSlotRequest.serializer(), SetSlotRequest("07:42")))
    }

    @Test
    fun invalidSlotErrorDecodes() {
        val e = json.decodeFromString(ApiError.serializer(), """{"code":"invalid_slot","message":"x"}""")
        assertEquals("invalid_slot", e.code)
    }
}
