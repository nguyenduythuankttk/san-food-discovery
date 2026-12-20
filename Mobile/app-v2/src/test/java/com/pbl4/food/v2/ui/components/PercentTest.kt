package com.pbl4.food.v2.ui.components

import org.junit.Assert.assertEquals
import org.junit.Test

class PercentTest {
    @Test
    fun roundsConfidenceToWholePercent() {
        assertEquals(87, percentOf(0.87f))
        assertEquals(64, percentOf(0.644f))
        assertEquals(65, percentOf(0.645f))
    }

    @Test
    fun clampsOutOfRangeValues() {
        assertEquals(0, percentOf(0.004f))
        assertEquals(0, percentOf(-0.1f))
        assertEquals(100, percentOf(1.2f))
    }

    @Test
    fun valueNextToThresholdStaysOnItsSide() {
        assertEquals(59, percentVsThreshold(0.596f, 0.6f)) // trước: "60%, cần ít nhất 60%"
        assertEquals(87, percentVsThreshold(0.87f, 0.6f))
        for (t in listOf(0.5f, 0.6f, 0.655f, 0.7f)) for (i in 0..1000) {
            val v = i / 1000f
            assertEquals("$v vs $t", v < t, percentVsThreshold(v, t) < percentOf(t))
        }
    }
}
