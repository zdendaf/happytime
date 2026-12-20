package cz.happytime.app.domain

import java.time.LocalDate
import java.time.LocalTime
import java.time.format.DateTimeParseException

/** České texty a výpočty k osobním číslům (slotům) a šťastným dnům. */
object SlotMessages {
    private const val DAY_SEC = 24 * 3600

    /** „07:42:18 ×1,8“. */
    fun line(time: String, multiplier: Double): String = "$time ${CatchMessages.factor(multiplier)}"

    /** Za kolik sekund nastane čas slotu příště (1 až 86 400; právě nastalý čas se počítá na zítřek). */
    fun secondsUntilNext(time: String, now: LocalTime): Int {
        val slot = try {
            LocalTime.parse(time)
        } catch (e: DateTimeParseException) {
            return 0
        }
        val diff = slot.toSecondOfDay() - now.withNano(0).toSecondOfDay()
        return if (diff > 0) diff else diff + DAY_SEC
    }

    /** Doba ve tvaru „3 h 12 min“, „12 min“ nebo „45 s“. */
    fun duration(totalSec: Int): String {
        val s = totalSec.coerceAtLeast(0)
        return when {
            s >= 3600 -> "${s / 3600} h ${s % 3600 / 60} min"
            s >= 60 -> "${s / 60} min"
            else -> "$s s"
        }
    }

    /** Stav slotu: „zachyceno dnes“, nebo čas do dalšího výskytu. */
    fun status(claimedToday: Boolean, time: String, now: LocalTime): String =
        if (claimedToday) "zachyceno dnes" else "příště za ${duration(secondsUntilNext(time, now))}"

    /** Potvrzení nového vylosování: kolik hráč ztratí. */
    fun rerollConfirm(multiplier: Double): String =
        (if (multiplier > 1.0) "Přijdeš o násobek ${CatchMessages.factor(multiplier)}. " else "") +
            "Nové číslo lze dnes vylosovat jen jednou. Pokračovat?"

    fun rerollInfo(available: Boolean): String =
        if (available) "Dnes můžeš jedno číslo vylosovat znovu." else "Nové vylosování je dnes využito."

    fun rerollFailure(code: String): String = AccessMessages.message(code) ?: when (code) {
        "reroll_limit" -> "Dnes už bylo nové číslo vylosováno, zkus to zítra."
        "rate_limited" -> "Příliš mnoho pokusů, zkus to za chvíli."
        "network" -> "Nepodařilo se spojit se serverem."
        else -> "Nové vylosování se nepovedlo."
    }

    /** Pruh šťastného dne, např. „Dnes ×2 (12.12.)“; null, pokud dnes šťastný den není. */
    fun luckyDayBanner(days: List<cz.happytime.app.data.LuckyDay>, today: LocalDate): String? {
        val d = days.firstOrNull { it.date == today.toString() } ?: return null
        return "Dnes ${CatchMessages.factor(d.multiplier)} (${today.dayOfMonth}.${today.monthValue}.)"
    }
}
