package com.pbl4.food.v2.data

import com.pbl4.food.v2.ui.components.Candidate
import org.json.JSONArray
import org.json.JSONObject
import java.text.SimpleDateFormat
import java.util.Locale
import java.util.TimeZone

/**
 * Một lần nhận diện (GET /scans, docs/api-thay-doi-11-2026.txt mục 1). [results] đã xếp theo confidence giảm dần.
 * [recognized] = món hạng 1 đạt [threshold]; [framesConfirmed] = số khung đã chốt (luồng stream), null = chụp 1 ảnh.
 */
data class Scan(
    val id: Long,
    val deviceId: Long?,
    val imageUrl: String?,
    val results: List<Candidate>,
    val recognized: Boolean,
    val threshold: Float,
    val framesConfirmed: Int?,
    val createdAtMillis: Long?,
    /** "Device" (ESP32) / "Phone" (quét điện thoại) / "Upload"...; null = server cũ chưa trả */
    val source: String? = null,
    /** Món người dùng báo là đúng (POST /scans/:id/confirm), null = chưa báo */
    val confirmedFoodId: Long? = null,
    /** Món AI nghi nhất khi quét điện thoại hết giờ mà chưa chốt được, chắc nhất trước: Trang 7 hỏi khách, không phải kết quả */
    val suggestions: List<Candidate> = emptyList(),
)

/**
 * Món ăn (GET /foods/:id). Các trường sau [imageUrls] theo HOP-DONG-DA-NGON-NGU mục 4.2 (A7); server chưa có đa ngôn ngữ
 * thì để mặc định: [lang] null = server cũ, nội dung luôn tiếng Việt.
 * [name], [description], [ingredients] theo ngôn ngữ server đã dùng ([lang]); [allergens] là MÃ (peanut, fish_sauce...),
 * app tự dịch; [vegetarian]: "yes" | "no" | "depends".
 */
data class Food(
    val id: Long,
    val name: String,
    val description: String?,
    val imageUrls: List<String>,
    val label: String? = null,
    val nameVi: String? = null,
    val lang: String? = null,
    val ingredients: List<String> = emptyList(),
    val allergens: List<String> = emptyList(),
    val vegetarian: String? = null,
    val region: String? = null,
    val availableLangs: List<String> = emptyList(),
)

/** Camera ESP32 (GET /devices). [lastSeenAtMillis] = lần heartbeat gần nhất (ESP gửi mỗi 60 giây). */
data class Device(val id: Long, val name: String, val lastSeenAtMillis: Long?, val isOwner: Boolean = true) {
    /** Còn kết nối nếu heartbeat trong 150 giây gần đây (2 lần heartbeat + dư). */
    fun isOnline(nowMillis: Long): Boolean = lastSeenAtMillis != null && nowMillis - lastSeenAtMillis < ONLINE_WINDOW_MS

    companion object {
        const val ONLINE_WINDOW_MS = 150_000L
    }
}

internal fun JSONObject.stringOrNull(key: String): String? = if (isNull(key)) null else optString(key)

private fun JSONArray?.strings(): List<String> =
    if (this == null) emptyList() else (0 until length()).mapNotNull { optString(it).takeIf { s -> s.isNotBlank() } }

internal fun JSONObject?.stringMap(): Map<String, String> =
    if (this == null) emptyMap() else keys().asSequence().associateWith { optString(it) }.filterValues { it.isNotBlank() }

internal fun parseScan(o: JSONObject): Scan {
    // HOP-DONG-DA-NGON-NGU mục 4.2: món đã chốt kèm tên 3 thứ tiếng -> tên món hạng 1 theo ngôn ngữ app (server cũ: bỏ qua)
    val food = o.optJSONObject("food")
    val foodId = food?.optLong("food_id")?.takeIf { it > 0 }
    val names = food?.optJSONObject("names").stringMap()
    names.values.forEach { FoodNames.remember(it, food?.stringOrNull("label")) }
    val items = o.optJSONArray("results") ?: JSONArray()
    val code = AppLanguage.requestCode()
    val results = (0 until items.length()).map { i ->
        val r = items.getJSONObject(i)
        val id = r.optLong("food_id")
        val picked = if (id == foodId) pickName(names, code) else null
        // Ghi tiếng của tên lúc đọc JSON (results[].food_name luôn tiếng Việt), không đoán lại lúc vẽ.
        Candidate(
            name = picked ?: r.optString("food_name"), confidence = r.optDouble("confidence", 0.0).toFloat(), foodId = id,
            lang = if (picked != null) pickNameLang(names, code) else "vi",
        )
    }
    return Scan(
        id = o.getLong("scan_id"),
        deviceId = if (o.isNull("device_id")) null else o.optLong("device_id"),
        imageUrl = o.stringOrNull("image_url")?.takeIf { it.isNotBlank() },
        results = results,
        recognized = o.optBoolean("recognized", false),
        threshold = o.optDouble("threshold", 0.6).toFloat(),
        framesConfirmed = if (o.isNull("frames_confirmed") || !o.has("frames_confirmed")) null else o.optInt("frames_confirmed"),
        createdAtMillis = o.stringOrNull("created_at")?.let { parseServerTime(it) },
        source = o.stringOrNull("source")?.takeIf { it.isNotBlank() },
        confirmedFoodId = if (o.isNull("confirmed_food_id") || !o.has("confirmed_food_id")) null else o.optLong("confirmed_food_id"),
    )
}

