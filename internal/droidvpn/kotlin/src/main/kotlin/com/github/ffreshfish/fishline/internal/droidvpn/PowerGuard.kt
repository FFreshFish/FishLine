package com.github.ffreshfish.fishline.internal.droidvpn

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.os.Build
import android.os.Handler
import android.os.Looper
import android.os.PowerManager

/**
 * PowerGuard observes Android Doze (device idle) state and manages FishLine's
 * smart auto-stop timer so mobile VPN residency stays battery-friendly with
 * minimal permissions and zero background data collection.
 */
internal class PowerGuard(
    private val context: Context,
    private val onIdlePause: () -> Unit,
    private val onIdleResume: () -> Unit,
    private val onSmartAutoStop: () -> Unit,
) {
    private val handler = Handler(Looper.getMainLooper())
    private var autoStopMs: Long = 0L
    private var registered = false

    private val stopTask = Runnable { onSmartAutoStop() }

    private val receiver = object : BroadcastReceiver() {
        override fun onReceive(ctx: Context, intent: Intent) {
            when (intent.action) {
                PowerManager.ACTION_DEVICE_IDLE_MODE_CHANGED -> {
                    if (isDeviceIdle(ctx)) {
                        onIdlePause()
                        scheduleAutoStop()
                    } else {
                        cancelAutoStop()
                        onIdleResume()
                    }
                }
                Intent.ACTION_SCREEN_OFF -> scheduleAutoStop()
                Intent.ACTION_SCREEN_ON -> cancelAutoStop()
            }
        }
    }

    fun start(autoStopMinutes: Int) {
        autoStopMs = if (autoStopMinutes > 0) autoStopMinutes * 60_000L else 0L
        if (registered) return
        val filter = IntentFilter().apply {
            addAction(Intent.ACTION_SCREEN_OFF)
            addAction(Intent.ACTION_SCREEN_ON)
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.M) {
                addAction(PowerManager.ACTION_DEVICE_IDLE_MODE_CHANGED)
            }
        }
        context.registerReceiver(receiver, filter)
        registered = true
    }

    fun stop() {
        cancelAutoStop()
        if (!registered) return
        runCatching { context.unregisterReceiver(receiver) }
        registered = false
    }

    private fun scheduleAutoStop() {
        cancelAutoStop()
        if (autoStopMs > 0L) {
            handler.postDelayed(stopTask, autoStopMs)
        }
    }

    private fun cancelAutoStop() {
        handler.removeCallbacks(stopTask)
    }

    private fun isDeviceIdle(ctx: Context): Boolean {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.M) return false
        val pm = ctx.getSystemService(Context.POWER_SERVICE) as? PowerManager ?: return false
        return pm.isDeviceIdleMode
    }
}
