package com.pbl4.food.v2.ui.theme

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.WindowInsetsSides
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.only
import androidx.compose.foundation.layout.safeDrawing
import androidx.compose.foundation.layout.systemBars
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.windowInsetsPadding
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.dp
import kotlin.math.roundToInt

internal const val DesignWidth = 360f
private const val MinimumContentHeight = 450f
private const val MaximumWidth = 480f

/** Chiều cao sử dụng được theo đơn vị thiết kế, không thay đổi khi bàn phím bật. */
internal val LocalFrameHeight = staticCompositionLocalOf { 720f }

/** Bớt khoảng đệm và tranh trang trí khi chiều cao sau khi trừ thanh hệ thống bị hạn chế. */
internal val isCompactHeight: Boolean
    @Composable get() = LocalFrameHeight.current < 590f

internal data class FrameSize(val widthPx: Int, val density: Float, val usableHeight: Float)

/** Điện thoại dọc dùng hết bề ngang. Cửa sổ rộng hoặc gần vuông giữ cột nội dung ở giữa. */
internal fun frameSize(width: Int, height: Int, bars: Int, deviceDensity: Float): FrameSize {
    val available = (height - bars).coerceAtLeast(0)
    // Chỉ thu ngang khi chiều cao không đủ. Cuộn cả Scaffold sẽ đẩy thanh điều hướng ra ngoài.
    val fitHeight = (available * DesignWidth / MinimumContentHeight).toInt()
    val widthPx = minOf(width, (MaximumWidth * deviceDensity).roundToInt(), fitHeight).coerceAtLeast(1)
    val density = widthPx / DesignWidth
    return FrameSize(widthPx, density, available / density)
}

/**
 * Đo vùng thật của ứng dụng trước khi đổi mật độ. Header và thanh dưới tự chừa khoảng
 * cho hai thanh hệ thống để nền vẫn liền mạch. Chỉ trừ phần khuyết ở hai cạnh tại đây.
 */
@Composable
fun BumpAppFrame(content: @Composable () -> Unit) {
    val device = LocalDensity.current
    val bars = WindowInsets.systemBars
    val reserved = bars.getTop(device) + bars.getBottom(device)
    BoxWithConstraints(
        Modifier.fillMaxSize().background(DefaultBumpColors.indigo)
            .windowInsetsPadding(WindowInsets.safeDrawing.only(WindowInsetsSides.Horizontal)),
        contentAlignment = Alignment.TopCenter,
    ) {
        if (constraints.maxWidth == 0 || constraints.maxHeight <= reserved) return@BoxWithConstraints
        val frame = frameSize(constraints.maxWidth, constraints.maxHeight, reserved, device.density)
        val density = Density(frame.density, device.fontScale)
        CompositionLocalProvider(LocalDensity provides density, LocalFrameHeight provides frame.usableHeight) {
            Box(Modifier.width(DesignWidth.dp).fillMaxHeight().clipToBounds()) {
                BumpTheme(content)
            }
        }
    }
}
