package com.pbl4.food.v2.ui.app

import com.pbl4.food.v2.data.FoodBrief
import com.pbl4.food.v2.data.Scan
import com.pbl4.food.v2.ui.components.Candidate
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** Lịch sử quét (MOB-SCAN-061/062) và chọn Trang 5 / Trang 7 cho lượt quét đã chốt (MOB-SCAN-039). */
class ScanHistoryTest {
    private val foods = listOf(FoodBrief(1, "Mì Quảng", "mi_quang"), FoodBrief(2, "Phở", "pho"), FoodBrief(7, "Hủ tiếu", "hu_tieu"))

    private fun scan(results: List<Candidate>, recognized: Boolean, confirmed: Long? = null) =
        Scan(45, null, null, results, recognized, 0.6f, 5, null, confirmedFoodId = confirmed)

    @Test
    fun recognizedScanOpensItsFood() {
        val item = scan(listOf(Candidate("Mì Quảng", 0.93f, 1)), recognized = true).toItem(foods)
        assertEquals("Mì Quảng", item.foodName)
        assertEquals(1L, item.foodId)
        assertTrue(item.recognized)
    }

    @Test
    fun unknownScanHasNoFoodToOpen() {
        val item = scan(listOf(Candidate("Phở", 0.4f, 2)), recognized = false).toItem(foods)
        assertNull(item.foodId)
        assertFalse(item.recognized)
        assertEquals(0.4f, item.confidence, 1e-6f)
    }

    @Test
    fun confirmedFoodWinsOverAiGuess() {
        val item = scan(listOf(Candidate("Mì Quảng", 0.93f, 1), Candidate("Hủ tiếu", 0.04f, 7)), recognized = true, confirmed = 7).toItem(foods)
        assertEquals("Hủ tiếu", item.foodName)
        assertEquals(7L, item.foodId)
        assertTrue(item.recognized)
        assertEquals(0.04f, item.confidence, 1e-6f)
        // chọn món ở Trang 7 (dưới ngưỡng, món chọn ngoài top-k) cũng hiện món đã chọn
        val picked = scan(listOf(Candidate("Phở", 0.4f, 2)), recognized = false, confirmed = 7).toItem(foods)
        assertEquals("Hủ tiếu", picked.foodName)
        assertEquals(7L, picked.foodId)
        assertEquals(0f, picked.confidence, 1e-6f)
    }

    @Test
    fun confirmedScanWithEmptyResultsGoesToUnknownPage() {
        val empty = scan(emptyList(), recognized = false)
        assertEquals(Route.Unknown(empty, fromPhone = true), scanRoute(empty, fromPhone = true))
        val below = scan(listOf(Candidate("Phở", 0.4f, 2)), recognized = false)
        assertEquals(Route.Unknown(below), scanRoute(below))
        val ok = scan(listOf(Candidate("Mì Quảng", 0.93f, 1)), recognized = true)
        assertEquals(Route.Result(ok), scanRoute(ok, fromPhone = true))
    }
}
