package com.pbl4.food.v2.data

import org.json.JSONArray
import org.json.JSONObject

/**
 * Món rút gọn (GET /foods): đủ để đổi food_id <-> mã món (label) và hiện tên.
 * [lang] = tiếng của [name] do server trả (thiếu bản dịch thì server lùi về vi); truyền vào translatedText để không dịch chồng.
 */
data class FoodBrief(val id: Long, val name: String, val label: String, val lang: String = "vi")

/** Bài đăng cộng đồng (GET /posts, MongoDB). */
data class Post(
    val id: String,
    val userId: String,
    val author: String,
    val avatarUrl: String?,
    val caption: String?,
    val images: List<String>,
    val reactions: Map<String, Int>,
    val reactionCount: Int,
    val myReaction: String?,
    val commentCount: Int,
    val createdAtMillis: Long?,
)

/** Bình luận (GET /posts/:id/comments). [userId] để biết bình luận của mình (nút ⋯ Sửa / Xoá, lượt G). */
data class Comment(val id: String, val author: String, val avatarUrl: String?, val content: String, val userId: String = "")

internal fun parseFoodBrief(o: JSONObject) = FoodBrief(
    o.getLong("food_id"), o.optString("name"), o.optString("label"),
    lang = o.stringOrNull("lang")?.takeIf { it.isNotBlank() } ?: "vi", // server cũ chưa trả lang: tên luôn tiếng Việt
).also {
    // tên theo ngôn ngữ app + tên tiếng Việt (A7) -> bảng tra sticker
    FoodNames.remember(it.name, it.label)
    FoodNames.remember(o.stringOrNull("name_vi"), it.label)
}

internal fun parsePost(o: JSONObject): Post {
    val author = o.optJSONObject("author")
    val images = o.optJSONArray("images") ?: JSONArray()
    val reactions = o.optJSONObject("reactions")
    return Post(
        id = o.optString("post_id"),
        userId = o.optString("user_id"),
        author = author?.optString("username")?.takeIf { it.isNotBlank() } ?: "?",
        avatarUrl = author?.stringOrNull("avatar_url")?.takeIf { it.isNotBlank() },
        caption = o.stringOrNull("caption")?.takeIf { it.isNotBlank() },
        images = (0 until images.length()).mapNotNull { images.optString(it).takeIf { s -> s.isNotBlank() } },
        reactions = reactions?.keys()?.asSequence()?.associateWith { reactions.optInt(it) } ?: emptyMap(),
        reactionCount = o.optInt("reaction_count"),
        myReaction = o.stringOrNull("my_reaction")?.takeIf { it.isNotBlank() },
        commentCount = o.optInt("comment_count"),
        createdAtMillis = o.stringOrNull("created_at")?.let { parseServerTime(it) },
    )
}

internal fun parseComment(o: JSONObject): Comment {
    val author = o.optJSONObject("author")
    return Comment(
        id = o.optString("comment_id"),
        userId = o.optString("user_id"),
        author = author?.optString("username")?.takeIf { it.isNotBlank() } ?: "?",
        avatarUrl = author?.stringOrNull("avatar_url")?.takeIf { it.isNotBlank() },
        content = o.stringOrNull("content").orEmpty(),
    )
}

internal fun JSONObject.items(): List<JSONObject> {
    val arr = optJSONArray("items") ?: return emptyList()
    return (0 until arr.length()).map { arr.getJSONObject(it) }
}

/** Danh sách món + tìm món (GET /foods?q=). Server tối đa 30 món / trang: trang đầu đủ 30 món của model. */
class FoodCatalog(private val http: HttpClient) {
    suspend fun all(): List<FoodBrief> = (http.call("GET", "/foods?page=1&size=30") as JSONObject).items().map(::parseFoodBrief)

    suspend fun search(q: String): List<FoodBrief> =
        (http.call("GET", "/foods?page=1&size=20&q=${enc(q)}") as JSONObject).items().map(::parseFoodBrief)
}

/** Món / quán đã bấm tim (GET /users/me/favorites/foods|stores, tối đa 30 / trang). Trả danh sách id. */
class FavoriteRepository(private val auth: AuthRepository) {
    suspend fun foodIds(): List<Long> = ids("foods", "food_id")

    /** Món có trong yêu thích không: 200 = có, 404 = không. */
    suspend fun isFood(id: Long): Boolean = try {
        auth.authed("GET", "/users/me/favorites/foods/$id"); true
    } catch (e: ApiException) {
        if (e.status == 404) false else throw e
    }

    /** Thêm / bỏ món yêu thích (tim ở Trang 6). Đã có (409) hoặc đã bỏ (404) coi như thành công. */
    suspend fun setFood(id: Long, favorite: Boolean) {
        try {
            if (favorite) auth.authed("POST", "/users/me/favorites/foods", JSONObject().put("food_id", id))
            else auth.authed("DELETE", "/users/me/favorites/foods/$id")
        } catch (e: ApiException) {
            if (!(favorite && e.status == 409) && !(!favorite && e.status == 404)) throw e
        }
    }
    suspend fun storeIds(): List<Long> = ids("stores", "store_id")

