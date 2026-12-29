package com.pbl4.food.v2.data

import org.json.JSONArray
import org.json.JSONObject

/**
 * Lời nhờ góp ảnh cho 1 món (GET /photo-calls), quản trị viên mở ở trang Huấn luyện AI của web. Đủ [target] ảnh thì server
 * thôi trả. [foodName] theo tiếng của app; [received] = ảnh mọi người đã gửi, tính cả ảnh chờ duyệt.
 */
data class PhotoCall(
    val foodId: Long,
    val foodName: String,
    val label: String?,
    val imageUrl: String?,
    val target: Int,
    val received: Int,
)

/** Ảnh khách gửi để dạy máy nhận ra món (POST /training-photos). Quản trị viên xem từng ảnh rồi mới nhận. */
class TrainingPhotoRepository(private val auth: AuthRepository) {
    suspend fun calls(): List<PhotoCall> {
        val arr = auth.authed("GET", "/photo-calls") as? JSONArray ?: return emptyList()
        return (0 until arr.length()).map { i ->
            val o = arr.getJSONObject(i)
            PhotoCall(
                o.getLong("food_id"), o.getString("food_name"), o.stringOrNull("label"),
                o.stringOrNull("image_url")?.takeIf { it.isNotBlank() }, o.optInt("target"), o.optInt("received"),
            )
        }
    }

    /** Gửi 1 ảnh. [foodId] null và [name] trống = khách không biết món gì. */
    suspend fun send(jpeg: ByteArray, foodId: Long? = null, name: String = "") {
        val fields = mapOf("food_id" to foodId?.toString().orEmpty(), "name" to name.trim())
        auth.authedUpload("POST", "/training-photos", jpeg, fields.filterValues { it.isNotEmpty() })
    }

    /** Ảnh của lượt quét đã lưu ở server: chỉ gửi mã lượt quét. Gửi lại cùng lượt thì server sửa câu trả lời cũ. */
    suspend fun sendScan(scanId: Long, name: String) {
        auth.authed("POST", "/training-photos", JSONObject().put("scan_id", scanId).put("name", name.trim()))
    }
}
