package app.literay.spike

import org.json.JSONArray
import org.json.JSONObject
import java.io.File

/** One saved server. [link] is the original share link; the Go facade rebuilds the config from it. */
data class StoredServer(val link: String, val name: String, val type: String, val address: String) {
    val id get() = link
}

class ServerStore(private val file: File) {
    fun load(): List<StoredServer> = try {
        val a = JSONArray(file.readText())
        (0 until a.length()).map { a.getJSONObject(it).let { o -> StoredServer(o.getString("link"), o.getString("name"), o.getString("type"), o.getString("address")) } }
    } catch (_: Exception) { emptyList() }

    fun save(list: List<StoredServer>) {
        file.writeText(JSONArray(list.map { JSONObject().put("link", it.link).put("name", it.name).put("type", it.type).put("address", it.address) }).toString())
    }
}

/** Parses pasted share links or a subscription URL with the shared Go parser. Blocking: call off the main thread. */
fun parseServers(input: String): List<StoredServer> {
    val t = input.trim()
    val text = if (t.startsWith("http://") || t.startsWith("https://")) {
        val arr = org.json.JSONArray(io.nekohasekai.mobile.Mobile.fetchSub(t))
        (0 until arr.length()).joinToString("\n") { arr.getString(it) }
    } else t
    val a = JSONArray(io.nekohasekai.mobile.Mobile.parseLinks(text))
    return (0 until a.length()).map { a.getJSONObject(it).let { o -> StoredServer(o.getString("link"), o.getString("name"), o.getString("type"), o.getString("address")) } }
}
