package com.dharmaai.app.ui.chat

import android.Manifest
import android.content.pm.PackageManager
import android.media.MediaRecorder
import android.os.Bundle
import android.util.Log
import android.view.LayoutInflater
import android.view.View
import android.view.ViewGroup
import android.widget.Toast
import androidx.activity.result.contract.ActivityResultContracts
import androidx.core.content.ContextCompat
import androidx.fragment.app.Fragment
import androidx.fragment.app.viewModels
import androidx.lifecycle.lifecycleScope
import androidx.recyclerview.widget.LinearLayoutManager
import com.dharmaai.app.databinding.FragmentChatBinding
import com.dharmaai.app.ui.settings.SettingsDialog
import dagger.hilt.android.AndroidEntryPoint
import kotlinx.coroutines.launch
import java.io.File

@AndroidEntryPoint
class ChatFragment : Fragment() {

    private var _binding: FragmentChatBinding? = null
    private val binding get() = _binding!!

    private val viewModel: ChatViewModel by viewModels()
    private lateinit var adapter: ChatAdapter

    private var mediaRecorder: MediaRecorder? = null
    private var isRecording = false
    private var audioFile: File? = null
    private val tag = "ChatFragment"

    private val micPermissionLauncher = registerForActivityResult(
        ActivityResultContracts.RequestPermission()
    ) { granted ->
        if (granted) startRecording()
        else Toast.makeText(context, "Microphone permission needed for voice input", Toast.LENGTH_SHORT).show()
    }

    override fun onCreateView(inflater: LayoutInflater, container: ViewGroup?, savedInstanceState: Bundle?): View {
        _binding = FragmentChatBinding.inflate(inflater, container, false)
        return binding.root
    }

    override fun onViewCreated(view: View, savedInstanceState: Bundle?) {
        super.onViewCreated(view, savedInstanceState)

        setupRecyclerView()
        setupInputControls()
        setupToolbar()
        observeViewModel()

        viewModel.connect()
    }

    private fun setupToolbar() {
        binding.btnSettings.setOnClickListener {
            SettingsDialog().show(parentFragmentManager, "settings")
        }
    }

    private fun setupRecyclerView() {
        adapter = ChatAdapter { audioUrl ->
            viewModel.playAudio(audioUrl)
        }
        binding.rvMessages.apply {
            layoutManager = LinearLayoutManager(context).apply { stackFromEnd = true }
            adapter = this@ChatFragment.adapter
        }
    }

    private fun setupInputControls() {
        // Send button
        binding.btnSend.setOnClickListener {
            val text = binding.etMessage.text.toString().trim()
            if (text.isNotEmpty()) {
                viewModel.sendMessage(text)
                binding.etMessage.setText("")
            }
        }

        binding.btnMic.setOnClickListener {
            if (isRecording) {
                stopRecordingAndSend()
            } else {
                if (ContextCompat.checkSelfPermission(requireContext(), Manifest.permission.RECORD_AUDIO)
                    == PackageManager.PERMISSION_GRANTED
                ) {
                    startRecording()
                } else {
                    micPermissionLauncher.launch(Manifest.permission.RECORD_AUDIO)
                }
            }
        }
    }

    private fun startRecording() {
        try {
            audioFile = File(requireContext().cacheDir, "voice_input.m4a")
            mediaRecorder = MediaRecorder().apply {
                setAudioSource(MediaRecorder.AudioSource.MIC)
                setOutputFormat(MediaRecorder.OutputFormat.MPEG_4)
                setAudioEncoder(MediaRecorder.AudioEncoder.AAC)
                setOutputFile(audioFile?.absolutePath)
                prepare()
                start()
            }
            isRecording = true
            binding.btnMic.setImageResource(android.R.drawable.ic_media_pause)
            binding.recordingIndicator.visibility = View.VISIBLE
            Toast.makeText(context, "Recording... tap mic again to send", Toast.LENGTH_SHORT).show()
        } catch (e: Exception) {
            Log.e(tag, "Failed to start recording", e)
            mediaRecorder?.release()
            mediaRecorder = null
            isRecording = false
            Toast.makeText(context, "Could not start recording", Toast.LENGTH_SHORT).show()
        }
    }

    private fun stopRecordingAndSend() {
        try {
            mediaRecorder?.stop()
        } catch (e: RuntimeException) {
            Log.w(tag, "Recording stop failed (likely too short)", e)
            Toast.makeText(context, "Recording too short. Try again.", Toast.LENGTH_SHORT).show()
            audioFile?.delete()
        } finally {
            mediaRecorder?.release()
        }
        mediaRecorder = null
        isRecording = false
        binding.btnMic.setImageResource(android.R.drawable.ic_btn_speak_now)
        binding.recordingIndicator.visibility = View.GONE

        audioFile?.let { file ->
            if (file.exists() && file.length() > 0) {
                viewModel.sendVoiceMessage(file)
            }
        }
    }

    private fun observeViewModel() {
        lifecycleScope.launch {
            viewModel.messages.collect { messages ->
                adapter.submitList(messages.toList())
                if (messages.isNotEmpty()) {
                    binding.rvMessages.scrollToPosition(messages.size - 1)
                }
            }
        }

        lifecycleScope.launch {
            viewModel.statusText.collect { status ->
                if (status.isNotEmpty()) {
                    binding.tvStatus.visibility = View.VISIBLE
                    binding.tvStatus.text = status
                } else {
                    binding.tvStatus.visibility = View.GONE
                }
            }
        }

        lifecycleScope.launch {
            viewModel.isLoading.collect { loading ->
                binding.btnSend.isEnabled = !loading
                binding.progressTyping.visibility = if (loading) View.VISIBLE else View.GONE
            }
        }
    }

    override fun onDestroyView() {
        super.onDestroyView()
        viewModel.disconnect()
        _binding = null
    }
}
