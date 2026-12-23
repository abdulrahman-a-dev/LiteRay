package app.literay.spike

import android.widget.Toast
import androidx.compose.animation.*
import androidx.compose.foundation.layout.*
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

private val tabs = listOf("Servers" to Icons.Filled.Dns, "Apps" to Icons.Filled.Apps, "Websites" to Icons.Filled.Language, "Settings" to Icons.Filled.Settings, "Log" to Icons.Filled.Subject)

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun App(onConnect: (String) -> Unit, onDisconnect: () -> Unit, onTheme: (Int) -> Unit) {
    val ctx = LocalContext.current
    val scope = rememberCoroutineScope()
    val haptic = LocalHapticFeedback.current
    val prefs = remember { Prefs(ctx) }
    val store = remember { ServerStore(java.io.File(ctx.filesDir, "servers.json")) }
    val servers = remember { mutableStateListOf<StoredServer>().apply { addAll(store.load()) } }
    var selected by remember { mutableStateOf(prefs.selected.takeIf { s -> servers.any { it.id == s } } ?: servers.firstOrNull()?.id ?: "") }
    var apps by remember { mutableStateOf(prefs.apps) }
    var appsMode by remember { mutableStateOf(prefs.appsMode) }
    var sites by remember { mutableStateOf(prefs.sites) }
    var tab by remember { mutableIntStateOf(0) }
    var usageFor by remember { mutableStateOf<String?>(null) }
    var menuFor by remember { mutableStateOf<StoredServer?>(null) }
    var editFor by remember { mutableStateOf<StoredServer?>(null) }
    var showAdd by remember { mutableStateOf(false) }
    var tick by remember { mutableIntStateOf(0) }
    val usage = remember { UsageStore(java.io.File(ctx.filesDir, "usage.json")) }
    val tally = remember { AppTally(ctx, usage) }
    LaunchedEffect(Unit) { // repaint live Status counters and book the traffic since the last tick to the selected server
        var lu = 0L; var ld = 0L
        try {
            while (true) {
                val u = Status.upTotal; val d = Status.downTotal
                val sel = selected; val mode = appsMode; val picked = apps; val du = u - lu; val dd = d - ld
                val booked = u >= lu && d >= ld // counters restart with each connection; re-baseline, don't book the drop
                lu = u; ld = d
                withContext(Dispatchers.IO) { // file writes and PackageManager lookups would drop animation frames on the main thread
                    if (booked && sel.isNotEmpty()) usage.add(sel, du, dd)
                    if (Status.msg == "connected") tally.poll(mode, picked)
                }
                tick++; delay(1000) // libbox pushes status once a second
            }
        } finally {
            usage.flush()
        }
    }

    fun toast(m: String) = Toast.makeText(ctx, m, Toast.LENGTH_LONG).show()
    fun connect() {
        val s = servers.firstOrNull { it.id == selected } ?: return toast("Add a server first")
        scope.launch {
            runCatching { withContext(Dispatchers.IO) { Core.buildConfig(ctx, prefs, s.link) } }
                .onSuccess(onConnect).onFailure { toast(it.message ?: "Could not build config") }
        }
    }

    LaunchedEffect(Unit) { if (prefs.autoConnect && selected.isNotEmpty()) connect() } // ponytail: a second launch while connected just restarts the service
    Scaffold(
        floatingActionButton = {
            AnimatedVisibility(tab == 0 && usageFor == null, enter = scaleIn(motionTween(Motion.MEDIUM)) + fadeIn(motionTween(Motion.MEDIUM)), exit = scaleOut(motionTween(Motion.EXIT)) + fadeOut(motionTween(Motion.EXIT))) {
                ExtendedFloatingActionButton(onClick = { Haptics.tick(haptic); showAdd = true }, icon = { Icon(Icons.Filled.Add, null) }, text = { Text("Add") })
            }
        },
        bottomBar = {
            NavigationBar {
                tabs.forEachIndexed { i, (name, vec) ->
                    NavigationBarItem(selected = tab == i, onClick = { if (tab != i) Haptics.tick(haptic); tab = i; usageFor = null }, icon = { Icon(vec, null) }, label = { Text(name) })
                }
            }
        },
    ) { pad ->
        Box(Modifier.padding(pad).fillMaxSize()) {
            AnimatedContent(targetState = tab to usageFor, label = "page",
                transitionSpec = { fadeIn(motionTween(Motion.MEDIUM)) + slideInVertically(motionTween(Motion.MEDIUM)) { it / 24 } togetherWith fadeOut(motionTween(Motion.EXIT)) }) { (t, u) ->
                // Only the live screens read tick, so the others don't recompose every second.
                when {
                    t == 0 && u != null -> { tick; UsageScreen(servers.firstOrNull { it.id == u }?.name ?: "", usage.day(u, 0).let { it.first + it.second }, usage.total(u, 30), usage.total(u),
                        (13L downTo 0L).map { n -> usage.day(u, n).let { DayUsage(java.time.LocalDate.now().minusDays(n).let { d -> "${d.monthValue}/${d.dayOfMonth}" }, it.first, it.second) } },
                        remember { appRows(ctx, usage) }, { usageFor = null }, { usage.reset(u) }) } // per-app totals are global, not per server; PackageManager lookups once per visit
                    t == 0 -> { tick; ServersScreen(servers.map { ServerRow(it.id, it.name.ifBlank { it.address }, 0, null, null) }, selected, selected.let { usage.day(it, 0).let { p -> p.first + p.second } },
                        { selected = it; prefs.selected = it; usageFor = it }, ::connect, onDisconnect, {}, { id -> menuFor = servers.firstOrNull { it.id == id } }) }
                    t == 1 -> AppsScreen(apps, appsMode, { p -> apps = if (p in apps) apps - p else apps + p; prefs.apps = apps }, { appsMode = it; prefs.appsMode = it })
                    t == 2 -> SitesScreen(sites, { add -> sites = sites + add; prefs.sites = sites }, { r -> sites = sites - r; prefs.sites = sites })
                    t == 4 -> LogScreen(Core.logFile(ctx))
                    else -> SettingsScreen(prefs, onTheme)
                }
            }
        }
    }

    if (showAdd) AddSheet({ showAdd = false }) { found ->
        val new = found.filter { f -> servers.none { it.id == f.id } }
        servers.addAll(new); store.save(servers.toList())
        if (selected.isEmpty()) new.firstOrNull()?.let { selected = it.id; prefs.selected = it.id }
        showAdd = false
        toast(if (new.isEmpty()) "Already added" else "Added ${new.size} server${if (new.size > 1) "s" else ""}")
    }
    editFor?.let { s ->
        EditServerDialog(s, { editFor = null }) { upd ->
            val i = servers.indexOfFirst { it.id == s.id }
            if (i < 0 || (upd.id != s.id && servers.any { it.id == upd.id })) return@EditServerDialog toast("Already added")
            servers[i] = upd; store.save(servers.toList())
            if (selected == s.id) { selected = upd.id; prefs.selected = upd.id }
            editFor = null
        }
    }
    menuFor?.let { s ->
        AlertDialog(onDismissRequest = { menuFor = null }, title = { Text(s.name.ifBlank { s.address }) }, text = { Text("${s.type.uppercase()} · ${s.address}") },
            confirmButton = { Row {
                TextButton({ menuFor = null; editFor = s }) { Text("Edit") }
                TextButton({ menuFor = null; usageFor = s.id }) { Text("Usage") }
            } },
            dismissButton = { TextButton({
                Haptics.reject(haptic); servers.remove(s); store.save(servers.toList())
                if (selected == s.id) { selected = servers.firstOrNull()?.id ?: ""; prefs.selected = selected }
                menuFor = null
            }) { Text("Delete", color = MaterialTheme.colorScheme.error) } })
    }
}
