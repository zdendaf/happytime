package cz.happytime.app.domain

import cz.happytime.app.data.DateMinute
import cz.happytime.app.data.LuckyDay
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.time.LocalDate
import java.time.LocalTime

class SlotMessagesTest {
    @Test
    fun lineShowsTimeAndMultiplier() {
        assertEquals("07:42:18 ×1,8", SlotMessages.line("07:42:18", 1.8))
        assertEquals("07:42:18 ×1,3", SlotMessages.line("07:42:18", 1.3))
        assertEquals("20:00:00 ×3", SlotMessages.line("20:00:00", 3.0))
    }

    @Test
    fun secondsUntilNextWrapsToTomorrow() {
        assertEquals(3600, SlotMessages.secondsUntilNext("11:00:00", LocalTime.of(10, 0, 0)))
        assertEquals(86400 - 3600, SlotMessages.secondsUntilNext("10:00:00", LocalTime.of(11, 0, 0)))
        assertEquals(86400, SlotMessages.secondsUntilNext("10:00:00", LocalTime.of(10, 0, 0)))
        assertEquals(1, SlotMessages.secondsUntilNext("10:00:01", LocalTime.of(10, 0, 0, 900_000_000)))
        assertEquals(0, SlotMessages.secondsUntilNext("nesmysl", LocalTime.of(10, 0, 0)))
    }

    @Test
    fun durationIsHumanReadable() {
        assertEquals("3 h 12 min", SlotMessages.duration(3 * 3600 + 12 * 60 + 5))
        assertEquals("12 min", SlotMessages.duration(12 * 60 + 59))
        assertEquals("45 s", SlotMessages.duration(45))
        assertEquals("0 s", SlotMessages.duration(-3))
    }

    @Test
    fun statusIsClaimedOrCountdown() {
        val now = LocalTime.of(10, 0, 0)
        assertEquals("zachyceno dnes", SlotMessages.status(true, "11:00:00", now))
        assertEquals("příště za 1 h 0 min", SlotMessages.status(false, "11:00:00", now))
    }

    @Test
    fun rerollConfirmWarnsAboutLostMultiplier() {
        assertEquals(
            "Přijdeš o násobek ×1,8. Nové číslo lze dnes vylosovat jen jednou. Pokračovat?",
            SlotMessages.rerollConfirm(1.8),
        )
        assertEquals("Nové číslo lze dnes vylosovat jen jednou. Pokračovat?", SlotMessages.rerollConfirm(1.0))
    }

    @Test
    fun rerollInfoAndFailures() {
        assertEquals(
            "Dnes můžeš jedno číslo změnit: vylosovat nové, nebo nastavit vlastní čas.",
            SlotMessages.rerollInfo(true),
        )
        assertEquals("Změna čísla dnes není k dispozici.", SlotMessages.rerollInfo(false))
        assertEquals("Dnes už bylo číslo změněno, zkus to zítra.", SlotMessages.rerollFailure("reroll_limit"))
    }

    @Test
    fun lineMarksCustomTime() {
        assertEquals("07:42:18 ×1,8 (vlastní)", SlotMessages.line("07:42:18", 1.8, custom = true))
        assertEquals("07:42:18 ×1,8", SlotMessages.line("07:42:18", 1.8, custom = false))
    }

    @Test
    fun changeConfirmWarnsAboutLostMultiplierAndPublicity() {
        val withLoss = SlotMessages.changeConfirm(1.8)
        assertTrue(withLoss, withLoss.startsWith("Přijdeš o násobek ×1,8. "))
        assertTrue(withLoss, withLoss.contains("vlastní čas"))
        assertTrue(SlotMessages.changeConfirm(1.0).startsWith("Číslo lze dnes změnit jen jednou"))
    }

    @Test
    fun changeFailuresAreCzech() {
        assertTrue(SlotMessages.changeFailure("invalid_slot").contains("6:00 a 23:59"))
        assertEquals("Dnes už bylo číslo změněno, zkus to zítra.", SlotMessages.changeFailure("reroll_limit"))
        assertEquals("Příliš mnoho pokusů, zkus to za chvíli.", SlotMessages.changeFailure("rate_limited"))
        assertEquals("Nepodařilo se spojit se serverem.", SlotMessages.changeFailure("network"))
        assertEquals("Změna času se nepovedla.", SlotMessages.changeFailure("něco jiného"))
        assertEquals(AccessMessages.message("account_banned"), SlotMessages.changeFailure("account_banned"))
        assertEquals(AccessMessages.message("blocked"), SlotMessages.changeFailure("blocked"))
    }

    @Test
    fun dateMinutesLineListsTodaysDateMinutes() {
        assertEquals(
            "Dnes také: 21:12, 12:21 (datum)",
            SlotMessages.dateMinutesLine(listOf(DateMinute("21:12", "palindrome"), DateMinute("12:21", "palindrome"))),
        )
        assertEquals("Dnes také: 12:24 (datum)", SlotMessages.dateMinutesLine(listOf(DateMinute("12:24", "date"))))
        assertNull(SlotMessages.dateMinutesLine(emptyList()))
    }

    @Test
    fun luckyDayBannerOnlyOnLuckyDays() {
        val days = listOf(LuckyDay("2026-12-12", 2.0, "same_digits"), LuckyDay("2026-12-24", 2.0, "holiday"))
        assertEquals("Dnes ×2 (12.12.)", SlotMessages.luckyDayBanner(days, LocalDate.of(2026, 12, 12)))
        assertEquals("Dnes ×2 (24.12.)", SlotMessages.luckyDayBanner(days, LocalDate.of(2026, 12, 24)))
        assertNull(SlotMessages.luckyDayBanner(days, LocalDate.of(2026, 12, 13)))
        assertNull(SlotMessages.luckyDayBanner(emptyList(), LocalDate.of(2026, 12, 12)))
    }
}
