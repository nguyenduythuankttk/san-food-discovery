package com.pbl4.food.v2.ui.stores

import com.pbl4.food.v2.data.LatLng
import com.pbl4.food.v2.data.MenuItem
import com.pbl4.food.v2.data.RecommendReason
import com.pbl4.food.v2.data.RecommendedStore
import com.pbl4.food.v2.data.Store
import com.pbl4.food.v2.data.distanceMeters
import com.pbl4.food.v2.data.hourLabel
import com.pbl4.food.v2.data.projectToBox
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** Trang 8–9: khoảng cách, giờ mở cửa, lọc / sắp xếp, vị trí ghim, sticker món. */
class StoreMappingTest {

    private fun store(id: Long, lat: Double, lng: Double, rating: Float, count: Int = 10, open: Boolean = true) =
        Store(id, "Quán $id", "Địa chỉ $id", emptyList(), lat, lng, "06:00", "22:00", open, rating, count)

    // Đà Nẵng: cầu Rồng và chợ Hàn, cách nhau khoảng 1 km theo đường chim bay
    private val me = LatLng(16.0610, 108.2272)

    @Test
    fun haversineKnownDistances() {
        assertEquals(0, distanceMeters(me, me))
        // 0,001 độ vĩ ≈ 111 m
        assertEquals(111, distanceMeters(LatLng(16.0, 108.0), LatLng(16.001, 108.0)))
        // Hà Nội – TP.HCM khoảng 1.140 km đường chim bay
        val hanoiHcm = distanceMeters(LatLng(21.0285, 105.8542), LatLng(10.7769, 106.7009))
        assertTrue(hanoiHcm in 1_130_000..1_150_000)
    }

    @Test
    fun hourLabels() {
        assertEquals("6h", hourLabel("06:00"))
        assertEquals("22h", hourLabel("22:00"))
        assertEquals("6h30", hourLabel("06:30"))
        assertEquals("7h05", hourLabel("07:05"))
        assertEquals("sáng", hourLabel("sáng"))
    }

    @Test
    fun projectionKeepsNorthUpAndPadding() {
        val p = projectToBox(listOf(LatLng(16.0, 108.0), LatLng(16.01, 108.01)))
        assertEquals(0.12f, p[0].first, 1e-4f) // tây nhất -> trái
        assertEquals(0.88f, p[0].second, 1e-4f) // nam nhất -> dưới
        assertEquals(0.88f, p[1].first, 1e-4f)
        assertEquals(0.12f, p[1].second, 1e-4f)
        assertEquals(listOf(0.5f to 0.5f), projectToBox(listOf(me)))
        assertTrue(projectToBox(emptyList()).isEmpty())
    }

    @Test
    fun nearestSortsByDistanceAndKeepsClosedStores() {
        val far = store(1, 16.0700, 108.2272, 5f)
        val near = store(2, 16.0615, 108.2272, 3f, open = false)
        val ui = buildNearbyStores(listOf(far, near), me, StoreFilter.Nearest)
        assertEquals(listOf(2L, 1L), ui.stores.map { it.id })
        assertEquals(56, ui.stores[0].distanceMeters)
        assertTrue(ui.me != null)
    }

    @Test
    fun topRatedBreaksTiesByCount() {
        val a = store(1, 16.0, 108.0, 4.5f, count = 3)
        val b = store(2, 16.0, 108.0, 4.5f, count = 300)
        val c = store(3, 16.0, 108.0, 4.8f, count = 1)
        assertEquals(listOf(3L, 2L, 1L), buildNearbyStores(listOf(a, b, c), null, StoreFilter.TopRated).stores.map { it.id })
    }

    @Test
    fun openNowFiltersAndNoLocationFallsBackToRating() {
        val closed = store(1, 16.0, 108.0, 5f, open = false)
        val low = store(2, 16.0, 108.0, 2f)
        val high = store(3, 16.0, 108.0, 4f)
        val ui = buildNearbyStores(listOf(closed, low, high), null, StoreFilter.OpenNow)
        assertEquals(listOf(3L, 2L), ui.stores.map { it.id })
        assertNull(ui.stores[0].distanceMeters)
        assertNull(ui.me)
    }

