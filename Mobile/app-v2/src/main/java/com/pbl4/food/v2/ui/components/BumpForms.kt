package com.pbl4.food.v2.ui.components

import androidx.compose.ui.res.painterResource
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Email
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.rotate
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextDecoration
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.TextUnit
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.pbl4.food.v2.ui.theme.BumpTheme
import androidx.compose.ui.platform.LocalDensity
import com.pbl4.food.v2.ui.theme.isCompactHeight
import com.pbl4.food.v2.ui.theme.ScaledDialog
import kotlin.math.cos
import kotlin.math.sin

/**
 * Ô nhập (Trang 12, 14, 16, 18, 19): nền kem, viền mực trơn, icon trái tùy chọn, cao 52dp. [placeholder] chỉ là nhãn
 * ngắn ("Email", "Mật khẩu"), không câu gợi ý dài (spec 1.6); ô bình luận Trang 12 để trống (spec 1.11).
 */
@Composable
fun BumpTextField(
    value: String,
    onValueChange: (String) -> Unit,
    modifier: Modifier = Modifier,
    placeholder: String? = null,
    icon: Int? = null,
    iconTint: Color? = null,
    keyboardOptions: KeyboardOptions = KeyboardOptions.Default,
    keyboardActions: KeyboardActions = KeyboardActions.Default,
    visualTransformation: VisualTransformation = VisualTransformation.None,
    seed: Int = 61,
    enabled: Boolean = true,
    trailingIcon: Int? = null,
    /** Màu lòng icon (SUA-LAN-2 mục 3: phong bì kem, ổ khóa / người vàng nghệ); null = chỉ nét */
    iconFill: androidx.compose.ui.graphics.Color? = null,
    height: Dp? = null,
    textStyle: TextStyle? = null,
    iconSize: Dp? = null,
    shape: androidx.compose.ui.graphics.Shape? = null,
    trailingDescription: String? = null,
    onTrailing: () -> Unit = {},
    /** Viền báo lỗi (Đăng nhập lỗi, mockup bump-man-thieu-3: ô Mật khẩu viền đỏ gạch dày) */
    errorBorder: Color? = null,
    /** > 1 = ô nhiều dòng (sửa chú thích / bình luận, A4): cao tối thiểu [minLines] dòng, giãn tới [maxLines] rồi cuộn trong ô */
    minLines: Int = 1,
    maxLines: Int = minLines,
) {
    val c = BumpTheme.colors
    val shape = shape ?: BumpTheme.shapes.small
    val multi = minLines > 1
    BasicTextField(
        value = value,
        onValueChange = onValueChange,
        enabled = enabled,
        singleLine = !multi,
        minLines = minLines,
        maxLines = if (multi) maxOf(maxLines, minLines) else 1,
        textStyle = (textStyle ?: fieldText()).copy(color = c.ink),
        cursorBrush = SolidColor(c.ink),
        keyboardOptions = keyboardOptions,
        keyboardActions = keyboardActions,
        visualTransformation = visualTransformation,
        modifier = modifier,
        decorationBox = { inner ->
            Row(
                Modifier
                    .fillMaxWidth()
                    .heightIn(min = height ?: BumpScale.fieldHeight())
                    .clip(shape)
                    .background(c.paper)
                    .handBorder(errorBorder ?: c.ink, shape, seed = seed, width = if (errorBorder != null) 3.5.dp else 2.dp)
                    .padding(horizontal = 12.dp, vertical = if (multi) 10.dp else 0.dp),
                verticalAlignment = if (multi) Alignment.Top else Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(10.dp),
            ) {
                if (icon != null) ColorIcon(icon, iconSize ?: BumpScale.fieldIcon(), fill = iconFill, stroke = if (iconFill != null) c.ink else iconTint ?: c.ink)
                Box(Modifier.weight(1f), contentAlignment = if (multi) Alignment.TopStart else Alignment.CenterStart) {
                    if (value.isEmpty() && placeholder != null) {
                        FittedLabel(
                            placeholder, (textStyle ?: fieldText()).copy(color = BumpScale.PlaceholderColor),
                            align = TextAlign.Start, maxLines = if (LocalDensity.current.fontScale >= 1.5f) 2 else 1,
                        )
                    }
                    inner()
                }
                if (trailingIcon != null) {
                    Box(
                        Modifier.size(44.dp).clickable(role = Role.Button, onClick = onTrailing),
                        contentAlignment = Alignment.Center,
                    ) { Icon(painterResource(trailingIcon), contentDescription = trailingDescription, tint = c.ink, modifier = Modifier.size(26.dp)) }
                }
            }
        },
    )
}

/** Chữ trong ô nhập: chữ hẹp SemiBold 0,068W (SUA-LAN-2 mục 2). */
@Composable
private fun fieldText(): TextStyle = scaled(BumpScale.field(), androidx.compose.ui.text.font.FontWeight.SemiBold)

