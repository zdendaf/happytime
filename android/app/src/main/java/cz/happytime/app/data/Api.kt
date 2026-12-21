package cz.happytime.app.data

import com.jakewharton.retrofit2.converter.kotlinx.serialization.asConverterFactory
import cz.happytime.app.BuildConfig
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json
import okhttp3.Interceptor
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import retrofit2.Response
import retrofit2.Retrofit
import retrofit2.http.Body
import retrofit2.http.DELETE
import retrofit2.http.GET
import retrofit2.http.POST
import retrofit2.http.PUT
import retrofit2.http.Path
import retrofit2.http.Query
import java.util.concurrent.TimeUnit

// DTO podle api/openapi.yaml (ručně, drží se kontraktu; generování z OpenAPI zatím není zapojeno).

@Serializable
data class RegisterPlayerRequest(
    val deviceHash: String,
    val nickname: String,
    val tzOffset: Int,
    val timeZone: String? = null,
)

@Serializable
data class SetTimeZoneRequest(val timeZone: String)

@Serializable
data class RegisterPlayerResponse(val playerId: Long, val token: String, val shareId: String)

/** Tělo `POST /v1/catches`; `usageMinutes` je null, pokud hráč nepovolil přístup k využití telefonu. */
@Serializable
data class CreateCatchRequest(val usageMinutes: Int? = null)

@Serializable
data class CatchResult(
    val score: Int,
    val baseScore: Int,
    val usageMultiplier: Double,
    val luckyMinute: String,
    val pattern: String,
    val localDate: String,
    val receivedAtMs: Long,
    // Vrstvy 2.0 (aditivní, starý server je neposílá). `pattern` je text: kromě vzorů
    // minut může být i "personal" (osobní číslo) nebo "date" (datová minuta).
    val secondsMultiplier: Double = 1.0,
    val exactSecond: String? = null,
    val dayMultiplier: Double = 1.0,
    val dayReason: String? = null,
    val personalMultiplier: Double? = null,
    val slot: Int? = null,
    // Parta (2.2): zachycení je při vzniku vždy mimo partu; k partě se připojuje až po něm.
    val groupMultiplier: Double = 1.0,
    val partyId: Long? = null,
)

/** Člen party (přezdívky jsou veřejné i v žebříčku). */
@Serializable
data class PartyMember(val nickname: String, val founder: Boolean = false)

/** Stav party; `token` je jen v odpovědi na první založení (server si pamatuje jen jeho hash). */
@Serializable
data class Party(
    val partyId: Long,
    val token: String? = null,
    val minute: String,
    val open: Boolean = false,
    val joinUntilMs: Long,
    val members: List<PartyMember> = emptyList(),
    val multiplier: Double = 1.0,
)

@Serializable
data class CreatePartyRequest(val minute: String)

@Serializable
data class JoinPartyRequest(val token: String)

@Serializable
data class JoinPartyResult(
    val partyId: Long,
    val founder: String,
    val members: List<PartyMember> = emptyList(),
    val multiplier: Double,
    val score: Int,
    val myBonus: Int,
)

@Serializable
data class ServerTime(val serverTimeMs: Long)

/** Osobní číslo hráče: čas `HH:MM:SS` (místní čas hráče), náhodný od serveru, nebo [custom] zadaný hráčem. */
@Serializable
data class PlayerSlot(
    val slot: Int,
    val time: String,
    val sinceMs: Long,
    val multiplier: Double,
    val claimedToday: Boolean,
    /** Čas nastavil hráč ručně (starý server pole neposílá). */
    val custom: Boolean = false,
)

/** Tělo `PUT /v1/players/me/slots/{slot}`: čas dne `HH:MM` nebo `HH:MM:SS`, nic jiného. */
@Serializable
data class SetSlotRequest(val time: String)

/** Datová minuta dne; `pattern` je `date`, nebo vzor šťastné minuty (text, ne uzavřený výčet). */
@Serializable
data class DateMinute(val time: String, val pattern: String)

@Serializable
data class DateMinutes(val date: String, val minutes: List<DateMinute>)

@Serializable
data class PlayerSlots(val slots: List<PlayerSlot>, val rerollAvailable: Boolean)

/** Šťastný den roku (`date` je `YYYY-MM-DD`). */
@Serializable
data class LuckyDay(val date: String, val multiplier: Double, val reason: String)

@Serializable
data class LinkCode(val code: String, val expiresInSec: Int)

@Serializable
data class LinkDeviceRequest(val code: String, val deviceHash: String, val tzOffset: Int, val timeZone: String? = null)

