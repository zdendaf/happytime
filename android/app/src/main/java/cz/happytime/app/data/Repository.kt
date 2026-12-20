package cz.happytime.app.data

import cz.happytime.app.domain.DeviceZone
import cz.happytime.app.domain.Schedule
import java.io.IOException
import java.security.MessageDigest
import java.util.TimeZone

sealed interface Outcome<out T> {
    data class Ok<T>(val value: T) : Outcome<T>
    /** [code] je strojový kód z API (např. outside_window) nebo "network" / "unknown". */
    data class Fail(val code: String, val message: String? = null) : Outcome<Nothing>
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

    /**
     * Oznámí serveru aktuální IANA zónu zařízení, pokud se liší od té, kterou server zná.
     * Server povoluje změnu jednou za 24 h (429 rate_limited); do úspěchu se alarmy dál plánují
     * podle zóny, kterou server zná, takže zůstávají ve shodě s jeho oknem.
     */
    suspend fun syncTimeZone(): Outcome<Unit> {
        val device = DeviceZone.ianaOrNull() ?: return Outcome.Ok(Unit)
        if (device == prefs.zoneName) return Outcome.Ok(Unit)
        val res = callNoBody { api.setTimeZone(SetTimeZoneRequest(device)) }
        if (res is Outcome.Ok) prefs.zoneName = device
        return res
    }

    /** A-2: offset vůči serverovému času z jednoho měření. */
    suspend fun syncTime(): Outcome<Long> {
        val before = System.currentTimeMillis()
        val res = call { api.getTime() }
        val after = System.currentTimeMillis()
        if (res is Outcome.Ok) {
            val offset = Schedule.clockOffsetMs(before, after, res.value.serverTimeMs)
            prefs.clockOffsetMs = offset
            return Outcome.Ok(offset)
        }
        return res as Outcome.Fail
    }

    suspend fun refreshLuckyMinutes(): Outcome<List<String>> {
        val res = call { api.listLuckyMinutes() }
        if (res is Outcome.Ok) {
            val minutes = res.value.items.map { it.minute }
            prefs.luckyMinutes = minutes
            return Outcome.Ok(minutes)
        }
        return res as Outcome.Fail
    }

    suspend fun catchMinute(minute: String, usageMinutes: Int?): Outcome<CatchResult> =
        call { api.createCatch(CreateCatchRequest(minute, usageMinutes)) }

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
            Outcome.Fail(err?.code ?: "unknown", err?.message)
        }
    } catch (e: IOException) {
        Outcome.Fail("network", e.message)
    }

    companion object {
        fun sha256Hex(s: String): String =
            MessageDigest.getInstance("SHA-256").digest(s.toByteArray()).joinToString("") { "%02x".format(it) }
    }
}