/** Nút phụ chữ (Google, Đăng xuất…): nền kem viền mực, cao 52dp, bo 14dp. [color] = màu viền và chữ. */
@Composable
fun BumpOutlineButton(
    text: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    color: Color = BumpTheme.colors.ink,
    seed: Int = 71,
    weight: androidx.compose.ui.text.font.FontWeight = androidx.compose.ui.text.font.FontWeight.Bold,
    textSize: androidx.compose.ui.unit.TextUnit? = null,
    horizontalPadding: Dp = 16.dp,
) {
    val c = BumpTheme.colors
    val shape = BumpTheme.shapes.button
    Box(
        modifier
            .height(buttonHeight())
            .clip(shape)
            .background(c.paper)
            .clickable(role = Role.Button, onClick = onClick)
            .handBorder(color, shape, seed = seed)
            .padding(horizontal = horizontalPadding),
        contentAlignment = Alignment.Center,
    ) {
        val style = buttonText().copy(fontWeight = weight)
        FittedLabel(text, style.copy(fontSize = textSize ?: style.fontSize, color = color))
    }
}

/** Liên kết chữ gạch chân (Đăng ký / Đăng nhập), vùng chạm 48dp. */
@Composable
fun BumpTextLink(
    text: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    color: Color = BumpTheme.colors.ink,
    weight: androidx.compose.ui.text.font.FontWeight = androidx.compose.ui.text.font.FontWeight.Bold,
    /** null = thang hàng 0,075W; link phụ nhỏ (Trang 5 "Không phải món này?") truyền cỡ nhỏ hơn */
    textSize: androidx.compose.ui.unit.TextUnit? = null,
) {
    Box(
        modifier
            .heightIn(min = 48.dp)
            .clickable(role = Role.Button, onClick = onClick)
            .padding(horizontal = 12.dp),
        contentAlignment = Alignment.Center,
    ) {
        Text(
            text,
            style = scaled(textSize ?: BumpScale.row(), weight).copy(textDecoration = TextDecoration.Underline),
            textAlign = TextAlign.Center,
            color = color,
        )
    }
}

/** Logo chữ S (bump-logo.png cắt tròn, spec 1.9 + quy tắc 0A). Dùng ở Màn chào, Đăng nhập, Đăng ký, góc thẻ tem. */
@Composable
fun BumpLogo(size: Dp, modifier: Modifier = Modifier) {
    androidx.compose.foundation.Image(
        androidx.compose.ui.res.painterResource(com.pbl4.food.v2.R.drawable.bump_logo),
        contentDescription = null,
        modifier = modifier.size(size),
    )
}

/** Chữ có viền (cách của tiêu đề header, spec 1.15-B): vẽ nét viền trước, thân chữ đè lên. */
@Composable
fun OutlinedText(
    text: String,
    style: TextStyle,
    fontSize: TextUnit,
    fill: Color,
    outline: Color,
    modifier: Modifier = Modifier,
    outlineWidth: Dp = 3.dp,
) {
    val sized = style.copy(fontSize = fontSize, lineHeight = fontSize * 1.1f)
    val px = with(LocalDensity.current) { outlineWidth.toPx() }
    Box(modifier, contentAlignment = Alignment.Center) {
        Text(text, style = sized.copy(drawStyle = Stroke(width = px * 2, join = StrokeJoin.Round)), color = outline, textAlign = TextAlign.Center)
        Text(text, style = sized, color = fill, textAlign = TextAlign.Center)
    }
}

/**
 * Hộp thoại (mockup bump-man-thieu-4/5.png): thẻ kem viền mực dày, rộng 0,84W, đặt giữa màn, nền phía sau tối mờ.
 * Tiêu đề chữ hẹp đậm màu mực ở giữa; [illustration] (nếu có) dưới tiêu đề; [content]; các nút xếp dọc rộng hết hộp.
 * Cách gọi ngắn: [confirmText] (nút chính vàng nghệ, [destructive] = nền đỏ gạch chữ kem) rồi [dismissText] (nút viền).
 * Thứ tự / kiểu nút khác (Đăng xuất: nút viền đỏ trước, nút chính "Ở lại" sau) thì truyền [buttons].
 */
