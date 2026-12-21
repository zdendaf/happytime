package cz.happytime.app.domain

import cz.happytime.app.domain.UsageCalculator.Event
import cz.happytime.app.domain.UsageCalculator.Type.PAUSED
import cz.happytime.app.domain.UsageCalculator.Type.RESUMED
import org.junit.Assert.assertEquals
import org.junit.Test

class UsageCalculatorTest {
    private val min = UsageCalculator.MINUTE_MS
    private val start = 0L
    private val end = 60 * min

    @Test fun noEvents() = assertEquals(0, UsageCalculator.minutes(emptyList(), start, end))

    @Test fun sumsSessions() {
        val ev = listOf(
            Event(5 * min, RESUMED, "a"), Event(10 * min, PAUSED, "a"),
            Event(20 * min, RESUMED, "b"), Event(23 * min, PAUSED, "b"),
        )
        assertEquals(8, UsageCalculator.minutes(ev, start, end))
    }

    @Test fun countsOwnApp() {
        // naše aplikace se počítá: hráč u ní sedí a sleduje čas
        val ev = listOf(Event(0, RESUMED, "cz.happytime.app"), Event(30 * min, PAUSED, "cz.happytime.app"))
        assertEquals(30, UsageCalculator.minutes(ev, start, end))
    }

    @Test fun pausedWithoutResumeIsIgnored() {
        // aplikace byla v popředí už před oknem, sleduje se jen paused uvnitř okna
        assertEquals(0, UsageCalculator.minutes(listOf(Event(10 * min, PAUSED, "a")), start, end))
    }

    @Test fun openSessionCountsToWindowEnd() {
        assertEquals(15, UsageCalculator.minutes(listOf(Event(45 * min, RESUMED, "a")), start, end))
    }

    @Test fun clampedToWindow() {
        val ev = listOf(
            Event(0, RESUMED, "a"), Event(60 * min, PAUSED, "a"),
            Event(0, RESUMED, "b"), Event(60 * min, PAUSED, "b"),
        )
        assertEquals(60, UsageCalculator.minutes(ev, start, end))
    }
}
