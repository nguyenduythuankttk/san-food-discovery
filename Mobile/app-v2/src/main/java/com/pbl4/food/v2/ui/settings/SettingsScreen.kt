package com.pbl4.food.v2.ui.settings

import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.style.TextAlign
import com.pbl4.food.v2.ui.components.dialogBody
import com.pbl4.food.v2.ui.components.dialogBodyLarge
import com.pbl4.food.v2.ui.components.dialogTextSize
import androidx.compose.ui.res.painterResource
import com.pbl4.food.v2.ui.components.ChevronRight
import androidx.compose.foundation.background
import com.pbl4.food.v2.ui.components.scaled
import com.pbl4.food.v2.ui.components.ColorIcon
import com.pbl4.food.v2.ui.components.BumpScale
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.graphics.Color
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.Image
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material.icons.filled.Email
import androidx.compose.material.icons.filled.Lock
import androidx.compose.material3.Icon
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import com.pbl4.food.v2.ui.i18n.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.input.KeyboardType
import com.pbl4.food.v2.ui.components.FittedLabel
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.coerceIn
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.max
import androidx.compose.ui.unit.sp
import com.pbl4.food.v2.R
import com.pbl4.food.v2.data.AppLanguage
import com.pbl4.food.v2.data.displayLanguageKey
import com.pbl4.food.v2.ui.i18n.currentAppLanguage
import java.util.Locale
import com.pbl4.food.v2.ui.components.BumpBottomNav
import com.pbl4.food.v2.ui.components.BumpButton
import com.pbl4.food.v2.ui.components.BumpDialog
import com.pbl4.food.v2.ui.components.BumpHeader
import com.pbl4.food.v2.ui.components.BumpIcons
import com.pbl4.food.v2.ui.components.BumpOutlineButton
import com.pbl4.food.v2.ui.components.BumpTab
import com.pbl4.food.v2.ui.components.BumpTextField
import com.pbl4.food.v2.ui.components.BumpTextLink
import com.pbl4.food.v2.ui.components.HeaderAction
import com.pbl4.food.v2.ui.components.handBorder
import com.pbl4.food.v2.ui.components.paperGrain
import com.pbl4.food.v2.ui.theme.BumpTheme

/** Camera của tài khoản trên Trang 15 (camera đầu tiên; có nhiều camera thì chọn ở Trang 4). */
@Immutable
data class SettingsCamera(val id: Long, val name: String, val online: Boolean, val isOwner: Boolean)

/** [language] là lựa chọn đã lưu: "system" hoặc mã ngôn ngữ BCP 47. */
@Immutable
data class SettingsUiState(
    val language: String,
    val camera: SettingsCamera?,
    val email: String,
    /** Địa chỉ máy chủ app đang gọi; chỉ truyền ở bản debug (chuyển từ màn Đăng nhập sang, SUA-TRANG-10-17) */
    val serverUrl: String? = null,
)

/**
 * Trang 15 — Cài đặt (mockup bump-dot-D.png, khung phải; số đo SUA-LAN-2): hàng 1 cao 0,28W, hàng 2–4 cao 0,23W, cách 0,035W, icon 0,15W:
 * ngôn ngữ (địa cầu + nút vàng nghệ tên ngôn ngữ), camera (máy ảnh + tên + chấm trạng thái + nút tạo lại khóa),
 * Đổi email, Đổi mật khẩu (mũi tên); nút "Đăng xuất" viền đỏ gạch. Thanh dưới: tab người sáng.
 * Đổi mật khẩu chưa có API: bấm báo "chưa hỗ trợ" (người dùng chốt 13/11).
 */
