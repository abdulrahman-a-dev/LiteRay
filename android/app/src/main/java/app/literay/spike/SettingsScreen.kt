package app.literay.spike

import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun SettingsScreen(prefs: Prefs, onTheme: (Int) -> Unit) {
    val cs = MaterialTheme.colorScheme
    var theme by remember { mutableIntStateOf(prefs.theme) }
    var stack by remember { mutableStateOf(prefs.stack) }
    var remote by remember { mutableStateOf(prefs.remoteDns) }
    var direct by remember { mutableStateOf(prefs.directDns) }
    var auto by remember { mutableStateOf(prefs.autoConnect) }

    @Composable fun section(t: String) = Text(t, color = cs.primary, fontSize = 13.sp, modifier = Modifier.padding(top = 12.dp, bottom = 2.dp))
    @Composable fun seg(opts: List<String>, sel: Int, on: (Int) -> Unit) = SingleChoiceSegmentedButtonRow(Modifier.fillMaxWidth()) {
        opts.forEachIndexed { i, o -> SegmentedButton(sel == i, { on(i) }, SegmentedButtonDefaults.itemShape(i, opts.size)) { Text(o) } }
    }

    Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
        Text("Settings", style = MaterialTheme.typography.headlineSmall)

        section("Appearance")
        seg(listOf("System", "Light", "Dark"), theme) { theme = it; prefs.theme = it; onTheme(it) }

        section("Connection")
        Text("TUN stack", fontSize = 15.sp)
        Text("Try system or mixed if something misbehaves. Applies on next connect.", fontSize = 12.sp, color = cs.onSurfaceVariant)
        val stacks = listOf("gvisor", "system", "mixed")
        seg(stacks, stacks.indexOf(stack).coerceAtLeast(0)) { stack = stacks[it]; prefs.stack = stack }
        OutlinedTextField(remote, { remote = it; prefs.remoteDns = it }, Modifier.fillMaxWidth(), singleLine = true,
            label = { Text("Remote DNS (through proxy)") }, placeholder = { Text("https://1.1.1.1/dns-query") })
        OutlinedTextField(direct, { direct = it; prefs.directDns = it }, Modifier.fillMaxWidth(), singleLine = true,
            label = { Text("Direct DNS (IP)") }, placeholder = { Text("8.8.8.8") })

        section("Startup")
        Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
            Column(Modifier.weight(1f)) {
                Text("Auto-connect", fontSize = 15.sp)
                Text("Connect to the selected server when LiteRay opens", fontSize = 12.sp, color = cs.onSurfaceVariant)
            }
            Switch(auto, { auto = it; prefs.autoConnect = it })
        }

        section("About")
        Text("LiteRay Android · sing-box 1.14.4", fontSize = 12.sp, color = cs.onSurfaceVariant)
        Spacer(Modifier.height(24.dp))
    }
}
