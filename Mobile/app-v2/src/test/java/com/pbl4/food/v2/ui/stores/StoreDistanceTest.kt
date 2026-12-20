package com.pbl4.food.v2.ui.stores

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

/** Khoảng cách trên thẻ quán Trang 8: dưới 1 km làm tròn tới 10 m như mockup (118 -> 120 m). */
class StoreDistanceTest {
    @Test
    fun roundsToTenMeters() {
        assertEquals(120, roundMeters(118))
        assertEquals(340, roundMeters(342))
        assertEquals(610, roundMeters(612))
        assertEquals(0, roundMeters(4))
        assertEquals(10, roundMeters(5))
        assertEquals(990, roundMeters(994))
    }

    /** MOB-EXP-043: 995–999 m làm tròn ra 1000 -> hiện km ("1,0 km"), không hiện "1000 m". */
    @Test
    fun roundedToOneKmSwitchesToKm() {
        assertNull(roundMeters(995))
        assertNull(roundMeters(996))
        assertNull(roundMeters(1000))
        assertNull(roundMeters(1250))
    }
}
