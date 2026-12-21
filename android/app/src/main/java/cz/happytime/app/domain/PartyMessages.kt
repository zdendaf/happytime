package cz.happytime.app.domain

import java.util.Locale

/** České texty party (SPEC-2.2.md §10.3). */
object PartyMessages {
    /** Skupinový násobek vždy s jedním desetinným místem: „×2,0“, „×1,5“. */
    fun multiplier(m: Double): String = "×" + "%.1f".format(Locale("cs"), m)

    /** „Parta ×2,0“ u zachycení a v historii; null bez party. */
    fun badge(groupMultiplier: Double): String? =
        if (groupMultiplier > 1.0) "Parta ${multiplier(groupMultiplier)}" else null

    /** Výsledek připojení: „Parta ×2,0: +50 b.“ (zvýšení bodů tímto připojením). */
    fun joined(multiplier: Double, bonus: Int): String = "Parta ${multiplier(multiplier)}: +$bonus b."

    /** Pomocný text pod výsledkem připojení: kdo je v partě. */
    fun members(nicknames: List<String>): String = "V partě: " + nicknames.joinToString(", ")

    const val WAITING = "Čekám na tvé zachycení"
    const val WAITING_HINT = "Klepni na „Chytit!“ ve stejné minutě. Připojení se odešle samo, dokud okno trvá."
    const val EXPIRED = "Okno pro připojení už skončilo"
    const val TOUCH_PHONES = "Přilož telefony k sobě"
    const val DISPLAYS_ON = "Oba telefony musí mít zapnutý displej."
    const val NO_NFC = "Tento telefon nemá NFC, použij QR kód."
    const val NFC_OFF = "NFC je vypnuté. Zapni ho v nastavení, nebo použij QR kód."
    const val CAMERA_DENIED = "Bez přístupu ke kameře QR kód nenaskenuješ. Povol ho v nastavení aplikace."
    const val NO_CAMERA = "Tento telefon nemá použitelnou kameru."
    const val CAMERA_PRIVACY = "Obraz z kamery se zpracovává jen v telefonu, nikam se neposílá ani neukládá."
    const val INVITE_UNAVAILABLE_CODE =
        "Kód party už znovu zobrazit nejde. Příští šťastnou minutu můžeš partu založit znovu."

    /** Odpočet okna: „Okno končí za 14 s“ nebo „Okno skončilo“. */
    fun windowCountdown(remainingMs: Long): String =
        if (remainingMs <= 0) "Okno skončilo" else "Okno končí za ${(remainingMs + 999) / 1000} s"

    /** Chyba připojení (`POST /v1/parties/join`). */
    fun joinFailure(code: String): String = AccessMessages.message(code) ?: when (code) {
        "party_closed" -> "Okno pro připojení už skončilo"
        "no_catch" -> "Nejdřív chyť stejnou minutu"
        "pair_limit" -> "S tímhle hráčem jste dnes už partu měli"
        "party_full" -> "Parta je plná (nejvýš 10 hráčů)"
        "same_device" -> "Zakladatel a ty nesmíte hrát na stejném zařízení"
        "party_limit" -> "Dnes už jsi byl ve třech partách, víc nejde"
        "own_party" -> "Tuhle minutu už v partě jsi"
        "party_not_found" -> "Tahle parta neexistuje, nebo kód není platný"
        "rate_limited" -> "Příliš mnoho pokusů, zkus to za chvíli"
        "unauthorized" -> "Přihlášení vypršelo."
        "network" -> "Nepodařilo se spojit se serverem."
        else -> "Připojení k partě se nepovedlo."
    }

    /** Chyba založení party (`POST /v1/parties`). */
    fun createFailure(code: String): String = AccessMessages.message(code) ?: when (code) {
        "party_closed" -> "Partu jde založit jen v minutě zachycení, a ta už skončila"
        "no_catch" -> "Partu lze založit jen po zachycení šťastné nebo datové minuty"
        "party_limit" -> "Dnes už jsi byl ve třech partách, víc nejde"
        "own_party" -> "Tuhle minutu už v jiné partě jsi"
        "rate_limited" -> "Příliš mnoho pokusů, zkus to za chvíli"
        "unauthorized" -> "Přihlášení vypršelo."
        "network" -> "Nepodařilo se spojit se serverem."
        else -> "Partu se nepodařilo založit."
    }
}