@Composable
fun SettingsScreen(
    state: SettingsUiState,
    onBack: () -> Unit,
    onLanguage: () -> Unit,
    onRotateKey: () -> Unit,
    onChangeEmail: () -> Unit,
    onChangePassword: () -> Unit,
    onLogout: () -> Unit,
    onPrivacy: () -> Unit,
    onSelectTab: (BumpTab) -> Unit,
    modifier: Modifier = Modifier,
) {
    val c = BumpTheme.colors
    BoxWithConstraints(modifier.fillMaxSize()) {
        val w = maxWidth
        val side = max(w * 0.05f, 16.dp)
        val row1H = w * 0.28f // hàng ngôn ngữ (SUA-LAN-2 Trang 15)
        val rowH = w * 0.23f // hàng 2–4
        val icon = BumpScale.rowIcon() // 0,15W
        Scaffold(
            containerColor = c.paper,
            contentWindowInsets = WindowInsets(0, 0, 0, 0),
            topBar = {
                BumpHeader(
                    title = stringResource(R.string.settings_title),
                    start = HeaderAction(BumpIcons.Back, stringResource(R.string.cd_back), onBack),
                )
            },
            bottomBar = { BumpBottomNav(selected = BumpTab.Profile, onSelect = onSelectTab) },
        ) { inner ->
            BoxWithConstraints(Modifier.padding(inner).fillMaxSize().paperGrain(c.ink, seed = 151)) {
                Column(
                    Modifier
                        .verticalScroll(rememberScrollState())
                        .fillMaxWidth()
                        .heightIn(min = maxHeight)
                        .padding(horizontal = side, vertical = w * 0.05f),
                    verticalArrangement = Arrangement.spacedBy(w * 0.035f),
                ) {
                    // ngôn ngữ: quả địa cầu có màu 0,17W + chip tên ngôn ngữ (viết bằng chính ngôn ngữ đó)
                    SettingRow(row1H, 151, onLanguage, stringResource(R.string.cd_settings_language)) {
                        ColorIcon(BumpIcons.Globe, w * 0.17f, fill = GlobeBlue) // ảnh màu ic_globe_color (lượt C)
                        Box(Modifier.weight(1f), contentAlignment = Alignment.CenterEnd) {
                            Box(
                                Modifier
                                    .clip(BumpTheme.shapes.small)
                                    .background(c.turmeric)
                                    .handBorder(c.ink, BumpTheme.shapes.small, seed = 152, width = 2.dp)
                                    .padding(horizontal = 14.dp, vertical = 6.dp),
                            ) {
                                val label = if (state.language == AppLanguage.SYSTEM) {
                                    stringResource(R.string.lang_system_current, languageName(currentAppLanguage()))
                                } else languageName(state.language)
                                Text(label, style = rowText().copy(fontSize = 22.sp, lineHeight = 26.sp), color = c.ink, maxLines = 3)
                            }
                        }
                    }
                    // camera: máy ảnh lòng vàng nghệ (KHÔNG ô vuông bao quanh), chấm trạng thái, nút tạo lại khóa trên tròn vàng nhạt
                    val camera = state.camera
                    SettingRow(rowH, 153, null, null) {
                        ColorIcon(BumpIcons.Camera, icon, fill = c.turmeric)
                        if (camera == null) {
                            Text(stringResource(R.string.settings_no_camera), style = rowText(), color = c.ink, modifier = Modifier.weight(1f))
                        } else {
                            val status = stringResource(if (camera.online) R.string.cd_camera_online else R.string.cd_camera_offline, camera.name)
                            Row(Modifier.weight(1f).semantics(mergeDescendants = true) { contentDescription = status }, verticalAlignment = Alignment.CenterVertically) {
                                FittedLabel(camera.name, rowText().copy(color = c.ink), Modifier.weight(1f, fill = false), align = TextAlign.Start)
                                Box(Modifier.padding(start = 8.dp).size(12.dp).background(if (camera.online) c.moss else c.brick, CircleShape))
                            }
                            // chỉ chủ camera mới tạo lại khóa được
                            if (camera.isOwner) {
                                Box(
                                    Modifier
                                        .size(icon)
                                        .clip(CircleShape)
                                        .background(SyncCircle)
                                        .clickable(role = Role.Button, onClick = onRotateKey),
                                    contentAlignment = Alignment.Center,
                                ) {
                                    Icon(painterResource(BumpIcons.Sync), contentDescription = stringResource(R.string.cd_rotate_key), tint = c.turmeric, modifier = Modifier.size(icon * 0.78f))
                                }
                            }
                        }
                    }
                    // mũi tên ">" mảnh cuối hàng bấm được (ic_chevron, lượt C)
                    SettingRow(rowH, 154, onChangeEmail, null) {
                        ColorIcon(BumpIcons.Mail, icon, fill = MailCream)
                        Text(stringResource(R.string.settings_change_email), style = rowText(), color = c.ink, modifier = Modifier.weight(1f))
                        ChevronRight(c.ink, w * 0.07f)
                    }
                    SettingRow(rowH, 155, onChangePassword, null) {
                        ColorIcon(BumpIcons.Lock, icon, fill = c.turmeric)
                        Text(stringResource(R.string.settings_change_password), style = rowText(), color = c.ink, modifier = Modifier.weight(1f))
                        ChevronRight(c.ink, w * 0.07f)
                    }
                    // "Đăng xuất" ở ≈ 0,83H như mockup: đẩy xuống cuối vùng nội dung
                    Spacer(Modifier.weight(1f))
                    Box(
                        Modifier
                            .fillMaxWidth()
                            .height(w * 0.17f)
                            .clip(BumpTheme.shapes.button)
                            .background(c.paper)
                            .clickable(role = Role.Button, onClick = onLogout)
                            .handBorder(c.brick, BumpTheme.shapes.button, seed = 157),
                        contentAlignment = Alignment.Center,
                    ) {
                        Text(stringResource(R.string.settings_logout), style = rowText().copy(fontWeight = FontWeight.Bold), color = c.brick)
                    }
                    BumpTextLink(stringResource(R.string.settings_privacy), onPrivacy, Modifier.align(Alignment.CenterHorizontally), textSize = BumpScale.small())
                    state.serverUrl?.let {
                        Text(stringResource(R.string.login_server, it), style = BumpTheme.typography.caption, color = c.moss)
                    }
                }
            }
        }
    }
}

