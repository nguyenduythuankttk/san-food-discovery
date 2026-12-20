package com.pbl4.food.v2.data

import com.pbl4.food.v2.R
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** Phần logic không cần Android: đọc giờ server, trạng thái camera, bảng dịch lỗi. */
class DataLogicTest {

    @Test
    fun parsesGoTimeWithNanosAndOffset() {
        // 2026-11-13 00:12:34 giờ Việt Nam = 2026-11-12 17:12:34 UTC
        val expected = parseServerTime("2026-11-12T17:12:34Z")
        assertEquals(expected, parseServerTime("2026-11-13T00:12:34.123456789+07:00"))
        assertEquals(1_794_503_554_000L, expected)
    }

    @Test
    fun badTimeIsNull() {
        assertNull(parseServerTime("hôm qua"))
        assertNull(parseServerTime(""))
    }

    @Test
    fun deviceOnlineWithinWindow() {
        val now = 1_000_000_000L
        assertTrue(Device(1, "Cam", now - 60_000).isOnline(now))
        assertFalse(Device(1, "Cam", now - Device.ONLINE_WINDOW_MS).isOnline(now))
        assertFalse(Device(1, "Cam", null).isOnline(now))
    }

    @Test
    fun errorMessagesMatchExactServerStrings() {
        assertEquals(R.string.error_invalid_login, ErrorMessages.of(ApiException(401, "invalid email or password")))
        assertEquals(R.string.error_network, ErrorMessages.of(ApiException(0, HttpClient.NETWORK)))
        assertEquals(R.string.error_ai_unavailable, ErrorMessages.of(ApiException(502, "AI service unavailable")))
        // QR kiosk (POST /scans/claim): câu riêng, không rơi về câu chung 404 / 409
        assertEquals(R.string.error_claim_invalid, ErrorMessages.of(ApiException(404, "invalid or expired claim code")))
        assertEquals(R.string.error_claim_taken, ErrorMessages.of(ApiException(409, "scan already claimed")))
        // câu riêng thay cho câu chung theo mã (400 / 429 / 503)
        assertEquals(R.string.error_too_many_requests, ErrorMessages.of(ApiException(429, "too many requests")))
        assertEquals(R.string.error_malformed_request, ErrorMessages.of(ApiException(400, "malformed request")))
        assertEquals(R.string.error_translation_unavailable, ErrorMessages.of(ApiException(503, "translation unavailable")))
        // chuỗi lạ: dịch theo mã HTTP
        assertEquals(R.string.error_not_found, ErrorMessages.of(ApiException(404, "something new")))
        assertEquals(R.string.error_server, ErrorMessages.of(ApiException(500, "")))
        assertEquals(R.string.error_server, ErrorMessages.of(IllegalStateException()))
        // giờ dữ liệu giả ghi bằng SimpleDateFormat (API 24), đọc lại bằng parseServerTime
        assertEquals("2026-11-15T03:58:09Z", formatServerTime(1_794_715_089_000L))
        assertEquals(1_794_715_089_000L, parseServerTime(formatServerTime(1_794_715_089_000L)))
        // HOP-DONG-API-DAY-DU mục 3.2: câu lỗi check-in mới
        assertEquals(R.string.error_location_required, ErrorMessages.of(ApiException(400, "location required")))
        assertEquals(R.string.error_qr_invalid, ErrorMessages.of(ApiException(400, "qr_token required")))
        assertEquals(R.string.error_checkin_scan_missing, ErrorMessages.of(ApiException(400, "scan_id required")))
    }
}
