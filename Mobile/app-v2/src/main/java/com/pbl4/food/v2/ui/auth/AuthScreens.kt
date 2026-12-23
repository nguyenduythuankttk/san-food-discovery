package com.pbl4.food.v2.ui.auth

import androidx.compose.ui.res.painterResource
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import com.pbl4.food.v2.ui.components.scaled
import com.pbl4.food.v2.ui.components.BumpScale
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.systemBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.relocation.BringIntoViewRequester
import androidx.compose.foundation.relocation.bringIntoViewRequester
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.filled.Email
import androidx.compose.material.icons.filled.Lock
import androidx.compose.material.icons.filled.Person
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.BiasAlignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.rotate
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.drawscope.Stroke
import com.pbl4.food.v2.ui.i18n.stringResource
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.coerceIn
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.max
import androidx.compose.ui.unit.min
import androidx.compose.ui.unit.sp
import com.pbl4.food.v2.R
import com.pbl4.food.v2.data.AppLanguage
import com.pbl4.food.v2.ui.components.BumpButton
import com.pbl4.food.v2.ui.components.BumpHeader
import com.pbl4.food.v2.ui.components.BumpIcons
import com.pbl4.food.v2.ui.components.BumpLogo
import com.pbl4.food.v2.ui.components.BumpOutlineButton
import com.pbl4.food.v2.ui.components.BumpTextField
import com.pbl4.food.v2.ui.components.BumpTextLink
import com.pbl4.food.v2.ui.components.HeaderAction
import com.pbl4.food.v2.ui.components.OutlinedText
import com.pbl4.food.v2.ui.components.SystemBarIcons
import com.pbl4.food.v2.ui.components.handBorder
import com.pbl4.food.v2.ui.components.paperGrain
import com.pbl4.food.v2.ui.theme.BumpTheme
import com.pbl4.food.v2.ui.components.FittedLabel
import com.pbl4.food.v2.ui.theme.isCompactHeight
import com.pbl4.food.v2.ui.theme.LocalFrameHeight
import kotlin.random.Random

// ======================= Trang 13 — Màn chào =======================

/**
 * Trang 13 — Màn chào (mockup bump-dot-D.png, khung trái): nền ảnh graffiti; 2 tờ giấy kem chồng lệch; logo S
 * 0,62 bề ngang thẻ; chữ BUMP graffiti là ảnh; nút theo máy và 3 ngôn ngữ, lựa chọn đang
 * dùng nền vàng nghệ. Bấm 1 ngôn ngữ = chọn + đi tiếp. Chỉ hiện lần đầu mở app (người dùng chốt 13/11).
 */
