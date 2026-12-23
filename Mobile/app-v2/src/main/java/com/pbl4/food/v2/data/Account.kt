package com.pbl4.food.v2.data

import android.content.Context
import androidx.core.content.edit
import org.json.JSONObject

/** Hồ sơ của tôi (GET /users/me). */
data class Me(
    val id: String,
    val username: String,
    val email: String,
    val emailVerified: Boolean,
    val avatarUrl: String?,
    /** Dạng E.164 (+84...), null = chưa có */
    val phone: String? = null,
    /** user (khách hàng) | seller (chủ quán, dùng được mọi tính năng khách hàng) */
    val role: String = "user",
)

internal fun parseMe(o: JSONObject, id: String) = Me(
    id = id,
    username = o.optString("username"),
    email = o.optString("email"),
    emailVerified = o.optBoolean("email_verified", true),
    avatarUrl = o.stringOrNull("avatar_url")?.takeIf { it.isNotBlank() },
    phone = o.stringOrNull("phone")?.takeIf { it.isNotBlank() },
    role = o.optString("role", "user"),
)

/**
 * Số điện thoại người dùng gõ -> E.164 cho server (PATCH /users/me: `phone` binding e164). Giống `toE164` của app cũ
 * (Mobile/app/.../Model.kt): giữ chữ số và dấu +; "0..." -> "+84...", "84..." -> "+84...".
 */
fun toE164(phone: String): String {
    val digits = phone.filter { it.isDigit() || it == '+' }
    return when {
        digits.startsWith("+") -> digits
        digits.startsWith("84") -> "+$digits"
        digits.startsWith("0") -> "+84" + digits.drop(1)
        else -> digits
    }
}

private val E164 = Regex("^\\+[1-9]\\d{7,14}$")

/** Đúng dạng E.164 server nhận (+ rồi 8–15 chữ số, không bắt đầu bằng 0). */
fun isE164(phone: String): Boolean = E164.matches(phone)

/** "+84901234567" -> "0901234567" để hiện trong ô nhập (số nước khác giữ nguyên). */
fun phoneForInput(e164: String?): String = when {
    e164 == null -> ""
    e164.startsWith("+84") -> "0" + e164.drop(3)
    else -> e164
}

/** Tài khoản đang đăng nhập: hồ sơ; đổi email, SĐT, mật khẩu đều qua OTP gửi tới email (Trang 19). */
class AccountRepository(private val auth: AuthRepository) {
    suspend fun me(): Me = parseMe(auth.authed("GET", "/users/me") as JSONObject, auth.currentUserId().orEmpty())

    /** Đổi email bước 2: gửi mã 6 số tới email MỚI (POST /users/me/email/otp), kèm mã email hiện tại đã kiểm. */
    suspend fun sendEmailOtp(newEmail: String, currentOtp: String) {
        auth.authed("POST", "/users/me/email/otp", JSONObject().put("email", newEmail.trim()).put("current_otp", currentOtp))
    }

    /** Sửa tên (PATCH /users/me, 3–255 ký tự). SĐT không đổi ở đây nữa: server đòi OTP, dùng [changePhone]. */
    suspend fun updateName(username: String): Me =
        parseMe(auth.authed("PATCH", "/users/me", JSONObject().put("username", username.trim())) as JSONObject, auth.currentUserId().orEmpty())

    /** Gửi mã 6 số tới email HIỆN TẠI (POST /users/me/otp) trước khi đổi email / mật khẩu / SĐT. */
    suspend fun sendAccountOtp() {
        auth.authed("POST", "/users/me/otp")
    }

    /** Kiểm mã email hiện tại (POST /users/me/otp/verify, 204), mã chưa bị dùng: đúng thì app mới cho nhập email / mật khẩu mới. */
    suspend fun verifyAccountOtp(otp: String) {
        auth.authed("POST", "/users/me/otp/verify", JSONObject().put("otp", otp))
    }

    /** Thêm / đổi SĐT (POST /users/me/phone, dạng E.164). Số đã có người dùng -> 409 "phone already in use". Server không xoá được số. */
    suspend fun changePhone(phoneE164: String, otp: String): Me =
        parseMe(auth.authed("POST", "/users/me/phone", JSONObject().put("phone", phoneE164).put("otp", otp)) as JSONObject, auth.currentUserId().orEmpty())

    /** Đổi mật khẩu (POST /users/me/password, 204). Tài khoản Google chưa có mật khẩu thì đây là đặt lần đầu. */
    suspend fun changePassword(password: String, otp: String) {
        auth.authed("POST", "/users/me/password", JSONObject().put("password", password).put("otp", otp))
        auth.forgetSession()
    }

    /** Đổi ảnh đại diện (PUT /users/me/avatar, multipart trường "image", ≤ 5MB) -> hồ sơ mới. */
    suspend fun uploadAvatar(jpeg: ByteArray): Me =
        parseMe(auth.authedUpload("PUT", "/users/me/avatar", jpeg), auth.currentUserId().orEmpty())

    /** Xoá tài khoản (DELETE /users/me, 204) bằng mã [sendAccountOtp] vừa gửi, rồi xoá phiên trên máy (không gọi /auth/logout: tài khoản đã mất). */
    suspend fun deleteAccount(otp: String) {
        auth.authed("DELETE", "/users/me", JSONObject().put("otp", otp))
        auth.forgetSession()
    }

    /** Đổi email (POST /users/me/email): [otp] = mã của email mới, [currentOtp] = mã email hiện tại; server dùng hết cả 2. */
    suspend fun changeEmail(newEmail: String, otp: String, currentOtp: String) {
        auth.authed("POST", "/users/me/email", JSONObject().put("email", newEmail.trim()).put("otp", otp).put("current_otp", currentOtp))
    }
}

/**
 * Cài đặt lưu trên máy (không bí mật nên không mã hóa): đã qua Màn chào chưa (Trang 13 chỉ hiện lần đầu, người dùng
 * chốt 13/11).
 */
class AppSettings(context: Context) {
    private val prefs = context.applicationContext.getSharedPreferences("bump_settings", Context.MODE_PRIVATE)

    var welcomeDone: Boolean
        get() = prefs.getBoolean(KEY_WELCOME, false)
        set(value) = prefs.edit { putBoolean(KEY_WELCOME, value) }

    /** Thẻ sưu tầm lưu trên máy theo từng tài khoản, độc lập với tim yêu thích trên máy chủ. */
    fun isCollected(userId: String, storeId: Long): Boolean = prefs.getBoolean("card:$userId:$storeId", false)

    fun setCollected(userId: String, storeId: Long, collected: Boolean) {
        val key = "card:$userId:$storeId"
        prefs.edit {
            if (collected) putBoolean(key, true) else remove(key)
        }
    }

    private companion object {
        const val KEY_WELCOME = "welcome_done"
    }
}
