package com.pbl4.food.v2.data

import org.junit.Assert.assertEquals
import org.junit.Test

/** Thân yêu cầu gửi 1 ảnh kèm ô chữ (POST /training-photos): tên món có dấu phải tới server nguyên vẹn, ảnh không bị đổi byte nào. */
class MultipartTest {
    @Test
    fun carriesTextFieldsThenPhoto() {
        val body = multipartBody("B", "image", byteArrayOf(-1, 0, 13, 10), mapOf("food_id" to "31", "name" to "Bún chả"))
        val expected = "--B\r\nContent-Disposition: form-data; name=\"food_id\"\r\n\r\n31\r\n" +
            "--B\r\nContent-Disposition: form-data; name=\"name\"\r\n\r\nBún chả\r\n" +
            "--B\r\nContent-Disposition: form-data; name=\"image\"; filename=\"photo.jpg\"\r\nContent-Type: image/jpeg\r\n\r\n"
        assertEquals((expected.toByteArray() + byteArrayOf(-1, 0, 13, 10) + "\r\n--B--\r\n".toByteArray()).toList(), body.toList())
    }

    @Test
    fun photoAloneNeedsNoFields() {
        val head = "--B\r\nContent-Disposition: form-data; name=\"file\"; filename=\"photo.jpg\"\r\nContent-Type: image/jpeg\r\n\r\n"
        assertEquals((head.toByteArray() + 7 + "\r\n--B--\r\n".toByteArray()).toList(), multipartBody("B", "file", byteArrayOf(7)).toList())
    }
}
