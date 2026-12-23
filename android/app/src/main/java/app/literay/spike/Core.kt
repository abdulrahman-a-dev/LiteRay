package app.literay.spike

import android.content.Context
import org.json.JSONArray
import org.json.JSONObject
import java.io.File

object Core {
    fun logFile(ctx: Context) = File(ctx.filesDir, "box.log")

    /** Full sing-box config for one server: Go facade builds it, then Android-only bits are added. Blocking. */
    fun buildConfig(ctx: Context, prefs: Prefs, link: String): String {
        val settings = JSONObject().put("data_dir", File(ctx.filesDir, "data").path).put("stack", prefs.stack)
            .apply { if (prefs.remoteDns.isNotEmpty()) put("remote_dns", prefs.remoteDns); if (prefs.directDns.isNotEmpty()) put("direct_dns", prefs.directDns) }
            .put("egypt_direct", false) // ponytail: needs a downloaded rule-set, not wired on Android yet
            .put("bypass_sites", JSONArray(prefs.sites))
        val conf = JSONObject(io.nekohasekai.mobile.Mobile.buildConfig(settings.toString(), link))
        val apps = prefs.apps
        if (apps.isNotEmpty()) {
            val ins = conf.getJSONArray("inbounds")
            for (i in 0 until ins.length()) ins.getJSONObject(i).takeIf { it.optString("type") == "tun" }
                ?.put(if (prefs.appsMode == "proxy_only") "include_package" else "exclude_package", JSONArray(apps.toList()))
        }
        logFile(ctx).delete()
        return conf.put("log", JSONObject().put("level", "warn").put("output", logFile(ctx).path).put("timestamp", true)).toString()
    }
}
