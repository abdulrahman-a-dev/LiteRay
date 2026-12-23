package app.literay.spike

import androidx.compose.foundation.layout.*
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.ContentPaste
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalClipboardManager
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.withContext

/** Paste share links (vless://, vmess://, trojan://, ss://, hysteria2://, tuic://) or a subscription URL. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun AddSheet(onDismiss: () -> Unit, onAdd: (List<StoredServer>) -> Unit) {
    val clip = LocalClipboardManager.current
    val haptic = LocalHapticFeedback.current
    var text by remember { mutableStateOf(clip.getText()?.text?.takeIf { it.contains("://") } ?: "") } // prefill from clipboard
    var found by remember { mutableStateOf<List<StoredServer>>(emptyList()) }
    var error by remember { mutableStateOf<String?>(null) }
    var busy by remember { mutableStateOf(false) }
    LaunchedEffect(text) {
        found = emptyList(); error = null
        if (text.isBlank()) return@LaunchedEffect
        busy = true; delay(350) // debounce typing
        runCatching { withContext(Dispatchers.IO) { parseServers(text) } }
            .onSuccess { found = it }.onFailure { error = it.message ?: "Could not read that" }
        busy = false
    }
    ModalBottomSheet(onDismissRequest = onDismiss) {
        Column(Modifier.fillMaxWidth().padding(horizontal = 20.dp).padding(bottom = 24.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
            Text("Add servers", fontSize = 22.sp, fontWeight = FontWeight.Medium)
            OutlinedTextField(text, { text = it }, Modifier.fillMaxWidth(), minLines = 3, maxLines = 6,
                label = { Text("Share links or subscription URL") }, placeholder = { Text("vless://…   vmess://…   https://…") })
            TextButton({ Haptics.tick(haptic); clip.getText()?.let { text = it.text } }) {
                Icon(Icons.Filled.ContentPaste, null, Modifier.size(18.dp)); Spacer(Modifier.width(8.dp)); Text("Paste from clipboard")
            }
            val cs = MaterialTheme.colorScheme
            when {
                busy -> Text("Reading…", color = cs.onSurfaceVariant, fontSize = 13.sp)
                error != null -> Text(error!!, color = cs.error, fontSize = 13.sp)
                found.isNotEmpty() -> Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
                    found.take(3).forEach { Text("${it.type.uppercase()} · ${it.name.ifBlank { it.address }}", fontSize = 13.sp, color = cs.onSurface) }
                    if (found.size > 3) Text("+${found.size - 3} more", fontSize = 13.sp, color = cs.onSurfaceVariant)
                }
            }
            Button({ Haptics.confirm(haptic); onAdd(found) }, Modifier.fillMaxWidth(), enabled = found.isNotEmpty()) {
                Text(if (found.size > 1) "Add ${found.size} servers" else "Add server")
            }
        }
    }
}
