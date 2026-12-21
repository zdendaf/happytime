package cz.happytime.app.domain

/**
 * Ruční zadání času osobního čísla: z polí hodiny, minuty a (volitelně) sekundy složí `HH:MM`
 * nebo `HH:MM:SS` pro `PUT /v1/players/me/slots/{slot}`. Klient hlídá jen tvar a okno 6:00–23:59;
 * šťastné minuty a kolize s jinými čísly posuzuje server (seznam šťastných minut klient nezná).
 */
object SlotTime {
    private const val FIRST_HOUR = 6

    sealed interface Result {
        data class Ok(val time: String) : Result
        data class Error(val message: String) : Result
    }

    /** Složí čas z textových polí; prázdná [second] znamená, že sekundu vylosuje server. */
    fun build(hour: String, minute: String, second: String): Result {
        val h = hour.trim()
        val m = minute.trim()
        val s = second.trim()
        if (h.isEmpty() || m.isEmpty()) return Result.Error("Zadej hodiny a minuty.")
        if (!isNumber(h) || !isNumber(m) || (s.isNotEmpty() && !isNumber(s))) {
            return Result.Error("Čas smí obsahovat jen číslice.")
        }
        val hh = h.toInt()
        val mm = m.toInt()
        val ss = if (s.isEmpty()) null else s.toInt()
        if (hh !in 0..23 || mm !in 0..59 || (ss != null && ss !in 0..59)) {
            return Result.Error("Hodiny jsou 0 až 23, minuty a sekundy 0 až 59.")
        }
        if (hh < FIRST_HOUR) return Result.Error("Čas musí být mezi 6:00 a 23:59.")
        val base = "%02d:%02d".format(hh, mm)
        return Result.Ok(if (ss == null) base else "$base:%02d".format(ss))
    }

    /** Rozloží čas slotu `HH:MM[:SS]` na hodiny a minuty pro předvyplnění dialogu. */
    fun hourAndMinute(time: String): Pair<String, String> {
        val parts = time.split(":")
        return if (parts.size >= 2) parts[0] to parts[1] else "" to ""
    }

    private fun isNumber(s: String) = s.length <= 2 && s.all { it in '0'..'9' }
}
