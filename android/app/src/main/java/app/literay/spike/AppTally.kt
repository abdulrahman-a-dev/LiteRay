package app.literay.spike

import android.content.Context
import android.content.Intent
import android.net.TrafficStats

/** Per-app traffic while connected, via TrafficStats (device-wide per app, no permission). Only apps routed through the VPN per the Apps rules. */
class AppTally(private val ctx: Context, private val store: UsageStore) {
    private val last = HashMap<Int, LongArray>() // uid -> [rx, tx] at last poll
    private var key = ""
    private var targets: List<Pair<Int, String>> = emptyList() // uid to package

    fun poll(mode: String, apps: Set<String>) {
        val k = mode + apps.sorted().joinToString()
        if (k != key) { // routing rules changed: rebuild targets, re-baseline
            key = k; last.clear()
            val pm = ctx.packageManager
            val launchers = pm.queryIntentActivities(Intent(Intent.ACTION_MAIN).addCategory(Intent.CATEGORY_LAUNCHER), 0)
                .mapNotNull { it.activityInfo?.packageName }.distinct().filter { it != ctx.packageName }
            targets = launchers.filter { (it in apps) == (mode == "proxy_only") }
                .mapNotNull { pkg -> runCatching { pm.getApplicationInfo(pkg, 0).uid to pkg }.getOrNull() }
                .distinctBy { it.first }
                .filter { TrafficStats.getUidRxBytes(it.first) >= 0 } // Android 7+ reports other UIDs as UNSUPPORTED: drop them once, not every poll
        }
        for ((uid, pkg) in targets) {
            val rx = TrafficStats.getUidRxBytes(uid); val tx = TrafficStats.getUidTxBytes(uid)
            if (rx < 0 || tx < 0) continue // unsupported on this device
            val prev = last.put(uid, longArrayOf(rx, tx))
            if (prev != null && (rx > prev[0] || tx > prev[1])) store.add("app:$pkg", tx - prev[1], rx - prev[0])
        }
    }
}

/** Per-app 30-day totals for the By app tab, biggest first. */
fun appRows(ctx: Context, store: UsageStore): List<AppUsage> = store.ids()
    .filter { it.startsWith("app:") }
    .map { id ->
        val pkg = id.removePrefix("app:")
        val label = runCatching { ctx.packageManager.getApplicationLabel(ctx.packageManager.getApplicationInfo(pkg, 0)).toString() }.getOrDefault(pkg)
        AppUsage(label, pkg, store.total(id, 30))
    }
    .filter { it.bytes > 0 }
    .sortedByDescending { it.bytes }
