package com.pbl4.food.v2.ui.auth

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.pbl4.food.v2.R
import com.pbl4.food.v2.data.AppGraph
import com.pbl4.food.v2.data.ErrorMessages
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

/** "minhanh@gmail.com" -> "m•••@gmail.com" (Trang 19, không lộ đủ địa chỉ trên màn). */
fun maskEmail(email: String): String {
    val at = email.indexOf('@')
    if (at <= 0) return email
    return email.first() + "•••" + email.substring(at)
}

/**
 * Email có đúng dạng "a@b.c" không (bỏ khoảng trắng đầu/cuối). Server kiểm `binding:"email"` và trả 400 với câu lỗi
 * kỹ thuật (app chỉ hiện được câu chung) -> app kiểm trước để báo đúng "Email chưa đúng định dạng.".
 */
fun looksLikeEmail(email: String): Boolean = Regex("""^[^@\s]+@[^@\s]+\.[^@\s]+$""").matches(email.trim())

/** Kiểm tra form đăng ký theo đúng ràng buộc server (username ≥ 3, email, mật khẩu). Trả câu lỗi hoặc null. */
fun validateRegister(name: String, email: String, password: String): Int? = when {
    name.trim().length < 3 -> R.string.register_name_short
    !looksLikeEmail(email) -> R.string.register_email_invalid
    else -> validatePassword(password)
}

/** Từ 8 ký tự, tối đa 72 byte (bcrypt), như server. Mật khẩu phổ biến và luật 12 ký tự của quản trị viên: server chặn. */
fun validatePassword(password: String): Int? = when {
    password.codePointCount(0, password.length) < 8 -> R.string.register_password_short
    password.toByteArray().size > 72 -> R.string.error_password_too_long
    else -> null
}

/** Trạng thái Trang 18 / 19. [otpEmail] khác null = đã gửi mã, đang ở Trang 19. [secondsLeft] = chờ gửi lại (60 giây). */
data class OtpFlowState(
    val busy: Boolean = false,
    val errorRes: Int? = null,
    val otpEmail: String? = null,
    val secondsLeft: Int = 0,
    val done: Boolean = false,
)

/**
 * Luồng có mã OTP: gửi mã -> Trang 19 nhập 6 số -> xác nhận. Dùng chung cho Đăng ký, Quên mật khẩu, Đổi email /
 * mật khẩu / SĐT, khác nhau ở [send] và [verify].
 */
abstract class OtpFlowViewModel : ViewModel() {
    protected val _state = MutableStateFlow(OtpFlowState())
    val state: StateFlow<OtpFlowState> = _state.asStateFlow()
    private var timer: Job? = null

    protected abstract suspend fun send(email: String)
    protected abstract suspend fun verify(email: String, otp: String)

    /** Câu báo cho lỗi [e]; luồng nào cần câu riêng thì ghi đè. */
    protected open fun errorOf(e: Exception): Int = ErrorMessages.of(e)

    protected fun startSend(email: String) {
        if (_state.value.busy) return
        _state.update { it.copy(busy = true, errorRes = null) }
        viewModelScope.launch {
            try {
                send(email)
                _state.update { it.copy(busy = false, otpEmail = email) }
                startTimer()
            } catch (e: Exception) {
                _state.update { it.copy(busy = false, errorRes = errorOf(e)) }
            }
        }
    }

    fun resend() {
        val email = _state.value.otpEmail ?: return
        if (_state.value.secondsLeft > 0) return
        startSend(email)
    }

    fun submit(otp: String, onDone: () -> Unit = {}) {
        val email = _state.value.otpEmail ?: return
        if (_state.value.busy) return
        if (otp.length != 6) {
            _state.update { it.copy(errorRes = R.string.otp_need_six) }
            return
        }
        _state.update { it.copy(busy = true, errorRes = null) }
        viewModelScope.launch {
            try {
                verify(email, otp)
                _state.update { it.copy(busy = false, done = true) }
                onDone()
            } catch (e: Exception) {
                _state.update { it.copy(busy = false, errorRes = errorOf(e)) }
            }
        }
    }

    /** Quay lại từ Trang 19 về form (sửa email). */
    fun backToForm() {
        timer?.cancel()
        _state.value = OtpFlowState()
    }

    fun showError(res: Int) = _state.update { it.copy(errorRes = res) }

    /**
     * Bước cuối của Quên mật khẩu / Đổi mật khẩu: kiểm 2 ô ở máy rồi [call]. Xong thì về trạng thái đầu và [onDone].
     * Mã hết hạn giữa chừng -> báo lỗi tại chỗ, bấm ← / Hủy để xin mã mới.
     */
    protected fun savePassword(password: String, repeat: String, call: suspend () -> Unit, onDone: () -> Unit) {
        if (_state.value.busy) return
        val err = if (password != repeat) R.string.settings_password_mismatch else validatePassword(password)
        if (err != null) {
            showError(err)
            return
        }
        _state.update { it.copy(busy = true, errorRes = null) }
        viewModelScope.launch {
            try {
                call()
                backToForm()
                onDone()
            } catch (e: Exception) {
                _state.update { it.copy(busy = false, errorRes = errorOf(e)) }
            }
        }
    }