/** 1 món gợi ý khi phiên quét hết giờ (`suggestions`): tên theo ngôn ngữ app, như món đã chốt trong [parseScan]. */
internal fun parseSuggestion(o: JSONObject): Candidate {
    val names = o.optJSONObject("names").stringMap()
    names.values.forEach { FoodNames.remember(it, o.stringOrNull("label")) }
    val code = AppLanguage.requestCode()
    return Candidate(
        name = pickName(names, code) ?: o.optString("food_name"), confidence = o.optDouble("confidence", 0.0).toFloat(),
        foodId = o.getLong("food_id"), lang = pickNameLang(names, code),
    )
}

internal fun parseFood(o: JSONObject): Food {
    val food = Food(
        id = o.getLong("food_id"),
        name = o.optString("name"),
        description = o.stringOrNull("description")?.takeIf { it.isNotBlank() },
        imageUrls = o.optJSONArray("images").strings(),
        label = o.stringOrNull("label")?.takeIf { it.isNotBlank() },
        nameVi = o.stringOrNull("name_vi")?.takeIf { it.isNotBlank() },
        lang = o.stringOrNull("lang")?.takeIf { it.isNotBlank() },
        ingredients = o.optJSONArray("ingredients").strings(),
        allergens = o.optJSONArray("allergens").strings(),
        vegetarian = o.stringOrNull("vegetarian")?.takeIf { it.isNotBlank() },
        region = o.stringOrNull("region")?.takeIf { it.isNotBlank() },
        availableLangs = o.optJSONArray("available_langs").strings(),
    )
    FoodNames.remember(food.name, food.label)
    FoodNames.remember(food.nameVi, food.label)
    return food
}

internal fun parseDevice(o: JSONObject) = Device(
    id = o.getLong("device_id"),
    name = o.optString("name"),
    lastSeenAtMillis = o.stringOrNull("last_seen_at")?.let { parseServerTime(it) },
    isOwner = o.optString("role", "owner") == "owner",
)

/**
 * Giờ Go trả về dạng RFC 3339, có thể kèm phần lẻ giây tới 9 chữ số: "2026-11-13T00:12:34.123456+07:00" hoặc "...Z".
 * Bỏ phần lẻ giây rồi đọc (SimpleDateFormat chạy được từ API 24). Sai định dạng trả null.
 */
fun parseServerTime(text: String): Long? = runCatching {
    val normalized = text.trim()
        .replace(Regex("""\.\d+"""), "")
        .replace(Regex("Z$"), "+00:00")
    SimpleDateFormat("yyyy-MM-dd'T'HH:mm:ssXXX", Locale.US).apply { timeZone = TimeZone.getTimeZone("UTC") }
        .parse(normalized)?.time
}.getOrNull()

/**
 * Giờ [millis] dạng RFC 3339 UTC như server Go trả ("2026-11-15T10:58:09Z"), cho dữ liệu giả. Không dùng java.time.Instant
 * (cần API 26, app chạy từ API 24: lint NewApi 15/11).
 */
fun formatServerTime(millis: Long): String =
    SimpleDateFormat("yyyy-MM-dd'T'HH:mm:ss'Z'", Locale.US).apply { timeZone = TimeZone.getTimeZone("UTC") }.format(java.util.Date(millis))

/**
 * Quán (GET /stores, /stores/:id). [openTime], [closeTime] dạng "HH:mm" (pkg/clock của Go); [isOpen] server tính theo giờ
 * server. API CHƯA có miền của quán (màu tem) và chưa lọc được theo món.
 */
data class Store(
    val id: Long,
    val name: String,
    val address: String,
    val imageUrls: List<String>,
    val latitude: Double,
    val longitude: Double,
    val openTime: String,
    val closeTime: String,
    val isOpen: Boolean,
    val rating: Float,
    val ratingCount: Int,
    val phone: String? = null,
    /** false: chủ quán nhận được (nút "Đây là quán của tôi" ở Thẻ quán) */
    val hasOwner: Boolean = true,
    /** bị ẩn khỏi bản đồ vì điểm thấp (chỉ chủ quán thấy, qua GET /users/me/store) */
    val hidden: Boolean = false,
    /** Chỉ có khi tìm quán theo món. Null khi không lọc món hoặc dùng server cũ. */
    val foodAvailable: Boolean? = null,
)

/** Một dòng menu của quán (GET /stores/:id/menu). Cùng 1 món có thể có nhiều dòng theo cỡ (size). */
data class MenuItem(
    val foodId: Long,
    val foodName: String,
    val isAvailable: Boolean,
    val size: String = "",
    val price: String = "",
)

internal fun parseStore(o: JSONObject): Store {
    val images = o.optJSONArray("images") ?: JSONArray()
    return Store(
        id = o.getLong("store_id"),
        name = o.optString("name"),
        address = o.optString("address"),
        imageUrls = (0 until images.length()).mapNotNull { images.optString(it).takeIf { s -> s.isNotBlank() } },
        latitude = o.optDouble("latitude", 0.0),
        longitude = o.optDouble("longitude", 0.0),
        openTime = o.optString("open_time"),
        closeTime = o.optString("close_time"),
        isOpen = o.optBoolean("is_open", true),
        rating = o.optDouble("rating", 0.0).toFloat(),
        ratingCount = o.optInt("rating_count", 0),
        phone = o.stringOrNull("phone")?.takeIf { it.isNotBlank() },
        hasOwner = o.optBoolean("has_owner", true),
        hidden = o.optBoolean("hidden", false),
        foodAvailable = if (o.isNull("food_available")) null else o.optBoolean("food_available"),
    )
}

internal fun parseMenuItem(o: JSONObject) = MenuItem(
    foodId = o.optLong("food_id"),
    foodName = o.optString("food_name"),
    isAvailable = o.optBoolean("is_available", true),
    size = o.stringOrNull("size").orEmpty(),
    price = o.stringOrNull("price").orEmpty(),
)
