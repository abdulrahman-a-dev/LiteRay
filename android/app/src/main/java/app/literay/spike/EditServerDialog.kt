package app.literay.spike

import android.content.ClipData
import android.content.ClipboardManager
import android.widget.Toast
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.ContentCopy
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import org.json.JSONObject

/** Editable share-link fields (the Go `link.Fields` JSON). Same form layout as the Windows editor. */
private class FieldsState(json: String) {
    private val o = JSONObject(json)
    var rev by mutableIntStateOf(0)
    fun s(k: String): String { rev; return o.optString(k) }
    fun b(k: String): Boolean { rev; return o.optBoolean(k) }
    fun set(k: String, v: Any) { o.put(k, v); rev++ }
    override fun toString() = o.toString()
}

private val protoTitle = mapOf("vless" to "VLESS", "vmess" to "VMess", "trojan" to "Trojan", "ss" to "Shadowsocks", "hysteria2" to "Hysteria2", "tuic" to "TUIC")
private val ssMethods = listOf("aes-128-gcm", "aes-256-gcm", "chacha20-ietf-poly1305", "xchacha20-ietf-poly1305", "2022-blake3-aes-128-gcm", "2022-blake3-aes-256-gcm", "2022-blake3-chacha20-poly1305", "none")
private val fingerprints = listOf("", "chrome", "firefox", "safari", "edge", "ios", "android", "360", "qq", "random", "randomized")

@Composable
fun EditServerDialog(server: StoredServer, onDismiss: () -> Unit, onSave: (StoredServer) -> Unit) {
    val ctx = LocalContext.current
    val scope = rememberCoroutineScope()
    val f = remember(server) { runCatching { FieldsState(io.nekohasekai.mobile.Mobile.decodeLink(server.link)) }.getOrNull() }
    if (f == null) { LaunchedEffect(Unit) { Toast.makeText(ctx, "This link can't be edited", Toast.LENGTH_LONG).show(); onDismiss() }; return }
    var busy by remember { mutableStateOf(false) }

    /** Encodes the form back to a link (blocking Go call). */
    suspend fun encode() = withContext(Dispatchers.IO) { io.nekohasekai.mobile.Mobile.encodeLink(server.link, f.toString()) }
    fun fail(e: Throwable) { busy = false; Toast.makeText(ctx, e.message ?: "Invalid fields", Toast.LENGTH_LONG).show() }

    Dialog(onDismissRequest = onDismiss, properties = DialogProperties(usePlatformDefaultWidth = false, decorFitsSystemWindows = false)) {
        Surface(Modifier.fillMaxSize(), color = MaterialTheme.colorScheme.surfaceContainer) {
            Column(Modifier.systemBarsPadding().imePadding().padding(horizontal = 20.dp, vertical = 16.dp)) {
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                    Text("Edit server", style = MaterialTheme.typography.headlineSmall)
                    AssistChip(onClick = {}, label = { Text(protoTitle[f.s("Scheme")] ?: f.s("Scheme")) })
                }
                Spacer(Modifier.height(16.dp))
                Column(Modifier.weight(1f).verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(16.dp)) {
                    Section("Common") { Field(f, "Name"); Field(f, "Address"); Field(f, "Port", number = true) }
                    ProtocolSection(f)
                    TransportSection(f)
                    TlsSection(f)
                }
                Spacer(Modifier.height(12.dp))
                Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                    TextButton(enabled = !busy, onClick = {
                        scope.launch { runCatching { encode() }.onSuccess { l ->
                            ctx.getSystemService(ClipboardManager::class.java).setPrimaryClip(ClipData.newPlainText("link", l))
                            Toast.makeText(ctx, "Link copied", Toast.LENGTH_SHORT).show()
                        }.onFailure(::fail) }
                    }) { Icon(Icons.Filled.ContentCopy, null, Modifier.size(18.dp)); Spacer(Modifier.width(8.dp)); Text("Copy link") }
                    Spacer(Modifier.weight(1f))
                    TextButton(onClick = onDismiss) { Text("Cancel") }
                    Button(enabled = !busy, onClick = {
                        busy = true
                        scope.launch {
                            runCatching { withContext(Dispatchers.IO) { parseServers(encode()).first() } }
                                .onSuccess { busy = false; onSave(it) }.onFailure(::fail)
                        }
                    }) { Text("Save") }
                }
            }
        }
    }
}

