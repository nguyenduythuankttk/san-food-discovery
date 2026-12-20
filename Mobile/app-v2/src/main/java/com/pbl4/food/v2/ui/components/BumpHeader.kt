package com.pbl4.food.v2.ui.components

import androidx.compose.ui.res.painterResource
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.IntrinsicSize
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.filled.Person
import androidx.compose.material.icons.filled.Notifications
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.platform.LocalDensity
import com.pbl4.food.v2.ui.i18n.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.rememberTextMeasurer
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.Constraints
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.pbl4.food.v2.R
import com.pbl4.food.v2.ui.theme.BumpTheme
import com.pbl4.food.v2.ui.theme.isCompactHeight

/** Một nút icon trong khối header: icon + mô tả cho trình đọc màn hình (bắt buộc, icon không có chữ). */
data class HeaderAction(
    val icon: Int,
    val contentDescription: String,
    val onClick: () -> Unit,
    /** Chấm đỏ báo có thông báo mới */
    val badge: Boolean = false,
    /** Tô đặc lòng icon cùng màu nét: nút đang bật (đã yêu thích quán / đã lưu món) */
    val filled: Boolean = false,
)

/**
 * Header 3 khối đỏ gạch / vàng nghệ / xanh rêu, tỉ lệ ngang 1 : 2 : 1 (spec 1.14, hai khối bên bằng nhau).
 * 3 khối kéo lên che cả thanh trạng thái như mockup. Chiều cao = thanh trạng thái thật + [contentHeight] (64dp).
 * Tiêu đề: chữ kem viền đen mực 1,5dp (spec 1.15 quyết định 13/11, phương án B), tự co 22 → 18sp, quá nữa mới "…".
 * [end]: 1 icon (quy tắc chung) hoặc 2 icon (Trang 6: tim + chuông, spec 1.15).
 * [bottom]: hàng vắt ngang cả 3 khối dưới hàng tiêu đề (Home: ô tìm kiếm), cao [bottomHeight].
 */
@Composable
fun BumpHeader(
    title: String,
    modifier: Modifier = Modifier,
    start: HeaderAction? = null,
    end: List<HeaderAction> = emptyList(),
    contentHeight: Dp = if (isCompactHeight && LocalDensity.current.fontScale < 1.5f) 54.dp else 64.dp,
    bottomHeight: Dp = 0.dp,
    bottom: (@Composable () -> Unit)? = null,
) {
    val c = BumpTheme.colors
    // Nền dưới giờ và pin là đỏ gạch / xanh rêu (tối) -> icon hệ thống màu sáng
    SystemBarIcons(darkStatusIcons = false, darkNavigationIcons = false)
    Box(modifier.fillMaxWidth()) {
        Row(Modifier.fillMaxWidth().height(IntrinsicSize.Min)) {
            Block(Modifier.weight(1f), c.brick, seed = 11, contentHeight, bottomHeight) {
                start?.let { ActionIcon(it, c.contentOn(c.brick), 48.dp) }
            }
            Block(Modifier.weight(2f), c.turmeric, seed = 12, contentHeight, bottomHeight) {
                HeaderTitle(title, Modifier.padding(horizontal = 8.dp))
            }
            Block(Modifier.weight(1f), c.moss, seed = 13, contentHeight, bottomHeight) {
                // 2 icon trong khối 0,25W (90dp ở máy 360dp): mỗi vùng chạm 44dp để vừa khối
                val touch = if (end.size > 1) 44.dp else 48.dp
                Row(horizontalArrangement = Arrangement.Center, verticalAlignment = Alignment.CenterVertically) {
                    end.forEach { ActionIcon(it, c.contentOn(c.moss), touch) }
                }
            }
        }
        if (bottom != null) {
            Box(Modifier.align(Alignment.BottomCenter).fillMaxWidth().height(bottomHeight), contentAlignment = Alignment.Center) {
                bottom()
            }
        }
    }
}

