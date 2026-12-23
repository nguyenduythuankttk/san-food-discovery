package com.pbl4.food.v2.ui.login

import androidx.compose.ui.Alignment
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import com.pbl4.food.v2.ui.components.BumpIcons
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Email
import androidx.compose.material.icons.filled.Lock
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import com.pbl4.food.v2.ui.i18n.stringResource
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.font.FontWeight
import com.pbl4.food.v2.ui.components.BumpScale
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.coerceIn
import androidx.compose.ui.unit.dp
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.pbl4.food.v2.R
import com.pbl4.food.v2.data.AppGraph
import com.pbl4.food.v2.data.ErrorMessages
import com.pbl4.food.v2.ui.auth.AuthScaffold
import com.pbl4.food.v2.ui.auth.ErrorLine
import com.pbl4.food.v2.ui.auth.looksLikeEmail
import com.pbl4.food.v2.ui.components.BumpButton
import com.pbl4.food.v2.ui.components.BumpLogo
import com.pbl4.food.v2.ui.components.BumpOutlineButton
import com.pbl4.food.v2.ui.components.BumpTextField
import com.pbl4.food.v2.ui.components.BumpTextLink
import com.pbl4.food.v2.ui.theme.BumpTheme
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch

/** Trạng thái màn đăng nhập. [errorRes] = câu lỗi (strings_app.xml) hoặc null. */
data class LoginUiState(val busy: Boolean = false, val errorRes: Int? = null)

class LoginViewModel : ViewModel() {
    private val _state = MutableStateFlow(LoginUiState())
    val state: StateFlow<LoginUiState> = _state.asStateFlow()

    fun login(email: String, password: String) {
        if (_state.value.busy) return
        if (email.isBlank() || password.isBlank()) {
            _state.value = LoginUiState(errorRes = R.string.login_missing)
            return
        }
        if (!looksLikeEmail(email)) {
            _state.value = LoginUiState(errorRes = R.string.register_email_invalid)
            return
        }
        _state.value = LoginUiState(busy = true)
        viewModelScope.launch {
            _state.value = try {
                AppGraph.auth.login(email, password) // thành công: session đổi, app tự rời màn này
                LoginUiState()
            } catch (e: Exception) {
                LoginUiState(errorRes = ErrorMessages.of(e))
            }
        }
    }
}

/**
 * Trang 14 — Đăng nhập (mockup bump-dot-D.png, khung giữa; POST /auth/login): header ← "Đăng nhập"; logo S 0,5W;
 * ô Email, ô Mật khẩu (icon khóa vàng nghệ); nút "Đăng nhập" vàng nghệ; nút "Google" (chọn tài khoản qua Credential Manager);
 * "Đăng ký" gạch chân; link Chính sách dữ liệu (mockup không có: nút Google ở đây cũng tạo tài khoản mới).
 * Địa chỉ máy chủ (API_URL lúc build) hiện ở Cài đặt, chỉ bản debug (SUA-TRANG-10-17).
 * [serverUrl] giữ trong tham số để không đổi chỗ gọi.
 */
@Composable
fun LoginScreen(
    state: LoginUiState,
    serverUrl: String,
    onLogin: (email: String, password: String) -> Unit,
    modifier: Modifier = Modifier,
    onBack: () -> Unit = {},
    onRegister: () -> Unit = {},
    onGoogle: () -> Unit = {},
    onForgot: () -> Unit = {},
    onPrivacy: () -> Unit = {},
    /** Giá trị sẵn trong ô (chỉ màn debug "Đăng nhập lỗi" dùng) */
    initialEmail: String = "",
    initialPassword: String = "",
) {
    val c = BumpTheme.colors
    var email by rememberSaveable { mutableStateOf(initialEmail) }
    var password by rememberSaveable { mutableStateOf(initialPassword) }
    AuthScaffold(R.string.login_title, onBack, modifier) { w ->
        BumpLogo(w * if (com.pbl4.food.v2.ui.theme.LocalFrameHeight.current < 590f) 0.23f else 0.5f)
        BumpTextField(
            email, { email = it }, Modifier.fillMaxWidth(), placeholder = stringResource(R.string.login_email),
            icon = BumpIcons.Mail, iconFill = com.pbl4.food.v2.ui.auth.MailCream,
            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Email, imeAction = ImeAction.Next), seed = 141,
            errorBorder = if (state.errorRes == R.string.register_email_invalid) c.brick else null,
        )
        // "Quên mật khẩu?" sát dưới ô mật khẩu, lệch phải, chữ nhỏ không đậm: không giành chỗ với link "Đăng ký" ở đáy
        Column(Modifier.fillMaxWidth(), horizontalAlignment = Alignment.End) {
            BumpTextField(
                password, { password = it }, Modifier.fillMaxWidth(), placeholder = stringResource(R.string.login_password),
                icon = BumpIcons.Lock, iconFill = c.turmeric,
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Password, imeAction = ImeAction.Done),
                keyboardActions = KeyboardActions(onDone = { onLogin(email, password) }),
                visualTransformation = PasswordVisualTransformation(), seed = 142,
                errorBorder = if (state.errorRes != null && state.errorRes != R.string.register_email_invalid) c.brick else null,
            )
            BumpTextLink(stringResource(R.string.login_forgot), onForgot, weight = FontWeight.SemiBold, textSize = BumpScale.field())
        }
        ErrorLine(state.errorRes)
        // 2 nút cách nhau đúng 0,05W (SUA-LAN-2 Trang 14); phần trống dư chia cho các khối khác
        Column(Modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(w * 0.05f), horizontalAlignment = Alignment.CenterHorizontally) {
            // đang gửi: nút giữ nguyên chỗ, vòng xoay thay chữ (mockup bump-man-thieu-3)
            BumpButton(stringResource(R.string.login_button), { onLogin(email, password) }, Modifier.fillMaxWidth(), loading = state.busy)
            BumpOutlineButton(stringResource(R.string.login_google), onGoogle, Modifier.fillMaxWidth())
        }
        Column(horizontalAlignment = Alignment.CenterHorizontally) {
            BumpTextLink(stringResource(R.string.register_title), onRegister)
            BumpTextLink(stringResource(R.string.settings_privacy), onPrivacy, textSize = BumpScale.small())
        }
    }
}

@Preview(name = "14 · Đăng nhập 393×852", widthDp = 393, heightDp = 852)
@Composable
private fun LoginPreview() {
    BumpTheme { LoginScreen(LoginUiState(), "http://192.168.1.19:8080", { _, _ -> }) }
}

@Preview(name = "14 · Đăng nhập lỗi · nhỏ 360×640", widthDp = 360, heightDp = 640)
@Composable
private fun LoginPreviewSmall() {
    BumpTheme { LoginScreen(LoginUiState(errorRes = R.string.error_invalid_login), "http://192.168.1.19:8080", { _, _ -> }) }
}

@Preview(name = "14 · Đăng nhập · cỡ chữ 1,3", widthDp = 393, heightDp = 852, fontScale = 1.3f)
@Composable
private fun LoginPreviewFont() {
    BumpTheme { LoginScreen(LoginUiState(), "http://192.168.1.19:8080", { _, _ -> }) }
}
