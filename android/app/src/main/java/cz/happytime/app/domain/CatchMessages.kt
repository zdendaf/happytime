package cz.happytime.app.domain

/** České texty k výsledkům klepnutí, včetně trestu za chybu (cooldown a penalizace). */
object CatchMessages {
    /** Odpočet ve tvaru m:ss (například 125 s → "2:05"). */
    fun countdown(totalSec: Int): String {
        val s = totalSec.coerceAtLeast(0)
        return "%d:%02d".format(s / 60, s % 60)
    }

    /** Násobitel s desetinnou čárkou, např. 1,5. */
    fun multiplier(m: Double): String = "%.1f".format(java.util.Locale("cs"), m)

    /** Řádek s body: bez bonusu „+80 b.“, jinak rozpis „80 b. × 1,5 = 120 b.“. */
    fun points(baseScore: Int, usageMultiplier: Double, score: Int): String =
        if (usageMultiplier == 1.0) "+$score b." else "$baseScore b. × ${multiplier(usageMultiplier)} = $score b."

    /** Klepnutí mimo šťastnou minutu: podle trestu buď varování, nebo penalizace s cooldownem. */
    fun missed(penalty: Int, freeMissesLeft: Int, retryAfterSec: Int): String {
        val head = "Teď není šťastná minuta."
        return when {
            penalty > 0 -> "$head −$penalty b. a cooldown ${countdown(retryAfterSec)}."
            freeMissesLeft > 0 -> "$head Dnes ti ještě zbývá ${freeMisses(freeMissesLeft)}."
            else -> "$head To byla poslední chyba zdarma, další stojí body a zamkne tlačítko."
        }
    }

    fun cooldown(retryAfterSec: Int): String =
        "Cooldown po chybných klepnutích, zkus to za ${countdown(retryAfterSec)}."

    private fun freeMisses(n: Int): String = when (n) {
        1 -> "1 chyba zdarma"
        2, 3, 4 -> "$n chyby zdarma"
        else -> "$n chyb zdarma"
    }
}
