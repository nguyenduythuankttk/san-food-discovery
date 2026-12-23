package com.pbl4.food.v2.data

import com.pbl4.food.v2.ui.app.RecommendUiState
import com.pbl4.food.v2.ui.app.needsRecommendLoad
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * A11: phần dữ liệu gợi ý quán (API N8 POST /foods/:id/recommend-stores). Hàm đọc JSON (parseRecommendation) và
 * FakeRecommendRepo không test được ở đây: unit test JVM chỉ có org.json rỗng của Android, dự án không thêm thư viện.
 */
class RecommendTest {

    @Test
    fun allReasonCodesMap() {
        assertEquals(RecommendReason.NearAndTopRated, RecommendReason.of("near_and_top_rated"))
        assertEquals(RecommendReason.TopRated, RecommendReason.of("top_rated"))
        assertEquals(RecommendReason.Nearest, RecommendReason.of("nearest"))
        assertEquals(RecommendReason.Popular, RecommendReason.of("popular"))
        assertEquals(RecommendReason.Unknown, RecommendReason.of(""))
        assertEquals(RecommendReason.Unknown, RecommendReason.of(null))
    }

    @Test
    fun bodySendsLocationOnlyWhenBothPresentAndClampsLimit() {
        assertEquals(mapOf("limit" to 3, "lat" to 16.05471, "lng" to 108.2022), recommendBody(16.05471, 108.2022, 3))
        assertEquals(mapOf("limit" to 3), recommendBody(16.05471, null, 3)) // thiếu 1 toạ độ: server trả 400 nên không gửi
        assertEquals(mapOf("limit" to 3), recommendBody(null, null, 3))
        assertEquals(mapOf("limit" to 20), recommendBody(null, null, 50))
        assertEquals(mapOf("limit" to 1), recommendBody(null, null, 0))
    }

    @Test
    fun reloadOnlyWhenNeeded() {
        val loaded = RecommendUiState(foodId = 3, stores = emptyList(), located = false)
        assertTrue(needsRecommendLoad(RecommendUiState(), 3, located = false, force = false)) // chưa tải
        assertFalse(needsRecommendLoad(loaded, 3, located = false, force = false)) // vào lại cùng món
        assertTrue(needsRecommendLoad(loaded, 4, located = false, force = false)) // món khác
        assertTrue(needsRecommendLoad(loaded, 3, located = true, force = false)) // vừa có vị trí: tải lại để có khoảng cách
        assertFalse(needsRecommendLoad(loaded.copy(located = true), 3, located = false, force = false))
        assertTrue(needsRecommendLoad(loaded.copy(errorRes = 1), 3, located = false, force = false)) // lần trước lỗi
        assertFalse(needsRecommendLoad(loaded.copy(loading = true), 3, located = true, force = false)) // đang tải: không gọi chồng
        assertTrue(needsRecommendLoad(loaded, 3, located = false, force = true))
    }
}
