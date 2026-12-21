package cz.happytime.app.domain

/** Stav NFC telefonu pro obrazovky party: bez NFC se nabídne QR, u vypnutého NFC odkaz do nastavení. */
enum class NfcStatus {
    /** Telefon NFC nemá. */
    Unsupported,

    /** NFC je vypnuté v nastavení. */
    Disabled,

    /** NFC je zapnuté. */
    Ready;

    companion object {
        fun of(hasNfc: Boolean, enabled: Boolean): NfcStatus = when {
            !hasNfc -> Unsupported
            !enabled -> Disabled
            else -> Ready
        }
    }
}
