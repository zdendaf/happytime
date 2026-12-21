package cz.happytime.app.nfc

import android.nfc.cardemulation.HostApduService
import android.os.Bundle
import android.os.SystemClock
import cz.happytime.app.domain.NfcApdu
import cz.happytime.app.domain.PartyOfferHolder

/**
 * NFC vysílač kódu party (SPEC-2.2.md §10.1): telefon se tváří jako karta s naším AID. Na `SELECT AID`
 * odpoví `ht1:<token>` + 9000; není-li otevřená parta, 6A82. Stav čte z procesního držitele,
 * nic neposílá po síti a žádné oprávnění za běhu nepotřebuje.
 */
class PartyHceService : HostApduService() {
    override fun processCommandApdu(commandApdu: ByteArray?, extras: Bundle?): ByteArray =
        NfcApdu.respond(commandApdu, PartyOfferHolder.token(SystemClock.elapsedRealtime()))

    override fun onDeactivated(reason: Int) = Unit
}
