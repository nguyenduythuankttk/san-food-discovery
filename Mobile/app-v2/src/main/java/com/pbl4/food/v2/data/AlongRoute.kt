package com.pbl4.food.v2.data

import org.json.JSONArray
import org.json.JSONObject

/** Chủ đề món, [code] = mã `topic` của server (admin chọn ở form món trên web). */
enum class FoodTopic(val code: String) { Snacks("an_vat"), Noodles("bun_pho_mi"), Rice("com_xoi_chao"), Cakes("banh") }

/** Tìm quán cách đường đi [from] -> [to] không quá [radiusM] mét, lọc theo [topic] hoặc [foodId] (null = không lọc). */
data class AlongQuery(val from: LatLng, val to: LatLng, val topic: FoodTopic?, val foodId: Long?, val radiusM: Int, val openNow: Boolean)

/** Quán trên đường: gặp sau [alongM] mét kể từ điểm đi, cách đường [offRouteM] mét. [foods] = món đang bán, khớp bộ lọc. */
data class AlongStore(val id: Long, val name: String, val isOpen: Boolean, val alongM: Int, val offRouteM: Int, val foods: List<FoodBrief>)

/**
 * [stores] theo thứ tự gặp trên đường. [straight] = server chưa hỏi được đường đi, tính theo đường thẳng nối 2 điểm ([durationS] = 0).
 * [total] = số quán hợp trên cả đường: danh sách dài thì server cắt bớt các quán gặp sau.
 */
data class AlongRoute(val straight: Boolean, val distanceM: Int, val durationS: Int, val stores: List<AlongStore>, val total: Int = stores.size) {
    /** Số quán ở đoạn sau không có trong [stores]. */
    val hidden: Int get() = maxOf(0, total - stores.size)
}

/** Số phút đi xe máy, làm tròn lên. */
fun rideMinutes(durationS: Int): Int = maxOf(1, (durationS + 59) / 60)

/** Vị trí đi trong body, không để trên URL (ASVS 14.2.1). */
internal fun alongBody(q: AlongQuery): Map<String, Any> = buildMap {
    put("from", mapOf("lat" to q.from.latitude, "lng" to q.from.longitude))
    put("to", mapOf("lat" to q.to.latitude, "lng" to q.to.longitude))
    put("radius_m", q.radiusM)
    put("open_now", q.openNow)
    q.topic?.let { put("topic", it.code) }
    q.foodId?.let { put("food_id", it) }
}

internal fun parseAlongRoute(o: JSONObject): AlongRoute {
    val route = o.getJSONObject("route")
    return AlongRoute(
        straight = route.optString("source") == "straight",
        distanceM = route.optInt("distance_m"),
        durationS = route.optInt("duration_s"),
        stores = o.items().map(::parseAlongStore),
        total = o.optInt("total"),
    )
}

private fun parseAlongStore(o: JSONObject): AlongStore {
    val foods = o.optJSONArray("foods") ?: JSONArray()
    val code = AppLanguage.requestCode()
    return AlongStore(
        id = o.getLong("store_id"),
        name = o.optString("name"),
        isOpen = o.optBoolean("is_open", true),
        alongM = o.optInt("along_m"),
        offRouteM = o.optInt("off_route_m"),
        foods = (0 until foods.length()).map { i ->
            val f = foods.getJSONObject(i)
            val names = f.optJSONObject("names").stringMap()
            FoodBrief(f.getLong("food_id"), pickName(names, code).orEmpty(), f.optString("label"), pickNameLang(names, code))
        },
    )
}

/** Tìm quán dọc đường (`POST /stores/along-route`, cần đăng nhập). */
class AlongRouteRepository(private val auth: AuthRepository) {
    suspend fun find(q: AlongQuery): AlongRoute =
        parseAlongRoute(auth.authed("POST", "/stores/along-route", JSONObject(alongBody(q))) as JSONObject)
}
