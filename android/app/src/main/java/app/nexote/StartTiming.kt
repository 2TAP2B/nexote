package app.nexote

import android.os.SystemClock
import android.util.Log
import org.json.JSONArray
import org.json.JSONObject

/**
 * Stopwatch for one start of the app, from the process start (cold) or the
 * activity's creation (warm) to the page's "ready": the native steps plus
 * what the page reports about itself (HTML, scripts, API requests, first
 * paint), as one timeline in ms from the start. Logged under the `Nexote`
 * tag and kept, so Settings › About can show the last start.
 *
 * Times are SystemClock.uptimeMillis(); the page's are relative to its
 * performance.timeOrigin (wall clock) and mapped over when they arrive.
 */
internal class StartTiming(private val cold: Boolean, private val t0: Long) {
    private data class Span(val label: String, val start: Long, val end: Long)

    private val spans = mutableListOf<Span>()
    private val open = mutableMapOf<String, Long>()

    fun begin(label: String) {
        open[label] = SystemClock.uptimeMillis()
    }

    fun end(label: String) {
        val start = open.remove(label) ?: return
        spans += Span(label, start, SystemClock.uptimeMillis())
    }

    fun span(label: String, start: Long, end: Long) {
        spans += Span(label, start, end)
    }

    fun point(label: String, at: Long = SystemClock.uptimeMillis()) {
        spans += Span(label, at, at)
    }

    /** The page's own timeline: {"origin": epoch ms, "spans": [{label, start, end}]}. */
    fun addPage(timing: JSONObject?) {
        val origin = timing?.optDouble("origin", Double.NaN) ?: return
        val list = timing.optJSONArray("spans") ?: return
        if (origin.isNaN()) return
        // Uptime of the page's time origin: now in uptime minus how long ago it was.
        val base = SystemClock.uptimeMillis() - (System.currentTimeMillis() - origin)
        for (i in 0 until list.length()) {
            val s = list.optJSONObject(i) ?: continue
            val label = s.optString("label").takeIf { it.isNotEmpty() } ?: continue
            val start = s.optDouble("start", Double.NaN)
            val end = s.optDouble("end", start)
            if (start.isNaN() || end.isNaN()) continue
            spans += Span(label, (base + start).toLong(), (base + end).toLong())
        }
    }

    /** Ends the stopwatch at [ready]: logs the timeline and returns it as JSON. */
    fun finish(ready: Long = SystemClock.uptimeMillis()): JSONObject {
        point("Ready: notes on screen", ready)
        val total = ready - t0
        val ordered = spans.sortedWith(compareBy({ it.start }, { it.end }))
        val json = JSONArray()
        val log = StringBuilder("start (${if (cold) "cold" else "warm"}): $total ms")
        for (s in ordered) {
            val start = s.start - t0
            val end = s.end - t0
            json.put(JSONObject().put("label", s.label).put("start", start).put("end", end))
            log.append(String.format("\n  %5d–%5d %5s  %s", start, end, if (end > start) "${end - start}" else "", s.label))
        }
        Log.i(TAG, log.toString())
        return JSONObject()
            .put("cold", cold)
            .put("at", System.currentTimeMillis())
            .put("total", total)
            .put("spans", json)
    }

    private companion object {
        const val TAG = "Nexote"
    }
}