@Composable
fun BumpDialog(
    title: String,
    onDismiss: () -> Unit,
    confirmText: String? = null,
    onConfirm: () -> Unit = {},
    dismissText: String? = null,
    destructive: Boolean = false,
    /** Cỡ chữ các nút mặc định (null = thang nút 0,072W). Hộp thoại Cài đặt truyền [dialogTextSize]. */
    buttonTextSize: androidx.compose.ui.unit.TextUnit? = null,
    illustration: (@Composable () -> Unit)? = null,
    buttons: (@Composable androidx.compose.foundation.layout.ColumnScope.() -> Unit)? = null,
    content: @Composable () -> Unit = {},
) {
    val c = BumpTheme.colors
    val shape = BumpTheme.shapes.card
    val w = BumpScale.w().dp
    ScaledDialog(onDismiss, scrollInsideCard = true) {
        val compact = isCompactHeight
        Column(
            Modifier
                .width(w * if (compact) 0.9f else 0.84f)
                .clip(shape)
                .background(c.paper)
                .paperGrain(c.ink, seed = 82)
                .handBorder(c.ink, shape, seed = 81, width = 3.dp)
                .padding(vertical = 5.dp)
                .verticalScroll(rememberScrollState())
                .padding(horizontal = w * 0.06f)
                .padding(top = if (compact) 11.dp else w * 0.08f - 5.dp, bottom = if (compact) 11.dp else w * 0.06f - 5.dp),
            verticalArrangement = Arrangement.spacedBy(if (compact) 10.dp else w * 0.05f),
            horizontalAlignment = Alignment.CenterHorizontally,
        ) {
            val titleStyle = if (compact) scaled(BumpScale.headerTitle(), androidx.compose.ui.text.font.FontWeight.Bold) else dialogTitle()
            Text(title, style = titleStyle, color = c.ink, textAlign = TextAlign.Center)
            illustration?.invoke()
            content()
            when {
                buttons != null -> buttons()
                else -> {
                    if (confirmText != null) {
                        if (destructive) BumpDangerButton(confirmText, onConfirm, Modifier.fillMaxWidth(), textSize = buttonTextSize)
                        else BumpButton(confirmText, onConfirm, Modifier.fillMaxWidth(), textSize = buttonTextSize)
                    }
                    if (dismissText != null) BumpOutlineButton(dismissText, onDismiss, Modifier.fillMaxWidth(), textSize = buttonTextSize)
                }
            }
        }
    }
}

/** Tiêu đề hộp thoại: chữ hẹp Bold 0,11W (spec không có vai trò này -> theo mockup bump-man-thieu-4/5: "Đổi email" rộng 0,41W). */
@Composable
fun dialogTitle(): TextStyle = scaled(BumpScale.sp(0.11f, 32f, 44f), androidx.compose.ui.text.font.FontWeight.Bold)

/** Câu trong hộp thoại: vai trò "chữ hàng" của thang cỡ 0,075W Regular, căn giữa. */
@Composable
fun dialogBody(): TextStyle = scaled(BumpScale.row(), androidx.compose.ui.text.font.FontWeight.Normal)

/**
 * Cỡ chữ to của các hộp thoại Cài đặt (mockup bump-man-thieu-4/5: chữ hoa của câu và nút cao 0,071W; thang 0,075W chỉ
 * ra 0,054W trên realme, thấp hơn 24%). Đo 15/11: chữ hoa ≈ 0,716 cỡ chữ -> 0,099W (30–40sp).
 */
@Composable
fun dialogTextSize(): androidx.compose.ui.unit.TextUnit = BumpScale.sp(0.099f, 30f, 40f)

/** Câu trong hộp thoại Cài đặt, cỡ [dialogTextSize] Regular (hộp "Có phải quán này?" vẫn dùng [dialogBody] như mockup). */
@Composable
fun dialogBodyLarge(): TextStyle = scaled(dialogTextSize(), androidx.compose.ui.text.font.FontWeight.Normal)

/** Nút việc khó hoàn tác (Tạo lại khóa): nền đỏ gạch, chữ kem, viền mực. */
@Composable
fun BumpDangerButton(
    text: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    seed: Int = 73,
    textSize: androidx.compose.ui.unit.TextUnit? = null,
) {
    val c = BumpTheme.colors
    val shape = BumpTheme.shapes.button
    Box(
        modifier
            .height(buttonHeight())
            .clip(shape)
            .background(c.brick)
            .paperGrain(c.ink, seed = seed)
            .clickable(role = Role.Button, onClick = onClick)
            .handBorder(c.ink, shape, seed = seed)
            .padding(horizontal = 16.dp),
        contentAlignment = Alignment.Center,
    ) {
        FittedLabel(text, buttonText().copy(fontSize = textSize ?: BumpScale.button(), color = c.paper))
    }
}

/** Ảnh đại diện tròn viền mực; chưa có ảnh, đang tải hay link hỏng thì tranh mặc định illus_avatar_default (không dùng chữ cái, SUA-TRANG-10-17). */
@Composable
fun Avatar(name: String, size: Dp, modifier: Modifier = Modifier, url: String? = null) {
    val c = BumpTheme.colors
    Box(
        modifier
            .size(size)
            .clip(CircleShape)
            .background(c.paper)
            .handBorder(c.ink, CircleShape, seed = 91, width = 2.dp),
        contentAlignment = Alignment.Center,
    ) {
        val default = @Composable {
            androidx.compose.foundation.Image(
                androidx.compose.ui.res.painterResource(com.pbl4.food.v2.R.drawable.illus_avatar_default),
                contentDescription = name,
                modifier = Modifier.fillMaxSize(),
            )
        }
        if (url != null) com.pbl4.food.v2.ui.common.RemoteImage(url, name, Modifier.fillMaxSize(), placeholder = default) else default()
    }
}

@Preview(showBackground = true, backgroundColor = 0xFFF3EEE0, widthDp = 360)
@Composable
private fun FormsPreview() {
    BumpTheme {
        Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
            BumpLogo(120.dp, Modifier.rotate(0f))
            BumpTextField("", {}, placeholder = "Email", icon = BumpIcons.Mail)
            BumpOutlineButton("Google", {}, Modifier.fillMaxWidth())
            BumpTextLink("Đăng ký", {})
            Avatar("Minh Anh", 64.dp)
        }
    }
}
