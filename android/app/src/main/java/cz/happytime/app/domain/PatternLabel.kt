package cz.happytime.app.domain

/** Česky pojmenované vzory šťastných minut (hodnoty `pattern` z API). */
object PatternLabel {
    fun of(pattern: String): String = when (pattern) {
        "repeating" -> "Samé stejné číslice"
        "sequence" -> "Postupka"
        "palindrome" -> "Zrcadlo"
        "pairs" -> "Dva páry"
        "twin" -> "Hodiny = minuty"
        "triple" -> "Tři stejné číslice"
        "round" -> "Celá hodina"
        "personal" -> "Osobní číslo"
        "date" -> "Datum"
        "year" -> "Minuta z roku"
        else -> "Šťastná minuta"
    }
}
