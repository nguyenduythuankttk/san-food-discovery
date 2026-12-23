package com.pbl4.food.v2.ui.app

import com.pbl4.food.v2.data.FoodBrief
import com.pbl4.food.v2.data.FoodRegion
import com.pbl4.food.v2.data.Scan
import com.pbl4.food.v2.ui.auth.looksLikeEmail
import com.pbl4.food.v2.ui.auth.maskEmail
import com.pbl4.food.v2.ui.auth.validateRegister
import com.pbl4.food.v2.ui.common.Ago
import com.pbl4.food.v2.ui.common.agoOf
import com.pbl4.food.v2.ui.components.Candidate
import com.pbl4.food.v2.ui.qr.QrTarget
import com.pbl4.food.v2.ui.qr.parseQr
import com.pbl4.food.v2.R
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** Hàm thuần của đợt Trang 10–19: "đã thử", Ba miền, Sách khám phá, QR, OTP, thời gian. */
class ScreenMappingTest {
    private val foods = listOf(
        FoodBrief(1, "Bún bò Huế", "bun_bo_hue"),
        FoodBrief(2, "Bánh xèo", "banh_xeo"),
        FoodBrief(3, "Phở", "pho"),
    )

    private fun scan(id: Long, foodId: Long, recognized: Boolean = true) =
        Scan(id, 1, null, listOf(Candidate("x", 0.9f, foodId)), recognized, 0.6f, 5, null)

    @Test
    fun triedSkipsUnrecognizedAndDuplicates() {
        val scans = listOf(scan(5, 2), scan(4, 1, recognized = false), scan(3, 1), scan(2, 2), scan(1, 99))
        assertEquals(listOf("banh_xeo", "bun_bo_hue"), triedLabelsNewestFirst(scans, foods))
    }

    @Test
    fun triedCountsConfirmedFoodEvenBelowThreshold() {
        // Q10 18/11: dưới ngưỡng nhưng người dùng xác nhận Phở -> tính Phở; AI đoán Bún bò nhưng người dùng sửa thành Bánh xèo -> Bánh xèo
        val scans = listOf(
            Scan(3, 1, null, listOf(Candidate("x", 0.3f, 1)), false, 0.6f, 5, null, confirmedFoodId = 3),
            Scan(2, 1, null, listOf(Candidate("x", 0.9f, 1)), true, 0.6f, 5, null, confirmedFoodId = 2),
            scan(1, 1, recognized = false),
        )
        assertEquals(listOf("pho", "banh_xeo"), triedLabelsNewestFirst(scans, foods))
    }

    @Test
    fun regionsPutTriedFirstAndHighlightNewest() {
        val ui = buildRegions(FoodRegion.Central, foods, listOf("banh_xeo", "pho", "bun_bo_hue"))
        assertEquals(listOf("bun_bo_hue", "banh_xeo"), ui.dishes.take(2).map { it.label })
        assertEquals(10, ui.dishes.size)
        assertEquals(3, ui.triedCount) // tính cả phở (miền Bắc)
        assertEquals(30, ui.total)
        assertEquals("banh_xeo", ui.highlightLabel)
        // món chưa có trong DB: tên dự phòng, không mở được Trang 6
        val caoLau = ui.dishes.first { it.label == "cao_lau" }
        assertEquals("Cao lau", caoLau.name)
        assertNull(caoLau.foodId)
    }

    @Test
    fun bookHasAll30TriedFirst() {
        val book = buildBook(foods, listOf("pho"))
        assertEquals(30, book.size)
        assertEquals("pho", book.first().label)
    }

    @Test
    fun qrParsing() {
        assertEquals(QrTarget.Store(12), parseQr("pbl4://stores/12"))
        assertEquals(QrTarget.ScanClaim("q3Vx9_LmTe2bQa"), parseQr(" san://scan/q3Vx9_LmTe2bQa "))
        assertNull(parseQr("san://scan/"))
        assertNull(parseQr("san://scan/ma co dau cach"))
        assertNull(parseQr("pbl4://devices/join?code=AbC_9-x")) // QR tham gia camera cũ: đã bỏ
        assertNull(parseQr("https://example.com"))
        assertNull(parseQr("pbl4://stores/abc"))
    }

    @Test
    fun otpHelpers() {
        assertEquals("m•••@gmail.com", maskEmail("minhanh@gmail.com"))
        assertEquals(R.string.register_name_short, validateRegister("ab", "a@b.co", "mat-khau-1"))
        assertEquals(R.string.register_email_invalid, validateRegister("Minh", "abc", "mat-khau-1"))
        assertEquals(R.string.register_password_short, validateRegister("Minh", "a@b.co", "123"))
        assertNull(validateRegister("Minh", "a@b.co", "mat-khau-1"))
        // đăng nhập kiểm cùng hàm (thử thật 15/11: gõ sai dạng email -> server trả 400, app chỉ hiện câu chung)
        assertTrue(looksLikeEmail(" admin@pbl4.vn "))
        assertFalse(looksLikeEmail("admin"))
        assertFalse(looksLikeEmail("admin@pbl4"))
        assertFalse(looksLikeEmail("ad min@pbl4.vn"))
    }

    @Test
    fun relativeTime() {
        val now = 10_000_000_000L
        assertEquals(Ago.JustNow, agoOf(now - 30_000, now))
        assertEquals(Ago.Minutes(5), agoOf(now - 5 * 60_000, now))
        assertEquals(Ago.Hours(2), agoOf(now - 2 * 3_600_000, now))
        assertEquals(Ago.Yesterday, agoOf(now - 30 * 3_600_000L, now))
        assertEquals(Ago.Days(3), agoOf(now - 3 * 24 * 3_600_000L, now))
        assertEquals(Ago.JustNow, agoOf(now + 60_000, now))
        assertEquals(Ago.JustNow, agoOf(null, now))
    }
}
