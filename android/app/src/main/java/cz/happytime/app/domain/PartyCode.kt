package cz.happytime.app.domain

/** Formát kódu party přenášeného NFC i QR: `ht1:<token>` (SPEC-2.2.md §7.1); předpona nese verzi formátu. */
object PartyCode {
    const val PREFIX = "ht1:"
    const val TOKEN_LENGTH = 11
    private val TOKEN = Regex("^[A-Za-z0-9_-]{$TOKEN_LENGTH}$")

    /** Text pro NFC a QR. */
    fun format(token: String): String = PREFIX + token

    /** Z přečteného textu vrátí token, nebo null, pokud to není platný kód `ht1:` (jiné QR kódy se ignorují). */
    fun parse(text: String?): String? {
        val t = text?.trim() ?: return null
        if (!t.startsWith(PREFIX)) return null
        val token = t.removePrefix(PREFIX)
        return if (TOKEN.matches(token)) token else null
    }
}