/** Màu tạm của SUA-LAN-2 mục 3 (ngoài bảng 7 màu, người dùng chỉ định). */
private val GlobeBlue = Color(0xFF9CC3CF)
private val MailCream = Color(0xFFEFE6CF)
private val SyncCircle = Color(0xFFF3DFA8)

@Composable
private fun SettingRow(
    height: androidx.compose.ui.unit.Dp,
    seed: Int,
    onClick: (() -> Unit)?,
    description: String?,
    content: @Composable androidx.compose.foundation.layout.RowScope.() -> Unit,
) {
    val c = BumpTheme.colors
    val shape = BumpTheme.shapes.card
    Row(
        Modifier
            .fillMaxWidth()
            .heightIn(min = height)
            .clip(shape)
            .background(c.paper)
            .then(if (onClick != null) Modifier.clickable(role = Role.Button, onClick = onClick) else Modifier)
            .handBorder(c.ink, shape, seed = seed)
            .then(if (description != null) Modifier.semantics(mergeDescendants = true) { contentDescription = description } else Modifier)
            .padding(horizontal = 16.dp, vertical = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(14.dp),
        content = content,
    )
}

/** Chữ hàng cài đặt: chữ hẹp SemiBold 0,075W (SUA-LAN-2 mục 2). */
@Composable
private fun rowText() = scaled(BumpScale.row(), FontWeight.SemiBold)

/** Tên ngôn ngữ viết bằng chính ngôn ngữ đó (spec 1.5 LanguageChips). */
@Composable
fun languageName(code: String): String = when (displayLanguageKey(code)) {
    AppLanguage.SYSTEM -> stringResource(R.string.lang_system)
    "vi" -> stringResource(R.string.lang_vi)
    "en" -> stringResource(R.string.lang_en)
    "ja" -> stringResource(R.string.lang_ja)
    else -> Locale.forLanguageTag(code).let { it.getDisplayName(it).ifBlank { code } }
}

// ---------- hộp thoại của Trang 15 (mockup bump-man-thieu-4.png, bump-man-thieu-5.png) ----------

/** Theo máy hoặc lựa chọn riêng; mọi màn hình dùng chung lựa chọn này. */
@Composable
fun LanguageDialog(current: String, onPick: (String) -> Unit, onDismiss: () -> Unit) {
    BumpDialog(
        title = stringResource(R.string.settings_language_title),
        onDismiss = onDismiss,
        buttons = {
            (listOf(AppLanguage.SYSTEM, "vi", "en", "ja") + listOf(current).filter { it != AppLanguage.SYSTEM }).distinct().forEach { code ->
                val name = languageName(code)
                if (code == current) BumpButton(name, { onPick(code) }, Modifier.fillMaxWidth(), trailingText = "✓", textSize = 22.sp)
                else BumpOutlineButton(name, { onPick(code) }, Modifier.fillMaxWidth(), weight = if (code == "ja") FontWeight.Normal else FontWeight.Bold, textSize = 22.sp)
            }
        },
    )
}

/** Đổi email: câu giải thích, ô "Email mới" (phong bì), "Gửi mã" rồi sang Trang 19, "Hủy". */
@Composable
fun NewEmailDialog(busy: Boolean, errorRes: Int?, onSend: (String) -> Unit, onDismiss: () -> Unit) {
    var email by rememberSaveable { mutableStateOf("") }
    BumpDialog(
        title = stringResource(R.string.settings_change_email),
        onDismiss = onDismiss,
        confirmText = stringResource(R.string.settings_send_code),
        onConfirm = { if (!busy) onSend(email) },
        dismissText = stringResource(R.string.common_cancel),
        buttonTextSize = dialogTextSize(),
    ) {
        Text(stringResource(R.string.settings_email_hint), style = dialogBodyLarge(), color = BumpTheme.colors.ink, textAlign = TextAlign.Center)
        BumpTextField(
            email, { email = it }, Modifier.fillMaxWidth(), placeholder = stringResource(R.string.settings_new_email),
            icon = BumpIcons.Mail, iconFill = MailCream, keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Email),
            height = dialogField(),
        )
        errorRes?.let { Text(stringResource(it), style = BumpTheme.typography.label, color = BumpTheme.colors.brick) }
    }
}

