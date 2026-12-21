package cz.happytime.app.domain

/** Stav připojení k partě na straně příjemce. */
sealed interface PartyJoinState {
    /** Nic se neděje. */
    data object Idle : PartyJoinState

    /** Kód je přečtený, ale hráč ještě nechytil stejnou minutu; čeká do [deadlineMs] (monotónní čas). */
    data class WaitingForCatch(val token: String, val deadlineMs: Long) : PartyJoinState

    /** Připojení se právě odesílá na server. */
    data class Joining(val token: String, val deadlineMs: Long) : PartyJoinState

    /** Připojeno; [score] je nové skóre zachycení a [bonus] o kolik se zvýšilo. */
    data class Joined(val multiplier: Double, val score: Int, val bonus: Int, val members: List<String>) : PartyJoinState

    /** Připojení selhalo s kódem chyby z API. */
    data class Failed(val code: String) : PartyJoinState

    /** Okno vypršelo dřív, než hráč minutu chytil. */
    data object Expired : PartyJoinState
}

/**
 * Logika „přečtu kód, a pokud jsem minutu ještě nechytil, počkám na zachycení a připojení odešlu sám“.
 * Klient neví, kterou minutu parta má, takže po přečtení kódu zkusí připojení hned: kdo minutu už chytil,
 * je v partě; server odpoví `no_catch` těm, kdo ne, a ti čekají, až jejich zachycení uspěje.
 * Kód platí nejvýš [windowMs] od přečtení (parta vznikla dřív, takže její okno do té doby jistě skončí).
 * Čistá třída bez Androidu a bez vláken; volající jí předává čas ([nowMs] monotónní) a výsledky volání API.
 */
class PartyJoinMachine(private val windowMs: Long = PartyRules.JOIN_WINDOW_MS) {
    var state: PartyJoinState = PartyJoinState.Idle
        private set

    /**
     * Kód přečtený z NFC nebo QR. Vrací token, který se má hned odeslat, nebo null (opakované čtení téhož
     * kódu během připojování nebo čekání, případně po úspěchu se ignoruje).
     */
    fun codeScanned(token: String, nowMs: Long): String? {
        when (val s = state) {
            is PartyJoinState.Joining -> return null
            is PartyJoinState.WaitingForCatch -> if (s.token == token) return null
            is PartyJoinState.Joined -> return null
            else -> {}
        }
        state = PartyJoinState.Joining(token, nowMs + windowMs)
        return token
    }

    /** Server odpověděl úspěchem. */
    fun joinSucceeded(multiplier: Double, score: Int, bonus: Int, members: List<String>) {
        if (state is PartyJoinState.Joining) state = PartyJoinState.Joined(multiplier, score, bonus, members)
    }

    /**
     * Server připojení odmítl. `no_catch` před koncem čekání znamená čekat na zachycení; vypršelé čekání je
     * [PartyJoinState.Expired]; ostatní chyby jsou konečné.
     */
    fun joinFailed(code: String, nowMs: Long) {
        val s = state as? PartyJoinState.Joining ?: return
        state = when {
            code == "no_catch" && nowMs <= s.deadlineMs -> PartyJoinState.WaitingForCatch(s.token, s.deadlineMs)
            code == "no_catch" -> PartyJoinState.Expired
            else -> PartyJoinState.Failed(code)
        }
    }

    /** Zachycení hráče uspělo. Vrací token k odeslání, pokud se čeká a okno ještě trvá. */
    fun catchSucceeded(nowMs: Long): String? {
        val s = state as? PartyJoinState.WaitingForCatch ?: return null
        if (nowMs > s.deadlineMs) {
            state = PartyJoinState.Expired
            return null
        }
        state = PartyJoinState.Joining(s.token, s.deadlineMs)
        return s.token
    }

    /** Hodiny běží: čekání po konci okna přejde do [PartyJoinState.Expired]. */
    fun tick(nowMs: Long) {
        val s = state as? PartyJoinState.WaitingForCatch ?: return
        if (nowMs > s.deadlineMs) state = PartyJoinState.Expired
    }

    /** Zapomene vše (hráč odešel z obrazovky nebo výsledek potvrdil). */
    fun reset() {
        state = PartyJoinState.Idle
    }
}
