package com.pbl4.food.v2.data

import androidx.compose.ui.text.AnnotatedString
import com.pbl4.food.v2.ui.seller.DongPrice
import com.pbl4.food.v2.ui.seller.priceInput
import com.pbl4.food.v2.ui.seller.POSTER_H
import com.pbl4.food.v2.ui.seller.POSTER_W
import com.pbl4.food.v2.ui.seller.formatPrice
import com.pbl4.food.v2.ui.seller.formatThousands
import com.pbl4.food.v2.ui.seller.parsePrice
import com.pbl4.food.v2.ui.seller.posterAspect
import com.pbl4.food.v2.ui.seller.serverPrice
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** Chủ quán: giờ mở cửa gõ tay -> "HH:MM" server nhận; giá menu hiện có dấu chấm ngăn nghìn; S1 ô giá; S7 poster A6. */
class SellerLogicTest {
    @Test
    fun normalizesTypedOpeningHours() {
        assertEquals("06:05", normalizeTime("6:5"))
        assertEquals("06:00", normalizeTime("6h"))
        assertEquals("22:30", normalizeTime(" 22.30 "))
        assertEquals("24:00", normalizeTime("24:00")) // server cho đóng cửa lúc 24:00
        assertNull(normalizeTime("24:30"))
        assertNull(normalizeTime("7"))
        assertNull(normalizeTime("ab:cd"))
    }

    @Test
    fun checksStorePhone() {
        assertTrue(isStorePhone("0905123456"))
        assertTrue(isStorePhone(" +84 905.123-456 "))
        assertTrue(!isStorePhone("123")) // lỗi 25/11: form Sửa quán lưu "123"
        assertTrue(!isStorePhone("0905abc456"))
        assertTrue(!isStorePhone("0905 123 456 789 0123")) // > 20 ký tự
    }

    @Test
    fun formatsMenuPrice() {
        assertEquals("25.000 đ", formatPrice("25000"))
        assertEquals("1.250.000 đ", formatPrice("1250000.00"))
        assertEquals("abc", formatPrice("abc"))
    }

    @Test
    fun priceDialogParsesAndFormats() {
        // S1: ô giá hiện "35.000", gửi server 35000
        assertEquals(35000L, parsePrice("35.000"))
        assertEquals(35000L, parsePrice("35 000 đ"))
        assertNull(parsePrice(""))
        assertEquals("35.000", formatThousands(35000))
        assertEquals("0", formatThousands(0))
        assertEquals("1.250.000", formatThousands(1250000))
        // giá server có thể có phần thập phân
        assertEquals(35000L, serverPrice("35000.00"))
        assertEquals(35000L, serverPrice("35000"))
        assertNull(serverPrice("abc"))
    }

    @Test
    fun posterIsA6AndPrintable() {
        // A6 = 105 x 148 mm; đủ 300 dpi khi in (≥ 1240 x 1748 px)
        assertTrue(Math.abs(posterAspect() - 105f / 148f) < 0.005f)
        assertTrue(POSTER_W >= 1240 && POSTER_H >= 1748)
    }

    @Test
    fun priceKeepsCursorThroughGroupingAndSuffix() {
        for ((raw, expected) in listOf(
            "" to "", "0" to "0 đ", "359" to "359 đ", "3599" to "3.599 đ",
            "35990" to "35.990 đ", "123456" to "123.456 đ", "1000000" to "1.000.000 đ",
            "00001234" to "00.001.234 đ", "99999999" to "99.999.999 đ",
        )) {
            val formatted = DongPrice.filter(AnnotatedString(raw))
            assertEquals(expected, formatted.text.text)
            val mapping = formatted.offsetMapping
            for (i in 0..raw.length) {
                val pos = mapping.originalToTransformed(i)
                assertEquals(raw.take(i), expected.take(pos).filter(Char::isDigit))
                assertEquals(i, mapping.transformedToOriginal(pos))
            }
            for (pos in 0..expected.length) {
                assertEquals(expected.take(pos).count(Char::isDigit), mapping.transformedToOriginal(pos))
            }
        }
    }

    @Test
    fun pricePasteAndBoundsNeverTruncate() {
        assertEquals("35990", priceInput("35.990 đ"))
        assertEquals(1L, parsePrice("1"))
        assertEquals(99_999_999L, parsePrice("99.999.999"))
        for (value in listOf("0", "-35990", "35.99", "abc12", "100000000", "111222333444555666777")) {
            assertNull(value, parsePrice(value))
        }
    }
}
