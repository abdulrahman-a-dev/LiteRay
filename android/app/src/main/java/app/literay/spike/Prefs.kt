package app.literay.spike

import android.content.Context
import org.json.JSONArray

/** App settings shared by the Apps, Websites and Settings screens and read by the VPN service. */
class Prefs(ctx: Context) {
    private val sp = ctx.getSharedPreferences("literay", Context.MODE_PRIVATE)

    /** "bypass": listed apps go direct, the rest use the VPN. "proxy_only": only listed apps use the VPN. (Same names as the Windows app.) */
    var appsMode: String
        get() = sp.getString("apps_mode", "bypass") ?: "bypass"
        set(v) { sp.edit().putString("apps_mode", v).apply() }

    /** Android package names. */
    var apps: Set<String>
        get() = sp.getStringSet("apps", emptySet()) ?: emptySet()
        set(v) { sp.edit().putStringSet("apps", v).apply() }

    /** Domain suffixes that bypass the VPN, lowercase, no scheme or path. */
    var sites: List<String>
        get() = try { JSONArray(sp.getString("sites", "[]")).let { a -> (0 until a.length()).map { a.getString(it) } } } catch (_: Exception) { emptyList() }
        set(v) { sp.edit().putString("sites", JSONArray(v).toString()).apply() }

    /** Link of the server chosen on the Servers tab. */
    var selected: String
        get() = sp.getString("selected", "") ?: ""
        set(v) { sp.edit().putString("selected", v).apply() }

    /** 0 system, 1 light, 2 dark. */
    var theme: Int
        get() = sp.getInt("theme", 0)
        set(v) { sp.edit().putInt("theme", v).apply() }

    /** "gvisor", "system" or "mixed" (same names as the Windows app). */
    var stack: String
        get() = sp.getString("stack", "gvisor") ?: "gvisor"
        set(v) { sp.edit().putString("stack", v).apply() }

    /** Empty means the facade default. */
    var remoteDns: String
        get() = sp.getString("remote_dns", "") ?: ""
        set(v) { sp.edit().putString("remote_dns", v.trim()).apply() }

    var directDns: String
        get() = sp.getString("direct_dns", "") ?: ""
        set(v) { sp.edit().putString("direct_dns", v.trim()).apply() }

    var autoConnect: Boolean
        get() = sp.getBoolean("auto_connect", false)
        set(v) { sp.edit().putBoolean("auto_connect", v).apply() }
}