@Serializable
data class LinkResult(val playerId: Long, val token: String, val shareId: String, val nickname: String)

/** Chyba z API; `retryAfterSec`, `penalty` a `freeMissesLeft` posílá server u `not_lucky_minute` a `cooldown`. */
@Serializable
data class ApiError(
    val code: String,
    val message: String,
    val retryAfterSec: Int? = null,
    val penalty: Int? = null,
    val freeMissesLeft: Int? = null,
)

interface HappyTimeApi {
    @POST("v1/players")
    suspend fun registerPlayer(@Body body: RegisterPlayerRequest): Response<RegisterPlayerResponse>

    @PUT("v1/players/me/timezone")
    suspend fun setTimeZone(@Body body: SetTimeZoneRequest): Response<Unit>

    /** Jednorázový 6místný kód pro přenos účtu na jiné zařízení (platí 5 minut). */
    @POST("v1/players/me/link-code")
    suspend fun createLinkCode(): Response<LinkCode>

    /** Bez přihlášení: výměnou za kód vydá tomuto zařízení token existujícího hráče. */
    @POST("v1/players/link")
    suspend fun linkDevice(@Body body: LinkDeviceRequest): Response<LinkResult>

    /** Server sám určí aktuální minutu hráče; klient posílá jen volitelný agregát používání telefonu. */
    @POST("v1/catches")
    suspend fun createCatch(@Body body: CreateCatchRequest): Response<CatchResult>

    /** Tři osobní čísla hráče (server je při prvním dotazu vylosuje). */
    @GET("v1/players/me/slots")
    suspend fun getSlots(): Response<PlayerSlots>

    /** Nové vylosování slotu (jedno za lokální den; jinak 429 `reroll_limit`). */
    @POST("v1/players/me/slots/{slot}/reroll")
    suspend fun rerollSlot(@Path("slot") slot: Int): Response<PlayerSlot>

    /** Ruční nastavení času slotu (jedna změna za lokální den, sdílená s novým vylosováním). */
    @PUT("v1/players/me/slots/{slot}")
    suspend fun setSlot(@Path("slot") slot: Int, @Body body: SetSlotRequest): Response<PlayerSlot>

    /** Datové minuty dne (`date` je `YYYY-MM-DD`; veřejné, cachovatelné). */
    @GET("v1/date-minutes")
    suspend fun getDateMinutes(@Query("date") date: String): Response<DateMinutes>

    /** Šťastné dny roku (veřejné, cachovatelné). */
    @GET("v1/lucky-days")
    suspend fun getLuckyDays(@Query("year") year: Int): Response<List<LuckyDay>>

    /** Založí partu k dnešnímu zachycení šťastné nebo datové minuty; kód je jen v první odpovědi (201). */
    @POST("v1/parties")
    suspend fun createParty(@Body body: CreatePartyRequest): Response<Party>

    /** Připojí k partě podle kódu přečteného z NFC nebo QR (bez předpony `ht1:`). */
    @POST("v1/parties/join")
    suspend fun joinParty(@Body body: JoinPartyRequest): Response<JoinPartyResult>

    /** Stav party (jen pro členy). */
    @GET("v1/parties/{id}")
    suspend fun getParty(@Path("id") id: Long): Response<Party>

    /** Čas serveru (bez přihlášení); slouží k přesnému odpočtu okna party. */
    @GET("v1/time")
    suspend fun getTime(): Response<ServerTime>

    /** Smaže účet a všechna data hráče (nevratné). */
    @DELETE("v1/players/me")
    suspend fun deletePlayer(): Response<Unit>
}

object ApiFactory {
    val json = Json { ignoreUnknownKeys = true; explicitNulls = false }

    /** [tokenProvider] se čte při každém požadavku, takže token získaný po registraci se použije hned. */
    fun create(tokenProvider: () -> String?): HappyTimeApi {
        val auth = Interceptor { chain ->
            val token = tokenProvider()
            val req = if (token != null) {
                chain.request().newBuilder().header("Authorization", "Bearer $token").build()
            } else chain.request()
            chain.proceed(req)
        }
        val client = OkHttpClient.Builder()
            .addInterceptor(auth)
            .connectTimeout(8, TimeUnit.SECONDS)
            .readTimeout(8, TimeUnit.SECONDS)
            .build()
        return Retrofit.Builder()
            .baseUrl(BuildConfig.API_BASE_URL)
            .client(client)
            .addConverterFactory(json.asConverterFactory("application/json".toMediaType()))
            .build()
            .create(HappyTimeApi::class.java)
    }
}