@Composable
fun WelcomeScreen(currentLang: String, onChoose: (String) -> Unit, modifier: Modifier = Modifier) {
    val c = BumpTheme.colors
    SystemBarIcons(darkStatusIcons = false, darkNavigationIcons = false)
    BoxWithConstraints(
        modifier
            .fillMaxSize()
            .background(c.indigo),
        // mockup: thẻ ở 0,22H–0,90H, tâm thấp hơn giữa màn. Lệch theo phần trống còn lại (không cộng offset cố định),
        // nên máy thấp 16:9 thẻ tự về giữa và không lọt xuống dưới thanh điều hướng.
        contentAlignment = BiasAlignment(0f, 0.5f),
    ) {
        val w = maxWidth
        // nền asset-bg-graffiti.png (đã bỏ 6% dưới có dấu ✦), phủ kín màn
        androidx.compose.foundation.Image(
            androidx.compose.ui.res.painterResource(R.drawable.bg_graffiti), contentDescription = null,
            contentScale = androidx.compose.ui.layout.ContentScale.Crop, modifier = Modifier.fillMaxSize(),
        )
        val compact = isCompactHeight
        val cardW = w * if (compact) 0.80f else 0.74f
        // systemBarsPadding: thẻ (cuộn được khi vẫn dài) không bao giờ cao quá vùng giữa hai thanh hệ thống
        Box(contentAlignment = Alignment.Center, modifier = Modifier.systemBarsPadding()) {
            // tờ giấy phía sau, nghiêng
            Box(
                Modifier
                    .width(cardW)
                    .height(minOf(cardW * 1.45f, LocalFrameHeight.current.dp - 28.dp))
                    .rotate(-4f)
                    .background(c.paper)
                    .handBorder(c.ink, androidx.compose.ui.graphics.RectangleShape, seed = 131, width = 2.dp),
            )
            Column(
                Modifier
                    .width(cardW)
                    .rotate(1f)
                    .background(c.paper)
                    .paperGrain(c.ink, seed = 132)
                    .handBorder(c.ink, androidx.compose.ui.graphics.RectangleShape, seed = 133, width = 2.dp)
                    .verticalScroll(rememberScrollState())
                    .padding(horizontal = cardW * 0.08f, vertical = if (compact) 12.dp else cardW * 0.08f),
                horizontalAlignment = Alignment.CenterHorizontally,
                verticalArrangement = Arrangement.spacedBy(w * 0.03f),
            ) {
                BumpLogo(w * if (compact) 0.22f else 0.36f)
                // chữ graffiti SAN: ảnh wordmark_bump cắt từ asset-huy-hieu-SAN.png (spec 1.17, tên file giữ nguyên)
                androidx.compose.foundation.Image(
                    androidx.compose.ui.res.painterResource(R.drawable.wordmark_bump), contentDescription = stringResource(R.string.app_name), contentScale = androidx.compose.ui.layout.ContentScale.FillWidth, 
                    modifier = Modifier.width(w * if (compact) 0.36f else 0.56f).rotate(-4f),
                )
                LanguageOption(R.string.lang_system, AppLanguage.SYSTEM, currentLang, w, onChoose)
                LanguageOption(R.string.lang_vi, "vi", currentLang, w, onChoose)
                LanguageOption(R.string.lang_en, "en", currentLang, w, onChoose)
                LanguageOption(R.string.lang_ja, "ja", currentLang, w, onChoose)
            }
        }
    }
}

@Composable
private fun LanguageOption(label: Int, code: String, current: String, w: Dp, onChoose: (String) -> Unit) {
    val text = stringResource(label)
    val height = Modifier.fillMaxWidth().height(w * 0.15f)
    if (code == current) BumpButton(text, { onChoose(code) }, height, textSize = 22.sp)
    else BumpOutlineButton(text, { onChoose(code) }, height, weight = if (code == "ja") FontWeight.Normal else FontWeight.Bold, textSize = 22.sp)
}

/** Lòng phong bì (SUA-LAN-2 mục 3). */
internal val MailCream = androidx.compose.ui.graphics.Color(0xFFEFE6CF)

// ======================= Trang 18 — Đăng ký =======================

/**
 * Trang 18 — Đăng ký (mockup bump-dot-E.png, khung phải): header ← "Đăng ký"; logo S 0,4W; 3 ô Tên / Email / Mật khẩu;
 * nút "Đăng ký" vàng nghệ; nút Google (chọn tài khoản qua Credential Manager); "Đăng nhập" gạch chân.
 * Bấm "Đăng ký" = gửi mã tới email rồi sang Trang 19.
 */
