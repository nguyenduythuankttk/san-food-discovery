package com.pbl4.food.v2.data

import com.pbl4.food.v2.R
import org.junit.Assert.assertEquals
import org.junit.Test

/** Ghép trang đánh giá (màn Đánh giá cuộn tải thêm) và câu lỗi khi đánh giá trùng. */
class ReviewsTest {
    private fun review(id: String) = Review(id, "u$id", "Tên $id", null, 4, null, emptyList(), null)

    @Test
    fun mergeDropsMineAndRepeatsAcrossPages() {
        // có người viết thêm giữa 2 lần tải: trang 2 lặp lại "c" của trang 1; "m" là đánh giá của mình (hiện riêng ở đầu)
        val page1 = listOf(review("a"), review("m"), review("c"))
        val page2 = listOf(review("c"), review("d"))
        val first = mergeReviews(emptyList(), page1, mineId = "m")
        assertEquals(listOf("a", "c"), first.map { it.id })
        assertEquals(listOf("a", "c", "d"), mergeReviews(first, page2, mineId = "m").map { it.id })
    }

    @Test
    fun mergeWithoutMineKeepsOrder() {
        assertEquals(listOf("a", "b"), mergeReviews(emptyList(), listOf(review("a"), review("b")), mineId = null).map { it.id })
    }

    private fun page(counts: List<Int>, mine: Review? = null) =
        ReviewPage(emptyList(), counts.sum(), 0f, counts.sum(), counts, mine)

    private fun mine(score: Int, uncounted: Boolean = false) = Review("m", "me", "Tôi", null, score, null, emptyList(), null, uncounted)

    @Test
    fun withMineRecountsAfterWriteEditDelete() {
        // quán chưa có đánh giá, mình viết 5 sao: 1 đánh giá, 5,0 (không còn "0,0" chờ đọc lại)
        val first = page(listOf(0, 0, 0, 0, 0)).withMine(mine(5))
        assertEquals(listOf(0, 0, 0, 0, 1), first.scoreCounts)
        assertEquals(1, first.ratingCount)
        assertEquals(1, first.total)
        assertEquals(5f, first.rating, 0.001f)
        // có 4★ và 2★ của người khác + 5★ của mình; sửa thành 3★: (4 + 2 + 3) / 3 = 3
        val edited = page(listOf(0, 1, 0, 1, 1), mine(5)).withMine(mine(3))
        assertEquals(listOf(0, 1, 1, 1, 0), edited.scoreCounts)
        assertEquals(3, edited.total)
        assertEquals(3f, edited.rating, 0.001f)
        // xoá: còn 4★ và 2★ -> 3,0; xoá đánh giá cuối cùng -> 0 đánh giá, điểm 0
        val deleted = page(listOf(0, 1, 0, 1, 1), mine(5)).withMine(null)
        assertEquals(2, deleted.ratingCount)
        assertEquals(3f, deleted.rating, 0.001f)
        val empty = page(listOf(0, 0, 0, 0, 1), mine(5)).withMine(null)
        assertEquals(0, empty.ratingCount)
        assertEquals(0, empty.total)
        assertEquals(0f, empty.rating, 0.001f)
    }

    // chưa check-in ở quán: đánh giá hiện ra, tính vào tổng số nhưng không đổi điểm quán (Server/internal/review ListResponse)
    @Test
    fun uncountedReviewDoesNotChangeRating() {
        val others = listOf(0, 1, 0, 1, 0) // 4★ và 2★ của người khác
        val written = page(others).withMine(mine(1, uncounted = true))
        assertEquals(others, written.scoreCounts)
        assertEquals(2, written.ratingCount)
        assertEquals(3, written.total)
        assertEquals(3f, written.rating, 0.001f)
        val deleted = page(others, mine(4, uncounted = true)).copy(total = 3).withMine(null)
        assertEquals(others, deleted.scoreCounts)
        assertEquals(2, deleted.total)
    }

    @Test
    fun duplicateReviewHasOwnMessage() {
        assertEquals(R.string.error_review_exists, ErrorMessages.of(ApiException(409, "you have already reviewed this item")))
        assertEquals(R.string.error_review_own_store, ErrorMessages.of(ApiException(403, "owners cannot review their own store")))
        assertEquals(R.string.error_too_many_replies, ErrorMessages.of(ApiException(409, "too many replies")))
        assertEquals(R.string.error_store_hidden, ErrorMessages.of(ApiException(409, "store is hidden by an admin")))
        assertEquals(R.string.error_store_images_full, ErrorMessages.of(ApiException(409, "too many images (max 30)")))
    }
}
