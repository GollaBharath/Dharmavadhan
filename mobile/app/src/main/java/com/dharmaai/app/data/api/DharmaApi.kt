package com.dharmaai.app.data.api

import com.dharmaai.app.BuildConfig
import okhttp3.OkHttpClient
import okhttp3.logging.HttpLoggingInterceptor
import retrofit2.Retrofit
import retrofit2.converter.gson.GsonConverterFactory
import retrofit2.http.Body
import retrofit2.http.GET
import retrofit2.http.Header
import retrofit2.http.POST
import retrofit2.http.Part
import retrofit2.http.Multipart
import okhttp3.MultipartBody
import okhttp3.RequestBody
import java.util.concurrent.TimeUnit

// ─── Data Models ─────────────────────────────────────────────────────────────

data class VerifyRequest(val id_token: String)
data class VerifyResponse(
    val user_id: String,
    val firebase_uid: String,
    val phone: String?,
    val preferred_language: String,
    val is_new: Boolean
)

data class ChatRequest(
    val message: String,
    val session_id: String? = null,
    val language: String = "en"
)

data class ChatResponse(
    val session_id: String,
    val message_id: String,
    val text: String,
    val verse_id: String?,
    val audio_url: String?,
    val audio_base64: String?,
    val source: String?,
    val sanskrit: String?,
    val latency_ms: Long
)

data class LanguageRequest(val language: String)
data class Session(val id: String, val created_at: String, val last_active: String)
data class VoiceResponse(
    val session_id: String,
    val message_id: String,
    val transcript: String,
    val text: String,
    val verse_id: String?,
    val audio_url: String?,
    val audio_base64: String?,
    val source: String?,
    val sanskrit: String?,
    val latency_ms: Long
)

// ─── API Interface ────────────────────────────────────────────────────────────

interface DharmaApi {

    @POST("auth/verify")
    suspend fun verifyToken(@Body request: VerifyRequest): VerifyResponse

    @POST("auth/language")
    suspend fun updateLanguage(
        @Header("Authorization") token: String,
        @Body request: LanguageRequest
    ): Map<String, String>

    @POST("api/chat/message")
    suspend fun sendMessage(
        @Header("Authorization") token: String,
        @Body request: ChatRequest
    ): ChatResponse

    @Multipart
    @POST("api/chat/voice")
    suspend fun sendVoiceMessage(
        @Header("Authorization") token: String,
        @Part audio: MultipartBody.Part,
        @Part("language") language: RequestBody,
        @Part("session_id") sessionId: RequestBody?
    ): VoiceResponse

    @GET("api/sessions")
    suspend fun getSessions(@Header("Authorization") token: String): List<Session>

    @GET("health")
    suspend fun health(): Map<String, String>
}

// ─── Retrofit Factory ─────────────────────────────────────────────────────────

object ApiClient {
    private var baseUrl: String = BuildConfig.BACKEND_URL

    private val loggingInterceptor = HttpLoggingInterceptor().apply {
        level = HttpLoggingInterceptor.Level.BODY
    }

    private val okhttp = OkHttpClient.Builder()
        .addInterceptor(loggingInterceptor)
        .connectTimeout(30, TimeUnit.SECONDS)
        .readTimeout(60, TimeUnit.SECONDS)
        .writeTimeout(30, TimeUnit.SECONDS)
        .build()

    fun setBaseUrl(url: String) {
        baseUrl = url
    }

    val api: DharmaApi
        get() = Retrofit.Builder()
            .baseUrl("$baseUrl/")
            .client(okhttp)
            .addConverterFactory(GsonConverterFactory.create())
            .build()
            .create(DharmaApi::class.java)
}
