package app.nexote

import android.content.Context
import android.os.SystemClock
import app.nexote.mobile.Mobile
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit

/** The one way into the Go engine, for the activity and the background sync alike. */
object Engine {
    // Re-reads the user CA certificates after a start (see start).
    private val caRefresh = Executors.newSingleThreadScheduledExecutor()
    private const val CA_REFRESH_DELAY_S = 3L

    /**
     * Blocking: points the engine at this app and starts it on [folder] (a no-op returning the
     * running port when it already serves that folder in this process). Returns the bound port.
     * [ifIdle] (background work): an engine already running in this process is left alone, even on
     * another folder, since the open page may have just switched it there. [step] hears how long
     * each part took (uptime ms), for the start-up timeline.
     */
    fun start(
        context: Context,
        prefs: AppPrefs,
        folder: String,
        port: Int = prefs.port,
        ifIdle: Boolean = false,
        step: (label: String, start: Long, end: Long) -> Unit = { _, _, _ -> },
    ): Int {
        var t = SystemClock.uptimeMillis()
        Mobile.setHost(EngineHost(context.applicationContext))
        step("Go runtime loaded, engine host set", t, SystemClock.uptimeMillis())
        t = SystemClock.uptimeMillis()
        // Reading Android's CA store takes about half a second: start with
        // the certificates the last start found and read them again a little
        // later, in case the user installed or removed one since (only the
        // sync with a paired server uses them).
        val cached = prefs.userCAs
        if (cached != null) {
            Mobile.setUserCAs(cached)
            caRefresh.schedule({ refreshUserCAs(prefs) }, CA_REFRESH_DELAY_S, TimeUnit.SECONDS)
        } else {
            refreshUserCAs(prefs)
        }
        step("User CA certificates set", t, SystemClock.uptimeMillis())
        t = SystemClock.uptimeMillis()
        val bound = if (ifIdle) {
            Mobile.startIfIdle(folder, port.toLong(), prefs.secret)
        } else {
            Mobile.start(folder, port.toLong(), prefs.secret)
        }.toInt()
        step("Go engine opens the folder and binds the port", t, SystemClock.uptimeMillis())
        prefs.keepFirstPort(bound)
        return bound
    }

    private fun refreshUserCAs(prefs: AppPrefs) {
        val pem = userCaPem()
        if (pem == prefs.userCAs) return
        prefs.userCAs = pem
        Mobile.setUserCAs(pem)
    }
}
