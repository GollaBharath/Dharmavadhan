package com.dharmaai.app

import android.app.Application
import android.app.NotificationChannel
import android.app.NotificationManager
import android.os.Build
import com.dharmaai.app.data.PreferencesManager
import com.dharmaai.app.data.api.ApiClient
import dagger.hilt.android.HiltAndroidApp
import javax.inject.Inject

@HiltAndroidApp
class DharmaApplication : Application() {

    @Inject
    lateinit var prefsManager: PreferencesManager

    override fun onCreate() {
        super.onCreate()

        // Initialize API base URL from preferences
        ApiClient.setBaseUrl(prefsManager.backendUrl)

        setupNotificationChannels()
        setupPostHog()
    }

    private fun setupNotificationChannels() {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            val dailyChannel = NotificationChannel(
                "dharma_daily",
                "Daily Verse",
                NotificationManager.IMPORTANCE_DEFAULT
            ).apply {
                description = "Your daily verse from the sacred texts"
            }
            val nm = getSystemService(NotificationManager::class.java)
            nm.createNotificationChannel(dailyChannel)
        }
    }

    private fun setupPostHog() {
        // Analytics setup disabled for now to unblock build
    }
}
