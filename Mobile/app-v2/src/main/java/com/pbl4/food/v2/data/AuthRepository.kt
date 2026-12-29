package com.pbl4.food.v2.data

import androidx.credentials.ClearCredentialStateRequest
import androidx.credentials.CredentialManager
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import org.json.JSONObject
import java.io.IOException
import java.net.HttpURLConnection
import java.net.URL

/**
 * Đăng nhập email + mật khẩu (POST /auth/login), lưu token mã hóa, tự gia hạn (POST /auth/refresh) khi gặp 401.
 * Refresh token chỉ dùng được 1 lần nên mọi lần gia hạn đi qua [mutex]; request khác vừa gia hạn xong thì dùng luôn.
 * [session] = null nghĩa là chưa đăng nhập: giao diện quay về màn đăng nhập.
 */
/** Đọc "sub" từ phần giữa JWT (base64url). Sai định dạng trả null. */
internal fun jwtSubject(token: String): String? = jwtClaim(token, "sub")

/** Đọc 1 claim chuỗi trong phần giữa JWT (base64url), vd "role". Sai định dạng trả null. */
internal fun jwtClaim(token: String, name: String): String? = runCatching {
    val payload = token.split(".")[1]
    // android.util.Base64 (java.util.Base64 cần API 26, app chạy từ API 24)
    val bytes = android.util.Base64.decode(payload, android.util.Base64.URL_SAFE or android.util.Base64.NO_PADDING or android.util.Base64.NO_WRAP)
    val json = String(bytes, Charsets.UTF_8)
    JSONObject(json).optString(name).takeIf { it.isNotBlank() }
}.getOrNull()

