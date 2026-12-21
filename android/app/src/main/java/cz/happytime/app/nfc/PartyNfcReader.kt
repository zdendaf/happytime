package cz.happytime.app.nfc

import android.app.Activity
import android.content.Context
import android.content.pm.PackageManager
import android.nfc.NfcAdapter
import android.nfc.Tag
import android.nfc.tech.IsoDep
import android.os.Bundle
import cz.happytime.app.domain.NfcApdu
import cz.happytime.app.domain.NfcStatus
import cz.happytime.app.domain.PartyCode
import java.io.IOException

/**
 * NFC čtečka kódu party (SPEC-2.2.md §10.1). Čtečka (`enableReaderMode`) běží jen na obrazovce
 * „Připojit se k partě“ a při odchodu se vypne. Přes IsoDep pošle `SELECT AID` a z odpovědi vezme `ht1:`.
 */
class PartyNfcReader(private val activity: Activity) {
    private val adapter: NfcAdapter? = NfcAdapter.getDefaultAdapter(activity)

    /** Má telefon NFC, je zapnuté? Volat po návratu z nastavení znovu. */
    fun status(): NfcStatus = NfcStatus.of(adapter != null, adapter?.isEnabled == true)

    /**
     * Zapne čtečku. [onToken] se volá z vlákna NFC; předává token bez předpony. Vrací false,
     * pokud NFC není k dispozici nebo je vypnuté.
     */
    fun start(onToken: (String) -> Unit): Boolean {
        val nfc = adapter ?: return false
        if (!nfc.isEnabled) return false
        val flags = NfcAdapter.FLAG_READER_NFC_A or NfcAdapter.FLAG_READER_NFC_B or NfcAdapter.FLAG_READER_SKIP_NDEF_CHECK
        val options = Bundle().apply { putInt(NfcAdapter.EXTRA_READER_PRESENCE_CHECK_DELAY, 250) }
        return try {
            nfc.enableReaderMode(activity, { tag -> readTag(tag)?.let(onToken) }, flags, options)
            true
        } catch (e: IllegalStateException) { // aktivita se zrovna ukončuje
            false
        }
    }

    fun stop() {
        try {
            adapter?.disableReaderMode(activity)
        } catch (e: IllegalStateException) {
            // aktivita už zaniká, čtečka se vypnula s ní
        }
    }

    private fun readTag(tag: Tag): String? {
        val iso = IsoDep.get(tag) ?: return null
        return try {
            iso.use {
                it.connect()
                it.timeout = 1500
                PartyCode.parse(NfcApdu.parseResponse(it.transceive(NfcApdu.selectCommand())))
            }
        } catch (e: IOException) {
            null // karta se vzdálila dřív, než jsme dočetli; čtečka počká na další přiložení
        }
    }

    companion object {
        /** Umí telefon vysílat jako NFC karta (HCE)? Bez toho se vysílá jen QR. */
        fun canEmulate(context: Context): Boolean =
            context.packageManager.hasSystemFeature(PackageManager.FEATURE_NFC_HOST_CARD_EMULATION)
    }
}
