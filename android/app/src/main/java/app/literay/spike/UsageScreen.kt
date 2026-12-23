package app.literay.spike

import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.togetherWith
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.SegmentedButton
import androidx.compose.material3.SegmentedButtonDefaults
import androidx.compose.material3.SingleChoiceSegmentedButtonRow
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import kotlinx.coroutines.delay

data class DayUsage(val label: String, val up: Long, val down: Long) {
    val total get() = up + down
}

data class AppUsage(val label: String, val packageName: String, val bytes: Long)


@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun UsageScreen(
    title: String,
    today: Long,
    month: Long,
    allTime: Long,
    days: List<DayUsage>,
    apps: List<AppUsage>,
    onBack: () -> Unit,
    onReset: () -> Unit,
) {
    val haptic = LocalHapticFeedback.current
    var selected by remember { mutableIntStateOf(0) }
    val options = listOf("By day", "By app")
    val scroll = rememberScrollState()

    Column(
        modifier = Modifier
            .fillMaxSize()
            .verticalScroll(scroll)
            .padding(horizontal = 16.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        TextButton(onClick = {
            Haptics.tick(haptic)
            onBack()
        }) {
            Text("← Back", fontSize = 15.sp)
        }

        Text(
            text = "Usage: $title",
            fontSize = 22.sp,
            fontWeight = FontWeight.Medium,
            color = MaterialTheme.colorScheme.onSurface,
        )

        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            StatTile("Today", fmtBytes(today), Modifier.weight(1f))
            StatTile("This month", fmtBytes(month), Modifier.weight(1f))
            StatTile("All time", fmtBytes(allTime), Modifier.weight(1f))
        }

        SingleChoiceSegmentedButtonRow(modifier = Modifier.fillMaxWidth()) {
            options.forEachIndexed { index, label ->
                SegmentedButton(
                    selected = selected == index,
                    onClick = {
                        if (selected != index) {
                            Haptics.tick(haptic)
                            selected = index
                        }
                    },
                    shape = SegmentedButtonDefaults.itemShape(index = index, count = options.size),
                ) {
                    Text(label)
                }
            }
        }

        AnimatedContent(
            targetState = selected,
            transitionSpec = {
                fadeIn(motionTween(Motion.MEDIUM)) togetherWith fadeOut(motionTween(Motion.FAST))
            },
            label = "usage-content",
        ) { index ->
            if (index == 0) DaysSection(days) else AppsSection(apps)
        }

        Spacer(Modifier.height(4.dp))
        OutlinedButton(
            onClick = onReset,
            modifier = Modifier.fillMaxWidth(),
        ) {
            Text("Reset usage")
        }
        Spacer(Modifier.height(16.dp))
    }
}

@Composable
private fun StatTile(label: String, value: String, modifier: Modifier = Modifier) {
    Column(
        modifier = modifier
            .clip(RoundedCornerShape(16.dp))
            .background(MaterialTheme.colorScheme.surfaceContainer)
            .padding(12.dp),
        verticalArrangement = Arrangement.spacedBy(4.dp),
    ) {
        Text(
            text = label,
            fontSize = 12.sp,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            maxLines = 1,
        )
        Text(
            text = value,
            fontSize = 18.sp,
            fontWeight = FontWeight.Medium,
            color = MaterialTheme.colorScheme.onSurface,
            maxLines = 1,
        )
    }
}

@Composable
private fun DaysSection(days: List<DayUsage>) {
    Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
        Surface(
            color = MaterialTheme.colorScheme.surfaceContainer,
            shape = RoundedCornerShape(20.dp),
            modifier = Modifier.fillMaxWidth(),
        ) {
            Column(
                modifier = Modifier.padding(16.dp),
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                Text(
                    text = "Last ${days.size} days",
                    fontSize = 14.sp,
                    fontWeight = FontWeight.Medium,
                    color = MaterialTheme.colorScheme.onSurface,
                )
                val primary = MaterialTheme.colorScheme.primary
                val tertiary = MaterialTheme.colorScheme.tertiary

                var target by remember(days.size) { mutableStateOf(0f) }
                val progress by animateFloatAsState(
                    targetValue = target,
                    animationSpec = motionTween(Motion.MEDIUM * 2),
                    label = "bars-progress",
                )
                LaunchedEffect(Unit) {
                    delay(16)
                    target = 1f
                }

                Canvas(
                    modifier = Modifier
                        .fillMaxWidth()
                        .height(140.dp),
                ) {
                    if (days.isEmpty()) return@Canvas
                    val gap = 6.dp.toPx()
                    val count = days.size
                    val barW = ((size.width - gap * (count - 1)) / count).coerceAtLeast(1f)
                    val maxTotal = days.maxOf { it.total }.coerceAtLeast(1L)
                    val r = 6.dp.toPx()
                    val radius = minOf(r, barW / 2f)
                    days.forEachIndexed { i, day ->
                        val frac = (day.total.toFloat() / maxTotal.toFloat()).coerceIn(0f, 1f)
                        val h = (size.height * frac * progress.coerceIn(0f, 1f)).coerceAtLeast(if (frac > 0f) radius * 2f else 0f)
                        if (h <= 0f) return@forEachIndexed
                        val x = i * (barW + gap)
                        val top = size.height - h
                        drawTopRoundedBar(
                            color = if (i == count - 1) tertiary else primary,
                            x = x,
                            top = top,
                            width = barW,
                            height = h,
                            radius = minOf(radius, h),
                        )
                    }
                }

                Row(
                    horizontalArrangement = Arrangement.spacedBy(16.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    LegendItem("Down + up", primary)
                    LegendItem("Today", tertiary)
                }
            }
        }

        Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
            days.asReversed().forEach { day ->
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(14.dp))
                        .background(MaterialTheme.colorScheme.surfaceContainer)
                        .padding(14.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(12.dp),
                ) {
                    Column(modifier = Modifier.weight(1f)) {
                        Text(
                            text = day.label,
                            fontSize = 15.sp,
                            fontWeight = FontWeight.Medium,
                            color = MaterialTheme.colorScheme.onSurface,
                        )
                        Text(
                            text = "↓ ${fmtBytes(day.down)} · ↑ ${fmtBytes(day.up)}",
                            fontSize = 12.sp,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                    Text(
                        text = fmtBytes(day.total),
                        fontSize = 14.sp,
                        fontWeight = FontWeight.Medium,
                        color = MaterialTheme.colorScheme.onSurface,
                    )
                }
            }
        }
    }
}