    private fun startTimer() {
        timer?.cancel()
        timer = viewModelScope.launch {
            for (s in RESEND_SECONDS downTo 0) {
                _state.update { it.copy(secondsLeft = s) }
                if (s > 0) delay(1_000)
            }
        }
    }

    companion object {
        /** Server cho xin mã mới sau 1 phút (Server/internal/auth/otp.go otpResendAfter). */
        const val RESEND_SECONDS = 60
    }
}

/** Đăng ký (Trang 18 -> 19). Thành công: server trả token, app vào thẳng (session đổi). */
class RegisterViewModel : OtpFlowViewModel() {
    private var name = ""
    private var password = ""
    private var role = "user"

    /** [role]: "user" (khách hàng) | "seller" (chủ quán), chọn ở màn trước form. */
    fun start(name: String, email: String, password: String, role: String) {
        validateRegister(name, email, password)?.let { showError(it); return }
        this.name = name.trim()
        this.password = password
        this.role = role
        startSend(email.trim())
    }

    override suspend fun send(email: String) = AppGraph.auth.sendRegisterOtp(email)
    override suspend fun verify(email: String, otp: String) = AppGraph.auth.register(name, email, password, otp, role)
}

/**
 * Bước đầu của đổi email / đổi mật khẩu (Cài đặt): mã tới email HIỆN TẠI -> Trang 19 -> server kiểm mã (chưa dùng mã)
 * -> [OtpFlowState.done] = lúc này mới mở hộp nhập email / mật khẩu mới. [otp] gửi kèm bước sau.
 */
open class AccountOtpViewModel : OtpFlowViewModel() {
    var otp = ""
        private set

    fun start(currentEmail: String) = startSend(currentEmail)

    override suspend fun send(email: String) = AppGraph.account.sendAccountOtp()
    override suspend fun verify(email: String, otp: String) {
        AppGraph.account.verifyAccountOtp(otp)
        this.otp = otp
    }
}

/** Đổi email bước 2 (sau [AccountOtpViewModel]): hộp email mới -> mã tới email MỚI -> Trang 19 -> đổi. */
class EmailChangeViewModel : OtpFlowViewModel() {
    private var currentOtp = ""

    fun start(newEmail: String, currentOtp: String) {
        if (!looksLikeEmail(newEmail)) {
            showError(R.string.register_email_invalid)
            return
        }
        this.currentOtp = currentOtp
        startSend(newEmail.trim())
    }

    override suspend fun send(email: String) = AppGraph.account.sendEmailOtp(email, currentOtp)
    override suspend fun verify(email: String, otp: String) = AppGraph.account.changeEmail(email, otp, currentOtp)

    // "Email này đã có tài khoản. Đăng nhập nhé." chỉ hợp lúc đăng ký: ở đây người dùng đang đăng nhập rồi
    override fun errorOf(e: Exception): Int =
        super.errorOf(e).let { if (it == R.string.error_email_in_use) R.string.error_email_in_use_other else it }
}

/** Thêm / đổi SĐT (Sửa hồ sơ): [AccountOtpViewModel] xong mới mở ô SĐT; mã [otp] gửi kèm lúc Lưu. Lớp riêng = ViewModel riêng. */
class PhoneChangeViewModel : AccountOtpViewModel()

/** Xoá tài khoản: hộp "Xoá tài khoản?" -> mã tới email hiện tại -> Trang 19 -> đúng mã thì xoá luôn. */
class AccountDeleteViewModel : OtpFlowViewModel() {
    fun start(currentEmail: String) = startSend(currentEmail)

    override suspend fun send(email: String) = AppGraph.account.sendAccountOtp()
    override suspend fun verify(email: String, otp: String) = AppGraph.account.deleteAccount(otp)
}

/** Đổi mật khẩu: [AccountOtpViewModel] (mã tới email hiện tại) xong mới mở hộp mật khẩu mới -> [save]. */
class PasswordChangeViewModel : AccountOtpViewModel() {
    fun save(password: String, repeat: String, onDone: () -> Unit) =
        savePassword(password, repeat, { AppGraph.account.changePassword(password, otp) }, onDone)
}

/**
 * Quên mật khẩu: nhập email -> Trang 19 (server kiểm mã, chưa dùng mã) -> [done] = sang màn Đặt mật khẩu mới -> [reset].
 */
class ForgotPasswordViewModel : OtpFlowViewModel() {
    private var otp = ""

    fun start(email: String) {
        if (!looksLikeEmail(email)) {
            showError(R.string.register_email_invalid)
            return
        }
        startSend(email.trim())
    }

    override suspend fun send(email: String) = AppGraph.auth.sendResetOtp(email)
    override suspend fun verify(email: String, otp: String) {
        AppGraph.auth.verifyResetOtp(email, otp)
        this.otp = otp
    }

    /** Đổi xong: [onDone] (về Đăng nhập, điền sẵn email). */
    fun reset(password: String, repeat: String, onDone: (email: String) -> Unit) {
        val email = state.value.otpEmail ?: return
        savePassword(password, repeat, { AppGraph.auth.resetPassword(email, otp, password) }) { onDone(email) }
    }
}
