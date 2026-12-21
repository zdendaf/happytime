package cz.happytime.app.domain

import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class NfcApduTest {
    private fun hex(s: String) = s.chunked(2).map { it.toInt(16).toByte() }.toByteArray()
    private fun ByteArray.hex() = joinToString("") { "%02X".format(it) }

    @Test
    fun selectCommandIsIso7816SelectByName() {
        assertEquals("00A4040008" + NfcApdu.AID_HEX, NfcApdu.selectCommand().hex())
        assertEquals("F048415050595449", NfcApdu.AID.hex())
    }

    @Test
    fun recognisesOnlyOurSelect() {
        data class Case(val name: String, val cmd: String?, val want: Boolean)
        listOf(
            Case("select aid", "00A4040008F048415050595449", true),
            Case("select aid with Le", "00A4040008F04841505059544900", true),
            Case("other aid", "00A4040008F048415050595400", false),
            Case("select by id", "00A4000C02E103", false),
            Case("too short", "00A40400", false),
            Case("trailing garbage", "00A4040008F04841505059544901", false),
            Case("null", null, false),
        ).forEach { c ->
            assertEquals(c.name, c.want, NfcApdu.isSelectAid(c.cmd?.let(::hex)))
        }
    }

    @Test
    fun respondsWithTokenAndStatusOk() {
        val r = NfcApdu.respond(NfcApdu.selectCommand(), "abcDEF-_123")
        assertEquals("ht1:abcDEF-_123", String(r, 0, r.size - 2, Charsets.UTF_8))
        assertEquals("9000", r.copyOfRange(r.size - 2, r.size).hex())
    }

    @Test
    fun respondsNotFoundWithoutOfferOrForOtherCommand() {
        assertEquals("6A82", NfcApdu.respond(NfcApdu.selectCommand(), null).hex())
        assertEquals("6A82", NfcApdu.respond(hex("00A4040008F048415050595400"), "abcDEF-_123").hex())
        assertEquals("6A82", NfcApdu.respond(null, "abcDEF-_123").hex())
    }

    @Test
    fun readerParsesResponseAndRoundTrips() {
        val token = "abcDEF-_123"
        val resp = NfcApdu.respond(NfcApdu.selectCommand(), token)
        assertEquals(token, PartyCode.parse(NfcApdu.parseResponse(resp)))
        assertNull(NfcApdu.parseResponse(hex("6A82")))
        assertNull(NfcApdu.parseResponse(hex("90")))
        assertNull(NfcApdu.parseResponse(null))
        assertArrayEquals(ByteArray(0), NfcApdu.parseResponse(hex("9000"))!!.toByteArray())
    }

    @Test
    fun partyCodeParsing() {
        data class Case(val text: String?, val want: String?)
        listOf(
            Case("ht1:abcDEF-_123", "abcDEF-_123"),
            Case("  ht1:abcDEF-_123\n", "abcDEF-_123"),
            Case("ht1:short", null),
            Case("ht1:abcDEF-_1234", null),
            Case("ht2:abcDEF-_123", null),
            Case("https://example.com", null),
            Case("abcDEF-_123", null),
            Case("ht1:abcDEF +123", null),
            Case(null, null),
        ).forEach { assertEquals(it.text, it.want, PartyCode.parse(it.text)) }
        assertTrue(PartyCode.format("abcDEF-_123").startsWith("ht1:"))
    }

    @Test
    fun nfcStatus() {
        assertEquals(NfcStatus.Unsupported, NfcStatus.of(false, false))
        assertEquals(NfcStatus.Unsupported, NfcStatus.of(false, true))
        assertEquals(NfcStatus.Disabled, NfcStatus.of(true, false))
        assertEquals(NfcStatus.Ready, NfcStatus.of(true, true))
    }

    @Test
    fun offerExpires() {
        PartyOfferHolder.set(PartyOffer(1, "11:11", "abcDEF-_123", 1000))
        assertEquals("abcDEF-_123", PartyOfferHolder.token(1000))
        assertNull(PartyOfferHolder.token(1001))
        PartyOfferHolder.set(PartyOffer(1, "11:11", "abcDEF-_123", 5000))
        PartyOfferHolder.clear()
        assertFalse(PartyOfferHolder.current(0) != null)
    }
}
