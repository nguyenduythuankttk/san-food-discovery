package com.pbl4.food.v2.data

import org.json.JSONArray
import org.json.JSONObject

/** Quán của tôi (GET /users/me/store): [store] = null khi chưa có; [claim] = yêu cầu nhận quán đang chờ duyệt / bị từ chối. */
data class MyStore(val store: Store?, val ownerCreated: Boolean, val claim: StoreClaim?)

/** [rejected]: admin từ chối ([rejectReason] có thể trống, [rejectedAt] RFC3339); server giữ tới khi chủ quán bấm "Đã hiểu". */
data class StoreClaim(val storeId: Long, val storeName: String, val rejected: Boolean = false, val rejectReason: String = "", val rejectedAt: String? = null)

/** Một dòng menu quán mình: món + cỡ + giá (chuỗi số của server, vd "25000"). */
data class OwnMenuItem(val foodId: Long, val foodName: String, val size: String, val price: String, val available: Boolean)

/** Món trong danh mục để chủ quán chọn, kèm các cỡ món đó có. */
data class FoodOption(val id: Long, val name: String, val sizes: List<String>)

data class StoreImageRef(val id: Long, val url: String)

/** Ô nhập ở màn Thêm / Sửa quán. Giờ dạng "HH:MM" như server. */
data class StoreInput(
    val name: String,
    val address: String,
    val phone: String,
    val latitude: Double,
    val longitude: Double,
    val openTime: String,
    val closeTime: String,
)

/** Chủ quán (role seller): 1 quán, tự tạo (hiện ngay) hoặc nhận quán có sẵn (admin duyệt). Server: internal/store/owner.go, claim.go. */
class SellerRepository(private val http: HttpClient, private val auth: AuthRepository) {
    suspend fun myStore(): MyStore {
        val o = auth.authed("GET", "/users/me/store") as JSONObject
        val claim = o.optJSONObject("claim")?.let {
            StoreClaim(it.getLong("store_id"), it.optString("store_name"), it.optString("status") == "rejected", it.optString("reject_reason"), it.stringOrNull("rejected_at"))
        }
        return MyStore(o.optJSONObject("store")?.let(::parseStore), o.optBoolean("owner_created"), claim)
    }

    suspend fun create(input: StoreInput, imageUrls: List<String>): Store =
        parseStore(auth.authed("POST", "/users/me/store", input.toJson().put("image_urls", JSONArray(imageUrls))) as JSONObject)

    suspend fun update(input: StoreInput): Store = parseStore(auth.authed("PATCH", "/users/me/store", input.toJson()) as JSONObject)

    /** Bỏ quán: quán tự tạo bị xoá hẳn, quán nhận thì chỉ gỡ chủ (server tự biết). */
    suspend fun leave() {
        auth.authed("DELETE", "/users/me/store")
    }

    suspend fun images(storeId: Long): List<StoreImageRef> {
        val arr = http.call("GET", "/stores/$storeId/images") as? JSONArray ?: return emptyList()
        return (0 until arr.length()).map { arr.getJSONObject(it).let { o -> StoreImageRef(o.getLong("image_id"), o.getString("url")) } }
    }

    /** Ảnh mới: tải lên /uploads trước rồi gắn link vào quán (server chỉ nhận link do chính nó tải lên). */
    suspend fun addImage(jpeg: ByteArray) {
        auth.authed("POST", "/users/me/store/images", JSONObject().put("urls", JSONArray(listOf(upload(jpeg)))))
    }

    suspend fun deleteImage(imageId: Long) {
        auth.authed("DELETE", "/users/me/store/images/$imageId")
    }

    suspend fun menu(): List<OwnMenuItem> {
        val arr = auth.authed("GET", "/users/me/store/menu") as? JSONArray ?: return emptyList()
        return (0 until arr.length()).map { i ->
            val o = arr.getJSONObject(i)
            OwnMenuItem(o.getLong("food_id"), o.optString("food_name"), o.optString("size"), o.optString("price"), o.optBoolean("is_available", true))
        }
    }

    suspend fun addMenu(foodId: Long, size: String, price: Long) {
        auth.authed("POST", "/users/me/store/menu", JSONObject().put("food_id", foodId).put("size", size).put("price", price))
    }

    suspend fun setAvailable(item: OwnMenuItem, available: Boolean) {
        auth.authed("PATCH", "/users/me/store/menu/${item.foodId}/${enc(item.size)}", JSONObject().put("is_available", available))
    }