@Composable
private fun ProtocolSection(f: FieldsState) {
    val scheme = f.s("Scheme")
    Section(protoTitle[scheme] ?: scheme) {
        when (scheme) {
            "vless" -> { Field(f, "UUID"); Choice(f, "Flow", listOf("", "xtls-rprx-vision")) }
            "vmess" -> { Field(f, "UUID"); Field(f, "Alter ID", key = "AlterID", number = true); Choice(f, "Encryption", listOf("auto", "aes-128-gcm", "chacha20-poly1305", "none", "zero"), key = "VMessSec") }
            "trojan" -> Field(f, "Password")
            "ss" -> { Choice(f, "Method", ssMethods); Field(f, "Password"); Field(f, "Plugin") }
            "hysteria2" -> {
                Field(f, "Password"); Choice(f, "Obfuscation", listOf("", "salamander"), key = "Obfs")
                if (f.s("Obfs").isNotEmpty()) Field(f, "Obfs password", key = "ObfsPassword")
                Field(f, "Port hopping", key = "MPort")
            }
            "tuic" -> {
                Field(f, "UUID"); Field(f, "Password")
                Choice(f, "Congestion", listOf("", "bbr", "cubic", "new_reno")); Choice(f, "UDP relay", listOf("", "native", "quic"), key = "UDPRelay")
            }
        }
    }
}

@Composable
private fun TransportSection(f: FieldsState) {
    if (f.s("Scheme") !in listOf("vless", "vmess", "trojan")) return
    Section("Transport") {
        Choice(f, "Network", listOf("tcp", "ws", "grpc", "http", "httpupgrade", "quic"))
        when (f.s("Network")) {
            "tcp" -> {
                Choice(f, "Header", listOf("none", "http"), key = "HeaderType")
                if (f.s("HeaderType") == "http") { Field(f, "Host"); Field(f, "Path") }
            }
            "ws" -> { Field(f, "Path"); Field(f, "Host"); Field(f, "Early data", key = "EarlyData", number = true) }
            "grpc" -> Field(f, "Service name", key = "ServiceName")
            "http", "httpupgrade" -> { Field(f, "Path"); Field(f, "Host") }
        }
    }
}

@Composable
private fun TlsSection(f: FieldsState) {
    val scheme = f.s("Scheme")
    val quic = scheme == "hysteria2" || scheme == "tuic"
    Section("TLS") {
        if (!quic) Choice(f, "Security", if (scheme == "vless") listOf("none", "tls", "reality") else listOf("none", "tls"))
        if (f.s("Security") != "none") {
            Field(f, "SNI"); Field(f, "ALPN")
            if (!quic) Choice(f, "Fingerprint", fingerprints)
            if (f.s("Security") == "reality") { Field(f, "Public key", key = "PublicKey"); Field(f, "Short ID", key = "ShortID") }
            Check(f, "Allow insecure (skip certificate check)", "Insecure")
            if (scheme == "tuic") Check(f, "Disable SNI", "DisableSNI")
        }
    }
}

@Composable
private fun Section(title: String, content: @Composable ColumnScope.() -> Unit) {
    Column {
        Text(title, Modifier.padding(start = 4.dp, bottom = 6.dp), style = MaterialTheme.typography.labelLarge, fontWeight = FontWeight.SemiBold, color = MaterialTheme.colorScheme.primary)
        Surface(Modifier.fillMaxWidth(), shape = RoundedCornerShape(16.dp), color = MaterialTheme.colorScheme.surfaceContainerLow) {
            Column(Modifier.padding(12.dp), verticalArrangement = Arrangement.spacedBy(8.dp), content = content)
        }
    }
}

@Composable
private fun Field(f: FieldsState, label: String, key: String = label, number: Boolean = false) {
    OutlinedTextField(f.s(key), { f.set(key, it) }, Modifier.fillMaxWidth(), label = { Text(label) }, singleLine = true,
        keyboardOptions = if (number) KeyboardOptions(keyboardType = KeyboardType.Number) else KeyboardOptions.Default)
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun Choice(f: FieldsState, label: String, options: List<String>, key: String = label) {
    var open by remember { mutableStateOf(false) }
    val cur = f.s(key)
    val shown = { v: String -> v.ifEmpty { "None" } }
    ExposedDropdownMenuBox(open, { open = it }) {
        OutlinedTextField(shown(cur), {}, Modifier.fillMaxWidth().menuAnchor(ExposedDropdownMenuAnchorType.PrimaryNotEditable), readOnly = true, singleLine = true,
            label = { Text(label) }, trailingIcon = { ExposedDropdownMenuDefaults.TrailingIcon(open) })
        ExposedDropdownMenu(open, { open = false }) {
            (if (cur in options) options else listOf(cur) + options).forEach { o ->
                DropdownMenuItem(text = { Text(shown(o)) }, onClick = { f.set(key, o); open = false })
            }
        }
    }
}

@Composable
private fun Check(f: FieldsState, label: String, key: String) {
    Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
        Checkbox(f.b(key), { f.set(key, it) })
        Text(label, Modifier.weight(1f), style = MaterialTheme.typography.bodyMedium)
    }
}