/**
 * Đổi mật khẩu: 2 ô có ổ khóa vàng nghệ, "Lưu", "Hủy". Chỉ mở SAU khi đã nhập đúng mã gửi tới email hiện tại.
 * [onSave] nhận (mới, nhập lại); ViewModel kiểm khớp / độ dài rồi báo [errorRes].
 */
@Composable
fun ChangePasswordDialog(busy: Boolean, errorRes: Int?, onSave: (String, String) -> Unit, onDismiss: () -> Unit) {
    var next by rememberSaveable { mutableStateOf("") }
    var repeat by rememberSaveable { mutableStateOf("") }
    BumpDialog(
        title = stringResource(R.string.settings_change_password),
        onDismiss = onDismiss,
        confirmText = stringResource(R.string.settings_save),
        onConfirm = { if (!busy) onSave(next, repeat) },
        dismissText = stringResource(R.string.common_cancel),
        buttonTextSize = dialogTextSize(),
    ) {
        // không hỏi mật khẩu hiện tại: mã gửi tới email thay cho bước đó (tài khoản Google cũng đặt được mật khẩu)
        val fields = listOf(
            Triple(next, R.string.settings_password_new) { v: String -> next = v },
            Triple(repeat, R.string.settings_password_repeat) { v: String -> repeat = v },
        )
        Column(verticalArrangement = Arrangement.spacedBy(BumpScale.w().dp * 0.03f)) {
            fields.forEachIndexed { i, (value, hint, set) ->
                BumpTextField(
                    value, set, Modifier.fillMaxWidth(), placeholder = stringResource(hint),
                    icon = BumpIcons.Lock, iconFill = BumpTheme.colors.turmeric,
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Password),
                    visualTransformation = PasswordVisualTransformation(),
                    height = dialogField(), seed = 161 + i,
                    textStyle = scaled(BumpScale.sp(0.058f, 18f, 24f), FontWeight.SemiBold),
                )
            }
        }
        errorRes?.let { Text(stringResource(it), style = BumpTheme.typography.label, color = BumpTheme.colors.brick) }
    }
}

/** Tạo lại khóa camera: máy ảnh vàng nghệ + chấm than đỏ gạch, câu cảnh báo, "Tạo lại" (đỏ gạch), "Hủy". */
@Composable
fun RotateKeyDialog(onConfirm: () -> Unit, onDismiss: () -> Unit) {
    val c = BumpTheme.colors
    val w = BumpScale.w().dp
    BumpDialog(
        title = stringResource(R.string.settings_rotate_title),
        onDismiss = onDismiss,
        confirmText = stringResource(R.string.settings_rotate_confirm),
        onConfirm = onConfirm,
        dismissText = stringResource(R.string.common_cancel),
        buttonTextSize = dialogTextSize(),
        destructive = true,
        illustration = {
            Box(Modifier.size(w * 0.41f, w * 0.31f)) {
                ColorIcon(BumpIcons.Camera, w * 0.32f, Modifier.align(Alignment.BottomStart), fill = c.turmeric)
                // chấm than: hình tròn đỏ gạch + chữ "!" (quy tắc 0A cho phép hình tròn + chữ)
                Box(
                    Modifier.align(Alignment.TopEnd).size(w * 0.1f).clip(CircleShape).background(c.brick)
                        .handBorder(c.paper, CircleShape, seed = 158, width = 2.dp),
                    contentAlignment = Alignment.Center,
                ) { Text("!", style = scaled(BumpScale.sp(0.06f, 18f, 24f), FontWeight.Bold), color = c.paper) }
            }
        },
    ) {
        Text(stringResource(R.string.settings_rotate_body), style = dialogBodyLarge(), color = c.ink, textAlign = TextAlign.Center)
    }
}

/**
 * Khóa mới (không có mockup, PROMPT-GEMINI-MAN-THIEU: cùng kiểu hộp thoại): câu hướng dẫn, khóa trong ô chữ kiểu
 * máy đánh chữ (font đơn cách), "Sao chép" (chép vào bộ nhớ tạm) + "Xong". Khóa chỉ hiện 1 lần.
 */
