package cz.happytime.app.data

import cz.happytime.app.domain.DeviceZone
import java.io.IOException
import java.security.MessageDigest
import java.util.TimeZone

sealed interface Outcome<out T> {
    data class Ok<T>(val value: T) : Outcome<T>
    /** [code] je strojový kód z API (např. outside_window) nebo "network" / "unknown". */
    data class Fail(
        val code: String,
        val message: String? = null,
        /** Za kolik sekund lze znovu klepnout (cooldown); null/0 = hned. */
        val retryAfterSec: Int? = null,
        /** Body odečtené za chybné klepnutí. */
        val penalty: Int? = null,
        /** Kolik chyb zdarma dnes zbývá. */
        val freeMissesLeft: Int? = null,
    ) : Outcome<Nothing>
}

class Repository(private val api: HappyTimeApi, private val prefs: Prefs) {

    /** A-1: registrace; deviceHash = SHA-256(deviceId), tzOffset = aktuální offset zařízení. */
    suspend fun register(nickname: String, deviceId: String): Outcome<RegisterPlayerResponse> {
        val tz = TimeZone.getDefault().getOffset(System.currentTimeMillis()) / 60_000
        val zone = DeviceZone.ianaOrNull()
        val res = call {
            api.registerPlayer(RegisterPlayerRequest(sha256Hex("happytime:$deviceId"), nickname, tz, zone))
        }
        if (res is Outcome.Ok) {
            prefs.zoneName = zone
            prefs.token = res.value.token
            prefs.shareId = res.value.shareId
            prefs.nickname = nickname
            prefs.tzOffsetMin = tz
        }
        return res
    }

    /** Vytvoří propojovací kód pro přenos účtu na jiné zařízení. */
    suspend fun createLinkCode(): Outcome<LinkCode> = call { api.createLinkCode() }

    /** Napojí toto zařízení na existující účet podle kódu ze starého zařízení. */
    suspend fun link(code: String, deviceId: String): Outcome<LinkResult> {
        val tz = TimeZone.getDefault().getOffset(System.currentTimeMillis()) / 60_000
        val zone = DeviceZone.ianaOrNull()
        val res = call {
            api.linkDevice(LinkDeviceRequest(code, sha256Hex("happytime:$deviceId"), tz, zone))
        }
        if (res is Outcome.Ok) {
            prefs.zoneName = zone
            prefs.token = res.value.token
            prefs.shareId = res.value.shareId
            prefs.nickname = res.value.nickname
            prefs.tzOffsetMin = tz
        }
        return res
    }

    /**
     * Oznámí serveru aktuální IANA zónu zařízení, pokud se liší od té, kterou server zná.
     * Server povoluje změnu jednou za 24 h (429 rate_limited); do úspěchu pro něj platí zóna,
     * kterou zná, a podle ní se počítá, jaká je u hráče minuta.
     */
    suspend fun syncTimeZone(): Outcome<Unit> {
        val device = DeviceZone.ianaOrNull() ?: return Outcome.Ok(Unit)
        if (device == prefs.zoneName) return Outcome.Ok(Unit)
        val res = callNoBody { api.setTimeZone(SetTimeZoneRequest(device)) }
        if (res is Outcome.Ok) prefs.zoneName = device
        return res
    }

    /** Klepnutí hráče: server rozhodne, jestli je právě šťastná minuta, a vrátí body nebo chybu (`not_lucky_minute`). */
    suspend fun catchNow(usageMinutes: Int?): Outcome<CatchResult> =
        call { api.createCatch(CreateCatchRequest(usageMinutes)) }

    /** Osobní čísla hráče. */
    suspend fun slots(): Outcome<PlayerSlots> = call { api.getSlots() }

    /** Nové vylosování jednoho slotu. */
    suspend fun reroll(slot: Int): Outcome<PlayerSlot> = call { api.rerollSlot(slot) }

