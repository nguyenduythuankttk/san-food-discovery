package com.pbl4.food.v2.ui.app

import androidx.annotation.StringRes
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.pbl4.food.v2.R
import com.pbl4.food.v2.data.AppGraph
import com.pbl4.food.v2.data.ErrorMessages
import com.pbl4.food.v2.data.Me
import com.pbl4.food.v2.data.Scan
import com.pbl4.food.v2.data.isE164
import com.pbl4.food.v2.data.nextGuesses
import com.pbl4.food.v2.data.phoneForInput
import com.pbl4.food.v2.data.toE164
import com.pbl4.food.v2.ui.components.Candidate
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

// Phần dữ liệu của lượt G (BAO-CAO-CLAUDE-CHAT-GUI-CLAUDE-CODE-15-11 mục 4a, 4b). Giao diện chờ mockup bump-man-g-1/2.

// ======================= 4a Báo sai món (Trang 5) =======================

/**
 * Hộp "Có phải là món nào dưới đây?". [guesses] = 3 món AI đoán tiếp theo ([nextGuesses]); [selected] = food_id đang
 * chọn, [WrongDishViewModel.NONE_OF_THESE] = "Không có trong này", null = chưa chọn (nút "Gửi" mờ). [done] = đã gửi
 * xong: giao diện cảm ơn rồi đóng hộp. Không đóng dấu sticker, không hỏi quán (spec 1.19).
 */
data class WrongDishState(
    val guesses: List<Candidate> = emptyList(),
    val selected: Long? = null,
    val sending: Boolean = false,
    val done: Boolean = false,
    @param:StringRes val errorRes: Int? = null,
)

class WrongDishViewModel : ViewModel() {
    private val _state = MutableStateFlow(WrongDishState())
    val state: StateFlow<WrongDishState> = _state.asStateFlow()
    private var scan: Scan? = null

    fun open(scan: Scan) {
        this.scan = scan
        _state.value = WrongDishState(guesses = nextGuesses(scan))
    }

    fun select(foodId: Long) = _state.update { it.copy(selected = foodId, errorRes = null) }

    fun submit() {
        val current = scan ?: return
        val pick = _state.value.selected ?: return
        if (_state.value.sending || _state.value.done) return
        if (pick == NONE_OF_THESE) {
            // Cần backend (sau demo): API báo sai không kèm món. Giờ chỉ cảm ơn, không gửi gì.
            _state.update { it.copy(done = true) }
            return
        }
        _state.update { it.copy(sending = true, errorRes = null) }
        viewModelScope.launch {
            try {
                scan = AppGraph.scanFeedback.confirm(current, pick)
                _state.update { it.copy(sending = false, done = true) }
            } catch (e: Exception) {
                _state.update { it.copy(sending = false, errorRes = ErrorMessages.of(e)) }
            }
        }
    }

    companion object {
        const val NONE_OF_THESE = -1L
    }
}

// ======================= 4b Sửa hồ sơ + Xoá tài khoản =======================

/**
 * Màn Sửa hồ sơ (chạm ảnh đại diện có bút chì nhỏ ở Trang 11). [phone] là dạng người dùng gõ ("0901234567"), lưu thì
 * đổi sang E.164. [nameError] / [phoneError] = lỗi dưới ô; [messageRes] = thông báo ngắn ("Đã lưu hồ sơ."); [deleted] =
 * đã xoá tài khoản (phiên trên máy đã xoá -> giao diện về màn chào).
 */
data class ProfileEditState(
    val loading: Boolean = true,
    /** GET /users/me lỗi: hiện màn lỗi + "Thử lại", không hiện form (Lưu khi chưa có hồ sơ từng báo "Đã lưu" giả) */
    val loadFailed: Boolean = false,
    val name: String = "",
    val phone: String = "",
    val email: String = "",
    val avatarUrl: String? = null,
    val saving: Boolean = false,
    val uploading: Boolean = false,
    val deleting: Boolean = false,
    @param:StringRes val nameError: Int? = null,
    @param:StringRes val phoneError: Int? = null,
    @param:StringRes val errorRes: Int? = null,
    @param:StringRes val messageRes: Int? = null,
    val deleted: Boolean = false,
)

class ProfileEditViewModel : ViewModel() {
    private val _state = MutableStateFlow(ProfileEditState())
    val state: StateFlow<ProfileEditState> = _state.asStateFlow()
    private var me: Me? = null

