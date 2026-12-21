package cz.happytime.app.domain

/** Drobná pravidla party na straně klienta (rozhoduje vždy server; tohle jen řídí nabídku na obrazovce). */
object PartyRules {
    /** Okno připojení po vzniku party (zrcadlí `game.PartyJoinWindow` na serveru). */
    const val JOIN_WINDOW_MS = 20_000L

    /** Zakladatel může partu založit do konce minuty zachycení + 5 s; nabídka „Pozvat partu“ se po této době skryje. */
    const val INVITE_WINDOW_MS = 65_000L

    /** Nejdéle zobrazovaný zbytek okna (okno je 20 s; rezerva na nepřesnost hodin). */
    private const val MAX_REMAINING_MS = 25_000L

    /** Parta je jen pro šťastnou a datovou minutu, ne pro osobní číslo. */
    fun isPartyPattern(pattern: String): Boolean = pattern != "personal"

    /** Zobrazit „Pozvat partu“: zachycení není osobní a od něj neuplynulo víc než [INVITE_WINDOW_MS]. */
    fun canInvite(pattern: String, sinceCatchMs: Long): Boolean =
        isPartyPattern(pattern) && sinceCatchMs in 0..INVITE_WINDOW_MS

    /**
     * Zbývající okno připojení v ms. [joinUntilMs] je čas serveru, [nowMs] čas zařízení a [serverOffsetMs]
     * rozdíl „server − zařízení“ (z `GET /v1/time`), takže odpočet nezávisí na správnosti hodin telefonu.
     */
    fun remainingMs(joinUntilMs: Long, nowMs: Long, serverOffsetMs: Long): Long =
        (joinUntilMs - (nowMs + serverOffsetMs)).coerceIn(0, MAX_REMAINING_MS)
}