    @Test
    fun storeCardTakesThreeDistinctDishesAvailableFirst() {
        val menu = listOf(
            MenuItem(1, "Bún bò", false),
            MenuItem(2, "Bánh bèo", true),
            MenuItem(2, "Bánh bèo", true), // cỡ khác cùng món
            MenuItem(3, "Bánh xèo", true),
            MenuItem(4, "Nem lụi", true),
        )
        val card = buildStoreCard(store(9, 16.0, 108.0, 4f), menu, isFavorite = true, isCollected = false) { a, b -> "$a – $b" }
        assertEquals(listOf(2L, 3L, 4L), card.dishes.map { it.foodId })
        assertEquals("6h – 22h", card.openHours)
        assertNull(card.imageUrl)
        assertTrue(card.isFavorite)
    }

    @Test
    fun storeCardMarksSoldOutOnlyWhenEverySizeIsOut() {
        val menu = listOf(
            MenuItem(1, "Bún bò", false),
            MenuItem(1, "Bún bò", true), // còn cỡ khác -> vẫn bán
            MenuItem(2, "Bánh bèo", false),
            MenuItem(2, "Bánh bèo", false), // hết mọi cỡ -> "Tạm hết"
        )
        val card = buildStoreCard(store(9, 16.0, 108.0, 4f), menu, isFavorite = false, isCollected = false) { a, b -> "$a – $b" }
        assertEquals(listOf(1L to true, 2L to false), card.dishes.map { it.foodId to it.available })
    }

    @Test
    fun recommendedRowsKeepServerOrderAndMissingDistance() {
        fun rec(id: Long, distance: Int?, open: Boolean) =
            RecommendedStore(id, "Quán $id", "Địa chỉ $id", 16.0, 108.0, distance, open, 4.5, 12, 0.8, RecommendReason.TopRated)
        val rows = recommendedRows(listOf(rec(22, 1200, true), rec(21, null, true), rec(24, 5000, false)))
        assertEquals(listOf(22L, 21L, 24L), rows.map { it.id }) // không tự xếp lại
        assertEquals(listOf(1200, null, 5000), rows.map { it.distanceMeters }) // null -> thẻ hiện địa chỉ
        assertEquals(listOf(true, true, false), rows.map { it.isOpen })
        assertEquals(4.5f, rows[0].rating, 0f)
        assertEquals(12, rows[0].ratingCount)
        assertEquals("Địa chỉ 21", rows[1].address)
    }

    @Test
    fun soldOutComesLastEvenIfCloserAndHigherRated() {
        val near = store(1, me.latitude, me.longitude, 5f).copy(foodAvailable = false)
        val far = store(2, 16.0, 108.0, 3f).copy(foodAvailable = true)
        for (filter in StoreFilter.entries) {
            val result = buildNearbyStores(listOf(near, far), me, filter, "Phở")
            assertEquals(listOf(2L, 1L), result.stores.map { it.id })
            assertEquals(listOf(false, true), result.stores.map { it.soldOut })
        }
    }

    @Test
    fun fullMenuRetainsSizesPricesAndIndividualAvailability() {
        val menu = listOf(
            MenuItem(1, "Phở", false, "M", "35990"),
            MenuItem(1, "Phở", true, "L", "39000.00"),
            MenuItem(2, "Nem", true), MenuItem(3, "Chè", true), MenuItem(4, "Kem", true),
        )
        val card = buildStoreCard(store(9, 16.0, 108.0, 4f), menu, false, true, mapOf("M" to "Vừa")) { _, _ -> "" }
        assertEquals(3, card.dishes.size)
        assertEquals(5, card.menu.size)
        assertEquals(listOf("Vừa", "L"), card.menu.take(2).map { it.size })
        assertEquals(menu.map { it.price }, card.menu.map { it.price })
        assertEquals(menu.map { it.isAvailable }, card.menu.map { it.dish.available })
        assertTrue(card.dishes.first { it.foodId == 1L }.available)
    }
}