    private suspend fun ids(kind: String, key: String): List<Long> {
        val out = mutableListOf<Long>()
        for (page in 1..10) {
            val items = (auth.authed("GET", "/users/me/favorites/$kind?page=$page&size=30") as JSONObject).items()
            out += items.map { it.optLong(key) }
            if (items.size < 30) break
        }
        return out
    }
}

fun validComment(text: String): Boolean = text.isNotBlank() && text.codePointCount(0, text.length) <= 1000

/** A successful send only clears the submitted draft, preserving text typed while waiting. */
fun draftAfterSend(current: String, submitted: String): String = if (current == submitted) "" else current

fun mergeComments(current: List<Comment>, next: List<Comment>): List<Comment> = (current + next).distinctBy { it.id }

data class SocialPage<T>(val items: List<T>, val page: Int, val total: Int) {
    val hasMore: Boolean get() = page * 30 < total
}

/** Cộng đồng: bảng tin, cảm xúc, bình luận, đăng bài (ảnh phải tải lên qua POST /uploads trước). */
class PostRepository(private val http: HttpClient, private val auth: AuthRepository) {
    suspend fun feedPage(page: Int = 1, userId: String? = null): SocialPage<Post> {
        val filter = userId?.let { "&user_id=${enc(it)}" }.orEmpty()
        val body = auth.authed("GET", "/posts?page=$page&size=30$filter") as JSONObject
        return SocialPage(body.items().map(::parsePost), page, body.getInt("total"))
    }

    suspend fun feed(page: Int = 1): List<Post> = feedPage(page).items

    /** Lọc tại server; không bỏ sót bài nằm ngoài các trang đầu của bảng tin. */
    suspend fun byUser(userId: String): List<Post> {
        val out = mutableListOf<Post>()
        var page = 1
        do {
            val result = feedPage(page++, userId)
            out += result.items
        } while (result.hasMore && result.items.isNotEmpty())
        return out.distinctBy { it.id }
    }

    suspend fun get(id: String): Post = parsePost(auth.authed("GET", "/posts/$id") as JSONObject)

    suspend fun commentsPage(id: String, page: Int = 1): SocialPage<Comment> {
        val body = auth.authed("GET", "/posts/$id/comments?page=$page&size=30") as JSONObject
        return SocialPage(body.items().map(::parseComment), page, body.getInt("total"))
    }

    suspend fun comments(id: String): List<Comment> = commentsPage(id).items

    suspend fun addComment(id: String, content: String): Comment =
        parseComment(auth.authed("POST", "/posts/$id/comments", JSONObject().put("content", content)) as JSONObject)

    /** Thả / đổi cảm xúc (server trả bài đã cập nhật). [type] null = gỡ cảm xúc. */
    suspend fun react(id: String, type: String?): Post? =
        if (type == null) {
            auth.authed("DELETE", "/posts/$id/reaction"); null
        } else {
            parsePost(auth.authed("PUT", "/posts/$id/reaction", JSONObject().put("type", type)) as JSONObject)
        }

    suspend fun create(caption: String?, imageUrl: String) {
        val body = JSONObject().put("image_urls", JSONArray().put(imageUrl))
        if (!caption.isNullOrBlank()) body.put("caption", caption.trim())
        auth.authed("POST", "/posts", body)
    }

    /** Tải 1 ảnh JPEG lên (POST /uploads, multipart, trường "image") -> URL ảnh. Hết hạn token thì gia hạn 1 lần. */
    suspend fun upload(jpeg: ByteArray): String = auth.authedUpload("POST", "/uploads", jpeg).getString("url")

    /** Sửa bài của mình (PUT /posts/:id thay cả caption lẫn ảnh; bài người khác -> 404). Caption rỗng = bỏ caption. */
    suspend fun update(id: String, caption: String?, images: List<String>): Post {
        val body = JSONObject().put("image_urls", JSONArray(images))
        if (!caption.isNullOrBlank()) body.put("caption", caption.trim())
        return parsePost(auth.authed("PUT", "/posts/$id", body) as JSONObject)
    }

    /** Xoá bài của mình (DELETE /posts/:id; server cho chủ bài hoặc admin, bài người khác -> 404 "post not found"). */
    suspend fun deletePost(id: String) {
        auth.authed("DELETE", "/posts/$id")
    }

    /** Sửa bình luận của mình (PUT /posts/:post_id/comments/:comment_id, nội dung ≤ 1000 ký tự). */
    suspend fun updateComment(postId: String, commentId: String, content: String) {
        auth.authed("PUT", "/posts/$postId/comments/$commentId", JSONObject().put("content", content.trim()))
    }

    /** Xoá bình luận của mình (DELETE /posts/:post_id/comments/:comment_id). */
    suspend fun deleteComment(postId: String, commentId: String) {
        auth.authed("DELETE", "/posts/$postId/comments/$commentId")
    }
}

internal fun enc(s: String): String = java.net.URLEncoder.encode(s.trim(), "UTF-8")
