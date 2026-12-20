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
import retrofit2.http.POST
import retrofit2.http.PUT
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
)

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
