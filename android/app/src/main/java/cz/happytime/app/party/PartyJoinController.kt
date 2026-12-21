package cz.happytime.app.party

import android.os.SystemClock
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import cz.happytime.app.data.Outcome
import cz.happytime.app.data.Repository
import cz.happytime.app.domain.PartyJoinMachine
import cz.happytime.app.domain.PartyJoinState
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.launch

/**
 * Drží stav připojení k partě pro celou aplikaci (přežije přechod mezi obrazovkami) a propojuje
 * [PartyJoinMachine] se serverem. Všechny metody se volají z hlavního vlákna.
 */
class PartyJoinController(
    private val repository: Repository,
    private val scope: CoroutineScope,
    private val clock: () -> Long = SystemClock::elapsedRealtime,
) {
    private val machine = PartyJoinMachine()

    /** Aktuální stav pro obrazovky (čitelný z Compose). */
    var state: PartyJoinState by mutableStateOf(PartyJoinState.Idle)
        private set

    /** Z NFC nebo QR přišel kód (token bez předpony). Odešle připojení, nebo počká na zachycení. */
    fun codeScanned(token: String) {
        val toSend = machine.codeScanned(token, clock())
        publish()
        if (toSend != null) send(toSend)
    }

    /** Hráči právě uspělo zachycení: čeká-li se na ně, připojení se odešle samo. */
    fun catchSucceeded() {
        val toSend = machine.catchSucceeded(clock())
        publish()
        if (toSend != null) send(toSend)
    }

    /** Pravidelně z obrazovky: čekání po konci okna vyprší. */
    fun tick() {
        machine.tick(clock())
        publish()
    }

    /** Odeslání výsledku (připojeno, chyba, vypršelo) potvrzeno; čekání na zachycení zůstává. */
    fun dismissResult() {
        when (machine.state) {
            is PartyJoinState.Joined, is PartyJoinState.Failed, PartyJoinState.Expired -> reset()
            else -> {}
        }
    }

    /** Zapomene vše (odhlášení, smazání účtu). */
    fun reset() {
        machine.reset()
        publish()
    }

    /** Zbývá čekání [PartyJoinState.WaitingForCatch] v ms; jinak 0. */
    fun waitRemainingMs(): Long =
        (machine.state as? PartyJoinState.WaitingForCatch)?.let { (it.deadlineMs - clock()).coerceAtLeast(0) } ?: 0L

    private fun send(token: String) {
        scope.launch {
            when (val r = repository.joinParty(token)) {
                is Outcome.Ok -> machine.joinSucceeded(r.value.multiplier, r.value.score, r.value.myBonus, r.value.members.map { it.nickname })
                is Outcome.Fail -> machine.joinFailed(r.code, clock())
            }
            publish()
        }
    }

    private fun publish() {
        state = machine.state
    }
}
