package com.pbl4.food.v2.ui.auth

import com.pbl4.food.v2.R
import com.pbl4.food.v2.data.ApiException
import com.pbl4.food.v2.data.ErrorMessages
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

/** Khớp Server/internal/auth/password_policy.go: từ 8 ký tự, tối đa 72 byte; server chặn thêm mật khẩu phổ biến. */
class PasswordRuleTest {
    @Test
    fun passwordLength() {
        assertEquals(R.string.register_password_short, validatePassword("1234567"))
        assertNull(validatePassword("12345678"))
        assertEquals(R.string.error_password_too_long, validatePassword("ắ".repeat(25)))
    }

    @Test
    fun securityErrorsHaveOwnMessages() {
        val expected = mapOf(
            "password must be at least 8 characters" to R.string.register_password_short,
            "admin password must be at least 12 characters" to R.string.error_password_admin,
            "password too common" to R.string.error_password_common,
            "totp required" to R.string.error_totp,
            "impossible travel since last check-in" to R.string.error_checkin_travel,
        )
        expected.forEach { (raw, res) -> assertEquals(raw, res, ErrorMessages.of(ApiException(400, raw))) }
    }
}
