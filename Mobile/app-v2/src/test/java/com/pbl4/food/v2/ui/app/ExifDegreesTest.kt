package com.pbl4.food.v2.ui.app

import android.media.ExifInterface
import org.junit.Assert.assertEquals
import org.junit.Test

/** Ảnh chụp dọc phải tới server đúng chiều: máy AI không đọc thẻ EXIF, và app nén lại ảnh nên thẻ cũng mất. */
class ExifDegreesTest {
    @Test
    fun turnsPhotoUpright() {
        assertEquals(90, exifDegrees(ExifInterface.ORIENTATION_ROTATE_90))
        assertEquals(180, exifDegrees(ExifInterface.ORIENTATION_ROTATE_180))
        assertEquals(270, exifDegrees(ExifInterface.ORIENTATION_ROTATE_270))
    }

    @Test
    fun leavesOtherPhotosAlone() {
        assertEquals(0, exifDegrees(ExifInterface.ORIENTATION_NORMAL))
        assertEquals(0, exifDegrees(0)) // không có thẻ
    }
}
