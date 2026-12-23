package com.pbl4.food.v2.data

import org.json.JSONArray
import org.json.JSONObject
import kotlin.math.atan2
import kotlin.math.cos
import kotlin.math.roundToInt
import kotlin.math.sin
import kotlin.math.sqrt

/**
 * Check-in quán (design-bump/HOP-DONG-API.md mục 4, ĐỀ XUẤT, server chưa làm). Tên trường JSON giữ ĐÚNG hợp đồng;
 * bản giả ([FakeCheckinRepo]) dựng JSON rồi đi qua cùng hàm đọc như bản thật.
 */
enum class CheckinMethod(val api: String) { Qr("qr"), Scan("scan") }

data class CheckinRequest(
    val storeId: Long,
    val method: CheckinMethod,
    val qrToken: String? = null,
    val scanId: Long? = null,
    val latitude: Double? = null,
    val longitude: Double? = null,
)

/** [firstTime] = lần đầu check-in quán này (201) -> app chạy khoảnh khắc đóng dấu; false (200) -> không tô thêm vệt. */
data class CheckinResult(val checkinId: Long, val storeId: Long, val firstTime: Boolean, val createdAt: String)

/**
 * 1 quán đã check-in (GET /checkins). [scanId], [foodLabel]: lượt quét và mã món của check-in bằng quét, null khi check-in
 * bằng QR hoặc server chưa trả (đã nhờ máy B thêm 17/11 cho bưu thiếp Trang 11; chưa có thì app ghép tạm, xem checkinFoodLabel).
 */
data class CheckinItem(
    val storeId: Long,
    val storeName: String,
    val latitude: Double,
    val longitude: Double,
    val method: String,
    val createdAt: String,
    val scanId: Long? = null,
    val foodLabel: String? = null,
)

data class NearbyStoreHit(val storeId: Long, val name: String, val distanceM: Int)

internal fun CheckinRequest.toJson(): JSONObject = JSONObject()
    .put("store_id", storeId)
    .put("method", method.api)
    .put("qr_token", qrToken ?: JSONObject.NULL)
    .put("scan_id", scanId ?: JSONObject.NULL)
    .put("latitude", latitude ?: JSONObject.NULL)
    .put("longitude", longitude ?: JSONObject.NULL)

internal fun parseCheckinResult(o: JSONObject) = CheckinResult(o.getLong("checkin_id"), o.getLong("store_id"), o.optBoolean("first_time"), o.optString("created_at"))

internal fun parseCheckinItem(o: JSONObject) = CheckinItem(
    o.getLong("store_id"), o.optString("store_name"), o.optDouble("latitude"), o.optDouble("longitude"), o.optString("method"), o.optString("created_at"),
    scanId = if (o.isNull("scan_id")) null else o.optLong("scan_id").takeIf { it > 0 }, // isNull cũng đúng khi thiếu trường
    foodLabel = if (o.isNull("food_label")) null else o.optString("food_label").takeIf { it.isNotBlank() },
)

internal fun parseNearbyHit(o: JSONObject) = NearbyStoreHit(o.getLong("store_id"), o.optString("name"), o.optInt("distance_m"))

private fun JSONArray.objects(): List<JSONObject> = (0 until length()).map { getJSONObject(it) }

interface CheckinRepo {
    suspend fun checkin(request: CheckinRequest): CheckinResult
    suspend fun list(): List<CheckinItem>
    /** Quán trong [radiusM] mét quanh vị trí có bán món [foodId], gần trước (hộp "Có phải quán X?"). */
    suspend fun nearby(latitude: Double?, longitude: Double?, foodId: Long, radiusM: Int = 100): List<NearbyStoreHit>
}

/** Gọi API thật (mặc định; `-PfakeApi=true` để dùng dữ liệu giả). Đã thử với server thật 16/11. */
class ApiCheckinRepo(private val auth: AuthRepository) : CheckinRepo {
    override suspend fun checkin(request: CheckinRequest): CheckinResult =
        parseCheckinResult(auth.authed("POST", "/checkins", request.toJson()) as JSONObject)

    override suspend fun list(): List<CheckinItem> = (auth.authed("GET", "/checkins") as JSONArray).objects().map(::parseCheckinItem)

    override suspend fun nearby(latitude: Double?, longitude: Double?, foodId: Long, radiusM: Int): List<NearbyStoreHit> {
        if (latitude == null || longitude == null) return emptyList() // chưa có vị trí: chỉ đóng dấu sticker
        // vị trí đi trong body, không để trên URL (ASVS 14.2.1)
        val body = JSONObject().put("latitude", latitude).put("longitude", longitude).put("food_id", foodId).put("radius_m", radiusM)
        return (auth.authed("POST", "/stores/nearby", body) as JSONArray).objects().map(::parseNearbyHit)
    }
}

