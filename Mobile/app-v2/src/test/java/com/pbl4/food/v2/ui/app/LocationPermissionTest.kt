package com.pbl4.food.v2.ui.app

import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/** MOB-EXP-004: chỉ mở Cài đặt khi hệ thống không hiện hộp xin quyền vị trí (đã từ chối vĩnh viễn). */
class LocationPermissionTest {
    @Test
    fun opensSettingsOnlyWhenDialogNotShown() {
        assertTrue(permissionBlocked(granted = false, rationaleBefore = false, rationaleAfter = false)) // từ chối 2 lần rồi
        assertFalse(permissionBlocked(granted = true, rationaleBefore = false, rationaleAfter = false)) // cho phép
        assertFalse(permissionBlocked(granted = false, rationaleBefore = false, rationaleAfter = true)) // lần đầu, vừa từ chối
        assertFalse(permissionBlocked(granted = false, rationaleBefore = true, rationaleAfter = false)) // lần 2, vừa từ chối
    }
}