    /** Ruční nastavení času slotu (`time` je `HH:MM` nebo `HH:MM:SS`). */
    suspend fun setSlot(slot: Int, time: String): Outcome<PlayerSlot> = call { api.setSlot(slot, SetSlotRequest(time)) }

    /** Datové minuty lokálního data `YYYY-MM-DD`; drží se v paměti (pro dané datum jsou stálé). */
    suspend fun dateMinutes(date: String): Outcome<DateMinutes> {
        dateMinutesCache[date]?.let { return Outcome.Ok(it) }
        val res = call { api.getDateMinutes(date) }
        if (res is Outcome.Ok) dateMinutesCache[date] = res.value
        return res
    }

    /** Šťastné dny roku; výsledek se drží v paměti (seznam se mění nejvýš s nasazením serveru). */
    suspend fun luckyDays(year: Int): Outcome<List<LuckyDay>> {
        luckyDaysCache[year]?.let { return Outcome.Ok(it) }
        val res = call { api.getLuckyDays(year) }
        if (res is Outcome.Ok) luckyDaysCache[year] = res.value
        return res
    }

    /** Založí partu k zachycení minuty [minute] (`HH:MM`). */
    suspend fun createParty(minute: String): Outcome<Party> = call { api.createParty(CreatePartyRequest(minute)) }

    /** Připojí k partě podle [token] (bez předpony `ht1:`). */
    suspend fun joinParty(token: String): Outcome<JoinPartyResult> = call { api.joinParty(JoinPartyRequest(token)) }

    /** Stav party pro člena. */
    suspend fun party(id: Long): Outcome<Party> = call { api.getParty(id) }

    /**
     * Rozdíl „čas serveru − čas zařízení“ v ms (z `GET /v1/time`); při chybě 0. Slouží k odpočtu okna party,
     * aby nezáleželo na tom, jestli má telefon správné hodiny.
     */
    suspend fun serverOffsetMs(): Long {
        val before = System.currentTimeMillis()
        val res = call { api.getTime() }
        val after = System.currentTimeMillis()
        return if (res is Outcome.Ok) res.value.serverTimeMs - (before + after) / 2 else 0L
    }

    /** Smaže účet na serveru; po úspěchu zapomene účet i na tomto zařízení. */
    suspend fun deleteAccount(): Outcome<Unit> {
        val res = callNoBody { api.deletePlayer() }
        if (res is Outcome.Ok) prefs.clear()
        return res
    }

    private val luckyDaysCache = mutableMapOf<Int, List<LuckyDay>>()
    private val dateMinutesCache = mutableMapOf<String, DateMinutes>()

    private suspend fun callNoBody(block: suspend () -> retrofit2.Response<Unit>): Outcome<Unit> = try {
        val r = block()
        if (r.isSuccessful) {
            Outcome.Ok(Unit)
        } else {
            val err = r.errorBody()?.string()?.let {
                runCatching { ApiFactory.json.decodeFromString(ApiError.serializer(), it) }.getOrNull()
            }
            Outcome.Fail(err?.code ?: "unknown", err?.message)
        }
    } catch (e: IOException) {
        Outcome.Fail("network", e.message)
    }

    private suspend fun <T> call(block: suspend () -> retrofit2.Response<T>): Outcome<T> = try {
        val r = block()
        val body = r.body()
        if (r.isSuccessful && body != null) {
            Outcome.Ok(body)
        } else {
            val err = r.errorBody()?.string()?.let {
                runCatching { ApiFactory.json.decodeFromString(ApiError.serializer(), it) }.getOrNull()
            }
            Outcome.Fail(err?.code ?: "unknown", err?.message, err?.retryAfterSec, err?.penalty, err?.freeMissesLeft)
        }
    } catch (e: IOException) {
        Outcome.Fail("network", e.message)
    }

    companion object {
        fun sha256Hex(s: String): String =
            MessageDigest.getInstance("SHA-256").digest(s.toByteArray()).joinToString("") { "%02x".format(it) }
    }
}