@Composable
private fun LegendItem(label: String, color: Color) {
    Row(
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(6.dp),
    ) {
        Box(
            modifier = Modifier
                .size(10.dp)
                .clip(RoundedCornerShape(3.dp))
                .background(color),
        )
        Text(
            text = label,
            fontSize = 12.sp,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
    }
}

@Composable
private fun AppsSection(apps: List<AppUsage>) {
    if (apps.isEmpty()) {
        Box(
            modifier = Modifier
                .fillMaxWidth()
                .height(160.dp),
            contentAlignment = Alignment.Center,
        ) {
            Text(
                text = "No per-app data source yet",
                fontSize = 14.sp,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
    } else {
        val maxBytes = apps.maxOf { it.bytes }.coerceAtLeast(1L)
        Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
            apps.forEach { app ->
                val fraction by animateFloatAsState(
                    targetValue = (app.bytes.toFloat() / maxBytes.toFloat()).coerceIn(0f, 1f),
                    animationSpec = motionTween(Motion.MEDIUM * 2),
                    label = "app-fraction",
                )
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(14.dp))
                        .background(MaterialTheme.colorScheme.surfaceContainer)
                        .padding(12.dp),
                    verticalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(12.dp),
                    ) {
                        Box(
                            modifier = Modifier
                                .size(36.dp)
                                .clip(CircleShape)
                                .background(MaterialTheme.colorScheme.secondaryContainer),
                            contentAlignment = Alignment.Center,
                        ) {
                            Text(
                                text = app.label.take(1).uppercase(),
                                fontSize = 15.sp,
                                fontWeight = FontWeight.Medium,
                                color = MaterialTheme.colorScheme.onSecondaryContainer,
                            )
                        }
                        Column(modifier = Modifier.weight(1f)) {
                            Text(
                                text = app.label,
                                fontSize = 15.sp,
                                fontWeight = FontWeight.Medium,
                                color = MaterialTheme.colorScheme.onSurface,
                                maxLines = 1,
                            )
                            Text(
                                text = app.packageName,
                                fontSize = 12.sp,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                                maxLines = 1,
                            )
                        }
                        Text(
                            text = fmtBytes(app.bytes),
                            fontSize = 14.sp,
                            fontWeight = FontWeight.Medium,
                            color = MaterialTheme.colorScheme.onSurface,
                        )
                    }
                    Box(
                        modifier = Modifier
                            .fillMaxWidth()
                            .height(4.dp)
                            .clip(RoundedCornerShape(2.dp))
                            .background(MaterialTheme.colorScheme.surfaceVariant),
                    ) {
                        Box(
                            modifier = Modifier
                                .fillMaxWidth(fraction)
                                .height(4.dp)
                                .clip(RoundedCornerShape(2.dp))
                                .background(MaterialTheme.colorScheme.primary),
                        )
                    }
                }
            }
        }
    }
}

private fun DrawScope.drawTopRoundedBar(
    color: Color,
    x: Float,
    top: Float,
    width: Float,
    height: Float,
    radius: Float,
) {
    if (width <= 0f || height <= 0f) return
    val path = Path().apply {
        moveTo(x, top + height)
        lineTo(x, top + radius)
        quadraticTo(x, top, x + radius, top)
        lineTo(x + width - radius, top)
        quadraticTo(x + width, top, x + width, top + radius)
        lineTo(x + width, top + height)
        close()
    }
    drawPath(path, color)
}
