package cz.happytime.app.domain

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class AccessMessagesTest {
    @Test
    fun bannedAndBlockedCodesHaveFriendlyTextsAndAreNotRetried() {
        assertEquals(
            "Tvůj účet zablokoval správce hry, takže teď nejde hrát. Účet můžeš v nastavení smazat.",
            AccessMessages.message("account_banned"),
        )
        assertEquals(
            "Přístup z tohoto zařízení nebo připojení je zablokován. Zkus to z jiné sítě.",
            AccessMessages.message("blocked"),
        )
        assertTrue(AccessMessages.isDenied("account_banned"))
        assertTrue(AccessMessages.isDenied("blocked"))
    }

    @Test
    fun otherCodesAreNotAccessDenials() {
        for (code in listOf("unauthorized", "rate_limited", "cooldown", "network", "unknown", "")) {
            assertNull(code, AccessMessages.message(code))
            assertFalse(code, AccessMessages.isDenied(code))
        }
    }

    @Test
    fun existingFailureTextsUseTheSameWordingForDenials() {
        val banned = AccessMessages.message("account_banned")
        assertNotNull(banned)
        assertEquals(banned, LinkMessages.failure("account_banned", null))
        assertEquals(banned, SlotMessages.rerollFailure("account_banned"))
        assertEquals(AccessMessages.message("blocked"), LinkMessages.failure("blocked", null))
        assertEquals(AccessMessages.message("blocked"), SlotMessages.rerollFailure("blocked"))
        assertEquals(banned, SlotMessages.changeFailure("account_banned"))
        assertEquals(AccessMessages.message("blocked"), SlotMessages.changeFailure("blocked"))
        // dosavadní texty se nezměnily
        assertEquals("Propojení se nepovedlo.", LinkMessages.failure("něco jiného", null))
        assertEquals("Nové vylosování se nepovedlo.", SlotMessages.rerollFailure("něco jiného"))
    }
}
