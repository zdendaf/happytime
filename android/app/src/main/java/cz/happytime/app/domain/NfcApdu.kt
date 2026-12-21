package cz.happytime.app.domain

/**
 * APDU výměny kódu party přes NFC (SPEC-2.2.md §10.1). Vysílač (HostApduService) odpoví na `SELECT AID`
 * tělem `ht1:<token>` a stavem 9000, jinak 6A82. Čtečka pošle `SELECT AID` a odpověď rozebere.
 * Čisté funkce bez Androidu, aby šly testovat na JVM.
 */
object NfcApdu {
    /** Vlastní (proprietární, začíná F0) AID aplikace: F0 'H' 'A' 'P' 'P' 'Y' 'T' 'I'. */
    val AID: ByteArray = byteArrayOf(0xF0.toByte(), 0x48, 0x41, 0x50, 0x50, 0x59, 0x54, 0x49)
    const val AID_HEX = "F048415050595449"

    private val SW_OK = byteArrayOf(0x90.toByte(), 0x00)
    private val SW_NOT_FOUND = byteArrayOf(0x6A, 0x82.toByte())

    private val SELECT_HEADER = byteArrayOf(0x00, 0xA4.toByte(), 0x04, 0x00, AID.size.toByte())

    /** Příkaz `00A4040008<AID>`, který posílá čtečka. */
    fun selectCommand(): ByteArray = SELECT_HEADER + AID

    /** Je [command] příkazem `SELECT` našeho AID? Povolen je i koncový bajt Le (00), který čtečky přidávají. */
    fun isSelectAid(command: ByteArray?): Boolean {
        if (command == null) return false
        val full = SELECT_HEADER.size + AID.size
        if (command.size != full && !(command.size == full + 1 && command[full] == 0x00.toByte())) return false
        return command.copyOfRange(0, SELECT_HEADER.size).contentEquals(SELECT_HEADER) &&
            command.copyOfRange(SELECT_HEADER.size, full).contentEquals(AID)
    }

    /** Odpověď vysílače: `ht1:<token>` + 9000 na SELECT AID, jinak (i bez otevřené party) 6A82. */
    fun respond(command: ByteArray?, token: String?): ByteArray {
        if (token == null || !isSelectAid(command)) return SW_NOT_FOUND.copyOf()
        return PartyCode.format(token).toByteArray(Charsets.UTF_8) + SW_OK
    }

    /** Z odpovědi čtečka vezme text před stavovým slovem 9000; u jiného stavu nebo krátké odpovědi null. */
    fun parseResponse(response: ByteArray?): String? {
        if (response == null || response.size < SW_OK.size) return null
        val bodyEnd = response.size - SW_OK.size
        if (response[bodyEnd] != SW_OK[0] || response[bodyEnd + 1] != SW_OK[1]) return null
        return String(response, 0, bodyEnd, Charsets.UTF_8)
    }
}
