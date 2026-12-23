package com.pbl4.food.v2.ui.seller

import com.pbl4.food.v2.data.LatLng
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/** CT-03: hỏi lại vị trí ghim trước khi lưu khi quán mới, đổi địa chỉ hoặc dời ghim. */
class PinCheckTest {
    private val here = LatLng(16.0544, 108.2022)
    private val saved = StoreFormState(edit = true, address = "18 Nguyễn Huệ", location = here, savedAddress = "18 Nguyễn Huệ", savedLocation = here)

    @Test
    fun asksOnlyWhenPinMayBeWrong() {
        assertTrue(pinNeedsCheck(StoreFormState(edit = false, address = "18 Nguyễn Huệ")))
        assertFalse(pinNeedsCheck(saved.copy(name = "Tên mới", address = " 18 Nguyễn Huệ ")))
        assertFalse(pinNeedsCheck(saved.copy(location = LatLng(16.05441, 108.2022)))) // ~1 m: bản đồ tự lệch khi mở
        assertTrue(pinNeedsCheck(saved.copy(address = "20 Nguyễn Huệ")))
        assertTrue(pinNeedsCheck(saved.copy(location = LatLng(16.0554, 108.2022))))
    }
}
