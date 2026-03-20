package com.dharmaai.app.data.api

import android.util.Log
import com.dharmaai.app.BuildConfig
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.receiveAsFlow
import okhttp3.*
import org.json.JSONObject

// ─── WebSocket Message Types ──────────────────────────────────────────────────

sealed class WsEvent {
    data class Status(val message: String) : WsEvent()
    data class TextChunk(val content: String) : WsEvent()
    data class TextComplete(val verseId: String, val messageId: String) : WsEvent()
    data class AudioReady(val url: String, val messageId: String) : WsEvent()
    data class Error(val message: String) : WsEvent()
    object Connected : WsEvent()
    object Disconnected : WsEvent()
}

// ─── WebSocket Client ─────────────────────────────────────────────────────────

class DharmaWebSocket(private val authToken: String, private val wsUrl: String = BuildConfig.WS_URL) {

    private val TAG = "DharmaWebSocket"

    private val client = OkHttpClient()
    private var webSocket: WebSocket? = null

    private val _events = Channel<WsEvent>(capacity = Channel.UNLIMITED)
    val events: Flow<WsEvent> = _events.receiveAsFlow()

    fun connect(sessionId: String? = null) {
        val url = buildString {
            append(wsUrl)
            if (sessionId != null) append("?session_id=$sessionId")
        }

        val request = Request.Builder()
            .url(url)
            .addHeader("Authorization", "Bearer $authToken")
            .build()

        webSocket = client.newWebSocket(request, object : WebSocketListener() {

            override fun onOpen(webSocket: WebSocket, response: Response) {
                Log.d(TAG, "WebSocket connected")
                _events.trySend(WsEvent.Connected)
            }

            override fun onMessage(webSocket: WebSocket, text: String) {
                Log.d(TAG, "WS message: $text")
                try {
                    val json = JSONObject(text)
                    val event = when (json.getString("type")) {
                        "status"        -> WsEvent.Status(json.optString("content"))
                        "text_chunk"    -> WsEvent.TextChunk(json.optString("content"))
                        "text_complete" -> WsEvent.TextComplete(
                            json.optString("verse_id"),
                            json.optString("message_id")
                        )
                        "audio_ready"   -> WsEvent.AudioReady(
                            json.optString("url"),
                            json.optString("message_id")
                        )
                        "error"         -> WsEvent.Error(json.optString("error"))
                        else            -> null
                    }
                    event?.let { _events.trySend(it) }
                } catch (e: Exception) {
                    Log.e(TAG, "Parse error", e)
                }
            }

            override fun onFailure(webSocket: WebSocket, t: Throwable, response: Response?) {
                Log.e(TAG, "WS failure", t)
                _events.trySend(WsEvent.Error(t.message ?: "Connection failed"))
                _events.trySend(WsEvent.Disconnected)
            }

            override fun onClosed(webSocket: WebSocket, code: Int, reason: String) {
                Log.d(TAG, "WS closed: $code $reason")
                _events.trySend(WsEvent.Disconnected)
            }
        })
    }

    fun sendMessage(content: String, language: String) {
        val json = JSONObject().apply {
            put("type", "message")
            put("content", content)
            put("language", language)
        }
        webSocket?.send(json.toString())
    }

    fun sendPing() {
        val json = JSONObject().apply { put("type", "ping") }
        webSocket?.send(json.toString())
    }

    fun disconnect() {
        webSocket?.close(1000, "User navigated away")
        webSocket = null
    }
}
