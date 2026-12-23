package app.literay.spike

import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.ui.graphics.Color

private val LightScheme = lightColorScheme(
    primary = Color(0xFF236b43),
    onPrimary = Color(0xFFffffff),
    primaryContainer = Color(0xFFa9f3c3),
    onPrimaryContainer = Color(0xFF00210e),
    secondary = Color(0xFF496552),
    onSecondary = Color(0xFFffffff),
    secondaryContainer = Color(0xFFcbead4),
    onSecondaryContainer = Color(0xFF062011),
    tertiary = Color(0xFF0e6873),
    onTertiary = Color(0xFFffffff),
    tertiaryContainer = Color(0xFFa4effb),
    onTertiaryContainer = Color(0xFF001f24),
    error = Color(0xFFbc0d32),
    onError = Color(0xFFffffff),
    errorContainer = Color(0xFFffdad8),
    onErrorContainer = Color(0xFF410004),
    surface = Color(0xFFf0fcf4),
    background = Color(0xFFf0fcf4),
    onSurface = Color(0xFF151d18),
    onBackground = Color(0xFF151d18),
    onSurfaceVariant = Color(0xFF3d4a41),
    surfaceContainerLowest = Color(0xFFffffff),
    surfaceContainerLow = Color(0xFFebf7ee),
    surfaceContainer = Color(0xFFe5f1e8),
    surfaceContainerHigh = Color(0xFFdfebe3),
    surfaceContainerHighest = Color(0xFFdae5dd),
    outline = Color(0xFF6d7a71),
    outlineVariant = Color(0xFFbbcabf),
    inverseSurface = Color(0xFF29322c),
    inverseOnSurface = Color(0xFFe8f4eb),
    inversePrimary = Color(0xFF8ed6a7),
    scrim = Color(0xFF000000),
)

private val DarkScheme = darkColorScheme(
    primary = Color(0xFF8ed6a7),
    onPrimary = Color(0xFF00391d),
    primaryContainer = Color(0xFF00522d),
    onPrimaryContainer = Color(0xFFa9f3c3),
    secondary = Color(0xFFafceb9),
    onSecondary = Color(0xFF1d3526),
    secondaryContainer = Color(0xFF324d3b),
    onSecondaryContainer = Color(0xFFcbead4),
    tertiary = Color(0xFF88d2de),
    onTertiary = Color(0xFF00363d),
    tertiaryContainer = Color(0xFF004f58),
    onTertiaryContainer = Color(0xFFa4effb),
    error = Color(0xFFffb3b0),
    onError = Color(0xFF690012),
    errorContainer = Color(0xFF920023),
    onErrorContainer = Color(0xFFffdad8),
    surface = Color(0xFF0b160f),
    background = Color(0xFF0b160f),
    onSurface = Color(0xFFdae5dd),
    onBackground = Color(0xFFdae5dd),
    onSurfaceVariant = Color(0xFFbbcabf),
    surfaceContainerLowest = Color(0xFF041108),
    surfaceContainerLow = Color(0xFF151d18),
    surfaceContainer = Color(0xFF19221c),
    surfaceContainerHigh = Color(0xFF232c26),
    surfaceContainerHighest = Color(0xFF2e3731),
    outline = Color(0xFF86948a),
    outlineVariant = Color(0xFF3d4a41),
    inverseSurface = Color(0xFFdae5dd),
    inverseOnSurface = Color(0xFF29322c),
    inversePrimary = Color(0xFF236b43),
    scrim = Color(0xFF000000),
)

@Composable
fun LiteRayTheme(
    dark: Boolean = isSystemInDarkTheme(),
    content: @Composable () -> Unit,
) = MaterialTheme(
    colorScheme = if (dark) DarkScheme else LightScheme,
    content = content,
)

@Composable
fun goodColor(): Color = if (isSystemInDarkTheme()) Color(0xFF8cd895) else Color(0xFF0d5f26)