@Composable
fun RegisterScreen(
    busy: Boolean,
    errorRes: Int?,
    onBack: () -> Unit,
    onRegister: (name: String, email: String, password: String) -> Unit,
    onGoogle: () -> Unit,
    onLogin: () -> Unit,
    onPrivacy: () -> Unit,
    modifier: Modifier = Modifier,
) {
    var name by rememberSaveable { mutableStateOf("") }
    var email by rememberSaveable { mutableStateOf("") }
    var password by rememberSaveable { mutableStateOf("") }
    var edited by remember { mutableStateOf(false) } // sửa ô sau khi báo lỗi thì ẩn câu lỗi cũ, bấm Đăng ký lại thì hiện
    val submit = { edited = false; onRegister(name, email, password) }
    AuthScaffold(R.string.register_title, onBack, modifier) { w ->
        // mockup 0,5W; nhường chỗ cho link Chính sách dữ liệu (mockup không có) để các ô vẫn cách nhau như cũ
        BumpLogo(w * if (isCompactHeight) 0.23f else 0.36f)
        BumpTextField(
            name, { name = it; edited = true }, Modifier.fillMaxWidth(), placeholder = stringResource(R.string.register_name),
            icon = BumpIcons.Person, iconFill = BumpTheme.colors.turmeric,
            keyboardOptions = KeyboardOptions(imeAction = ImeAction.Next), seed = 181,
        )
        BumpTextField(
            email, { email = it; edited = true }, Modifier.fillMaxWidth(), placeholder = stringResource(R.string.login_email),
            icon = BumpIcons.Mail, iconFill = MailCream,
            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Email, imeAction = ImeAction.Next), seed = 182,
        )
        BumpTextField(
            password, { password = it; edited = true }, Modifier.fillMaxWidth(), placeholder = stringResource(R.string.login_password),
            icon = BumpIcons.Lock, iconFill = BumpTheme.colors.turmeric,
            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Password, imeAction = ImeAction.Done),
            keyboardActions = KeyboardActions(onDone = { submit() }),
            visualTransformation = PasswordVisualTransformation(), seed = 183,
        )
        ErrorLine(errorRes.takeUnless { edited })
        Column(Modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(w * 0.05f), horizontalAlignment = Alignment.CenterHorizontally) {
            if (busy) CircularProgressIndicator(color = BumpTheme.colors.turmeric)
            else BumpButton(stringResource(R.string.register_button), submit, Modifier.fillMaxWidth())
            BumpOutlineButton(stringResource(R.string.login_google), onGoogle, Modifier.fillMaxWidth())
        }
        Column(horizontalAlignment = Alignment.CenterHorizontally) {
            BumpTextLink(stringResource(R.string.login_button), onLogin)
            BumpTextLink(stringResource(R.string.settings_privacy), onPrivacy, textSize = BumpScale.small())
        }
    }
}

// ======================= Trang 19 — Xác thực email (OTP) =======================

/**
 * Trang 19 — Xác thực email (mockup bump-trang-19.png): header ← "Xác thực"; tranh phong bì 0,6W (ảnh, tạm cắt từ
 * mockup); email che bớt "m•••@gmail.com"; 6 ô số, ô đang nhập viền vàng nghệ; nút "Xác nhận"; đồng hồ đếm 60 giây,
 * hết giờ thành "Gửi lại mã". Dùng cho Đăng ký và Đổi email.
 */
