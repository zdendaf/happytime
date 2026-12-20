package cz.happytime.app.domain

/** Texty kolem propojení zařízení. */
object LinkMessages {
    /** „123456“ → „123 456“ (snáze se opisuje). */
    fun format(code: String): String =
        if (code.length == 6) code.substring(0, 3) + " " + code.substring(3) else code

    /** Z toho, co hráč napsal, nechá jen číslice (mezery a oddělovače se tolerují), nejvýše 6. */
    fun normalize(input: String): String = input.filter { it.isDigit() }.take(6)

    fun failure(code: String, retryAfterSec: Int?): String = AccessMessages.message(code) ?: when (code) {
        "invalid_code" -> "Kód je neplatný nebo vypršel. Vytvoř nový ve staré aplikaci."
        "device_registered" -> "Toto zařízení už má vlastní účet. Smaž data aplikace a zkus to znovu."
        "rate_limited" -> {
            val min = ((retryAfterSec ?: 60) + 59) / 60
            "Příliš mnoho pokusů, zkus to za $min min."
        }
        "network" -> "Nepodařilo se spojit se serverem."
        else -> "Propojení se nepovedlo."
    }
}
