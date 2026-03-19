package com.dharmaai.app.ui.login

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.dharmaai.app.data.api.ApiClient
import com.dharmaai.app.data.api.VerifyRequest
import com.google.firebase.auth.FirebaseUser
import dagger.hilt.android.lifecycle.HiltViewModel
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.launch
import javax.inject.Inject

sealed class LoginUiState {
    object Idle : LoginUiState()
    object Loading : LoginUiState()
    data class Success(val userId: String) : LoginUiState()
    data class Error(val message: String) : LoginUiState()
}

@HiltViewModel
class LoginViewModel @Inject constructor() : ViewModel() {

    private val _uiState = MutableStateFlow<LoginUiState>(LoginUiState.Idle)
    val uiState: StateFlow<LoginUiState> = _uiState

    fun onFirebaseSignIn(user: FirebaseUser?) {
        if (user == null) {
            _uiState.value = LoginUiState.Error("Sign in failed")
            return
        }

        _uiState.value = LoginUiState.Loading

        viewModelScope.launch {
            try {
                val idToken = user.getIdToken(false).result?.token ?: ""
                val response = ApiClient.api.verifyToken(VerifyRequest(idToken))
                // Store userId for later use
                _uiState.value = LoginUiState.Success(response.user_id)
            } catch (e: Exception) {
                _uiState.value = LoginUiState.Error(e.message ?: "Authentication failed")
            }
        }
    }
}
