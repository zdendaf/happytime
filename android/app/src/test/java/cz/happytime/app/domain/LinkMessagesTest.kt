package cz.happytime.app.domain

import org.junit.Assert.assertEquals
import org.junit.Test

class LinkMessagesTest {
    @Test fun formatsCodeInGroups() {
        assertEquals("123 456", LinkMessages.format("123456"))
        assertEquals("12", LinkMessages.format("12"))
    }

    @Test fun normalizeKeepsOnlyDigitsAndSixAtMost() {
        assertEquals("123456", LinkMessages.normalize("123 456"))
        assertEquals("123456", LinkMessages.normalize("12-34-56-78"))
        assertEquals("", LinkMessages.normalize("abc"))
    }

    @Test fun failureMessages() {
        assertEquals("Kód je neplatný nebo vypršel. Vytvoř nový ve staré aplikaci.", LinkMessages.failure("invalid_code", null))
        assertEquals("Příliš mnoho pokusů, zkus to za 10 min.", LinkMessages.failure("rate_limited", 600))
        assertEquals("Příliš mnoho pokusů, zkus to za 2 min.", LinkMessages.failure("rate_limited", 61))
        assertEquals("Propojení se nepovedlo.", LinkMessages.failure("whatever", null))
    }
}