@Composable
fun NewKeyDialog(key: String, onCopy: () -> Unit, onDismiss: () -> Unit) {
    val c = BumpTheme.colors
    BumpDialog(
        title = stringResource(R.string.settings_new_key_title),
        onDismiss = onDismiss,
        confirmText = stringResource(R.string.settings_copy),
        onConfirm = onCopy,
        dismissText = stringResource(R.string.common_done),
        buttonTextSize = dialogTextSize(),
    ) {
        Text(stringResource(R.string.settings_new_key_body), style = dialogBody(), color = c.ink, textAlign = TextAlign.Center)
        SelectionContainer {
            Text(
                key,
                style = BumpTheme.typography.body.copy(fontFamily = FontFamily.Monospace, fontSize = BumpScale.sp(0.042f, 13f, 18f)),
                color = c.ink,
                textAlign = TextAlign.Center,
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(BumpTheme.shapes.small)
                    .background(MailCream)
                    .handBorder(c.ink, BumpTheme.shapes.small, seed = 159, width = 2.dp)
                    .padding(12.dp),
            )
        }
    }
}

/**
 * Đăng xuất: tranh vẫy tay, "Bạn sẽ cần đăng nhập lại.", nút viền đỏ gạch "Đăng xuất" ở trên, nút chính "Ở lại" ở dưới
 * (mockup bump-man-thieu-5.png: nút an toàn nổi bật hơn). Giữa 2 nút: "Đăng xuất mọi thiết bị" (không có trong mockup).
 * Minh họa = `illus_hand_wave` (lượt E, bàn tay vàng nắng + 2 nét vẫy).
 */
@Composable
fun LogoutDialog(onLogout: () -> Unit, onLogoutAll: () -> Unit, onDismiss: () -> Unit) {
    val c = BumpTheme.colors
    val w = BumpScale.w().dp
    BumpDialog(
        title = stringResource(R.string.settings_logout_confirm),
        onDismiss = onDismiss,
        // mockup bàn tay 0,28W × 0,28W; tay lượt E thon hơn -> khớp chiều cao (rộng còn thiếu, xem khung-con-thieu.md)
        illustration = { Image(painterResource(R.drawable.illus_hand_wave), null, Modifier.height(w * 0.30f)) },
        buttons = {
            BumpOutlineButton(stringResource(R.string.settings_logout), onLogout, Modifier.fillMaxWidth(), color = c.brick, textSize = dialogTextSize())
            BumpOutlineButton(stringResource(R.string.settings_logout_all), onLogoutAll, Modifier.fillMaxWidth(), color = c.brick, textSize = dialogTextSize())
            BumpButton(stringResource(R.string.settings_stay), onDismiss, Modifier.fillMaxWidth(), textSize = dialogTextSize())
        },
    ) {
        Text(stringResource(R.string.settings_logout_body), style = dialogBodyLarge(), color = c.ink, textAlign = TextAlign.Center)
    }
}

/** Ô nhập trong hộp thoại cao 0,16W như ô thường (đo mockup bump-man-thieu-4: 0,159W). */
@Composable
private fun dialogField(): androidx.compose.ui.unit.Dp = BumpScale.fieldHeight()

// ---------- @Preview ----------

internal val PreviewSettings = SettingsUiState(
    language = "vi",
    camera = SettingsCamera(4, "Camera 4", online = true, isOwner = true),
    email = "minhanh@gmail.com",
)

@Composable
private fun SettingsPreview(state: SettingsUiState = PreviewSettings) {
    BumpTheme { SettingsScreen(state, {}, {}, {}, {}, {}, {}, {}, {}) }
}

@Preview(name = "15 · Nhỏ 360×640", widthDp = 360, heightDp = 640)
@Composable
private fun SettingsPreviewSmall() = SettingsPreview()

@Preview(name = "15 · Phổ biến 393×852", widthDp = 393, heightDp = 852)
@Composable
private fun SettingsPreviewCommon() = SettingsPreview()

@Preview(name = "15 · Chưa có camera, tiếng Nhật", locale = "ja", widthDp = 393, heightDp = 852)
@Composable
private fun SettingsPreviewNoCamera() = SettingsPreview(PreviewSettings.copy(camera = null, language = "ja"))

@Preview(name = "15 · Cỡ chữ 1,3", widthDp = 393, heightDp = 852, fontScale = 1.3f)
@Composable
private fun SettingsPreviewFont() = SettingsPreview()

@Preview(name = "15 · Rất rộng 480×1000", widthDp = 480, heightDp = 1000)
@Composable
private fun SettingsPreviewWide() = SettingsPreview()
