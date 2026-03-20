package com.dharmaai.app.ui.login

import android.os.Bundle
import android.view.LayoutInflater
import android.view.View
import android.view.ViewGroup
import android.widget.Toast
import androidx.fragment.app.Fragment
import androidx.fragment.app.viewModels
import androidx.lifecycle.lifecycleScope
import androidx.navigation.fragment.findNavController
import com.dharmaai.app.R
import com.dharmaai.app.databinding.FragmentLoginBinding
import com.dharmaai.app.ui.settings.SettingsDialog
import com.google.firebase.auth.FirebaseAuth
import com.google.firebase.auth.PhoneAuthCredential
import com.google.firebase.auth.PhoneAuthOptions
import com.google.firebase.auth.PhoneAuthProvider
import dagger.hilt.android.AndroidEntryPoint
import kotlinx.coroutines.launch
import java.util.concurrent.TimeUnit

@AndroidEntryPoint
class LoginFragment : Fragment() {

    private var _binding: FragmentLoginBinding? = null
    private val binding get() = _binding!!

    private val viewModel: LoginViewModel by viewModels()

    private var verificationId: String? = null
    private val auth = FirebaseAuth.getInstance()

    override fun onCreateView(inflater: LayoutInflater, container: ViewGroup?, savedInstanceState: Bundle?): View {
        _binding = FragmentLoginBinding.inflate(inflater, container, false)
        return binding.root
    }

    override fun onViewCreated(view: View, savedInstanceState: Bundle?) {
        super.onViewCreated(view, savedInstanceState)

        // If already logged in, skip to chat
        if (auth.currentUser != null) {
            findNavController().navigate(R.id.action_login_to_chat)
            return
        }

        binding.btnSettings.setOnClickListener {
            SettingsDialog().show(parentFragmentManager, "settings")
        }

        binding.btnSendOtp.setOnClickListener {
            val phone = binding.etPhone.text.toString().trim()
            if (phone.length < 10) {
                binding.etPhone.error = "Enter a valid phone number"
                return@setOnClickListener
            }
            sendOtp("+91$phone")
        }

        binding.btnVerifyOtp.setOnClickListener {
            val otp = binding.etOtp.text.toString().trim()
            val vid = verificationId
            if (otp.length != 6 || vid == null) {
                binding.etOtp.error = "Enter the 6-digit OTP"
                return@setOnClickListener
            }
            val credential = PhoneAuthProvider.getCredential(vid, otp)
            signIn(credential)
        }

        observeViewModel()
    }

    private fun sendOtp(phone: String) {
        binding.btnSendOtp.isEnabled = false
        binding.progressBar.visibility = View.VISIBLE

        val options = PhoneAuthOptions.newBuilder(auth)
            .setPhoneNumber(phone)
            .setTimeout(60L, TimeUnit.SECONDS)
            .setActivity(requireActivity())
            .setCallbacks(object : PhoneAuthProvider.OnVerificationStateChangedCallbacks() {
                override fun onVerificationCompleted(credential: PhoneAuthCredential) {
                    signIn(credential)
                }
                override fun onVerificationFailed(e: com.google.firebase.FirebaseException) {
                    binding.progressBar.visibility = View.GONE
                    binding.btnSendOtp.isEnabled = true
                    Toast.makeText(context, "OTP failed: ${e.message}", Toast.LENGTH_LONG).show()
                }
                override fun onCodeSent(vId: String, token: PhoneAuthProvider.ForceResendingToken) {
                    verificationId = vId
                    binding.progressBar.visibility = View.GONE
                    binding.otpGroup.visibility = View.VISIBLE
                    Toast.makeText(context, "OTP sent!", Toast.LENGTH_SHORT).show()
                }
            })
            .build()

        PhoneAuthProvider.verifyPhoneNumber(options)
    }

    private fun signIn(credential: PhoneAuthCredential) {
        binding.progressBar.visibility = View.VISIBLE
        auth.signInWithCredential(credential).addOnCompleteListener { task ->
            if (task.isSuccessful) {
                viewModel.onFirebaseSignIn(task.result?.user)
            } else {
                binding.progressBar.visibility = View.GONE
                Toast.makeText(context, "Sign in failed: ${task.exception?.message}", Toast.LENGTH_LONG).show()
            }
        }
    }

    private fun observeViewModel() {
        lifecycleScope.launch {
            viewModel.uiState.collect { state ->
                when (state) {
                    is LoginUiState.Success -> {
                        binding.progressBar.visibility = View.GONE
                        findNavController().navigate(R.id.action_login_to_chat)
                    }
                    is LoginUiState.Error -> {
                        binding.progressBar.visibility = View.GONE
                        Toast.makeText(context, state.message, Toast.LENGTH_LONG).show()
                    }
                    is LoginUiState.Loading -> {
                        binding.progressBar.visibility = View.VISIBLE
                    }
                    else -> {}
                }
            }
        }
    }

    override fun onDestroyView() {
        super.onDestroyView()
        _binding = null
    }
}