class AuthRepository(
    private val http: HttpClient,
    private val store: TokenStore,
    private val credentials: CredentialManager,
) {
    private val tokens = MutableStateFlow(store.load())
    val session: StateFlow<Tokens?> = tokens.asStateFlow()
    private val mutex = Mutex()

    /**
     * true: đăng nhập Google vừa tạo tài khoản mới mà chưa biết khách hàng hay chủ quán -> BumpAppRoot hiện màn chọn.
     * Chỉ giữ trong RAM: app bị tắt trước khi chọn thì tài khoản là khách hàng, đổi sau được ở Sửa hồ sơ.
     */
    val needsRole = MutableStateFlow(false)

    suspend fun login(email: String, password: String) {
        val res = http.call("POST", "/auth/login", JSONObject().put("email", email.trim()).put("password", password))
        save(res as JSONObject)
    }

    /** Chỉ giữ ID token của Google trong lần gọi này. App lưu cặp token do server cấp. */
    suspend fun loginGoogle(role: String?, pickAccount: suspend (String, String) -> String) {
        // Bảo vệ cả cấu hình client nhận từ server và ID token gửi ngược lại.
        if (!AppGraph.apiUrl.startsWith("https://", ignoreCase = true)) {
            throw ApiException(503, "google sign-in unavailable")
        }
        val challenge = http.call("POST", "/auth/google/nonce", JSONObject()) as JSONObject
        val nonce = challenge.getString("nonce")
        val idToken = pickAccount(challenge.getString("server_client_id"), nonce)
        val body = JSONObject().put("id_token", idToken).put("nonce", nonce)
        if (role != null) body.put("role", role)
        val res = http.call("POST", "/auth/google", body) as JSONObject
        needsRole.value = role == null && res.optBoolean("is_new")
        save(res)
    }

    /**
     * Khách hàng thành chủ quán (POST /users/me/seller), rồi gia hạn token để claim "role" trong JWT thành "seller"
     * ([currentRole] đọc từ đó: Menu hiện "Quán của tôi", Thẻ quán hiện nút nhận quán).
     */
    suspend fun becomeSeller() {
        authed("POST", "/users/me/seller")
        refresh(tokens.value ?: throw ApiException(401, ErrorMessages.SESSION_EXPIRED))
    }

    /** "user" | "seller" | "admin" theo access token hiện tại; null = chưa đăng nhập. */
    fun currentRole(): String? = tokens.value?.access?.let { jwtClaim(it, "role") }

    /**
     * Mã người dùng đang đăng nhập: trường "sub" trong access token (JWT). GET /users/me không trả mã này mà
     * GET /posts chỉ có user_id, nên Hồ sơ cần nó để lọc "bài của tôi". Chỉ đọc, không kiểm chữ ký (server đã kiểm).
     */
    fun currentUserId(): String? = tokens.value?.access?.let { jwtSubject(it) }

    /** Đăng ký bước 1: gửi mã 6 số tới email (POST /auth/register/otp). Server chỉ cho xin lại sau 60 giây. */
    suspend fun sendRegisterOtp(email: String) {
        http.call("POST", "/auth/register/otp", JSONObject().put("email", email.trim()))
    }

    /** Đăng ký bước 2 (POST /auth/register): thành công thì server trả token, app vào thẳng như đã đăng nhập. */
    suspend fun register(username: String, email: String, password: String, otp: String, role: String = "user") {
        val body = JSONObject()
            .put("username", username.trim())
            .put("email", email.trim())
            .put("password", password)
            .put("otp", otp)
            .put("role", role)
        save(http.call("POST", "/auth/register", body) as JSONObject)
    }

    /** Quên mật khẩu bước 1 (POST /auth/password/otp): email không có tài khoản server vẫn trả 204 (không lộ ai đã đăng ký). */
    suspend fun sendResetOtp(email: String) {
        http.call("POST", "/auth/password/otp", JSONObject().put("email", email.trim()))
    }

    /** Bước 2: kiểm mã trước khi cho đặt mật khẩu mới (POST /auth/password/otp/verify), mã chưa bị dùng. */
    suspend fun verifyResetOtp(email: String, otp: String) {
        http.call("POST", "/auth/password/otp/verify", JSONObject().put("email", email.trim()).put("otp", otp))
    }

    /** Bước 3 (POST /auth/password/reset): đổi mật khẩu, server đăng xuất mọi máy -> người dùng đăng nhập lại. */
    suspend fun resetPassword(email: String, otp: String, password: String) {
        http.call("POST", "/auth/password/reset", JSONObject().put("email", email.trim()).put("otp", otp).put("password", password))
    }

    /** Đăng xuất ở máy trước, thu hồi refresh token ở server sau (lỗi mạng thì bỏ qua). */
    suspend fun logout() {
        val old = tokens.value
        forgetSession()
        if (old != null) withContext(NonCancellable) {
            runCatching { http.call("POST", "/auth/logout", JSONObject().put("refresh_token", old.refresh)) }
        }
    }

    /** Đăng xuất mọi thiết bị (POST /auth/logout-all). Lỗi mạng thì ném lỗi và giữ phiên: các máy khác vẫn chưa bị đăng xuất. */
    suspend fun logoutAll() {
        authed("POST", "/auth/logout-all")
        forgetSession()
    }

    /** Xoá phiên trên máy, KHÔNG gọi server (vd vừa xoá tài khoản: refresh token đã vô hiệu cùng tài khoản). */
    suspend fun forgetSession() {
        clear()
        // Đổi màn hủy coroutine của màn cũ. Vẫn thông báo đăng xuất để lần sau chọn lại tài khoản.
        withContext(NonCancellable) {
            runCatching { credentials.clearCredentialState(ClearCredentialStateRequest()) }
        }
    }

    /**
     * Gửi 1 ảnh JPEG dạng multipart (trường "image", như app cũ và web) tới API cần đăng nhập: POST /uploads (trả {url}),
     * PUT /users/me/avatar (trả hồ sơ), POST /training-photos (kèm ô chữ [fields]). 401 thì gọi nhẹ GET /users/me để
     * [authed] tự gia hạn token rồi thử lại 1 lần.
     */
    suspend fun authedUpload(method: String, path: String, jpeg: ByteArray, fields: Map<String, String> = emptyMap()): JSONObject {
        val token = tokens.value?.access ?: throw ApiException(401, ErrorMessages.SESSION_EXPIRED)
        return try {
            multipartJpeg(method, path, jpeg, fields, token)
        } catch (e: ApiException) {
            if (e.status != 401) throw e
            authed("GET", "/users/me")
            multipartJpeg(method, path, jpeg, fields, tokens.value?.access ?: throw e)
        }
    }

    private suspend fun multipartJpeg(method: String, path: String, jpeg: ByteArray, fields: Map<String, String>, token: String): JSONObject = withContext(Dispatchers.IO) {
        val boundary = "bump" + System.currentTimeMillis()
        val conn = URL("${AppGraph.apiUrl}/api/v1$path").openConnection() as HttpURLConnection
        try {
            conn.requestMethod = method
            conn.connectTimeout = 8_000
            conn.readTimeout = 30_000
            conn.doOutput = true
            conn.setRequestProperty("Authorization", "Bearer $token")
            conn.setRequestProperty("Accept-Language", AppLanguage.requestCode())
            conn.setRequestProperty("Content-Type", "multipart/form-data; boundary=$boundary")
            conn.outputStream.use { it.write(multipartBody(boundary, "image", jpeg, fields)) }
            val code = conn.responseCode
            val text = (if (code < 400) conn.inputStream else conn.errorStream)?.bufferedReader()?.use { it.readText() }.orEmpty()
            if (code >= 400) throw ApiException(code, runCatching { JSONObject(text).optString("error") }.getOrDefault(""))
            JSONObject(text)
        } catch (e: IOException) {
            throw ApiException(0, HttpClient.NETWORK)
        } finally {
            conn.disconnect()
        }
    }

    /** Gọi API cần đăng nhập; 401 thì gia hạn 1 lần rồi thử lại. */
    suspend fun authed(method: String, path: String, body: JSONObject? = null): Any? {
        val used = tokens.value ?: throw ApiException(401, ErrorMessages.SESSION_EXPIRED)
        try {
            return http.call(method, path, body, used.access)
        } catch (e: ApiException) {
            if (e.status != 401) throw e
        }
        return http.call(method, path, body, refresh(used).access)
    }

    /** Gia hạn token (POST /auth/refresh) nếu [used] vẫn là token hiện tại; request khác vừa gia hạn thì dùng luôn token đó. */
    private suspend fun refresh(used: Tokens): Tokens = mutex.withLock {
        val now = tokens.value ?: throw ApiException(401, ErrorMessages.SESSION_EXPIRED)
        if (now.access != used.access) return@withLock now
        try {
            save(http.call("POST", "/auth/refresh", JSONObject().put("refresh_token", now.refresh)) as JSONObject)
        } catch (e: ApiException) {
            if (e.status == 400 || e.status == 401) {
                clear()
                throw ApiException(401, ErrorMessages.SESSION_EXPIRED)
            }
            throw e
        }
    }

    private fun save(o: JSONObject): Tokens {
        val t = Tokens(o.getString("access_token"), o.getString("refresh_token"))
        store.save(t)
        tokens.value = t
        return t
    }

    private fun clear() {
        store.clear()
        tokens.value = null
        needsRole.value = false
    }
}

/** Thân yêu cầu multipart: các ô chữ [fields] trước, rồi 1 ảnh JPEG ở trường [field]. */
internal fun multipartBody(boundary: String, field: String, jpeg: ByteArray, fields: Map<String, String> = emptyMap()): ByteArray {
    val text = fields.map { (name, value) -> "--$boundary\r\nContent-Disposition: form-data; name=\"$name\"\r\n\r\n$value\r\n" }.joinToString("")
    val photo = "--$boundary\r\nContent-Disposition: form-data; name=\"$field\"; filename=\"photo.jpg\"\r\nContent-Type: image/jpeg\r\n\r\n"
    return (text + photo).toByteArray() + jpeg + "\r\n--$boundary--\r\n".toByteArray()
}
