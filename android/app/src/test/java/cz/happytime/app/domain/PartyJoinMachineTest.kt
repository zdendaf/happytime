package cz.happytime.app.domain

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class PartyJoinMachineTest {
    private val tok = "abcDEF-_123"

    @Test
    fun scanThenJoinSucceeds() {
        val m = PartyJoinMachine()
        assertEquals(tok, m.codeScanned(tok, 0))
        assertTrue(m.state is PartyJoinState.Joining)
        assertNull("opakované čtení během odesílání", m.codeScanned(tok, 100))
        m.joinSucceeded(2.0, 50, 25, listOf("A", "B"))
        assertEquals(PartyJoinState.Joined(2.0, 50, 25, listOf("A", "B")), m.state)
        assertNull(m.codeScanned(tok, 200))
    }

    @Test
    fun noCatchWaitsAndJoinsAfterCatch() {
        val m = PartyJoinMachine(windowMs = 20_000)
        m.codeScanned(tok, 1_000)
        m.joinFailed("no_catch", 1_100)
        assertEquals(PartyJoinState.WaitingForCatch(tok, 21_000), m.state)
        assertNull("stejný kód při čekání", m.codeScanned(tok, 2_000))
        assertEquals(tok, m.catchSucceeded(15_000))
        assertTrue(m.state is PartyJoinState.Joining)
        m.joinSucceeded(1.5, 30, 10, listOf("A", "B"))
        assertTrue(m.state is PartyJoinState.Joined)
    }

    @Test
    fun catchAfterWindowExpires() {
        val m = PartyJoinMachine(windowMs = 20_000)
        m.codeScanned(tok, 0)
        m.joinFailed("no_catch", 10)
        assertNull(m.catchSucceeded(20_001))
        assertEquals(PartyJoinState.Expired, m.state)
    }

    @Test
    fun tickExpiresWaiting() {
        val m = PartyJoinMachine(windowMs = 20_000)
        m.codeScanned(tok, 0)
        m.joinFailed("no_catch", 10)
        m.tick(20_000)
        assertTrue(m.state is PartyJoinState.WaitingForCatch)
        m.tick(20_001)
        assertEquals(PartyJoinState.Expired, m.state)
    }

    @Test
    fun noCatchAfterDeadlineExpiresImmediately() {
        val m = PartyJoinMachine(windowMs = 1_000)
        m.codeScanned(tok, 0)
        m.joinFailed("no_catch", 5_000)
        assertEquals(PartyJoinState.Expired, m.state)
    }

    @Test
    fun otherErrorsAreFinalAndAllowRescan() {
        listOf("party_closed", "pair_limit", "party_full", "party_not_found", "network").forEach { code ->
            val m = PartyJoinMachine()
            m.codeScanned(tok, 0)
            m.joinFailed(code, 10)
            assertEquals(code, PartyJoinState.Failed(code), m.state)
            assertEquals("nový pokus po chybě", tok, m.codeScanned(tok, 20))
        }
    }

    @Test
    fun differentCodeWhileWaitingReplacesIt() {
        val m = PartyJoinMachine()
        m.codeScanned(tok, 0)
        m.joinFailed("no_catch", 10)
        assertEquals("zzzzzzzzzzz", m.codeScanned("zzzzzzzzzzz", 50))
    }

    @Test
    fun catchWithoutWaitingDoesNothingAndResetClears() {
        val m = PartyJoinMachine()
        assertNull(m.catchSucceeded(0))
        m.codeScanned(tok, 0)
        m.reset()
        assertEquals(PartyJoinState.Idle, m.state)
        m.joinSucceeded(2.0, 1, 1, emptyList())
        assertEquals("pozdní odpověď po resetu se ignoruje", PartyJoinState.Idle, m.state)
    }
}
