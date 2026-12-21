package cz.happytime.app.domain

import java.time.LocalDate
import java.time.LocalTime
import java.time.format.DateTimeParseException

/** České texty a výpočty k osobním číslům (slotům) a šťastným dnům. */
object SlotMessages {
    private const val DAY_SEC = 24 * 3600

    /** „07:42:18 ×1,8“; u ručně nastaveného času „07:42:18 ×1,8 (vlastní)“. */
    fun line(time: String, multiplier: Double, custom: Boolean = false): String =
        "$time ${CatchMessages.factor(multiplier)}" + if (custom) " (vlastní)" else ""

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

    /** Potvrzení ruční změny času: kolik hráč ztratí a co se nezveřejňuje. */
    fun changeConfirm(multiplier: Double): String =
        (if (multiplier > 1.0) "Přijdeš o násobek ${CatchMessages.factor(multiplier)}. " else "") +
            "Číslo lze dnes změnit jen jednou (nové vylosování se počítá také). " +
            "Zadej jen čas dne a nevol čas s osobním významem: ručně zadaný čas se nezveřejňuje, " +
            "na veřejné stránce se zobrazí jako „vlastní čas“."

    /** Stav změny čísla: sdílená jedna změna za den (nové vylosování i ruční nastavení). */
    fun rerollInfo(available: Boolean): String =
        if (available) "Dnes můžeš jedno číslo změnit: vylosovat nové, nebo nastavit vlastní čas." else "Změna čísla dnes není k dispozici."

    /** Chyba ruční změny času (`PUT /v1/players/me/slots/{slot}`). */
    fun changeFailure(code: String): String = AccessMessages.message(code) ?: when (code) {
        "invalid_slot" -> "Tenhle čas nejde nastavit. Musí být mezi 6:00 a 23:59, nesmí být šťastná minuta " +
            "ani minuta jiného čísla nebo minuta, kterou jsi dnes zachytil, a nesmí být stejný jako dosavadní."
        "reroll_limit" -> "Dnes už bylo číslo změněno, zkus to zítra."
        "rate_limited" -> "Příliš mnoho pokusů, zkus to za chvíli."
        "network" -> "Nepodařilo se spojit se serverem."
        else -> "Změna času se nepovedla."
    }

    /** Řádek datových minut dne, např. „Dnes také: 21:12, 12:21 (datum)“; null, pokud žádné nejsou. */
    fun dateMinutesLine(minutes: List<cz.happytime.app.data.DateMinute>): String? =
        if (minutes.isEmpty()) null else "Dnes také: " + minutes.joinToString(", ") { it.time } + " (datum)"

    fun rerollFailure(code: String): String = AccessMessages.message(code) ?: when (code) {
        "reroll_limit" -> "Dnes už bylo číslo změněno, zkus to zítra."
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