@Composable
fun OtpScreen(
    email: String,
    busy: Boolean,
    errorRes: Int?,
    secondsLeft: Int,
    onBack: () -> Unit,
    onSubmit: (String) -> Unit,
    onResend: () -> Unit,
    modifier: Modifier = Modifier,
    /** câu nhỏ dưới ô mã (Quên mật khẩu: email chưa chắc có tài khoản, server cố ý không cho biết) */
    noteRes: Int? = null,
) {
    val c = BumpTheme.colors
    var code by rememberSaveable { mutableStateOf("") }
    // bàn phím số che nửa dưới (câu lỗi, nút, đồng hồ): có lỗi thì cuộn câu lỗi lên trên bàn phím
    val errorView = remember { BringIntoViewRequester() }
    LaunchedEffect(errorRes) { if (errorRes != null) errorView.bringIntoView() }
    AuthScaffold(R.string.otp_title, onBack, modifier, sideFraction = 0.05f) { w ->
        // tranh phong bì illus_envelope (lượt D, thay bản tạm cắt từ mockup)
        androidx.compose.foundation.Image(
            androidx.compose.ui.res.painterResource(R.drawable.illus_envelope), contentDescription = null, contentScale = androidx.compose.ui.layout.ContentScale.FillWidth, 
            modifier = Modifier.width(w * if (isCompactHeight) 0.42f else 0.70f), // viền trắng của tranh không thấy trên nền kem: phần nét thấy = 0,885 ảnh -> 0,62W
        )
        Text(maskEmail(email), style = scaled(BumpScale.row(), FontWeight.Bold), color = c.ink)
        // chỉ nhận số 0–9 (dán "12ab56" bị bỏ qua, không gửi); đủ 6 số thì tự gửi
        OtpBoxes(code, { if (it.length <= 6 && it.all { ch -> ch in '0'..'9' }) { code = it; if (it.length == 6) onSubmit(it) } }, w)
        ErrorLine(errorRes, Modifier.bringIntoViewRequester(errorView))
        noteRes?.let { Text(stringResource(it), style = scaled(BumpScale.small(), FontWeight.Normal), color = c.ink, textAlign = TextAlign.Center) }
        if (busy) CircularProgressIndicator(color = c.turmeric)
        else BumpButton(stringResource(R.string.otp_confirm), { onSubmit(code) }, Modifier.fillMaxWidth().height(w * 0.18f), textSize = BumpScale.sp(0.085f, 26f, 34f))
        if (secondsLeft > 0) {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                Icon(painterResource(BumpIcons.Stopwatch), contentDescription = null, tint = c.ink, modifier = Modifier.size(w * 0.08f))
                Text(
                    stringResource(R.string.otp_timer, secondsLeft / 60, secondsLeft % 60),
                    style = scaled(BumpScale.sp(0.08f, 24f, 32f), FontWeight.SemiBold),
                    color = BumpScale.MutedColor,
                )
            }
        } else {
            BumpTextLink(stringResource(R.string.otp_resend), onResend)
        }
    }
}

/** 6 ô số: 1 ô nhập ẩn phía sau, vẽ 6 ô viền mực; ô đang nhập viền vàng nghệ dày hơn. Bàn phím số. */
@Composable
private fun OtpBoxes(code: String, onChange: (String) -> Unit, w: Dp) {
    val c = BumpTheme.colors
    val description = stringResource(R.string.cd_otp_input)
    BasicTextField(
        value = code,
        onValueChange = onChange,
        singleLine = true,
        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.NumberPassword, imeAction = ImeAction.Done),
        modifier = Modifier.semantics { contentDescription = description },
        decorationBox = {
            Row(horizontalArrangement = Arrangement.spacedBy(w * 0.02f)) {
                repeat(6) { i ->
                    val active = i == code.length.coerceAtMost(5)
                    val shape = BumpTheme.shapes.small
                    Box(
                        Modifier
                            .size(width = w * 0.13f, height = w * 0.17f)
                            .clip(shape)
                            .background(c.paper)
                            .handBorder(if (active) c.turmeric else c.ink, shape, seed = 190 + i, width = if (active) 3.dp else 2.dp),
                        contentAlignment = Alignment.Center,
                    ) {
                        FittedLabel(
                            code.getOrNull(i)?.toString().orEmpty(),
                            scaled(BumpScale.sp(0.1f, 30f, 40f), FontWeight.Bold).copy(color = c.ink),
                        )
                    }
                }
            }
        },
    )
}

// ======================= dùng chung trong cụm đăng nhập =======================

