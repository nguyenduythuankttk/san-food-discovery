package com.pbl4.food.v2.ui.phonescan

import com.pbl4.food.v2.ui.components.Candidate
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Test

/**
 * Hết giờ mà chưa chốt được: Trang 7 hỏi "Có phải món này?" với các món AI nghi nhất. Phần đọc JSON (parseFrameResult)
 * và FakeScanSessionRepo không test được ở đây, lý do như RecommendTest.
 */
class SuggestionsTest {

    @Test
    fun unknownScanCarriesSuggestionsButStaysUnrecognized() {
        val suggestions = listOf(Candidate("Phở", 0.4f, 2), Candidate("Bún bò Huế", 0.3f, 5))
        val scan = PhoneScanUiState(topName = "Phở", topConfidence = 0.42f, threshold = 0.75f, suggestions = suggestions).unknownScan()
        assertEquals(suggestions, scan.suggestions)
        assertFalse(scan.recognized)
        assertEquals(0.75f, scan.threshold, 1e-6f)
        // món đứng đầu chỉ để vẽ thanh độ tin cậy: không có foodId nên không mở được như một kết quả
        assertEquals(listOf(Candidate("Phở", 0.42f, 0)), scan.results)
    }

    @Test
    fun nothingSeenMeansNothingToSuggest() {
        val scan = PhoneScanUiState(threshold = 0.75f).unknownScan()
        assertEquals(emptyList<Candidate>(), scan.suggestions)
        assertEquals(emptyList<Candidate>(), scan.results)
    }
}
