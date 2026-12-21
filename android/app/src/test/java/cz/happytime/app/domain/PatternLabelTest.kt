package cz.happytime.app.domain

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotEquals
import org.junit.Test

class PatternLabelTest {
    private val patterns = listOf("repeating", "sequence", "palindrome", "pairs", "twin", "triple", "round", "personal", "date", "year")

    @Test
    fun everyServerPatternHasItsOwnLabel() {
        val labels = patterns.map { PatternLabel.of(it) }
        assertEquals(patterns.size, labels.toSet().size)
        labels.forEach { assertNotEquals("Šťastná minuta", it) }
    }

    @Test
    fun unknownPatternFallsBack() {
        assertEquals("Šťastná minuta", PatternLabel.of("something-new"))
    }
}
