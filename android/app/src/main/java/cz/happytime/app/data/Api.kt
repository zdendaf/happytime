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
import retrofit2.http.GET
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

@Serializable
data class ServerTime(val serverTimeMs: Long)

@Serializable
data class LuckyMinute(val minute: String, val pattern: String)

@Serializable
data class LuckyMinutes(val items: List<LuckyMinute>)

@Serializable
data class CreateCatchRequest(val luckyMinute: String, val usageMinutes: Int? = null)

@Serializable
data class CatchResult(val score: Int, val luckyMinute: String, val localDate: String, val receivedAtMs: Long)

@Serializable
data class ApiError(val code: String, val message: String)

interface HappyTimeApi {
    @POST("v1/players")
    suspend fun registerPlayer(@Body body: RegisterPlayerRequest): Response<RegisterPlayerResponse>

    @PUT("v1/players/me/timezone")
    suspend fun setTimeZone(@Body body: SetTimeZoneRequest): Response<Unit>

    @GET("v1/time")
    suspend fun getTime(): Response<ServerTime>

    @GET("v1/lucky-minutes")
    suspend fun listLuckyMinutes(): Response<LuckyMinutes>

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
