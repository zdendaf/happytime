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

    /** Násobek s ×: celé číslo bez desetinné čárky („×2“), jinak „×1,8“. */
    fun factor(m: Double): String = "×" + multiplier(m).removeSuffix(",0")

    /**
     * Řádek s body: bez násobků „+80 b.“, jinak rozpis všech vrstev nad ×1, např.
     * „100 b. × sekunda 3 × den 2 × telefon 1,5 = 900 b.“. Osobní násobek jen u osobní minuty.
     */
    fun points(
        baseScore: Int,
        usageMultiplier: Double,
        score: Int,
        secondsMultiplier: Double = 1.0,
        dayMultiplier: Double = 1.0,
        personalMultiplier: Double? = null,
        groupMultiplier: Double = 1.0,
    ): String {
        val parts = listOf(
            "osobní" to (personalMultiplier ?: 1.0),
            "sekunda" to secondsMultiplier,
            "den" to dayMultiplier,
            "telefon" to usageMultiplier,
            "parta" to groupMultiplier,
        ).filter { it.second != 1.0 }
        if (parts.isEmpty()) return "+$score b."
        return "$baseScore b." + parts.joinToString("") { " × ${it.first} ${multiplier(it.second).removeSuffix(",0")}" } + " = $score b."
    }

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