/** Tiêu đề kem viền đen mực: ưu tiên một dòng, cho phép hai dòng khi tên dài hoặc người dùng phóng chữ. */
@Composable
private fun HeaderTitle(title: String, modifier: Modifier = Modifier) {
    val c = BumpTheme.colors
    val base = BumpTheme.typography.title
    val measurer = rememberTextMeasurer()
    val outlinePx = with(LocalDensity.current) { 4.dp.toPx() } // nét 4dp vẽ giữa viền chữ -> lộ ra ngoài 2dp (SUA-LAN-2)
    val top = BumpScale.headerTitle().value.toInt()
    val minimum = if (LocalDensity.current.fontScale >= 1.5f) 12 else 14
    BoxWithConstraints(modifier, contentAlignment = Alignment.Center) {
        val maxPx = constraints.maxWidth
        val maxH = constraints.maxHeight
        val (size, lines) = remember(title, maxPx, maxH, top, minimum, base, measurer) {
            // Ưu tiên một dòng, cho tên quán dài xuống hai dòng nếu cả hai vừa chiều cao.
            val bounds = Constraints(maxWidth = maxPx, maxHeight = maxH)
            fun fits(sp: Int, count: Int) = !measurer.measure(
                title, base.copy(fontSize = sp.sp, lineHeight = (sp * 1.25f).sp),
                maxLines = count, constraints = bounds,
            ).hasVisualOverflow
            val oneLine = (top downTo 18).firstOrNull { fits(it, 1) }
            if (oneLine != null) oneLine to 1
            else ((22 downTo minimum).firstOrNull { fits(it, 2) } ?: minimum) to 2
        }
        val style = base.copy(fontSize = size.sp, lineHeight = (size * 1.25f).sp)
        // lớp dưới: viền đen mực (trình đọc màn hình bỏ qua lớp này)
        Text(
            title,
            style = style.copy(drawStyle = Stroke(width = outlinePx, join = StrokeJoin.Round)),
            color = c.ink,
            maxLines = lines,
            overflow = TextOverflow.Ellipsis,
            textAlign = TextAlign.Center,
            modifier = Modifier.clearAndSetSemantics { },
        )
        // lớp trên: thân chữ kem
        Text(
            title,
            style = style,
            color = c.paper,
            maxLines = lines,
            overflow = TextOverflow.Ellipsis,
            textAlign = TextAlign.Center,
            modifier = Modifier.semantics { heading() },
        )
    }
}

@Composable
private fun Block(
    modifier: Modifier,
    color: Color,
    seed: Int,
    contentHeight: Dp,
    bottomHeight: Dp,
    content: @Composable () -> Unit,
) {
    Column(modifier.fillMaxHeight().background(color).paperGrain(BumpTheme.colors.ink, seed = seed)) {
        Box(
            Modifier
                .statusBarsPadding()
                .fillMaxWidth()
                .height(contentHeight),
            contentAlignment = Alignment.Center,
        ) { content() }
        if (bottomHeight > 0.dp) Box(Modifier.height(bottomHeight))
    }
}

@Composable
private fun ActionIcon(action: HeaderAction, tint: Color, touch: Dp) {
    Box(
        Modifier
            .size(touch)
            .clip(CircleShape)
            .clickable(role = Role.Button, onClickLabel = null, onClick = action.onClick)
            .semantics { },
        contentAlignment = Alignment.Center,
    ) {
        Box {
            // mũi tên "←" dẹt (ảnh 192×121): mockup dài 0,1W -> khung 0,107W (phần nét chiếm 0,93 khung); icon khác 0,09W
            val iconSize = if (action.icon == BumpIcons.Back) BumpScale.headerIcon() * (0.107f / 0.09f) else BumpScale.headerIcon()
            ColorIcon(action.icon, iconSize, fill = if (action.filled) tint else null, stroke = tint, contentDescription = action.contentDescription)
            if (action.badge) {
                Box(
                    Modifier
                        .align(Alignment.TopEnd)
                        .size(9.dp)
                        .background(BumpTheme.colors.brick, CircleShape)
                        .handBorder(BumpTheme.colors.paper, CircleShape, seed = 3, width = 1.5.dp, cornerJitter = 0.dp),
                )
            }
        }
    }
}

@Preview(widthDp = 360, showBackground = true)
@Composable
private fun BumpHeaderPreview() {
    BumpTheme {
        Column {
            BumpHeader(
                title = stringResource(R.string.result_title),
                start = HeaderAction(BumpIcons.Back, stringResource(R.string.cd_back), {}),
                end = listOf(HeaderAction(BumpIcons.Bell, stringResource(R.string.cd_nav_notifications), {}, badge = true)),
            )
            BumpHeader(
                title = "Bánh tráng nướng Đà Lạt",
                start = HeaderAction(BumpIcons.Back, stringResource(R.string.cd_back), {}),
                end = listOf(
                    // preview 2 icon: chỉ dùng chuỗi chung (strings.xml) để thành phần không phụ thuộc chuỗi của màn
                    HeaderAction(BumpIcons.Person, stringResource(R.string.cd_nav_profile), {}),
                    HeaderAction(BumpIcons.Bell, stringResource(R.string.cd_nav_notifications), {}, badge = true),
                ),
            )
        }
    }
}
