package app.literay.spike

import android.content.Intent
import android.content.pm.PackageManager
import androidx.compose.animation.animateColorAsState
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Search
import androidx.compose.material3.Checkbox
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.SegmentedButton
import androidx.compose.material3.SegmentedButtonDefaults
import androidx.compose.material3.SingleChoiceSegmentedButtonRow
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.core.graphics.drawable.toBitmap
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext

private data class AppEntry(val label: String, val pkg: String)

private const val MODE_BYPASS = "bypass"
private const val MODE_PROXY_ONLY = "proxy_only"

@Composable
fun AppsScreen(
    selected: Set<String>,
    mode: String,
    onToggle: (String) -> Unit,
    onMode: (String) -> Unit,
) {
    val context = LocalContext.current
    val haptics = LocalHapticFeedback.current

    val apps by produceState<List<AppEntry>?>(initialValue = null, context) {
        value = withContext(Dispatchers.IO) {
            val pm = context.packageManager
            val intent = Intent(Intent.ACTION_MAIN).addCategory(Intent.CATEGORY_LAUNCHER)
            val resolved = pm.queryIntentActivities(intent, 0)
            resolved
                .mapNotNull { info ->
                    val activityInfo = info.activityInfo ?: return@mapNotNull null
                    val pkg = activityInfo.packageName ?: return@mapNotNull null
                    if (pkg == context.packageName) return@mapNotNull null
                    val label = activityInfo.loadLabel(pm)?.toString()?.takeIf { it.isNotBlank() } ?: pkg
                    AppEntry(label = label, pkg = pkg)
                }
                .distinctBy { it.pkg }
                .sortedBy { it.label.lowercase() }
        }
    }

    var query by remember { mutableStateOf("") }
    val isBypass = mode == MODE_BYPASS

    Column(
        modifier = Modifier
            .fillMaxSize()
            .padding(horizontal = 16.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
            Text(
                text = "Apps",
                fontSize = 22.sp,
                fontWeight = FontWeight.Medium,
                modifier = Modifier.padding(top = 16.dp),
            )
            if (selected.isNotEmpty()) {
                Text(
                    text = "${selected.size} selected",
                    fontSize = 12.sp,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
        }

        SingleChoiceSegmentedButtonRow(modifier = Modifier.fillMaxWidth()) {
            SegmentedButton(
                selected = isBypass,
                onClick = {
                    Haptics.tick(haptics)
                    onMode(MODE_BYPASS)
                },
                shape = SegmentedButtonDefaults.itemShape(index = 0, count = 2),
            ) {
                Text("Bypass selected")
            }
            SegmentedButton(
                selected = !isBypass,
                onClick = {
                    Haptics.tick(haptics)
                    onMode(MODE_PROXY_ONLY)
                },
                shape = SegmentedButtonDefaults.itemShape(index = 1, count = 2),
            ) {
                Text("Only selected")
            }
        }

        Text(
            text = if (isBypass) {
                "Selected apps skip the VPN. Everything else is protected."
            } else {
                "Only selected apps use the VPN. Everything else connects directly."
            },
            fontSize = 12.sp,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )

        OutlinedTextField(
            value = query,
            onValueChange = { query = it },
            modifier = Modifier.fillMaxWidth(),
            singleLine = true,
            placeholder = { Text("Search apps") },
            leadingIcon = {
                Icon(
                    imageVector = Icons.Filled.Search,
                    contentDescription = null,
                )
            },
        )

        val loaded = apps
        if (loaded == null) {
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .weight(1f),
                contentAlignment = Alignment.Center,
            ) {
                CircularProgressIndicator()
            }
        } else {
            val trimmed = query.trim()
            val filtered = remember(loaded, trimmed) {
                if (trimmed.isEmpty()) {
                    loaded
                } else {
                    loaded.filter {
                        it.label.contains(trimmed, ignoreCase = true) ||
                            it.pkg.contains(trimmed, ignoreCase = true)
                    }
                }
            }
            val sorted = remember(filtered, selected) {
                filtered.sortedWith(
                    compareBy<AppEntry> { if (it.pkg in selected) 0 else 1 }
                        .thenBy { it.label.lowercase() }
                )
            }

            if (sorted.isEmpty()) {
                Box(
                    modifier = Modifier
                        .fillMaxWidth()
                        .weight(1f),
                    contentAlignment = Alignment.Center,
                ) {
                    Text(
                        text = "No apps found",
                        fontSize = 15.sp,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            } else {
                LazyColumn(
                    modifier = Modifier
                        .fillMaxWidth()
                        .weight(1f),
                    contentPadding = PaddingValues(bottom = 16.dp),
                    verticalArrangement = Arrangement.spacedBy(2.dp),
                ) {
                    items(items = sorted, key = { it.pkg }) { entry ->
                        AppRow(
                            modifier = Modifier.animateItem(),
                            entry = entry,
                            isSelected = entry.pkg in selected,
                            haptics = haptics,
                            onToggle = {
                                val wasSelected = entry.pkg in selected
                                Haptics.toggle(haptics, !wasSelected)
                                onToggle(entry.pkg)
                            },
                        )
                    }
                }
            }
        }
    }
}

@Composable
private fun AppRow(
    modifier: Modifier,
    entry: AppEntry,
    isSelected: Boolean,
    haptics: androidx.compose.ui.hapticfeedback.HapticFeedback,
    onToggle: () -> Unit,
) {
    val interactionSource = remember { MutableInteractionSource() }
    val background by animateColorAsState(
        targetValue = if (isSelected) {
            MaterialTheme.colorScheme.secondaryContainer
        } else {
            MaterialTheme.colorScheme.surfaceContainer
        },
        animationSpec = motionTween(Motion.MEDIUM),
        label = "appRowBackground",
    )

    Row(
        modifier = modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(16.dp))
            .background(background)
            .pressScale(interactionSource)
            .clickable(
                interactionSource = interactionSource,
                indication = null,
                onClick = onToggle,
            )
            .padding(horizontal = 12.dp, vertical = 10.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        AppIcon(pkg = entry.pkg)
        Spacer(modifier = Modifier.width(12.dp))
        Column(modifier = Modifier.weight(1f)) {
            Text(
                text = entry.label,
                fontSize = 15.sp,
                fontWeight = FontWeight.Medium,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            Text(
                text = entry.pkg,
                fontSize = 12.sp,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
        }
        Spacer(modifier = Modifier.width(8.dp))
        Checkbox(
            checked = isSelected,
            onCheckedChange = { onToggle() },
        )
    }
}

private val iconCache = android.util.LruCache<String, ImageBitmap>(64) // ~2.3 MB at 96x96 ARGB

@Composable
private fun AppIcon(pkg: String) {
    val context = LocalContext.current
    val icon by produceState(initialValue = iconCache.get(pkg), pkg) {
        if (value == null) value = withContext(Dispatchers.IO) {
            try {
                val pm: PackageManager = context.packageManager
                pm.getApplicationIcon(pkg).toBitmap(96, 96).asImageBitmap().also { iconCache.put(pkg, it) }
            } catch (t: Throwable) {
                null
            }
        }
    }

    val current = icon
    val shape = RoundedCornerShape(10.dp)
    if (current != null) {
        Image(
            bitmap = current,
            contentDescription = null,
            modifier = Modifier
                .size(40.dp)
                .clip(shape),
        )
    } else {
        Box(
            modifier = Modifier
                .size(40.dp)
                .clip(shape)
                .background(MaterialTheme.colorScheme.secondaryContainer),
        )
    }
}
