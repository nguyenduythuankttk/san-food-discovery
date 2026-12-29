package com.pbl4.food.v2.data

import com.pbl4.food.v2.ui.components.Candidate
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import org.json.JSONArray
import org.json.JSONObject
import java.io.IOException
import java.net.HttpURLConnection
import java.net.URL

/**
 * Phiên quét bằng camera điện thoại (design-bump/HOP-DONG-API.md mục 1–2, ĐỀ XUẤT, server chưa làm).
 * Tên trường JSON giữ ĐÚNG hợp đồng; bản giả ([FakeScanSessionRepo]) dựng JSON rồi đi qua cùng hàm đọc như bản thật.
 */
enum class SessionStatus(val api: String) {
    Idle("idle"), Scanning("scanning"), Confirmed("confirmed"), NotRecognized("not_recognized");

    companion object {
        fun of(s: String): SessionStatus = entries.firstOrNull { it.api == s } ?: Idle
    }
}

/** Kết quả `POST /scan-sessions`. App dùng [fps], [timeoutS], [confirmFrames], [threshold] từ server, không ghi cứng. */
data class ScanSession(
    val sessionId: String,
    val status: SessionStatus,
    val fps: Int,
    val confirmFrames: Int,
    val threshold: Float,
    val timeoutS: Int,
    val expiresAt: String,
)

data class FrameTop(val foodId: Long, val foodName: String, val confidence: Float)

/**
 * Kết quả `POST /scan-sessions/:id/frames`. [scan] chỉ có khi [status] = confirmed. [suggestions] (tối đa 3 món AI nghi nhất)
 * chỉ có khi not_recognized; server cũ không trả thì rỗng.
 */
data class FrameResult(
    val status: SessionStatus,
    val streak: Int,
    val top: FrameTop?,
    val scan: Scan?,
    val suggestions: List<Candidate> = emptyList(),
)

internal fun parseScanSession(o: JSONObject) = ScanSession(
    sessionId = o.getString("session_id"),
    status = SessionStatus.of(o.getString("status")),
    fps = o.optInt("fps", 2),
    confirmFrames = o.optInt("confirm_frames", 5),
    threshold = o.optDouble("threshold", 0.6).toFloat(),
    timeoutS = o.optInt("timeout_s", 8),
    expiresAt = o.optString("expires_at"),
)

internal fun parseFrameResult(o: JSONObject): FrameResult {
    val suggestions = o.optJSONArray("suggestions") ?: JSONArray()
    return FrameResult(
        status = SessionStatus.of(o.getString("status")),
        streak = o.optInt("streak", 0),
        top = o.optJSONObject("top")?.let { FrameTop(it.getLong("food_id"), it.optString("food_name"), it.optDouble("confidence", 0.0).toFloat()) },
        scan = o.optJSONObject("scan")?.let(::parseScan),
        suggestions = (0 until suggestions.length()).map { parseSuggestion(suggestions.getJSONObject(it)) },
    )
}

interface ScanSessionRepo {
    suspend fun open(): ScanSession
    suspend fun sendFrame(sessionId: String, jpeg: ByteArray): FrameResult
}

/** Gọi API thật (mặc định; `-PfakeApi=true` để dùng dữ liệu giả). Đã thử với server thật 16/11. */
class ApiScanSessionRepo(private val auth: AuthRepository) : ScanSessionRepo {
    override suspend fun open(): ScanSession = parseScanSession(auth.authed("POST", "/scan-sessions") as JSONObject)

    override suspend fun sendFrame(sessionId: String, jpeg: ByteArray): FrameResult =
        parseFrameResult(postJpeg(auth, "/scan-sessions/$sessionId/frames", "file", jpeg))
}

/**
 * Dữ liệu giả (HOP-DONG-API mục 6). Các phiên luân phiên 2 kịch bản, bắt đầu bằng [Scenario.Confirm]:
 * - Confirm: streak tăng 1 → [CONFIRM_FRAMES] theo từng khung, khung cuối trả `confirmed` + scan (`source: "Phone"`).
 * - NotRecognized: món dẫn đầu luôn dưới ngưỡng (streak 0); quá `timeout_s` giây kể từ lúc mở phiên thì `not_recognized`
 *   kèm 3 món gợi ý.
 * Gửi khung cho phiên lạ -> 404 `scan session not found`; phiên đã xong -> 409 `scan session finished` (đúng chuỗi hợp đồng).
 */
class FakeScanSessionRepo(private val now: () -> Long = System::currentTimeMillis) : ScanSessionRepo {
    enum class Scenario { Confirm, NotRecognized }

    private class State(val startedAt: Long, val scenario: Scenario, var frames: Int = 0, var done: Boolean = false)

    private val sessions = mutableMapOf<String, State>()
    private var count = 0

    /** Kịch bản cho phiên kế tiếp; null = luân phiên. Màn debug đặt để chụp từng nhánh. */
    var forceScenario: Scenario? = null

