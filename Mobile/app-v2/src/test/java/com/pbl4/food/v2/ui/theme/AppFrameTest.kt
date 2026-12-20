package com.pbl4.food.v2.ui.theme

import com.pbl4.food.v2.ui.regions.regionLayout
import kotlin.math.hypot
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class AppFrameTest {
    @Test
    fun portraitPhonesUseTheEntireSafeWidth() {
        for ((width, height) in listOf(320 to 480, 360 to 640, 360 to 780, 393 to 852, 448 to 998)) {
            for (scale in listOf(1f, 1.5f, 2f, 2.75f, 3f, 4f)) {
                val px = (width * scale).toInt()
                val frame = frameSize(px, (height * scale).toInt(), (56 * scale).toInt(), scale)
                assertEquals(px, frame.widthPx)
                assertEquals(360f, frame.widthPx / frame.density, 0.01f)
                assertEquals((height - 56) * 360f / width, frame.usableHeight, 1.5f)
            }
        }
    }

    @Test
    fun measureAfterInsetsAndResizingNeverEnlargesTheAvailableSpace() {
        val portrait = frameSize(1080 - 90, 2340, 120, 3f)
        assertEquals(990, portrait.widthPx)
        assertEquals(480, frameSize(800, 1280, 72, 1f).widthPx)
        assertEquals(0f, frameSize(200, 50, 80, 1f).usableHeight, 0f)
    }

    @Test
    fun veryShortWindowsDoNotPushNavigationOffScreen() {
        for (height in 400..960 step 5) {
            val frame = frameSize(640, height, 148, 2f)
            assertTrue(frame.widthPx <= 640)
            assertTrue(frame.usableHeight >= 449.99f)
            assertTrue(450f * frame.density + 148 <= height + 0.01f)
        }
    }

    @Test
    fun portraitAndLandscapeFramesFitBetweenSystemBarsAndCutouts() {
        for ((w, h) in listOf(320 to 480, 360 to 780, 412 to 915, 600 to 800)) {
            for (density in listOf(1f, 2.75f, 3f)) {
                val width = (w * density).toInt()
                val height = (h * density).toInt()
                val bars = (72 * density).toInt()
                val portrait = frameSize(width, height, bars, density)
                val landscape = frameSize(height - (32 * density).toInt(), width, bars, density)
                assertTrue(landscape.widthPx <= height - 32 * density)
                assertTrue(450 * landscape.density + bars <= width + 0.01f)
                assertTrue(portrait.widthPx <= width)
                assertTrue(450 * portrait.density + bars <= height + 0.01f)
            }
        }
    }

    @Test
    fun regionStickersStayInsideAndApartAtEveryHeight() {
        for (count in 9..11) for (h in 220..820 step 4) {
            val layout = regionLayout(count, 324f, h.toFloat())
            assertEquals(count, layout.points.size)
            assertTrue(layout.sticker in 48f..72f)
            layout.points.forEachIndexed { i, (x, y) ->
                assertTrue(x in 0f..(324f - layout.band))
                assertTrue(y in 0f..(h - layout.band))
                for (j in 0 until i) {
                    val (a, b) = layout.points[j]
                    assertTrue("count=$count height=$h pair=$i,$j", hypot(a - x, b - y) >= layout.sticker)
                }
            }
        }
    }
}