    /** Sửa giá món (S1) và / hoặc còn bán: cùng route PATCH, trường nào null thì không gửi. */
    suspend fun updateMenu(item: OwnMenuItem, price: Long?, available: Boolean?) {
        val body = JSONObject()
        if (price != null) body.put("price", price)
        if (available != null) body.put("is_available", available)
        auth.authed("PATCH", "/users/me/store/menu/${item.foodId}/${enc(item.size)}", body)
    }

    suspend fun removeMenu(item: OwnMenuItem) {
        auth.authed("DELETE", "/users/me/store/menu/${item.foodId}/${enc(item.size)}")
    }

    /** Nội dung mã QR check-in dán tại quán (san://store/<id>?t=...), chưa có thì server tạo. */
    suspend fun qrContent(): String = (auth.authed("GET", "/users/me/store/qr-token") as JSONObject).getString("qr_content")

    /** Món trong danh mục theo từ khoá (trống = 30 món đầu). */
    suspend fun foods(q: String): List<FoodOption> {
        val path = "/foods?page=1&size=30" + (q.trim().takeIf { it.isNotEmpty() }?.let { "&q=${enc(it)}" } ?: "")
        return (http.call("GET", path) as JSONObject).items().map { o ->
            val sizes = o.optJSONArray("sizes") ?: JSONArray()
            FoodOption(o.getLong("food_id"), o.optString("name"), (0 until sizes.length()).map(sizes::getString))
        }
    }

    /** Tên cỡ theo mã (GET /sizes): S -> Nhỏ... */
    suspend fun sizeNames(): Map<String, String> {
        val arr = http.call("GET", "/sizes") as? JSONArray ?: return emptyMap()
        return (0 until arr.length()).associate { arr.getJSONObject(it).let { o -> o.getString("code") to o.optString("name") } }
    }

    /** Nhận quán có sẵn (POST /stores/:id/claim): ảnh giấy tờ / biển hiệu đã tải lên /uploads. */
    suspend fun claim(storeId: Long, phone: String, note: String, imageUrls: List<String>) {
        val body = JSONObject().put("phone", phone.trim()).put("note", note.trim()).put("image_urls", JSONArray(imageUrls))
        auth.authed("POST", "/stores/$storeId/claim", body)
    }

    /** Huỷ yêu cầu nhận quán đang chờ, hoặc bỏ yêu cầu đã bị từ chối ("Đã hiểu"). */
    suspend fun dropClaim() {
        // 404 = yêu cầu đã không còn (admin vừa duyệt / đã xoá ở máy khác) -> coi như xong để màn tải lại.
        try {
            auth.authed("DELETE", "/users/me/store/claim")
        } catch (e: ApiException) {
            if (e.status != 404) throw e
        }
    }

    /** POST /uploads (multipart "image") -> link ảnh. */
    suspend fun upload(jpeg: ByteArray): String = auth.authedUpload("POST", "/uploads", jpeg).getString("url")

    private fun StoreInput.toJson() = JSONObject()
        .put("name", name.trim())
        .put("address", address.trim())
        .put("phone", phone.trim())
        .put("latitude", latitude)
        .put("longitude", longitude)
        .put("open_time", openTime.trim())
        .put("close_time", closeTime.trim())
}

private val HHMM = Regex("^([01]\\d|2[0-3]):[0-5]\\d$|^24:00$")
private val PHONE_CHARS = Regex("^\\+?[\\d\\s.-]+$") // như PHONE_RE của web admin (Web/js/stores/form.js)

/** SĐT quán / nhận quán: chữ số, "+", khoảng trắng, chấm, gạch; 8–15 chữ số; tối đa 20 ký tự (server). */
fun isStorePhone(text: String): Boolean = text.trim().let { it.length <= 20 && PHONE_CHARS.matches(it) && it.count(Char::isDigit) in 8..15 }

/** "6:5" / "06:05" -> "06:05"; sai dạng trả null. Server nhận "HH:MM" (pkg/clock). */
fun normalizeTime(text: String): String? {
    val parts = text.trim().split(':', 'h', 'H', '.')
    if (parts.size != 2) return null
    val h = parts[0].toIntOrNull() ?: return null
    val m = parts[1].ifEmpty { "0" }.toIntOrNull() ?: return null
    return "%02d:%02d".format(h, m).takeIf { HHMM.matches(it) }
}