/** Khung chung Trang 14 / 18 / 19: header ← + tiêu đề, nền kem; logo cách header 0,07W, nội dung trải tới đáy, cuộn được, đẩy lên khi có bàn phím. */
@Composable
internal fun AuthScaffold(
    title: Int,
    onBack: () -> Unit,
    modifier: Modifier = Modifier,
    sideFraction: Float = 0.08f,
    content: @Composable (Dp) -> Unit,
) {
    val c = BumpTheme.colors
    BoxWithConstraints(modifier.fillMaxSize()) {
        val w = maxWidth
        val side = w * sideFraction // ô nhập / nút rộng 1 - 2·0,08 = 0,84W (SUA-LAN-2 Trang 14)
        Scaffold(
            containerColor = c.paper,
            contentWindowInsets = WindowInsets(0, 0, 0, 0),
            topBar = {
                BumpHeader(
                    title = stringResource(title),
                    start = HeaderAction(BumpIcons.Back, stringResource(R.string.cd_back), onBack),
                )
            },
        ) { inner ->
            BoxWithConstraints(Modifier.padding(inner).fillMaxSize().paperGrain(c.ink, seed = 141).navigationBarsPadding().imePadding()) {
                Column(
                    Modifier
                        .verticalScroll(rememberScrollState())
                        .fillMaxWidth()
                        .heightIn(min = maxHeight)
                        .padding(start = side, end = side, top = w * 0.07f, bottom = w * 0.05f),
                    // trải đều tới đáy (mockup lấp tới 0,88–0,93H); máy thấp thì cuộn, không thu nhỏ
                    verticalArrangement = if (maxHeight < 580.dp) Arrangement.spacedBy(10.dp) else Arrangement.SpaceBetween,
                    horizontalAlignment = Alignment.CenterHorizontally,
                ) { content(w) }
            }
        }
    }
}

@Composable
internal fun ErrorLine(errorRes: Int?, modifier: Modifier = Modifier) {
    errorRes?.let {
        Text(stringResource(it), modifier, style = com.pbl4.food.v2.ui.components.scaled(BumpScale.field(), FontWeight.SemiBold), color = BumpTheme.colors.brick, textAlign = TextAlign.Center)
    }
}

// ---------- @Preview ----------

@Preview(name = "13 · Màn chào 393×852", widthDp = 393, heightDp = 852)
@Composable
private fun WelcomePreview() = BumpTheme { WelcomeScreen("vi", {}) }

@Preview(name = "13 · Màn chào nhỏ 360×640", widthDp = 360, heightDp = 640)
@Composable
private fun WelcomePreviewSmall() = BumpTheme { WelcomeScreen("vi", {}) }

@Preview(name = "18 · Đăng ký 393×852", widthDp = 393, heightDp = 852)
@Composable
private fun RegisterPreview() = BumpTheme { RegisterScreen(false, null, {}, { _, _, _ -> }, {}, {}, {}) }

@Preview(name = "18 · Đăng ký lỗi, cỡ chữ 1,3", widthDp = 393, heightDp = 852, fontScale = 1.3f)
@Composable
private fun RegisterPreviewFont() = BumpTheme { RegisterScreen(false, R.string.error_email_in_use, {}, { _, _, _ -> }, {}, {}, {}) }

@Preview(name = "18 · Đăng ký nhỏ 360×640", widthDp = 360, heightDp = 640)
@Composable
private fun RegisterPreviewSmall() = BumpTheme { RegisterScreen(false, null, {}, { _, _, _ -> }, {}, {}, {}) }

@Preview(name = "19 · OTP 393×852", widthDp = 393, heightDp = 852)
@Composable
private fun OtpPreview() = BumpTheme { OtpScreen("minhanh@gmail.com", false, null, 45, {}, {}, {}) }

@Preview(name = "19 · OTP hết giờ, sai mã · 360×640", widthDp = 360, heightDp = 640)
@Composable
private fun OtpPreviewSmall() = BumpTheme { OtpScreen("minhanh@gmail.com", false, R.string.error_otp_invalid, 0, {}, {}, {}) }

@Preview(name = "19 · OTP tiếng Nhật", locale = "ja", widthDp = 393, heightDp = 852)
@Composable
private fun OtpPreviewJa() = BumpTheme { OtpScreen("minhanh@gmail.com", false, null, 45, {}, {}, {}) }
