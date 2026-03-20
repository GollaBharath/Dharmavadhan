package com.dharmaai.app.ui.chat

import android.util.Log
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import androidx.media3.common.MediaItem
import androidx.media3.exoplayer.ExoPlayer
import com.dharmaai.app.data.api.ApiClient
import com.dharmaai.app.data.api.ChatRequest
import com.dharmaai.app.data.api.DharmaWebSocket
import com.dharmaai.app.data.api.WsEvent
import com.dharmaai.app.data.PreferencesManager
import com.google.firebase.auth.FirebaseAuth
import dagger.hilt.android.lifecycle.HiltViewModel
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import okhttp3.MediaType.Companion.toMediaTypeOrNull
import okhttp3.RequestBody.Companion.asRequestBody
import okhttp3.RequestBody.Companion.toRequestBody
import java.io.File
import javax.inject.Inject

// ─── Chat Message Model ───────────────────────────────────────────────────────

data class ChatMessage(
    val id: String = java.util.UUID.randomUUID().toString(),
    val role: String, // "user" or "assistant"
    val text: String = "",
    val verseId: String? = null,
    val serverMessageId: String? = null,
    val audioUrl: String? = null,
    val isStreaming: Boolean = false
)

// ─── ViewModel ────────────────────────────────────────────────────────────────

