package com.dharmaai.app

import android.app.Application
import android.app.NotificationChannel
import android.app.NotificationManager
import android.os.Build
import dagger.hilt.android.HiltAndroidApp

@HiltAndroidApp
class DharmaApplication : Application() {

    override fun onCreate() {
        super.onCreate()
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
