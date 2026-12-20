package com.pbl4.food.v2.ui.components

import androidx.annotation.DrawableRes
import androidx.compose.foundation.Image
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.size
import androidx.compose.material3.Icon
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ColorFilter
import com.pbl4.food.v2.ui.theme.DesignWidth
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.TextUnit
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.pbl4.food.v2.R
import com.pbl4.food.v2.ui.theme.BumpTheme

/**
 * Thang cỡ thống nhất theo bề ngang màn W (SUA-LAN-2 mục 2). Mockup 9:19,5 gần bằng realme 360×800 nên số đo theo W
 * dùng được trực tiếp. Mỗi cỡ có giới hạn trên/dưới để máy rất hẹp / rất rộng không vỡ bố cục.
 */
object BumpScale {
    /** Cùng một khung cho màn chính, hộp thoại và popup, kể cả khi cửa sổ rộng hơn khung. */
    fun w(): Float = DesignWidth

    @Composable
    fun sp(fraction: Float, min: Float, max: Float): TextUnit = (w() * fraction).coerceIn(min, max).sp

    @Composable
    fun dp(fraction: Float, min: Float, max: Float): Dp = (w() * fraction).coerceIn(min, max).dp

    // ---- chữ ----
    /** Tiêu đề header 0,085W Bold (28–34sp) */
    @Composable fun headerTitle(): TextUnit = sp(0.085f, 28f, 34f)

    /** Chữ nút chính / nút viền 0,072W Bold (24–30sp) */
    @Composable fun button(): TextUnit = sp(0.072f, 24f, 30f)

    /** Chữ hàng (Cài đặt, kết quả tìm kiếm) 0,075W SemiBold (25–30sp) */
    @Composable fun row(): TextUnit = sp(0.075f, 25f, 30f)

    /** Tiêu đề mục (MÓN, QUÁN) 0,085W Bold in hoa (28–34sp) */
    @Composable fun section(): TextUnit = sp(0.085f, 28f, 34f)

    /** Placeholder / chữ trong ô nhập 0,068W SemiBold (22–28sp) */
    @Composable fun field(): TextUnit = sp(0.068f, 22f, 28f)

    /** Chữ phụ (2 giờ, 120 m, 12/30) 0,05W Regular (16–20sp) */
    @Composable fun small(): TextUnit = sp(0.05f, 16f, 20f)

    /** Nhãn tab nhỏ (Sách khám phá) 0,03W SemiBold, 1 dòng (10–12sp) */
    @Composable fun tab(): TextUnit = sp(0.03f, 10f, 12f)

    // ---- khối ----
    /** Nút chính cao 0,165W */
    @Composable fun buttonHeight(): Dp = dp(0.165f, 52f, 72f)

    /** Ô nhập cao 0,16W */
    @Composable fun fieldHeight(): Dp = dp(0.16f, 52f, 70f)

    // ---- icon ----
    @Composable fun navIcon(): Dp = dp(0.085f, 28f, 38f)
    @Composable fun headerIcon(): Dp = dp(0.09f, 28f, 40f)
    @Composable fun fieldIcon(): Dp = dp(0.10f, 28f, 44f)
    @Composable fun rowIcon(): Dp = dp(0.15f, 44f, 64f)
    @Composable fun pinIcon(): Dp = dp(0.07f, 22f, 32f)

    /** Màu placeholder ô nhập (SUA-LAN-2 mục 2) */
    val PlaceholderColor = Color(0xFF9A958A)

    /** Màu chữ đồng hồ OTP (SUA-LAN-2 Trang 19) */
    val MutedColor = Color(0xFF7A766C)
}

/** Kiểu chữ theo thang: [weight] + cỡ [size], cao dòng 1,2 lần, cùng font chữ hẹp. */
@Composable
fun scaled(size: TextUnit, weight: FontWeight): TextStyle =
    BumpTheme.typography.title.copy(fontSize = size, lineHeight = size * 1.2f, fontWeight = weight)

