package com.pbl4.food.v2.data

import org.json.JSONArray
import org.json.JSONObject

/** Đánh giá quán hay món: phần đường dẫn API (/stores/:id/reviews, /foods/:id/reviews). */
enum class ReviewTarget(val path: String) { Store("stores"), Food("foods") }

/** Một đánh giá (MongoDB review_stores / review_foods). [comment] null = chỉ chấm sao. */
data class Review(
    val id: String,
    val userId: String,
    val author: String,
    val avatarUrl: String?,
    val score: Int,
    val comment: String?,
    val images: List<String>,
    val createdAtMillis: Long?,
    /** Người viết chưa check-in ở quán: hiện ra nhưng server không tính vào điểm quán. */
    val uncounted: Boolean = false,
)

/**
 * 1 trang GET /{stores|foods}/:id/reviews (mới nhất trước). [rating], [ratingCount], [scoreCounts] tính trên MỌI đánh giá
 * được tính điểm (bỏ [Review.uncounted]), không theo trang; [scoreCounts] đủ 5 số, [0] = số đánh giá 1 sao. [mine] = đánh giá
 * của người đang đăng nhập (null = chưa viết), có thể nằm cả trong [items]. [total] đếm cả [mine] và đánh giá không tính điểm.
 */
data class ReviewPage(
    val items: List<Review>,
    val total: Int,
    val rating: Float,
    val ratingCount: Int,
    val scoreCounts: List<Int>,
    val mine: Review?,
)

internal fun parseReview(o: JSONObject): Review {
    val author = o.optJSONObject("author") // null: tài khoản người viết đã xoá
    val images = o.optJSONArray("images") ?: JSONArray()
    return Review(
        id = o.optString("review_id"),
        userId = o.optString("user_id"),
        author = author?.optString("username")?.takeIf { it.isNotBlank() } ?: "?",
        avatarUrl = author?.stringOrNull("avatar_url")?.takeIf { it.isNotBlank() },
        score = o.optInt("score").coerceIn(1, 5),
        comment = o.stringOrNull("comment")?.takeIf { it.isNotBlank() },
        images = (0 until images.length()).mapNotNull { images.optString(it).takeIf { s -> s.isNotBlank() } },
        createdAtMillis = o.stringOrNull("created_at")?.let { parseServerTime(it) },
        uncounted = o.optBoolean("uncounted"),
    )
}

internal fun parseReviewPage(o: JSONObject): ReviewPage {
    val counts = o.optJSONArray("score_counts")
    return ReviewPage(
        items = o.items().map(::parseReview),
        total = o.optInt("total"),
        rating = o.optDouble("rating", 0.0).toFloat(),
        ratingCount = o.optInt("rating_count", o.optInt("total")),
        scoreCounts = List(5) { counts?.optInt(it) ?: 0 },
        mine = o.optJSONObject("mine")?.let(::parseReview),
    )
}

/**
 * Trang đầu sau khi mình viết / sửa ([mine] = đánh giá server trả về) hoặc xoá ([mine] null) đánh giá: tính lại tại máy số
 * đánh giá theo sao, điểm trung bình (trung bình đúng như server: tổng sao / số đánh giá) và [ReviewPage.total], để màn đổi
 * ngay, không chờ đọc lại trang đầu (đọc lại chạy ngầm sau đó).
 */
fun ReviewPage.withMine(mine: Review?): ReviewPage {
    val counts = scoreCounts.toMutableList()
    this.mine?.takeIf { !it.uncounted }?.let { old -> counts[old.score - 1] = (counts[old.score - 1] - 1).coerceAtLeast(0) }
    mine?.takeIf { !it.uncounted }?.let { counts[it.score - 1] += 1 }
    val n = counts.sum()
    val delta = (if (mine != null) 1 else 0) - (if (this.mine != null) 1 else 0)
    return copy(
        items = items.filter { it.id != this.mine?.id && it.id != mine?.id },
        total = (total + delta).coerceAtLeast(0),
        rating = if (n == 0) 0f else counts.withIndex().sumOf { (i, c) -> (i + 1) * c }.toFloat() / n,
        ratingCount = n,
        scoreCounts = counts,
        mine = mine,
    )
}

/**
 * Ghép trang vừa tải vào danh sách đang hiện: bỏ đánh giá của mình ([mineId], hiện riêng ở đầu màn) và đánh giá đã có
 * (có người viết thêm giữa 2 lần tải thì trang sau lặp lại vài đánh giá cuối trang trước).
 */
fun mergeReviews(current: List<Review>, page: List<Review>, mineId: String?): List<Review> =
    (current + page).distinctBy { it.id }.filter { it.id != mineId }

/** Đánh giá quán / món. Đọc kèm token để server trả [ReviewPage.mine]; mỗi người 1 đánh giá cho mỗi quán / món (trùng -> 409). */
class ReviewRepository(private val auth: AuthRepository) {
    suspend fun page(target: ReviewTarget, id: Long, page: Int = 1, size: Int = PAGE_SIZE): ReviewPage =
        parseReviewPage(auth.authed("GET", "${base(target, id)}?page=$page&size=$size") as JSONObject)

    /** [images] = link đã tải lên qua POST /uploads (tối đa 5). Cảm nhận trống thì không gửi (chỉ chấm sao). Trả đánh giá vừa tạo. */
    suspend fun create(target: ReviewTarget, id: Long, score: Int, comment: String, images: List<String>): Review {
        val body = JSONObject().put("score", score).put("image_urls", JSONArray(images))
        comment.trim().takeIf { it.isNotEmpty() }?.let { body.put("comment", it) }
        return parseReview(auth.authed("POST", base(target, id), body) as JSONObject)
    }

    /**
     * Sửa đánh giá của mình (PATCH): cảm nhận trống = xoá cảm nhận. [images] thay cả danh sách ảnh; null = giữ ảnh cũ (không
     * gửi lại link cũ: server kiểm lại từng link, link ảnh cũ ngoài kho hiện tại sẽ bị từ chối).
     */
    suspend fun update(target: ReviewTarget, id: Long, reviewId: String, score: Int, comment: String, images: List<String>?): Review {
        val body = JSONObject().put("score", score).put("comment", comment.trim())
        images?.let { body.put("image_urls", JSONArray(it)) }
        return parseReview(auth.authed("PATCH", "${base(target, id)}/$reviewId", body) as JSONObject)
    }

    suspend fun delete(target: ReviewTarget, id: Long, reviewId: String) {
        auth.authed("DELETE", "${base(target, id)}/$reviewId")
    }

    private fun base(target: ReviewTarget, id: Long) = "/${target.path}/$id/reviews"

    companion object {
        /** Server cho tối đa 30 / trang */
        const val PAGE_SIZE = 20
    }
}
