package com.dharmaai.app.data

import android.content.Context
import android.content.SharedPreferences
import dagger.hilt.android.qualifiers.ApplicationContext
import javax.inject.Inject
import javax.inject.Singleton

@Singleton
class PreferencesManager @Inject constructor(
    @ApplicationContext context: Context
) {
    private val prefs: SharedPreferences = context.getSharedPreferences(
        "dharma_prefs",
        Context.MODE_PRIVATE
    )

    companion object {
        private const val KEY_BACKEND_URL = "backend_url"
        private const val KEY_WS_URL = "ws_url"
        private const val DEFAULT_BACKEND_URL = "http://10.0.2.2:8080"
        private const val DEFAULT_WS_URL = "ws://10.0.2.2:8080/ws/chat"
    }

    var backendUrl: String
        get() = prefs.getString(KEY_BACKEND_URL, DEFAULT_BACKEND_URL) ?: DEFAULT_BACKEND_URL
        set(value) = prefs.edit().putString(KEY_BACKEND_URL, value).apply()

    var wsUrl: String
        get() = prefs.getString(KEY_WS_URL, DEFAULT_WS_URL) ?: DEFAULT_WS_URL
        set(value) = prefs.edit().putString(KEY_WS_URL, value).apply()

    fun isBackendUrlCustom(): Boolean {
        return prefs.contains(KEY_BACKEND_URL)
    }

    fun resetToDefaults() {
        prefs.edit()
            .remove(KEY_BACKEND_URL)
            .remove(KEY_WS_URL)
            .apply()
    }
}
