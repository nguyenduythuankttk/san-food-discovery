package com.pbl4.food.v2.ui.theme

import androidx.compose.material3.ColorScheme
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Shapes
import androidx.compose.material3.Typography
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.ReadOnlyComposable
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.safeDrawing
import androidx.compose.foundation.layout.windowInsetsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties

private val LocalBumpColors = staticCompositionLocalOf { DefaultBumpColors }
private val LocalBumpTypography = staticCompositionLocalOf { DefaultBumpTypography }
private val LocalBumpDimens = staticCompositionLocalOf { BumpDimens() }
private val LocalBumpShapes = staticCompositionLocalOf { BumpShapes() }

/**
 * Theme của app. App chỉ có 1 bộ màu cố định (spec 1.2), không đổi theo chế độ tối của máy.
 * Thành phần BUMP đọc [BumpTheme.colors] / [BumpTheme.typography]...; MaterialTheme bên dưới cũng được
 * gán đúng 7 màu để thành phần Material (nếu có dùng) không lộ màu xám / trắng mặc định.
 */
@Composable
fun BumpTheme(content: @Composable () -> Unit) {
    val colors = DefaultBumpColors
    val typography = DefaultBumpTypography
    val shapes = BumpShapes()
    CompositionLocalProvider(
        LocalBumpColors provides colors,
        LocalBumpTypography provides typography,
        LocalBumpDimens provides BumpDimens(),
        LocalBumpShapes provides shapes,
    ) {
        MaterialTheme(
            colorScheme = materialColors(colors),
            typography = materialTypography(typography),
            shapes = Shapes(small = shapes.small, medium = shapes.button, large = shapes.card),
            content = content,
        )
    }
}

/** Dialog là cửa sổ riêng nên Compose trả lại mật độ thật của máy: giữ mật độ của màn cha để hộp thoại co giãn như màn. */
@Composable
fun ScaledDialog(onDismissRequest: () -> Unit, scrollInsideCard: Boolean = false, content: @Composable () -> Unit) {
    val density = LocalDensity.current
    Dialog(onDismissRequest, DialogProperties(usePlatformDefaultWidth = false, decorFitsSystemWindows = false)) {
        CompositionLocalProvider(LocalDensity provides density) {
            // Cửa sổ riêng nên phải đo lại vùng an toàn, kể cả bàn phím. Nếu thẻ có viền,
            // cuộn bên trong viền. Hộp có sticker nhô lên trên cuộn cả khối.
            Box(
                Modifier.windowInsetsPadding(WindowInsets.safeDrawing)
                    .widthIn(max = DesignWidth.dp).padding(vertical = 8.dp)
                    .then(if (scrollInsideCard) Modifier else Modifier.verticalScroll(rememberScrollState())),
            ) { content() }
        }
    }
}

/** Truy cập theme trong composable: `BumpTheme.colors.brick`, `BumpTheme.typography.display`... */
object BumpTheme {
    val colors: BumpColors
        @Composable @ReadOnlyComposable get() = LocalBumpColors.current
    val typography: BumpTypography
        @Composable @ReadOnlyComposable get() = LocalBumpTypography.current
    val dimens: BumpDimens
        @Composable @ReadOnlyComposable get() = LocalBumpDimens.current
    val shapes: BumpShapes
        @Composable @ReadOnlyComposable get() = LocalBumpShapes.current
}

private fun materialColors(c: BumpColors): ColorScheme = lightColorScheme(
    primary = c.turmeric, onPrimary = c.ink,
    primaryContainer = c.turmeric, onPrimaryContainer = c.ink,
    inversePrimary = c.sun,
    secondary = c.moss, onSecondary = c.paper,
    secondaryContainer = c.moss, onSecondaryContainer = c.paper,
    tertiary = c.brick, onTertiary = c.paper,
    tertiaryContainer = c.brick, onTertiaryContainer = c.paper,
    background = c.paper, onBackground = c.ink,
    surface = c.paper, onSurface = c.ink,
    surfaceVariant = c.paper, onSurfaceVariant = c.ink,
    surfaceTint = c.paper,
    inverseSurface = c.indigo, inverseOnSurface = c.paper,
    error = c.brick, onError = c.paper,
    errorContainer = c.brick, onErrorContainer = c.paper,
    outline = c.ink, outlineVariant = c.ink,
    scrim = c.indigo,
    surfaceBright = c.paper, surfaceDim = c.paper,
    surfaceContainer = c.paper, surfaceContainerHigh = c.paper, surfaceContainerHighest = c.paper,
    surfaceContainerLow = c.paper, surfaceContainerLowest = c.paper,
)

private fun materialTypography(t: BumpTypography) = Typography(
    displayLarge = t.display, displayMedium = t.display, displaySmall = t.display,
    headlineLarge = t.title, headlineMedium = t.title, headlineSmall = t.title,
    titleLarge = t.title, titleMedium = t.heading, titleSmall = t.label,
    bodyLarge = t.body, bodyMedium = t.body, bodySmall = t.label,
    labelLarge = t.heading, labelMedium = t.label, labelSmall = t.caption,
)
