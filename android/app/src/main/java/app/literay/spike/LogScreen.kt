package app.literay.spike

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.ContentCopy
import androidx.compose.material.icons.filled.Delete
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalClipboardManager
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.withContext
import java.io.File
import java.io.RandomAccessFile

private const val MAX_TAIL_LINES = 300
private const val TAIL_BYTES = 64 * 1024
private val AnsiRegex = Regex("\u001B\\[[0-9;]*m")

private fun readTail(file: File): List<String> {
    if (!file.exists() || !file.isFile) return emptyList()
    val text = try {
        RandomAccessFile(file, "r").use { raf ->
            val len = raf.length()
            val start = maxOf(0L, len - TAIL_BYTES)
            val size = (len - start).toInt()
            if (size <= 0) "" else {
                val buf = ByteArray(size)
                raf.seek(start)
                raf.readFully(buf)
                String(buf, Charsets.UTF_8)
            }
        }
    } catch (_: Throwable) {
        return emptyList()
    }
    val raw = text.split('\n')
    // Drop a possibly partial first line when we did not start at the beginning of the file.
    val complete = if (text.isNotEmpty() && file.length() > TAIL_BYTES) raw.drop(1) else raw
    return complete
        .map { it.trimEnd('\r') }
        .map { it.replace(AnsiRegex, "") }
        .filter { it.isNotEmpty() }
        .takeLast(MAX_TAIL_LINES)
}

private fun lineColor(line: String, scheme: androidx.compose.material3.ColorScheme): Color = when {
    line.contains(" ERROR") || line.startsWith("ERROR") -> scheme.error
    line.contains("WARN") -> scheme.tertiary
    line.contains("DEBUG") -> scheme.onSurfaceVariant
    else -> scheme.onSurface
}

@Composable
fun LogScreen(file: File) {
    var lines by remember { mutableStateOf<List<String>>(emptyList()) }
    val listState: LazyListState = rememberLazyListState()
    val clipboard = LocalClipboardManager.current
    val haptics = LocalHapticFeedback.current

    LaunchedEffect(file) {
        var seen = -1L
        while (true) {
            val len = withContext(Dispatchers.IO) { file.length() }
            if (len != seen) { seen = len; lines = withContext(Dispatchers.IO) { readTail(file) } } // re-read only when the file changed
            delay(1000)
        }
    }

    LaunchedEffect(lines.size) {
        if (lines.isNotEmpty()) {
            val info = listState.layoutInfo
            val lastVisible = info.visibleItemsInfo.lastOrNull()?.index ?: -1
            val atBottom = lastVisible == -1 || lastVisible >= lines.lastIndex - 1
            if (atBottom) listState.animateScrollToItem(lines.lastIndex)
        }
    }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .padding(horizontal = 16.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(top = 12.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(
                text = "Log",
                fontSize = 22.sp,
                fontWeight = FontWeight.Medium,
                modifier = Modifier.weight(1f),
            )
            IconButton(onClick = {
                clipboard.setText(AnnotatedString(lines.joinToString("\n")))
                Haptics.confirm(haptics)
            }) {
                Icon(Icons.Filled.ContentCopy, contentDescription = "Copy log")
            }
            IconButton(onClick = {
                try {
                    file.writeText("")
                } catch (_: Throwable) {
                    // ignore failures (file missing / not writable)
                }
                Haptics.tick(haptics)
                lines = emptyList()
            }) {
                Icon(Icons.Filled.Delete, contentDescription = "Clear log")
            }
        }

        Surface(
            shape = RoundedCornerShape(20.dp),
            color = MaterialTheme.colorScheme.surfaceContainerLow,
            modifier = Modifier
                .fillMaxWidth()
                .weight(1f),
        ) {
            Box(modifier = Modifier.fillMaxSize().padding(12.dp)) {
                if (lines.isEmpty()) {
                    Text(
                        text = "No log yet. Connect to see core output.",
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        fontSize = 13.sp,
                        modifier = Modifier.align(Alignment.Center),
                    )
                } else {
                    val scheme = MaterialTheme.colorScheme
                    LazyColumn(
                        state = listState,
                        modifier = Modifier.fillMaxSize(),
                        contentPadding = PaddingValues(bottom = 8.dp),
                    ) {
                        itemsIndexed(lines) { _, line ->
                            Text(
                                text = line,
                                fontFamily = FontFamily.Monospace,
                                fontSize = 12.sp,
                                lineHeight = 16.sp,
                                softWrap = true,
                                color = lineColor(line, scheme),
                                modifier = Modifier.fillMaxWidth(),
                            )
                        }
                    }
                }
            }
        }
    }
}
