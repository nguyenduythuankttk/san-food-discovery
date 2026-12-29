package com.pbl4.food.v2.data

import androidx.annotation.StringRes
import com.pbl4.food.v2.R

/**
 * Đổi lỗi API sang câu hiển thị (strings_errors.xml, 3 ngôn ngữ). So khớp NGUYÊN CHUỖI field "error" của server
 * như app cũ (Mobile/app/.../Api.kt) và web (Web/js/shared/api.js); server đổi câu lỗi thì phải sửa bảng này.
 */
object ErrorMessages {
    private val byRaw = mapOf(
        HttpClient.NETWORK to R.string.error_network,
        "invalid email or password" to R.string.error_invalid_login,
        "invalid or expired refresh token" to R.string.error_session_expired,
        "invalid or expired token" to R.string.error_session_expired,
        "user no longer exists" to R.string.error_session_expired,
        SESSION_EXPIRED to R.string.error_session_expired,
        "AI service unavailable" to R.string.error_ai_unavailable,
        "food not found" to R.string.error_food_not_found,
        "scan not found" to R.string.error_not_found,
        "device not found" to R.string.error_not_found,
        "store not found" to R.string.error_not_found,
        "email already in use" to R.string.error_email_in_use,
        "phone already in use" to R.string.error_phone_in_use,
        "email or phone already in use" to R.string.error_phone_in_use,
        "image upload is not configured" to R.string.error_upload_unavailable,
        "invalid or expired otp" to R.string.error_otp_invalid,
        "otp requested too recently" to R.string.error_otp_too_soon,
        "password must be at most 72 bytes" to R.string.error_password_too_long,
        "password must be at least 8 characters" to R.string.register_password_short,
        "admin password must be at least 12 characters" to R.string.error_password_admin,
        "password too common" to R.string.error_password_common,
        "totp required" to R.string.error_totp, // app không có ô nhập mã 2 lớp: quản trị viên dùng web
        "email change requires verification" to R.string.error_otp_invalid,
        "phone change requires verification" to R.string.error_otp_invalid,
        // HOP-DONG-API mục 2, 4 (đề xuất): chuỗi lỗi tiếng Anh của server giữ nguyên, chỉ dịch ở đây
        "too far from store" to R.string.error_too_far,
        "impossible travel since last check-in" to R.string.error_checkin_travel,
        "invalid qr token" to R.string.error_qr_invalid,
        "scan session not found" to R.string.error_scan_session,
        "scan session finished" to R.string.error_scan_session,
        // HOP-DONG-API-DAY-DU mục 3.2 (15/11): thiếu trường khi check-in
        "location required" to R.string.error_location_required,
        "qr_token required" to R.string.error_qr_invalid,
        "scan_id required" to R.string.error_checkin_scan_missing,
        // N5 (giới hạn, lỗi đọc dữ liệu) + C6-3 (dịch máy bài / bình luận / đánh giá)
        "too many requests" to R.string.error_too_many_requests,
        "malformed request" to R.string.error_malformed_request,
        "translation unavailable" to R.string.error_translation_unavailable,
        // gợi ý món (POST /food-suggestions)
        "food already exists" to R.string.error_food_exists,
        "name must contain letters or digits" to R.string.error_suggest_name,
        // chủ quán (Server/internal/store/owner.go, claim.go; menu)
        "seller role required" to R.string.error_not_seller,
        "you already have a store" to R.string.error_already_owner,
        "store claim already pending" to R.string.error_claim_pending,
        "store already has an owner" to R.string.error_store_owned,
        "you have no store" to R.string.error_no_store,
        "owners cannot review their own store" to R.string.error_review_own_store,
        "store is hidden by an admin" to R.string.error_store_hidden,
        "too many images (max 30)" to R.string.error_store_images_full,
        // đánh giá (Server/internal/review): mỗi người 1 đánh giá cho mỗi quán / món
        "you have already reviewed this item" to R.string.error_review_exists,
        "too many replies" to R.string.error_too_many_replies,
        "menu item already exists" to R.string.error_menu_exists,
        "price must be greater than 0" to R.string.error_price,
        "price must be at most 99999999.99" to R.string.error_price,
        // 19/11: quét QR trên màn kiosk (POST /scans/claim)
        "invalid or expired claim code" to R.string.error_claim_invalid,
        "scan already claimed" to R.string.error_claim_taken,
        "route too long (max 100 km)" to R.string.error_route_too_long,
    )

    /** raw nội bộ khi gia hạn token thất bại (không phải chuỗi của server) */
    const val SESSION_EXPIRED = "session expired"

    @StringRes
    fun of(error: Throwable): Int {
        val api = error as? ApiException ?: return R.string.error_server
        byRaw[api.raw]?.let { return it }
        return when {
            api.status == 0 -> R.string.error_network
            api.status == 400 -> R.string.error_bad_request
            api.status == 401 -> R.string.error_session_expired
            api.status == 403 -> R.string.error_forbidden
            api.status == 404 -> R.string.error_not_found
            else -> R.string.error_server
        }
    }
}
