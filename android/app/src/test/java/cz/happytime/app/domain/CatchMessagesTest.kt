package cz.happytime.app.domain

import org.junit.Assert.assertEquals
import org.junit.Test

class CatchMessagesTest {
    @Test
    fun countdownFormatsMinutesAndSeconds() {
        assertEquals("0:00", CatchMessages.countdown(0))
        assertEquals("0:09", CatchMessages.countdown(9))
        assertEquals("1:00", CatchMessages.countdown(60))
        assertEquals("2:05", CatchMessages.countdown(125))
        assertEquals("60:00", CatchMessages.countdown(3600))
        assertEquals("0:00", CatchMessages.countdown(-5))
    }

    @Test
    fun freeMissWarnsWithCzechPlural() {
        assertEquals(
            "Teď není šťastná minuta. Dnes ti ještě zbývá 2 chyby zdarma.",
            CatchMessages.missed(penalty = 0, freeMissesLeft = 2, retryAfterSec = 0),
        )
        assertEquals(
            "Teď není šťastná minuta. Dnes ti ještě zbývá 1 chyba zdarma.",
            CatchMessages.missed(0, 1, 0),
        )
    }

    @Test
    fun lastFreeMissSaysNextOneCosts() {
        assertEquals(
            "Teď není šťastná minuta. To byla poslední chyba zdarma, další stojí body a zamkne tlačítko.",
            CatchMessages.missed(0, 0, 0),
        )
    }

    @Test
    fun penalizedMissShowsPenaltyAndCooldown() {
        assertEquals(
            "Teď není šťastná minuta. −5 b. a cooldown 2:00.",
            CatchMessages.missed(5, 0, 120),
        )
    }

    @Test
    fun cooldownMessageShowsRemainingTime() {
        assertEquals("Cooldown po chybných klepnutích, zkus to za 0:40.", CatchMessages.cooldown(40))
    }

    @Test
    fun pointsShowBonusBreakdownOnlyWhenThereIsOne() {
        assertEquals("+80 b.", CatchMessages.points(80, 1.0, 80))
        assertEquals("80 b. × 1,5 = 120 b.", CatchMessages.points(80, 1.5, 120))
        assertEquals("100 b. × 2,0 = 200 b.", CatchMessages.points(100, 2.0, 200))
        assertEquals("100 b. × 0,5 = 50 b.", CatchMessages.points(100, 0.5, 50))
    }
}
