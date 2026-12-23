package app.literay.spike

import androidx.compose.animation.animateColorAsState
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.LocalIndication
import androidx.compose.foundation.background
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp

data class ServerRow(val id: String, val name: String, val monthBytes: Long, val speedBps: Long?, val latencyMs: Int?)

@OptIn(ExperimentalFoundationApi::class)
@Composable
fun ServersScreen(
    servers: List<ServerRow>, selectedId: String, todayBytes: Long,
    onSelect: (String) -> Unit, onConnect: () -> Unit, onDisconnect: () -> Unit,
    onTestAll: () -> Unit, onOpenUsage: (String) -> Unit,
) {
    val haptic = LocalHapticFeedback.current
    val cs = MaterialTheme.colorScheme
    val connected = Status.msg == "connected"
    Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(horizontal = 16.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
        Text("Servers", fontSize = 22.sp, fontWeight = FontWeight.Medium, modifier = Modifier.padding(top = 12.dp))

        val bg by animateColorAsState(if (connected) cs.primaryContainer else cs.surfaceContainerHigh, motionTween(Motion.CARD), label = "card")
        val fg by animateColorAsState(if (connected) cs.onPrimaryContainer else cs.onSurface, motionTween(Motion.CARD), label = "cardfg")
        Column(Modifier.fillMaxWidth().clip(RoundedCornerShape(28.dp)).background(bg).padding(20.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text(if (connected) "Connected" else "Not connected", color = fg, fontSize = 22.sp, fontWeight = FontWeight.Medium, modifier = Modifier.weight(1f))
                val src = remember { MutableInteractionSource() }
                if (connected) FilledTonalButton({ Haptics.reject(haptic); onDisconnect() }, Modifier.pressScale(src), interactionSource = src) { Icon(Icons.Filled.PowerSettingsNew, null, Modifier.size(18.dp)); Spacer(Modifier.width(8.dp)); Text("Disconnect") }
                else Button({ Haptics.confirm(haptic); onConnect() }, Modifier.pressScale(src), interactionSource = src) { Icon(Icons.Filled.PowerSettingsNew, null, Modifier.size(18.dp)); Spacer(Modifier.width(8.dp)); Text("Connect") }
            }
            if (connected) Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                Icon(Icons.Filled.ArrowDownward, null, Modifier.size(16.dp), tint = fg); Text("${fmtBytes(Status.down)}/s", color = fg, fontSize = 14.sp, fontWeight = FontWeight.Medium)
                Spacer(Modifier.width(8.dp))
                Icon(Icons.Filled.ArrowUpward, null, Modifier.size(16.dp), tint = fg); Text("${fmtBytes(Status.up)}/s", color = fg, fontSize = 14.sp, fontWeight = FontWeight.Medium)
            }
            Text("Today ${fmtBytes(todayBytes)} · Session ${fmtBytes(Status.downTotal + Status.upTotal)}", color = fg.copy(alpha = .8f), fontSize = 12.sp, modifier = Modifier.padding(top = 6.dp))
        }
        Row(verticalAlignment = Alignment.CenterVertically) {
            val src = remember { MutableInteractionSource() }
            OutlinedButton({ Haptics.tick(haptic); onTestAll() }, Modifier.pressScale(src), interactionSource = src) { Icon(Icons.Filled.Timeline, null, Modifier.size(18.dp)); Spacer(Modifier.width(8.dp)); Text("Test all") }
            Spacer(Modifier.weight(1f))
            Text("${servers.size} servers", color = cs.onSurfaceVariant, fontSize = 12.sp)
        }

        if (servers.isEmpty()) {
            Box(Modifier.fillMaxWidth().padding(vertical = 32.dp), contentAlignment = Alignment.Center) { Text("No servers yet", style = MaterialTheme.typography.titleMedium) }
        } else {
            Column(Modifier.clip(RoundedCornerShape(20.dp)), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                servers.forEach { s ->
                    val sel = s.id == selectedId
                    val rowBg by animateColorAsState(if (sel) cs.secondaryContainer else cs.surfaceContainer, motionTween(Motion.MEDIUM), label = "row")
                    val src = remember { MutableInteractionSource() }
                    val slow = (s.latencyMs ?: 0) > 800
                    val ok = if (slow) cs.error else goodColor()
                    Row(
                        Modifier.fillMaxWidth().pressScale(src).background(rowBg)
                            .combinedClickable(interactionSource = src, indication = LocalIndication.current,
                                onClick = { Haptics.tick(haptic); onSelect(s.id) },
                                onLongClick = { Haptics.longPress(haptic); onOpenUsage(s.id) })
                            .padding(horizontal = 16.dp, vertical = 14.dp),
                        verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(14.dp),
                    ) {
                        Box(Modifier.size(10.dp).clip(CircleShape).background(ok))
                        Column(Modifier.weight(1f)) {
                            Text(s.name, fontSize = 15.sp, fontWeight = FontWeight.Medium, color = cs.onSurface)
                            Text("Month ${fmtBytes(s.monthBytes)}" + (s.speedBps?.let { " · ${fmtBytes(it)}/s" } ?: " · not tested"), fontSize = 12.sp, color = cs.onSurfaceVariant)
                        }
                        Text(s.latencyMs?.let { "$it ms" } ?: "—", fontSize = 13.sp, fontWeight = FontWeight.Medium, color = if (s.latencyMs == null) cs.onSurfaceVariant else ok)
                    }
                }
            }
        }
        Spacer(Modifier.height(88.dp)) // room for the FAB
    }
}

fun fmtBytes(b: Long): String {
    if (b < 1024) return "$b B"
    val u = arrayOf("KB", "MB", "GB", "TB"); var v = b / 1024.0; var i = 0
    while (v >= 1024 && i < u.lastIndex) { v /= 1024; i++ }
    return "%.1f %s".format(v, u[i])
}