@HiltViewModel
class ChatViewModel @Inject constructor(
    private val prefsManager: PreferencesManager
) : ViewModel() {

    private val TAG = "ChatViewModel"

    private val auth = FirebaseAuth.getInstance()
    private var wsClient: DharmaWebSocket? = null
    private var userLanguage = "en" // loaded from preferences

    private val _messages = MutableStateFlow<List<ChatMessage>>(emptyList())
    val messages: StateFlow<List<ChatMessage>> = _messages.asStateFlow()

    private val _statusText = MutableStateFlow("")
    val statusText: StateFlow<String> = _statusText.asStateFlow()

    private val _isLoading = MutableStateFlow(false)
    val isLoading: StateFlow<Boolean> = _isLoading.asStateFlow()

    // Current streaming assistant message ID
    private var streamingMessageId: String? = null
    private var activeSessionId: String? = null

    fun connect() {
        val user = auth.currentUser ?: return
        user.getIdToken(false).addOnSuccessListener { result ->
            val token = result.token ?: return@addOnSuccessListener
            wsClient = DharmaWebSocket(token, prefsManager.wsUrl).also { ws ->
                ws.connect()
                viewModelScope.launch { observeWebSocket(ws) }
            }
        }
    }

    private suspend fun observeWebSocket(ws: DharmaWebSocket) {
        ws.events.collect { event ->
            when (event) {
                is WsEvent.Connected -> {
                    Log.d(TAG, "Connected")
                    _statusText.value = ""
                }
                is WsEvent.Status -> {
                    _statusText.value = event.message
                    _isLoading.value = true
                }
                is WsEvent.TextChunk -> {
                    _statusText.value = ""
                    appendTextChunk(event.content)
                }
                is WsEvent.TextComplete -> {
                    _isLoading.value = false
                    _statusText.value = ""
                    completeStreamingMessage(event.verseId, event.messageId)
                }
                is WsEvent.AudioReady -> {
                    updateAudioUrl(event.messageId, event.url)
                }
                is WsEvent.Error -> {
                    _isLoading.value = false
                    _statusText.value = ""
                    addErrorMessage(event.message)
                }
                is WsEvent.Disconnected -> {
                    Log.d(TAG, "Disconnected")
                }
            }
        }
    }

    fun sendMessage(text: String) {
        if (_isLoading.value) return

        // Add user message
        val userMsg = ChatMessage(role = "user", text = text)
        _messages.value = _messages.value + userMsg

        // Start streaming assistant placeholder
        val assistantMsg = ChatMessage(role = "assistant", text = "", isStreaming = true)
        streamingMessageId = assistantMsg.id
        _messages.value = _messages.value + assistantMsg

        _isLoading.value = true

        // Send via WebSocket if connected, else fallback to REST
        if (wsClient != null) {
            wsClient?.sendMessage(text, userLanguage)
        } else {
            sendViaRest(text)
        }
    }

    private fun sendViaRest(text: String) {
        viewModelScope.launch {
            try {
                val user = auth.currentUser ?: return@launch
                val token = user.getIdToken(false).result?.token ?: return@launch
                val response = ApiClient.api.sendMessage(
                    "Bearer $token",
                    ChatRequest(message = text, session_id = activeSessionId, language = userLanguage)
                )
                activeSessionId = response.session_id
                val msgId = streamingMessageId ?: return@launch
                _messages.value = _messages.value.map { msg ->
                    if (msg.id == msgId) msg.copy(
                        text = response.text,
                        verseId = response.verse_id,
                        serverMessageId = response.message_id,
                        audioUrl = sanitizeAudioPayload(response.audio_url, response.audio_base64),
                        isStreaming = false
                    ) else msg
                }
            } catch (e: Exception) {
                addErrorMessage(e.message ?: "Request failed")
            } finally {
                _isLoading.value = false
            }
        }
    }

    fun sendVoiceMessage(audioFile: File) {
        if (_isLoading.value) return
        _isLoading.value = true
        _statusText.value = "Listening..."
        
        viewModelScope.launch {
            try {
                val user = auth.currentUser ?: return@launch
                val token = user.getIdToken(false).result?.token ?: return@launch
                
                val reqFile = audioFile.asRequestBody("audio/*".toMediaTypeOrNull())
                val body = okhttp3.MultipartBody.Part.createFormData("audio", audioFile.name, reqFile)
                val langReq = toSarvamLanguageCode(userLanguage)
                    .toRequestBody("text/plain".toMediaTypeOrNull())
                val sessionReq = activeSessionId
                    ?.toRequestBody("text/plain".toMediaTypeOrNull())
                
                Log.d(TAG, "Sending voice via STT API...")
                val response = ApiClient.api.sendVoiceMessage(
                    "Bearer $token",
                    body,
                    langReq,
                    sessionReq
                )

                activeSessionId = response.session_id
                val transcript = response.transcript.trim()
                Log.d(TAG, "STT Result: $transcript")

                if (transcript.isNotBlank()) {
                    _statusText.value = ""
                    val userMsg = ChatMessage(role = "user", text = transcript)
                    val assistantMsg = ChatMessage(
                        role = "assistant",
                        text = response.text,
                        verseId = response.verse_id,
                        serverMessageId = response.message_id,
                        audioUrl = sanitizeAudioPayload(response.audio_url, response.audio_base64),
                        isStreaming = false
                    )
                    _messages.value = _messages.value + userMsg + assistantMsg
                } else {
                    addErrorMessage("Could not understand audio")
                }
            } catch (e: Exception) {
                Log.e(TAG, "STT Failed", e)
                addErrorMessage(e.message ?: "Voice transcription failed")
            } finally {
                _isLoading.value = false
            }
        }
    }

    fun playAudio(url: String) {
        // ExoPlayer playback — handled in adapter via context
        Log.d(TAG, "Play audio: $url")
    }

    fun disconnect() {
        wsClient?.disconnect()
        wsClient = null
    }

    // ─── Message State Helpers ────────────────────────────────────────────────

    private fun appendTextChunk(chunk: String) {
        val id = streamingMessageId ?: return
        _messages.value = _messages.value.map { msg ->
            if (msg.id == id) msg.copy(text = msg.text + chunk, isStreaming = true)
            else msg
        }
    }

    private fun completeStreamingMessage(verseId: String, serverId: String) {
        val id = streamingMessageId ?: return
        _messages.value = _messages.value.map { msg ->
            if (msg.id == id) msg.copy(verseId = verseId, serverMessageId = serverId, isStreaming = false)
            else msg
        }
        streamingMessageId = null
    }

    private fun updateAudioUrl(messageId: String, url: String) {
        if (url.isBlank()) return

        var updated = false
        _messages.value = _messages.value.map { msg ->
            if (msg.serverMessageId == messageId) {
                updated = true
                msg.copy(audioUrl = url)
            } else {
                msg
            }
        }

        // Fallback for dev flows where server does not send a stable message ID.
        if (!updated) {
            val lastIdx = _messages.value.indexOfLast { it.role == "assistant" && !it.isStreaming }
            if (lastIdx >= 0) {
                val mutable = _messages.value.toMutableList()
                mutable[lastIdx] = mutable[lastIdx].copy(audioUrl = url)
                _messages.value = mutable
            }
        }
    }

    private fun toSarvamLanguageCode(language: String): String {
        return when (language.lowercase()) {
            "hi", "hi-in" -> "hi-IN"
            "te", "te-in" -> "te-IN"
            "ta", "ta-in" -> "ta-IN"
            "kn", "kn-in" -> "kn-IN"
            "ml", "ml-in" -> "ml-IN"
            "bn", "bn-in" -> "bn-IN"
            "gu", "gu-in" -> "gu-IN"
            "mr", "mr-in" -> "mr-IN"
            "pa", "pa-in" -> "pa-IN"
            "or", "od", "or-in", "od-in" -> "od-IN"
            "en", "en-in" -> "en-IN"
            else -> "en-IN"
        }
    }

    private fun sanitizeAudioPayload(audioUrl: String?, audioBase64: String?): String? {
        if (!audioUrl.isNullOrBlank()) return audioUrl
        if (!audioBase64.isNullOrBlank()) return audioBase64
        return null
    }

    private fun addErrorMessage(text: String) {
        val errMsg = ChatMessage(role = "assistant", text = "⚠️ $text")
        _messages.value = _messages.value
            .filter { it.id != streamingMessageId } // remove streaming placeholder
            .plus(errMsg)
        streamingMessageId = null
    }
}
