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
import com.google.firebase.auth.FirebaseAuth
import dagger.hilt.android.lifecycle.HiltViewModel
import kotlinx.coroutines.flow.MutableStateFlow
import okhttp3.MediaType.Companion.toMediaTypeOrNull
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import java.io.File
import javax.inject.Inject

// ─── Chat Message Model ───────────────────────────────────────────────────────

data class ChatMessage(
    val id: String = java.util.UUID.randomUUID().toString(),
    val role: String, // "user" or "assistant"
    val text: String = "",
    val verseId: String? = null,
    val audioUrl: String? = null,
    val isStreaming: Boolean = false
)

// ─── ViewModel ────────────────────────────────────────────────────────────────

@HiltViewModel
class ChatViewModel @Inject constructor() : ViewModel() {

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

    fun connect() {
        val user = auth.currentUser ?: return
        user.getIdToken(false).addOnSuccessListener { result ->
            val token = result.token ?: return@addOnSuccessListener
            wsClient = DharmaWebSocket(token).also { ws ->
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
                    ChatRequest(message = text, language = userLanguage)
                )
                val msgId = streamingMessageId ?: return@launch
                _messages.value = _messages.value.map { msg ->
                    if (msg.id == msgId) msg.copy(
                        text = response.text,
                        verseId = response.verse_id,
                        audioUrl = response.audio_url ?: response.audio_base64,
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
                
                val reqFile = okhttp3.RequestBody.create("audio/*".toMediaTypeOrNull(), audioFile)
                val body = okhttp3.MultipartBody.Part.createFormData("audio", audioFile.name, reqFile)
                val langReq = okhttp3.RequestBody.create("text/plain".toMediaTypeOrNull(), userLanguage)
                
                Log.d(TAG, "Sending voice via STT API...")
                val response = ApiClient.api.sendVoiceMessage(
                    "Bearer $token",
                    body,
                    langReq
                )
                
                val transcript = response.transcript
                Log.d(TAG, "STT Result: $transcript")
                
                if (transcript.isNotBlank()) {
                    sendMessage(transcript)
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
            if (msg.id == id) msg.copy(verseId = verseId, isStreaming = false)
            else msg
        }
        streamingMessageId = null
    }

    private fun updateAudioUrl(messageId: String, url: String) {
        // Find and update the message with matching server messageId
        _messages.value = _messages.value.map { msg ->
            if (msg.verseId != null && msg.audioUrl == null && !msg.isStreaming)
                msg.copy(audioUrl = url)
            else msg
        }
    }

    private fun addErrorMessage(text: String) {
        val errMsg = ChatMessage(role = "assistant", text = "⚠️ $text")
        _messages.value = _messages.value
            .filter { it.id != streamingMessageId } // remove streaming placeholder
            .plus(errMsg)
        streamingMessageId = null
    }
}