/** Lớp lòng (ic_x_fill) của icon vẽ tay, tạo bằng xử lý ảnh (SUA-LAN-2 mục 3). Icon không có lòng kín trả null. */
@DrawableRes
fun iconFillRes(@DrawableRes icon: Int): Int? = when (icon) {
    R.drawable.ic_home -> R.drawable.ic_home_fill
    R.drawable.ic_compass -> R.drawable.ic_compass_fill
    R.drawable.ic_chat -> R.drawable.ic_chat_fill
    R.drawable.ic_bell -> R.drawable.ic_bell_fill
    R.drawable.ic_person -> R.drawable.ic_person_fill
    R.drawable.ic_camera -> R.drawable.ic_camera_fill
    R.drawable.ic_heart -> R.drawable.ic_heart_fill
    R.drawable.ic_pin -> R.drawable.ic_pin_fill
    R.drawable.ic_lock -> R.drawable.ic_lock_fill
    R.drawable.ic_mail -> R.drawable.ic_mail_fill
    R.drawable.ic_globe -> R.drawable.ic_globe_fill
    R.drawable.ic_star -> R.drawable.ic_star_fill
    R.drawable.ic_send -> R.drawable.ic_send_fill
    R.drawable.ic_warning -> R.drawable.ic_warning_fill
    R.drawable.ic_bulb -> R.drawable.ic_bulb_fill
    R.drawable.ic_hand_phone -> R.drawable.ic_hand_phone_fill
    R.drawable.ic_pencil -> R.drawable.ic_pencil_fill
    R.drawable.ic_bowl -> R.drawable.ic_bowl_fill
    R.drawable.ic_storefront -> R.drawable.ic_storefront_fill
    R.drawable.ic_bookmark -> R.drawable.ic_bookmark_fill
    R.drawable.ic_chat_double -> R.drawable.ic_chat_double_fill
    R.drawable.ic_settings -> R.drawable.ic_settings_fill
    R.drawable.ic_search -> R.drawable.ic_search_fill
    R.drawable.ic_sync -> R.drawable.ic_sync_fill
    else -> null
}

/**
 * Icon vẽ màu sẵn (asset-icon-C.png, Gemini lượt C) cho đúng cặp icon + màu lòng mockup; null = dùng 2 lớp lòng + nét.
 * Chỉ thay khi nét là mực (mặc định), để nav chưa chọn / cảnh báo đỏ vẫn giữ kiểu nét màu.
 */
@DrawableRes
private fun colorIconRes(@DrawableRes icon: Int, fill: Color, c: com.pbl4.food.v2.ui.theme.BumpColors): Int? = when (icon) {
    R.drawable.ic_globe -> R.drawable.ic_globe_color
    R.drawable.ic_mail -> R.drawable.ic_mail_color
    R.drawable.ic_camera -> if (fill == c.turmeric) R.drawable.ic_camera_color else null
    R.drawable.ic_lock -> if (fill == c.turmeric) R.drawable.ic_lock_color else null
    R.drawable.ic_person -> if (fill == c.turmeric) R.drawable.ic_person_color else null
    R.drawable.ic_heart -> if (fill == c.brick) R.drawable.ic_heart_color else null
    R.drawable.ic_pin -> when (fill) {
        c.brick -> R.drawable.ic_pin_color
        c.turmeric -> R.drawable.ic_pin_color_yellow
        else -> null
    }
    else -> null
}

/**
 * Icon có màu (SUA-LAN-2 mục 3): ảnh màu lượt C nếu có ([colorIconRes]); không thì lớp lòng tô [fill] + lớp nét tô [stroke].
 */
@Composable
fun ColorIcon(
    @DrawableRes icon: Int,
    size: Dp,
    modifier: Modifier = Modifier,
    fill: Color? = null,
    stroke: Color = BumpTheme.colors.ink,
    contentDescription: String? = null,
) {
    val c = BumpTheme.colors
    val colorRes = if (fill != null && stroke == c.ink) colorIconRes(icon, fill, c) else null
    if (colorRes != null) {
        Image(painterResource(colorRes), contentDescription = contentDescription, modifier = modifier.size(size))
        return
    }
    Box(modifier.size(size), contentAlignment = Alignment.Center) {
        val fillRes = if (fill != null) iconFillRes(icon) else null
        if (fillRes != null && fill != null) {
            Image(painterResource(fillRes), contentDescription = null, colorFilter = ColorFilter.tint(fill), modifier = Modifier.size(size))
        }
        Icon(painterResource(icon), contentDescription = contentDescription, tint = stroke, modifier = Modifier.size(size))
    }
}
