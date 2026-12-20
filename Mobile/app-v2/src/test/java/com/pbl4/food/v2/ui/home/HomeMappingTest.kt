package com.pbl4.food.v2.ui.home

import androidx.compose.ui.geometry.Offset
import com.pbl4.food.v2.data.CheckinItem
import com.pbl4.food.v2.data.LatLng
import com.pbl4.food.v2.data.Store
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** Trang chủ (A6): ghim theo toạ độ thật, thẻ quán gần nhất / đánh giá cao nhất, 1 vệt mỗi quán đã check-in. */
class HomeMappingTest {

    private fun store(id: Long, lat: Double, lng: Double, rating: Float, count: Int = 10) =
        Store(id, "Quán $id", "Địa chỉ $id", emptyList(), lat, lng, "06:00", "22:00", true, rating, count)

    private fun visit(storeId: Long, lat: Double, lng: Double) =
        CheckinItem(storeId, "Quán $storeId", lat, lng, "qr", "2026-11-19T08:00:00Z")

    // Đà Nẵng: cầu Rồng; quán 1 cách ~1 km về phía bắc, quán 2 cách ~56 m
    private val me = LatLng(16.0610, 108.2272)
    private val far = store(1, 16.0700, 108.2272, 5f)
    private val near = store(2, 16.0615, 108.2272, 3f)

    @Test
    fun pinsKeepStoreIdsAndRealCoordinates() {
        val ui = buildHome(listOf(far, near), emptyList(), me, locationMissing = false)
        assertEquals(listOf(1L, 2L), ui.pins.map { it.storeId })
        assertEquals(16.0700, ui.pins[0].lat, 1e-9)
        assertEquals(108.2272, ui.pins[0].lng, 1e-9)
        assertEquals("Quán 1", ui.pins[0].foodName)
        assertEquals(me, ui.meLatLng)
        assertNotNull(ui.me)
        // khung minh hoạ: mọi điểm nằm trong khung, bắc lên trên
        assertTrue(ui.pins.all { it.x in 0f..1f && it.y in 0f..1f })
        assertTrue(ui.pins[0].y < ui.pins[1].y)
    }

    @Test
    fun cardIsNearestWithLocationTopRatedWithout() {
        val withMe = buildHome(listOf(far, near), emptyList(), me, locationMissing = false)
        assertEquals(2L, withMe.nearestStoreId)
        assertEquals("Địa chỉ 2", withMe.nearestStore?.address)

        val noMe = buildHome(listOf(near, far), emptyList(), null, locationMissing = true)
        assertEquals(1L, noMe.nearestStoreId) // 5 sao > 3 sao
        assertNull(noMe.me)
        assertNull(noMe.meLatLng)
        assertTrue(noMe.locationMissing)

        // cùng điểm: nhiều lượt đánh giá hơn thắng
        val tie = buildHome(listOf(store(3, 16.0, 108.0, 4f, 5), store(4, 16.1, 108.1, 4f, 50)), emptyList(), null, false)
        assertEquals(4L, tie.nearestStoreId)
    }

    @Test
    fun oneTrailPerVisitedStore() {
        val visits = listOf(visit(2, 16.0615, 108.2272), visit(2, 16.0615, 108.2272), visit(9, 16.0500, 108.2100))
        val ui = buildHome(listOf(far, near), visits, me, locationMissing = false)
        assertEquals(2, ui.trails.size)
        assertEquals(16.0500, ui.trails[1].lat, 1e-9)
        assertTrue(ui.trails.all { it.region == Region.Central })
        assertTrue(ui.trails.all { it.x in 0f..1f && it.y in 0f..1f })
    }

    @Test
    fun overlappingPinsClusterAroundTheFirstPin() {
        // 0 và 1 chồng nhau; 2 cách 1 chỉ 50 px nhưng cách 0 tới 90 px: không nối chuỗi vào nhóm đầu; 3 đứng riêng
        val points = listOf(Offset(0f, 0f), Offset(40f, 0f), Offset(90f, 0f), Offset(0f, 300f))
        assertEquals(listOf(listOf(0, 1), listOf(2), listOf(3)), clusterPins(points, radius = 60f))
        // thu nhỏ hơn nữa (bán kính lớn): gom hết về ghim ưu tiên nhất
        assertEquals(listOf(listOf(0, 1, 2, 3)), clusterPins(points, radius = 400f))
        assertEquals(emptyList<List<Int>>(), clusterPins(emptyList(), radius = 60f))
    }

    @Test
    fun emptyDataGivesEmptyMap() {
        val ui = buildHome(emptyList(), emptyList(), null, locationMissing = false)
        assertTrue(ui.pins.isEmpty() && ui.trails.isEmpty())
        assertNull(ui.nearestStore)
        assertNull(ui.nearestStoreId)
        assertFalse(ui.locationMissing)
    }

    @Test
    fun nearbyFilterKeepsOnlyStoresWithin5kmButNearestCardUsesAll() {
        val hoiAn = store(3, 15.8801, 108.3380, 4f) // ~23 km
        val ui = buildHome(listOf(hoiAn, far, near), emptyList(), me, locationMissing = false, nearbyOnly = true)
        assertEquals(listOf(1L, 2L), ui.pins.map { it.storeId })
        assertTrue(ui.nearbyOnly)
        assertEquals(2L, ui.nearestStoreId)
        // chưa có vị trí: không lọc được, hiện mọi quán
        val noMe = buildHome(listOf(hoiAn, far, near), emptyList(), null, locationMissing = true, nearbyOnly = true)
        assertEquals(3, noMe.pins.size)
        assertFalse(noMe.nearbyOnly) // Chưa có vị trí nên vẫn hiển thị tất cả quán.
    }
}
