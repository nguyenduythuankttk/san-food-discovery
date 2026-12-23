package com.pbl4.food.v2.data

import org.json.JSONArray
import org.json.JSONObject

/**
 * Gợi ý quán cho món vừa nhận diện (A11). API N8 của máy B (PR #31): `POST /foods/:id/recommend-stores`,
 * công khai, không cần đăng nhập; công thức + bảng tính tay ở `docs/goi-y-quan.txt`, mô tả trường ở `docs/openapi.yaml`.
 * Server xếp sẵn (quán đang mở trước, điểm cao trước, gần trước): app giữ nguyên thứ tự, không tự xếp lại.
 */
enum class RecommendReason(val api: String) {
    /** gần (≤ 1 km) và điểm cao (Bayes ≥ 4,2 sao, ≥ 5 đánh giá) */
    NearAndTopRated("near_and_top_rated"),
    TopRated("top_rated"),
    Nearest("nearest"),
    /** không gần, chưa đủ điểm cao: xếp nhờ độ phổ biến */
    Popular("popular"),
    /** mã server thêm sau mà app chưa biết: giao diện không hiện câu giải thích */
    Unknown("");

    companion object {
        fun of(code: String?): RecommendReason = entries.firstOrNull { it != Unknown && it.api == code } ?: Unknown
    }
}

/** 1 quán gợi ý. [distanceM] null = app không gửi vị trí (chưa cấp quyền): server bỏ thành phần khoảng cách. */
data class RecommendedStore(
    val storeId: Long,
    val name: String,
    val address: String,
    val latitude: Double,
    val longitude: Double,
    val distanceM: Int?,
    val openNow: Boolean,
    val rating: Double,
    val ratingCount: Int,
    val score: Double,
    val reason: RecommendReason,
)

data class Recommendation(val foodId: Long, val lang: String, val stores: List<RecommendedStore>)

internal fun parseRecommendedStore(o: JSONObject) = RecommendedStore(
    storeId = o.getLong("store_id"),
    name = o.optString("name"),
    address = o.optString("address"),
    latitude = o.optDouble("latitude", 0.0),
    longitude = o.optDouble("longitude", 0.0),
    distanceM = if (o.isNull("distance_m")) null else o.optInt("distance_m"), // isNull cũng đúng khi thiếu trường
    openNow = o.optBoolean("open_now"),
    rating = o.optDouble("rating", 0.0),
    ratingCount = o.optInt("rating_count"),
    score = o.optDouble("score", 0.0),
    reason = RecommendReason.of(o.optString("reason")),
)

internal fun parseRecommendation(o: JSONObject): Recommendation {
    val items = o.optJSONArray("items") ?: JSONArray()
    return Recommendation(o.optLong("food_id"), o.optString("lang", "vi"), (0 until items.length()).map { parseRecommendedStore(items.getJSONObject(it)) })
}

/**
 * Body JSON. Vị trí đi trong body, không để trên URL: URL dễ bị proxy và công cụ xem request giữ lại (ASVS 14.2.1).
 * Toạ độ chỉ gửi khi có đủ cả 2 (thiếu 1 thì server trả 400). limit 1..20 (giới hạn của server).
 * Ngôn ngữ đi theo header Accept-Language của HttpClient (A7), không cần `?lang=`.
 */
internal fun recommendBody(latitude: Double?, longitude: Double?, limit: Int): Map<String, Any> = buildMap {
    put("limit", limit.coerceIn(1, 20))
    if (latitude != null && longitude != null) {
        put("lat", latitude)
        put("lng", longitude)
    }
}

interface RecommendRepo {
    suspend fun recommend(foodId: Long, latitude: Double?, longitude: Double?, limit: Int = LIMIT): Recommendation

    companion object {
        /** TRA-LOI-CLAUDE-CODE-17-11 mục A11: hiện 3 quán gợi ý ở Trang 5 / Thẻ món */
        const val LIMIT = 3
    }
}

/** Gọi API thật (mặc định; `-PfakeApi=true` để dùng dữ liệu giả). */
class ApiRecommendRepo(private val http: HttpClient) : RecommendRepo {
    override suspend fun recommend(foodId: Long, latitude: Double?, longitude: Double?, limit: Int): Recommendation =
        parseRecommendation(http.call("POST", "/foods/$foodId/recommend-stores", JSONObject(recommendBody(latitude, longitude, limit))) as JSONObject)
}

/**
 * Dữ liệu giả theo bảng tính tay trong `docs/goi-y-quan.txt` (C > B > A > E, D đóng cửa xếp cuối), dựng JSON rồi đi qua
 * cùng hàm đọc như bản thật. Không có vị trí thì `distance_m` = null và lý do theo bảng "không có toạ độ".
 * Món không có quán bán ([foodsWithoutStores]) -> mảng rỗng.
 */
class FakeRecommendRepo(private val foodsWithoutStores: Set<Long> = emptySet()) : RecommendRepo {
    private data class Row(val id: Long, val name: String, val distance: Int, val open: Boolean, val rating: Double, val count: Int,
                           val score: Double, val reason: String, val scoreNoLoc: Double, val reasonNoLoc: String)

    private val rows = listOf(
        Row(21, "Quán C", 200, true, 4.0, 40, 0.822, "nearest", 0.799, "popular"),
        Row(22, "Quán B", 1200, true, 4.6, 128, 0.795, "top_rated", 0.943, "top_rated"),
        Row(23, "Quán A", 300, true, 5.0, 1, 0.741, "nearest", 0.707, "popular"),
        Row(25, "Quán E", 100, true, 0.0, 0, 0.741, "nearest", 0.657, "popular"),
        Row(24, "Quán D", 5000, false, 4.8, 60, 0.658, "top_rated", 0.925, "top_rated"),
    )

    override suspend fun recommend(foodId: Long, latitude: Double?, longitude: Double?, limit: Int): Recommendation {
        val located = latitude != null && longitude != null
        val ordered = if (located) rows else rows.sortedWith(compareBy<Row>({ !it.open }, { -it.scoreNoLoc }))
        val items = JSONArray()
        if (foodId !in foodsWithoutStores) {
            ordered.take(limit.coerceIn(1, 20)).forEach { r ->
                items.put(
                    JSONObject()
                        .put("store_id", r.id).put("name", r.name).put("address", "${r.id} Lê Duẩn, Đà Nẵng")
                        .put("latitude", 16.0544).put("longitude", 108.2022)
                        .put("distance_m", if (located) r.distance else JSONObject.NULL)
                        .put("open_now", r.open).put("rating", r.rating).put("rating_count", r.count)
                        .put("score", if (located) r.score else r.scoreNoLoc)
                        .put("reason", if (located) r.reason else r.reasonNoLoc),
                )
            }
        }
        return parseRecommendation(JSONObject().put("food_id", foodId).put("lang", "vi").put("items", items))
    }
}