/**
 * Dữ liệu giả (HOP-DONG-API mục 6). Bản giả KHÔNG dùng GPS thật: coi như điện thoại đang đứng tại quán 12, để chạy được
 * trong phòng. Các nhánh:
 * - QR `san://store/12?t=k3J9xP`: lần 1 `first_time: true` (201), lần sau `first_time: false` (200).
 * - QR `san://store/13?t=hx2026`: quán cách ≈ 2 km -> 403 `too far from store`.
 * - Token sai -> 400 `invalid qr token`; thiếu token / scan_id -> 400 `qr_token required` / `scan_id required`;
 *   quán lạ -> 404 `store not found`.
 * - Quán gần có bán món: chỉ quán 12 (bán món 3 Mì Quảng, theo ví dụ hợp đồng), cách 35 m; món khác -> mảng rỗng.
 */
class FakeCheckinRepo(private val now: () -> Long = System::currentTimeMillis) : CheckinRepo {
    private data class FakeStore(val id: Long, val name: String, val lat: Double, val lng: Double, val token: String, val foods: Set<Long>)

    private val stores = listOf(
        FakeStore(12, "Bún bò mụ Rơi", 16.0544, 108.2022, "k3J9xP", setOf(3L, 1L)),
        FakeStore(13, "Quán Huế xưa", 16.0712, 108.2195, "hx2026", setOf(1L)),
    )
    private val done = mutableListOf<Pair<FakeStore, JSONObject>>()
    private var nextId = 1L

    /** Vị trí giả của điện thoại (tại quán 12, lệch 35 m). */
    private val phoneLat = 16.05471
    private val phoneLng = 108.2022

    override suspend fun checkin(request: CheckinRequest): CheckinResult {
        val body = request.toJson() // đi qua JSON như bản thật
        val store = stores.firstOrNull { it.id == body.getLong("store_id") } ?: throw ApiException(404, "store not found")
        when (body.getString("method")) {
            "qr" -> {
                if (body.isNull("qr_token")) throw ApiException(400, "qr_token required")
                if (body.getString("qr_token") != store.token) throw ApiException(400, "invalid qr token")
            }
            "scan" -> if (body.isNull("scan_id")) throw ApiException(400, "scan_id required")
        }
        if (distanceM(phoneLat, phoneLng, store.lat, store.lng) > 100) throw ApiException(403, "too far from store")
        val first = done.none { it.first.id == store.id }
        val json = JSONObject()
            .put("checkin_id", nextId++)
            .put("store_id", store.id)
            .put("first_time", first)
            .put("created_at", formatServerTime(now()))
        if (first) {
            done += store to JSONObject()
                .put("store_id", store.id).put("store_name", store.name)
                .put("latitude", store.lat).put("longitude", store.lng)
                .put("method", body.getString("method")).put("created_at", json.getString("created_at"))
        }
        return parseCheckinResult(json)
    }

    override suspend fun list(): List<CheckinItem> = done.map { parseCheckinItem(it.second) }

    /** Tên quán giả (quán 12, 13 có thể chưa có ở server thật) */
    fun storeName(id: Long): String? = stores.firstOrNull { it.id == id }?.name

    /** Tọa độ quán giả và vị trí giả của điện thoại (màn "Bạn đang ở xa quán" tính khoảng cách, nút "Chỉ đường"). */
    fun storeLocation(id: Long): Pair<Double, Double>? = stores.firstOrNull { it.id == id }?.let { it.lat to it.lng }

    fun phoneLocation(): Pair<Double, Double> = phoneLat to phoneLng

    override suspend fun nearby(latitude: Double?, longitude: Double?, foodId: Long, radiusM: Int): List<NearbyStoreHit> {
        val arr = JSONArray()
        stores.filter { foodId in it.foods }
            .map { it to distanceM(phoneLat, phoneLng, it.lat, it.lng) }
            .filter { it.second <= radiusM }
            .sortedBy { it.second }
            .forEach { (s, d) -> arr.put(JSONObject().put("store_id", s.id).put("name", s.name).put("distance_m", d)) }
        return arr.objects().map(::parseNearbyHit)
    }
}

/** Khoảng cách 2 điểm (mét), công thức haversine. */
internal fun distanceM(lat1: Double, lng1: Double, lat2: Double, lng2: Double): Int {
    val r = 6_371_000.0
    val dLat = Math.toRadians(lat2 - lat1)
    val dLng = Math.toRadians(lng2 - lng1)
    val a = sin(dLat / 2) * sin(dLat / 2) + cos(Math.toRadians(lat1)) * cos(Math.toRadians(lat2)) * sin(dLng / 2) * sin(dLng / 2)
    return (r * 2 * atan2(sqrt(a), sqrt(1 - a))).roundToInt()
}
