package app.literay.spike

import org.json.JSONArray
import org.json.JSONObject
import java.io.File
import java.time.LocalDate

/** Per-server, per-day traffic: {serverId: {"yyyy-MM-dd": [up, down]}}. */
class UsageStore(private val file: File) {
    private val o: JSONObject = try {
        if (file.exists()) JSONObject(file.readText()) else JSONObject()
    } catch (_: Exception) { JSONObject() }

    private var lastSaved = 0L
    private var dirty = false

    @Synchronized fun add(id: String, up: Long, down: Long) {
        if (up <= 0 && down <= 0) return
        val s = o.optJSONObject(id) ?: JSONObject().also { o.put(id, it) }
        val d = LocalDate.now().toString()
        val a = s.optJSONArray(d)
        val nu = (a?.optLong(0) ?: 0L) + up.coerceAtLeast(0L)
        val nd = (a?.optLong(1) ?: 0L) + down.coerceAtLeast(0L)
        s.put(d, JSONArray().put(nu).put(nd))

        if (System.currentTimeMillis() - lastSaved >= 5000L) writeNow() else dirty = true
    }

    /** [up, down] for [daysAgo] days back (0 = today). */
    @Synchronized fun day(id: String, daysAgo: Long): Pair<Long, Long> =
        o.optJSONObject(id)?.optJSONArray(LocalDate.now().minusDays(daysAgo).toString())?.let {
            it.optLong(0) to it.optLong(1)
        } ?: (0L to 0L)

    @Synchronized fun total(id: String, days: Long): Long =
        if (days <= 0) 0L else (0 until days).sumOf { d -> day(id, d).let { it.first + it.second } }

    @Synchronized fun total(id: String): Long = allTime(id)

    @Synchronized fun ids(): List<String> = o.keys().asSequence().toList()

    private fun allTime(id: String): Long {
        val s = o.optJSONObject(id) ?: return 0L
        var sum = 0L
        val keys = s.keys()
        while (keys.hasNext()) {
            val a = s.optJSONArray(keys.next()) ?: continue
            sum += a.optLong(0) + a.optLong(1)
        }
        return sum
    }

    @Synchronized fun reset(id: String) {
        o.remove(id)
        writeNow()
    }

    @Synchronized fun flush() {
        if (dirty) writeNow()
    }

    private fun writeNow() {
        try {
            file.writeText(o.toString())
            dirty = false
            lastSaved = System.currentTimeMillis()
        } catch (_: Exception) {
            dirty = true
        }
    }
}