    override suspend fun open(): ScanSession {
        val scenario = forceScenario ?: if (count % 2 == 0) Scenario.Confirm else Scenario.NotRecognized
        val id = "fake-" + (++count)
        sessions[id] = State(now(), scenario)
        val json = JSONObject()
            .put("session_id", id)
            .put("status", "scanning")
            .put("fps", FPS)
            .put("confirm_frames", CONFIRM_FRAMES)
            .put("threshold", THRESHOLD)
            .put("timeout_s", TIMEOUT_S)
            .put("expires_at", formatServerTime(now() + 30_000))
        return parseScanSession(json)
    }

    override suspend fun sendFrame(sessionId: String, jpeg: ByteArray): FrameResult {
        val st = sessions[sessionId] ?: throw ApiException(404, "scan session not found")
        if (st.done) throw ApiException(409, "scan session finished")
        st.frames++
        val json = when (st.scenario) {
            Scenario.Confirm -> {
                val streak = st.frames.coerceAtMost(CONFIRM_FRAMES)
                val confirmed = streak >= CONFIRM_FRAMES
                if (confirmed) st.done = true
                JSONObject()
                    .put("status", if (confirmed) "confirmed" else "scanning")
                    .put("streak", streak)
                    .put("top", top(0.74 + 0.04 * streak))
                    .put("scan", if (confirmed) fakeScan() else JSONObject.NULL)
            }
            Scenario.NotRecognized -> {
                val timedOut = now() - st.startedAt >= TIMEOUT_S * 1000L
                if (timedOut) st.done = true
                JSONObject()
                    .put("status", if (timedOut) "not_recognized" else "scanning")
                    .put("streak", 0)
                    .put("top", top(0.31 + 0.02 * (st.frames % 5)))
                    .put("scan", JSONObject.NULL)
                    .apply { if (timedOut) put("suggestions", JSONArray().put(top(0.35)).put(food(26, "Hủ tiếu", 0.22)).put(food(5, "Bún bò Huế", 0.11))) }
            }
        }
        return parseFrameResult(json)
    }

    private fun food(id: Long, name: String, confidence: Double) = JSONObject().put("food_id", id).put("food_name", name).put("confidence", confidence)

    private fun top(confidence: Double) = food(FOOD_ID, FOOD_NAME, confidence)

    /** Giống object `GET /scans/:id`; `source` = "Phone" (giá trị mới của hợp đồng). */
    private fun fakeScan(): JSONObject = JSONObject()
        .put("scan_id", 9000 + count)
        .put("device_id", JSONObject.NULL)
        .put("image_url", JSONObject.NULL)
        .put("source", "Phone")
        .put(
            "results",
            JSONArray()
                .put(JSONObject().put("rank", 1).put("food_id", FOOD_ID).put("food_name", FOOD_NAME).put("confidence", 0.93))
                .put(JSONObject().put("rank", 2).put("food_id", 26).put("food_name", "Hủ tiếu").put("confidence", 0.03)),
        )
        .put("recognized", true)
        .put("threshold", THRESHOLD)
        .put("frames_confirmed", CONFIRM_FRAMES)
        .put("created_at", formatServerTime(now()))

    companion object {
        const val FPS = 2
        const val CONFIRM_FRAMES = 5
        const val THRESHOLD = 0.6
        const val TIMEOUT_S = 8
        /** Món giả theo ví dụ hợp đồng (food_id 3 = Mì Quảng). DB thật có thể đánh số khác. */
        const val FOOD_ID = 3L
        const val FOOD_NAME = "Mì Quảng"
    }
}

/**
 * POST multipart 1 ảnh JPEG kèm token đăng nhập; hết hạn token thì gia hạn 1 lần (như PostRepository.upload).
 * Trả JSON server.
 */
internal suspend fun postJpeg(auth: AuthRepository, path: String, field: String, jpeg: ByteArray): JSONObject {
    val token = auth.session.value?.access ?: throw ApiException(401, ErrorMessages.SESSION_EXPIRED)
    return try {
        postJpegOnce(path, field, jpeg, token)
    } catch (e: ApiException) {
        if (e.status != 401) throw e
        auth.authed("GET", "/users/me") // gọi nhẹ 1 API để AuthRepository tự gia hạn token
        postJpegOnce(path, field, jpeg, auth.session.value?.access ?: throw e)
    }
}

private suspend fun postJpegOnce(path: String, field: String, jpeg: ByteArray, token: String): JSONObject = withContext(Dispatchers.IO) {
    val boundary = "san" + System.currentTimeMillis()
    val conn = URL("${AppGraph.apiUrl}/api/v1$path").openConnection() as HttpURLConnection
    try {
        conn.requestMethod = "POST"
        conn.connectTimeout = 8_000
        conn.readTimeout = 15_000
        conn.doOutput = true
        conn.setRequestProperty("Authorization", "Bearer $token")
        conn.setRequestProperty("Accept-Language", AppLanguage.requestCode())
        conn.setRequestProperty("Content-Type", "multipart/form-data; boundary=$boundary")
        conn.outputStream.use { out ->
            out.write("--$boundary\r\nContent-Disposition: form-data; name=\"$field\"; filename=\"frame.jpg\"\r\nContent-Type: image/jpeg\r\n\r\n".toByteArray())
            out.write(jpeg)
            out.write("\r\n--$boundary--\r\n".toByteArray())
        }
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
