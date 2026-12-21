package cz.happytime.app.domain

/**
 * Otevřená parta, kterou telefon právě vysílá: kód a konec okna. Drží ji procesní držitel [PartyOfferHolder];
 * NFC služba z něj čte stav, nic neposílá po síti. Čas je monotónní (elapsedRealtime), ne hodiny telefonu.
 */
data class PartyOffer(val partyId: Long, val minute: String, val token: String, val expiresAtMs: Long)

object PartyOfferHolder {
    @Volatile
    private var offer: PartyOffer? = null

    fun set(o: PartyOffer) {
        offer = o
    }

    fun clear() {
        offer = null
    }

    /** Nabídka platná v čase [nowMs]; prošlou vrací null. */
    fun current(nowMs: Long): PartyOffer? = offer?.takeIf { nowMs <= it.expiresAtMs }

    /** Kód, který má NFC vysílač odeslat (null = žádná otevřená parta, služba odpoví 6A82). */
    fun token(nowMs: Long): String? = current(nowMs)?.token
}
