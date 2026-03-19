package com.dharmaai.app.ui.chat

import android.content.Context
import android.view.LayoutInflater
import android.view.View
import android.view.ViewGroup
import androidx.media3.common.MediaItem
import androidx.media3.exoplayer.ExoPlayer
import androidx.recyclerview.widget.DiffUtil
import androidx.recyclerview.widget.ListAdapter
import androidx.recyclerview.widget.RecyclerView
import com.dharmaai.app.databinding.ItemMessageAssistantBinding
import com.dharmaai.app.databinding.ItemMessageUserBinding

private const val VIEW_USER = 0
private const val VIEW_ASSISTANT = 1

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

            // Audio play button
            if (msg.audioUrl != null) {
                binding.btnPlay.visibility = View.VISIBLE
                binding.btnPlay.setOnClickListener {
                    playAudio(binding.root.context, msg.audioUrl)
                }
            } else {
                binding.btnPlay.visibility = View.GONE
            }
        }

        private fun playAudio(context: Context, url: String) {
            exoPlayer?.release()
            exoPlayer = ExoPlayer.Builder(context).build().apply {
                setMediaItem(MediaItem.fromUri(url))
                prepare()
                play()
            }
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
