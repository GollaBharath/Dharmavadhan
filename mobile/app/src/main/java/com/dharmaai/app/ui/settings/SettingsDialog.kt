package com.dharmaai.app.ui.settings

import android.app.AlertDialog
import android.app.Dialog
import android.os.Bundle
import android.view.LayoutInflater
import androidx.fragment.app.DialogFragment
import com.dharmaai.app.data.PreferencesManager
import com.dharmaai.app.databinding.DialogSettingsBinding
import dagger.hilt.android.AndroidEntryPoint
import javax.inject.Inject

@AndroidEntryPoint
class SettingsDialog : DialogFragment() {

    @Inject
    lateinit var prefsManager: PreferencesManager

    private var _binding: DialogSettingsBinding? = null
    private val binding get() = _binding!!

    override fun onCreateDialog(savedInstanceState: Bundle?): Dialog {
        _binding = DialogSettingsBinding.inflate(LayoutInflater.from(requireContext()))

        // Set current values
        binding.etBackendUrl.setText(prefsManager.backendUrl)
        binding.etWsUrl.setText(prefsManager.wsUrl)

        return AlertDialog.Builder(requireContext())
            .setTitle("Backend Settings")
            .setView(binding.root)
            .setPositiveButton("Save") { _, _ ->
                saveSettings()
            }
            .setNegativeButton("Cancel", null)
            .setNeutralButton("Reset to Default") { _, _ ->
                resetToDefaults()
            }
            .create()
    }

    private fun saveSettings() {
        val backendUrl = binding.etBackendUrl.text.toString().trim()
        val wsUrl = binding.etWsUrl.text.toString().trim()

        if (backendUrl.isNotEmpty()) {
            prefsManager.backendUrl = backendUrl
        }
        if (wsUrl.isNotEmpty()) {
            prefsManager.wsUrl = wsUrl
        }

        // Show restart notice
        AlertDialog.Builder(requireContext())
            .setTitle("Settings Saved")
            .setMessage("Please restart the app for changes to take effect.")
            .setPositiveButton("OK") { _, _ ->
                requireActivity().finish()
            }
            .show()
    }

    private fun resetToDefaults() {
        prefsManager.resetToDefaults()
        AlertDialog.Builder(requireContext())
            .setTitle("Reset Complete")
            .setMessage("Settings reset to defaults. Please restart the app.")
            .setPositiveButton("OK") { _, _ ->
                requireActivity().finish()
            }
            .show()
    }

    override fun onDestroyView() {
        super.onDestroyView()
        _binding = null
    }
}
