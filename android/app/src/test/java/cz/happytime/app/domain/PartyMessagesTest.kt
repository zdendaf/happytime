package cz.happytime.app.domain

import cz.happytime.app.data.ApiFactory
import cz.happytime.app.data.CatchResult
import cz.happytime.app.data.JoinPartyResult
import cz.happytime.app.data.Party
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class PartyMessagesTest {
    @Test
    fun multiplierAndBadge() {
        assertEquals("×2,0", PartyMessages.multiplier(2.0))
        assertEquals("×1,5", PartyMessages.multiplier(1.5))
        assertEquals("×3,0", PartyMessages.multiplier(3.0))
        assertEquals("Parta ×2,0", PartyMessages.badge(2.0))
        assertNull(PartyMessages.badge(1.0))
        assertEquals("Parta ×2,0: +50 b.", PartyMessages.joined(2.0, 50))
        assertEquals("V partě: A, B", PartyMessages.members(listOf("A", "B")))
    }

    @Test
    fun joinFailureTexts() {
        mapOf(
            "party_closed" to "Okno pro připojení už skončilo",
            "no_catch" to "Nejdřív chyť stejnou minutu",
            "pair_limit" to "S tímhle hráčem jste dnes už partu měli",
        ).forEach { (code, text) -> assertEquals(code, text, PartyMessages.joinFailure(code)) }
        listOf("party_full", "same_device", "party_limit", "own_party", "party_not_found", "network", "x").forEach {
            assertTrue(it, PartyMessages.joinFailure(it).isNotBlank())
        }
        assertTrue(PartyMessages.createFailure("party_limit").isNotBlank())
    }

    @Test
    fun windowCountdown() {
        assertEquals("Okno končí za 20 s", PartyMessages.windowCountdown(20_000))
        assertEquals("Okno končí za 1 s", PartyMessages.windowCountdown(1))
        assertEquals("Okno skončilo", PartyMessages.windowCountdown(0))
    }

    @Test
    fun remainingUsesServerOffsetAndClamps() {
        assertEquals(15_000, PartyRules.remainingMs(120_000, 100_000, 5_000))
        assertEquals(0, PartyRules.remainingMs(100_000, 120_000, 0))
        assertEquals(25_000, PartyRules.remainingMs(1_000_000, 0, 0))
    }

    @Test
    fun invitePolicy() {
        assertTrue(PartyRules.canInvite("sequence", 0))
        assertTrue(PartyRules.canInvite("date", 64_000))
        assertTrue(!PartyRules.canInvite("personal", 0))
        assertTrue(!PartyRules.canInvite("sequence", 66_000))
    }

    @Test
    fun apiDecodesPartyResponses() {
        val json = ApiFactory.json
        val p = json.decodeFromString(
            Party.serializer(),
            """{"partyId":7,"token":"abcDEF-_123","minute":"11:11","open":true,"joinUntilMs":5,
               "members":[{"nickname":"A","founder":true}],"multiplier":1.0,"future":1}""",
        )
        assertEquals("abcDEF-_123", p.token)
        assertTrue(p.members.single().founder)
        val j = json.decodeFromString(
            JoinPartyResult.serializer(),
            """{"partyId":7,"founder":"A","members":[{"nickname":"A","founder":true},{"nickname":"B","founder":false}],
               "multiplier":1.5,"score":150,"myBonus":50}""",
        )
        assertEquals(50, j.myBonus)
        val c = json.decodeFromString(
            CatchResult.serializer(),
            """{"score":1,"baseScore":1,"usageMultiplier":1,"luckyMinute":"01:01","pattern":"x","localDate":"2026-12-19","receivedAtMs":1,"groupMultiplier":2,"partyId":null}""",
        )
        assertEquals(2.0, c.groupMultiplier, 0.0)
        assertNull(c.partyId)
    }
}
