package com.dharmaai.app.ui.chat

import android.content.Context
import android.net.Uri
import android.util.Base64
import android.util.Log
import android.view.LayoutInflater
import android.view.View
import android.view.ViewGroup
import android.widget.Toast
import androidx.media3.common.MediaItem
import androidx.media3.exoplayer.ExoPlayer
import androidx.recyclerview.widget.DiffUtil
import androidx.recyclerview.widget.ListAdapter
import androidx.recyclerview.widget.RecyclerView
import com.dharmaai.app.databinding.ItemMessageAssistantBinding
import com.dharmaai.app.databinding.ItemMessageUserBinding
import java.io.File

private const val VIEW_USER = 0
private const val VIEW_ASSISTANT = 1
private const val AUDIO_TAG = "ChatAdapter"

class ChatAdapter(
    private val onPlayAudio: (String) -> Unit
) : ListAdapter<ChatMessage, RecyclerView.ViewHolder>(DiffCallback()) {

    override fun getItemViewType(position: Int) =
        if (getItem(position).role == "user") VIEW_USER else VIEW_ASSISTANT

    override fun onCreateViewHolder(parent: ViewGroup, viewType: Int): RecyclerView.ViewHolder {
        val inflater = LayoutInflater.from(parent.context)
        return when (viewType) {
            VIEW_USER -> UserVH(ItemMessageUserBinding.inflate(inflater, parent, false))
            else -> AssistantVH(ItemMessageAssistantBinding.inflate(inflater, parent, false))
        }
    }

    override fun onBindViewHolder(holder: RecyclerView.ViewHolder, position: Int) {
        val msg = getItem(position)
        when (holder) {
            is UserVH -> holder.bind(msg)
            is AssistantVH -> holder.bind(msg, onPlayAudio)
        }
    }

    // ─── User ViewHolder ──────────────────────────────────────────────────────
    class UserVH(private val binding: ItemMessageUserBinding) : RecyclerView.ViewHolder(binding.root) {
        fun bind(msg: ChatMessage) {
            binding.tvMessage.text = msg.text
        }
    }

    // ─── Assistant ViewHolder ─────────────────────────────────────────────────
    class AssistantVH(private val binding: ItemMessageAssistantBinding) : RecyclerView.ViewHolder(binding.root) {
        private var exoPlayer: ExoPlayer? = null

        fun bind(msg: ChatMessage, onPlayAudio: (String) -> Unit) {
            binding.tvMessage.text = msg.text

            // Streaming indicator
            binding.typingIndicator.visibility = if (msg.isStreaming && msg.text.isEmpty()) View.VISIBLE else View.GONE

            // Verse badge
            if (msg.verseId != null) {
                binding.tvVerseId.visibility = View.VISIBLE
                binding.tvVerseId.text = msg.verseId
            } else {
                binding.tvVerseId.visibility = View.GONE
            }

            // Audio control state.
            if (msg.isStreaming) {
                binding.btnPlay.visibility = View.GONE
                return
            }

            binding.btnPlay.visibility = View.VISIBLE
            if (!msg.audioUrl.isNullOrBlank()) {
                binding.btnPlay.text = "▶ PLAY"
                binding.btnPlay.isEnabled = true
                binding.btnPlay.alpha = 1.0f
                binding.btnPlay.setOnClickListener {
                    val audio = msg.audioUrl
                    if (audio.isNullOrBlank()) {
                        Toast.makeText(binding.root.context, "Audio is not ready yet", Toast.LENGTH_SHORT).show()
                        return@setOnClickListener
                    }
                    onPlayAudio(audio)
                    playAudio(binding.root.context, audio)
                }
            } else {
                binding.btnPlay.text = "AUDIO N/A"
                binding.btnPlay.isEnabled = false
                binding.btnPlay.alpha = 0.7f
                binding.btnPlay.setOnClickListener(null)
            }
        }

        private fun playAudio(context: Context, url: String) {
            try {
                val uri = resolvePlayableUri(context, url)
                exoPlayer?.release()
                exoPlayer = ExoPlayer.Builder(context).build().apply {
                    setMediaItem(MediaItem.fromUri(uri))
                    prepare()
                    playWhenReady = true
                    play()
                }
            } catch (e: Exception) {
                Log.e(AUDIO_TAG, "Audio playback failed", e)
                Toast.makeText(context, "Audio playback failed", Toast.LENGTH_SHORT).show()
            }
        }

        private fun resolvePlayableUri(context: Context, audio: String): Uri {
            val trimmed = audio.trim()
            if (
                trimmed.startsWith("http://") ||
                trimmed.startsWith("https://") ||
                trimmed.startsWith("file://") ||
                trimmed.startsWith("content://")
            ) {
                return Uri.parse(trimmed)
            }

            val base64Data = if (trimmed.startsWith("data:audio")) {
                trimmed.substringAfter("base64,", "")
            } else {
                trimmed
            }

            if (base64Data.isBlank()) {
                throw IllegalArgumentException("Empty audio payload")
            }

            val decoded = Base64.decode(base64Data, Base64.DEFAULT)
            val outFile = File(context.cacheDir, "tts_${System.currentTimeMillis()}.wav")
            outFile.writeBytes(decoded)
            return Uri.fromFile(outFile)
        }

        fun releasePlayer() {
            exoPlayer?.release()
            exoPlayer = null
        }
    }

    class DiffCallback : DiffUtil.ItemCallback<ChatMessage>() {
        override fun areItemsTheSame(a: ChatMessage, b: ChatMessage) = a.id == b.id
        override fun areContentsTheSame(a: ChatMessage, b: ChatMessage) = a == b
    }
}
