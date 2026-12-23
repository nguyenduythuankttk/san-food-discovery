package com.pbl4.food.v2.ui.reviews

import org.junit.Assert.assertEquals
import org.junit.Test

/** APP-142, APP-143: mở lại bộ chọn ảnh không thêm trùng, không quá 5 ảnh. */
class DraftPhotosTest {
    private fun jpeg(n: Int) = byteArrayOf(n.toByte(), 1, 2)

    @Test
    fun skipsPhotosAlreadyInDraft() {
        val first = addDraftPhotos(emptyList(), listOf(jpeg(1), jpeg(2)))
        val again = addDraftPhotos(first, listOf(jpeg(2), jpeg(3), jpeg(3)))
        assertEquals(listOf(1, 2, 3), again.map { it.jpeg!![0].toInt() })
        // ảnh đã tải lên (gửi lỗi giữa chừng) vẫn nhận ra khi chọn lại; ảnh cũ trên server không có jpeg thì giữ nguyên
        val uploaded = listOf(DraftPhoto(url = "https://x/old.jpg"), DraftPhoto(url = "https://x/1.jpg", jpeg = jpeg(1)))
        assertEquals(2, addDraftPhotos(uploaded, listOf(jpeg(1))).size)
    }

    @Test
    fun keepsAtMostFive() {
        val three = addDraftPhotos(emptyList(), (1..3).map(::jpeg))
        assertEquals(listOf(1, 2, 3, 4, 5), addDraftPhotos(three, (3..9).map(::jpeg)).map { it.jpeg!![0].toInt() })
    }
}
