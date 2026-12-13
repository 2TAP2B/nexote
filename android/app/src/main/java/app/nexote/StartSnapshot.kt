package app.nexote

import android.app.Activity
import android.content.Context
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.graphics.Rect
import android.os.Handler
import android.os.Looper
import android.view.PixelCopy
import android.view.View
import java.io.File
import java.util.concurrent.Executor

/**
 * A picture of the page, shown at the next start in place of the loading
 * screen until the page is ready, so the app looks there at once (like the
 * screenshots Android's recent-apps list shows). Kept in the app's private
 * cache folder; it only ever shows what this phone showed before.
 */
internal object StartSnapshot {
    private const val FILE = "start-snapshot.webp"
    private const val QUALITY = 85

    private fun file(context: Context) = File(context.cacheDir, FILE)

    /** Decodes the saved picture; null when there is none (or it is unreadable). Off the main thread. */
    fun load(context: Context): Bitmap? {
        val f = file(context)
        if (!f.isFile) return null
        return runCatching { BitmapFactory.decodeFile(f.path) }.getOrNull()
    }

    fun clear(context: Context) {
        file(context).delete()
    }

    /**
     * Copies what [view] shows on screen (the WebView's area of the window)
     * and saves it on [io]. Does nothing when the view isn't laid out.
     */
    fun capture(activity: Activity, view: View, io: Executor) {
        if (view.width == 0 || view.height == 0 || !view.isAttachedToWindow) return
        val location = IntArray(2)
        view.getLocationInWindow(location)
        val rect = Rect(location[0], location[1], location[0] + view.width, location[1] + view.height)
        val bitmap = Bitmap.createBitmap(view.width, view.height, Bitmap.Config.ARGB_8888)
        val context = activity.applicationContext
        try {
            PixelCopy.request(activity.window, rect, bitmap, { result ->
                if (result != PixelCopy.SUCCESS) {
                    bitmap.recycle()
                    return@request
                }
                io.execute {
                    val target = file(context)
                    val tmp = File(target.path + ".tmp")
                    val ok = runCatching {
                        tmp.outputStream().use { out ->
                            @Suppress("DEPRECATION")
                            val format = if (android.os.Build.VERSION.SDK_INT >= 30) Bitmap.CompressFormat.WEBP_LOSSY else Bitmap.CompressFormat.WEBP
                            bitmap.compress(format, QUALITY, out)
                        }
                    }.getOrDefault(false)
                    bitmap.recycle()
                    if (ok) tmp.renameTo(target) else tmp.delete()
                }
            }, Handler(Looper.getMainLooper()))
        } catch (e: IllegalArgumentException) {
            // The window has no surface any more (it is going away).
            bitmap.recycle()
        }
    }
}
