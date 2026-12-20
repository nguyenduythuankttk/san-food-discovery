package com.pbl4.food.v2.ui.components

import androidx.compose.ui.res.painterResource
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.LocationOn
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Shape
import com.pbl4.food.v2.ui.i18n.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.foundation.text.BasicText
import androidx.compose.foundation.text.TextAutoSize
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.em
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.pbl4.food.v2.R
import com.pbl4.food.v2.ui.theme.BumpTheme

/**
 * Nút chính (spec 1.5): nền vàng nghệ, chữ đen mực 18sp đậm, cao 52dp, bo 14dp, viền tay. Tối đa 2 từ.
 * [icon] tùy chọn, đặt trước chữ (vd ghim ở nút "Tìm quán" Trang 6); icon chỉ minh họa, trình đọc màn hình đọc chữ.
 */
@Composable
fun BumpButton(
    text: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    icon: Int? = null,
    seed: Int = 31,
    textSize: androidx.compose.ui.unit.TextUnit? = null,
    /** Chữ phụ sát mép phải (vd dấu "✓" ngôn ngữ đang chọn, mockup bump-man-thieu-4) */
    trailingText: String? = null,
    /** Đang gửi: vòng xoay mực nhỏ thay cho chữ (mockup bump-man-thieu-3 "Đăng nhập lỗi") */
    loading: Boolean = false,
    /** Lề trong 2 bên (mặc định 16dp). Nút hẹp cạnh nhau (hộp "Có phải quán này?") dùng lề nhỏ để chữ to vừa nút. */
    horizontalPadding: androidx.compose.ui.unit.Dp = 16.dp,
) {
    val c = BumpTheme.colors
    val shape = BumpTheme.shapes.button
    Box(
        modifier
            .height(buttonHeight())
            .clip(shape)
            .background(c.turmeric)
            .paperGrain(c.ink, seed = seed)
            .clickable(role = Role.Button, enabled = !loading, onClick = onClick)
            .handBorder(c.ink, shape, seed = seed)
            .padding(horizontal = horizontalPadding),
        contentAlignment = Alignment.Center,
    ) {
        if (loading) {
            androidx.compose.material3.CircularProgressIndicator(
                color = c.ink, trackColor = c.turmeric, strokeWidth = 3.5.dp, modifier = Modifier.size(BumpScale.dp(0.11f, 34f, 46f)),
            )
            return@Box
        }
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp, Alignment.CenterHorizontally),
        ) {
            if (icon != null) Icon(painterResource(icon), contentDescription = null, tint = c.contentOn(c.turmeric), modifier = Modifier.size(22.dp))
            FittedLabel(
                text, buttonText().copy(fontSize = textSize ?: BumpScale.button(), color = c.contentOn(c.turmeric)),
                Modifier.weight(1f, fill = false),
            )
            if (trailingText != null) Text(trailingText, style = buttonText(), color = c.contentOn(c.turmeric))
        }
    }
}

/** Chỉ co nhãn trong khung hữu hạn, không thay đổi cỡ chữ hệ thống của phần nội dung. */
@Composable
internal fun FittedLabel(
    text: String,
    style: TextStyle,
    modifier: Modifier = Modifier,
    align: TextAlign = TextAlign.Center,
    maxLines: Int = 1,
) {
    BasicText(
        text, modifier = modifier, maxLines = maxLines, overflow = TextOverflow.Ellipsis,
        style = style.copy(textAlign = align, lineHeight = 1.18.em),
        autoSize = TextAutoSize.StepBased(minFontSize = minOf(14f, style.fontSize.value).sp, maxFontSize = style.fontSize),
    )
}

/** Chữ nút chính / nút viền: chữ hẹp Bold 0,072W (24–30sp, SUA-LAN-2 mục 2). */
@Composable
fun buttonText(): androidx.compose.ui.text.TextStyle = scaled(BumpScale.button(), androidx.compose.ui.text.font.FontWeight.Bold)

/** Cao nút chính 0,165W (SUA-LAN-2 mục 2). */
@Composable
fun buttonHeight(): androidx.compose.ui.unit.Dp = BumpScale.buttonHeight()

/**
 * Nút phụ (spec 1.5): nền kem, viền đen mực, icon 24dp, không chữ.
 * Mặc định tròn 52dp. [shape] khác hình tròn (vd nút ghim cạnh "Chi tiết", spec 1.14): cao 52dp bằng nút chính,
 * bề ngang do [modifier] quyết định (tối thiểu 52dp).
 */
@Composable
fun BumpIconButton(
    icon: Int,
    contentDescription: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    shape: Shape = CircleShape,
    seed: Int = 32,
    fill: androidx.compose.ui.graphics.Color? = null,
) {
    val c = BumpTheme.colors
    Box(
        modifier
            .then(if (shape == CircleShape) Modifier.size(52.dp) else Modifier.height(52.dp).widthIn(min = 52.dp))
            .clip(shape)
            .background(c.paper)
            .clickable(role = Role.Button, onClick = onClick)
            .handBorder(c.ink, shape, seed = seed),
        contentAlignment = Alignment.Center,
    ) {
        ColorIcon(icon, BumpScale.dp(0.075f, 24f, 32f), fill = fill, contentDescription = contentDescription)
    }
}

@Preview(showBackground = true, backgroundColor = 0xFFF3EEE0)
@Composable
private fun BumpButtonPreview() {
    BumpTheme {
        Row(Modifier.padding(16.dp), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
            BumpButton(stringResource(R.string.result_details), {}, Modifier.weight(1f, fill = false))
            BumpIconButton(BumpIcons.Pin, stringResource(R.string.cd_show_stores), {})
        }
    }
}