    fun load() {
        _state.update { it.copy(loading = true, loadFailed = false, errorRes = null) }
        viewModelScope.launch {
            try {
                show(AppGraph.account.me())
            } catch (e: Exception) {
                _state.update { it.copy(loading = false, loadFailed = true, errorRes = ErrorMessages.of(e)) }
            }
        }
    }

    private fun show(m: Me) {
        me = m
        _state.update {
            it.copy(loading = false, name = m.username, phone = phoneForInput(m.phone), email = m.email, avatarUrl = m.avatarUrl)
        }
    }

    fun setName(v: String) = _state.update { it.copy(name = v, nameError = null) }
    fun setPhone(v: String) = _state.update { it.copy(phone = v, phoneError = null) }

    /**
     * Kiểm ở máy trước (như app cũ), chỉ gửi trường có đổi; không đổi gì thì báo đã lưu luôn. Tên: PATCH /users/me.
     * SĐT chỉ sửa được sau khi nhập đúng mã gửi tới email hiện tại (ô SĐT mở khoá): [phoneOtp] = mã đó, gửi kèm
     * POST /users/me/phone. Đổi SĐT xong gọi [onPhoneSaved] (khoá lại ô, mã đã dùng).
     */
    fun save(phoneOtp: String?, onPhoneSaved: () -> Unit) {
        val m = me ?: return
        if (_state.value.saving) return
        val name = _state.value.name.trim()
        val typed = _state.value.phone.trim()
        val e164 = typed.takeIf { it.isNotEmpty() }?.let(::toE164)
        val nameError = if (name.length < 3) R.string.register_name_short else null
        val phoneError = when {
            typed.isEmpty() && m.phone != null -> R.string.profile_phone_cannot_clear // server không xoá được số
            e164 != null && !isE164(e164) -> R.string.profile_phone_invalid
            else -> null
        }
        if (nameError != null || phoneError != null) {
            _state.update { it.copy(nameError = nameError, phoneError = phoneError) }
            return
        }
        val newName = name.takeIf { it != m.username }
        val newPhone = e164?.takeIf { it != m.phone && phoneOtp != null }
        if (newName == null && newPhone == null) {
            _state.update { it.copy(messageRes = R.string.profile_saved) }
            return
        }
        _state.update { it.copy(saving = true, errorRes = null) }
        val typedPhone = _state.value.phone // show() điền lại SĐT cũ của server: đổi SĐT lỗi thì giữ số vừa gõ để sửa
        viewModelScope.launch {
            try {
                if (newName != null) show(AppGraph.account.updateName(newName))
                if (newPhone != null && phoneOtp != null) {
                    show(AppGraph.account.changePhone(newPhone, phoneOtp))
                    onPhoneSaved()
                }
                _state.update { it.copy(saving = false, messageRes = R.string.profile_saved) }
            } catch (e: Exception) {
                _state.update { it.copy(saving = false, phone = typedPhone, errorRes = ErrorMessages.of(e)) }
            }
        }
    }

    /** Ảnh đã chọn + nén JPEG (cạnh dài ≤ 1024 như ảnh bài đăng) -> PUT /users/me/avatar. */
    fun uploadAvatar(jpeg: ByteArray) {
        if (_state.value.uploading) return
        _state.update { it.copy(uploading = true, errorRes = null) }
        viewModelScope.launch {
            try {
                show(AppGraph.account.uploadAvatar(jpeg))
                _state.update { it.copy(uploading = false) }
            } catch (e: Exception) {
                _state.update { it.copy(uploading = false, errorRes = ErrorMessages.of(e)) }
            }
        }
    }

    /**
     * Gọi sau khi người dùng xác nhận ở hộp "Xoá tài khoản?" (mockup G). Xoá xong phiên trên máy mất -> app tự về màn chào;
     * [onDone] chạy ngay sau khi xoá thành công (vd hiện "Đã xoá tài khoản.").
     */
    fun deleteAccount(onDone: () -> Unit = {}) {
        if (_state.value.deleting) return
        _state.update { it.copy(deleting = true, errorRes = null) }
        viewModelScope.launch {
            try {
                AppGraph.account.deleteAccount()
                onDone()
                _state.update { it.copy(deleting = false, deleted = true) }
            } catch (e: Exception) {
                _state.update { it.copy(deleting = false, errorRes = ErrorMessages.of(e)) }
            }
        }
    }

    fun consumeMessage() = _state.update { it.copy(messageRes = null) }
}
