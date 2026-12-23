package app.literay.spike

import androidx.compose.animation.core.CubicBezierEasing
import androidx.compose.animation.core.TweenSpec
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.tween
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsPressedAsState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.hapticfeedback.HapticFeedback
import androidx.compose.ui.hapticfeedback.HapticFeedbackType

object Motion {
    const val FAST = 120
    const val MEDIUM = 220
    const val CARD = 300
    const val DIALOG = 240
    const val EXIT = 150
    val EaseOut = CubicBezierEasing(0.33f, 1f, 0.68f, 1f)
}

fun <T> motionTween(ms: Int = Motion.MEDIUM): TweenSpec<T> = tween(durationMillis = ms, easing = Motion.EaseOut)

object Haptics {
    fun confirm(h: HapticFeedback) = h.performHapticFeedback(HapticFeedbackType.Confirm)
    fun reject(h: HapticFeedback) = h.performHapticFeedback(HapticFeedbackType.Reject)
    fun toggle(h: HapticFeedback, on: Boolean) =
        h.performHapticFeedback(if (on) HapticFeedbackType.ToggleOn else HapticFeedbackType.ToggleOff)
    fun tick(h: HapticFeedback) = h.performHapticFeedback(HapticFeedbackType.SegmentTick)
    fun longPress(h: HapticFeedback) = h.performHapticFeedback(HapticFeedbackType.LongPress)
}

@Composable
fun Modifier.pressScale(
    interaction: MutableInteractionSource,
    pressed: Float = 0.97f,
): Modifier {
    val isPressed by interaction.collectIsPressedAsState()
    val scale by animateFloatAsState(
        targetValue = if (isPressed) pressed else 1f,
        animationSpec = motionTween(Motion.FAST),
    )
    return this.graphicsLayer {
        scaleX = scale
        scaleY = scale
    }
}
