package com.pbl4.food.v2.data

import android.content.Context
import android.location.Geocoder
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import java.io.IOException
import java.util.Locale

/** 1 địa chỉ tìm được: [label] để người dùng chọn, [location] để đặt ghim. */
data class AddressHit(val label: String, val location: LatLng)

/**
 * Tìm toạ độ theo địa chỉ gõ tay (form Thêm / Sửa quán) bằng Geocoder có sẵn của Android: không cần khoá API.
 * Chỉ tìm trong khung bao quanh Việt Nam. Không thấy, hoặc máy không có dịch vụ này: danh sách rỗng. Mất mạng: [ApiException].
 */
object AddressSearch {
    private const val MAX_RESULTS = 4

    suspend fun find(context: Context, address: String): List<AddressHit> = withContext(Dispatchers.IO) {
        if (!Geocoder.isPresent()) return@withContext emptyList()
        try {
            @Suppress("DEPRECATION") // bản có callback chỉ từ Android 13; ở đây đã chạy trên Dispatchers.IO
            Geocoder(context, Locale.forLanguageTag("vi-VN")).getFromLocationName(address.trim(), MAX_RESULTS, 8.0, 102.0, 23.5, 110.0)
                .orEmpty()
                .map { AddressHit(it.getAddressLine(0) ?: address.trim(), LatLng(it.latitude, it.longitude)) }
                .distinctBy { it.label }
        } catch (e: IOException) {
            throw ApiException(0, HttpClient.NETWORK)
        }
    }
}
