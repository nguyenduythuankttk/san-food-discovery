package com.pbl4.food.v2.ui.along

import com.pbl4.food.v2.R
import com.pbl4.food.v2.data.AddressHit
import com.pbl4.food.v2.data.AlongQuery
import com.pbl4.food.v2.data.AlongRoute
import com.pbl4.food.v2.data.AlongStore
import com.pbl4.food.v2.data.FoodBrief
import com.pbl4.food.v2.data.FoodTopic
import com.pbl4.food.v2.data.LatLng
import com.pbl4.food.v2.data.alongBody
import com.pbl4.food.v2.data.rideMinutes
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

/**
 * Quán dọc đường: đổi chỗ và món gõ tay ra kết quả tra được, chưa rõ thì hỏi lại, đủ điểm đi và điểm đến mới gọi server.
 * Hàm đọc JSON (parseAlongRoute) không test được ở đây: unit test JVM chỉ có org.json rỗng của Android.
 */
class AlongRouteTest {
    private val here = LatLng(16.0738, 108.1499)
    private val bridge = AddressHit("Cầu Rồng, Đà Nẵng", LatLng(16.0612, 108.2270))
    private val hue = AddressHit("Cầu Rồng, Huế", LatLng(16.46, 107.59))
    private val pho = FoodBrief(7, "Phở", "pho")
    private val phoCuon = FoodBrief(40, "Phở cuốn", "pho_cuon")
    private val answer = AlongRoute(straight = false, distanceM = 9_100, durationS = 1_201, stores = emptyList())
    private val asked = mutableListOf<AlongQuery>()
    private val lookedUp = mutableListOf<String>()

    private fun find(
        s: AlongUiState,
        places: List<AddressHit> = listOf(bridge),
        dishes: List<FoodBrief> = listOf(pho),
        me: LatLng? = here,
    ) = runBlocking {
        findAlong(
            s.copy(loading = true),
            address = { lookedUp += it; places }, dish = { lookedUp += it; dishes }, here = { me }, route = { asked += it; answer },
        )
    }

    @Test
    fun goesFromHereToTheTypedPlace() {
        val s = find(AlongUiState(to = Lookup(" cầu rồng ")))
        assertEquals(listOf("cầu rồng"), lookedUp)
        assertEquals(listOf(AlongQuery(here, bridge.location, null, null, 300, false)), asked)
        assertEquals(answer, s.result)
        assertEquals(bridge, s.to.picked)
        assertEquals(false, s.loading)
    }

    @Test
    fun destinationIsRequired() {
        val s = find(AlongUiState())
        assertEquals(R.string.along_to_required, s.to.errorRes)
        assertEquals(false, s.loading)
        assertEquals(emptyList<AlongQuery>(), asked)
    }

    @Test
    fun severalPlacesAskTheUserFirst() {
        val s = find(AlongUiState(to = Lookup("cầu rồng")), places = listOf(bridge, hue))
        assertEquals(listOf(bridge, hue), s.to.options)
        assertNull(s.to.picked)
        assertNull(s.result)
        assertEquals(emptyList<AlongQuery>(), asked)
    }

    @Test
    fun pickedPlacesAreNotLookedUpAgain() {
        val s = find(AlongUiState(from = Lookup(hue.label, hue), to = Lookup(bridge.label, bridge), radiusM = 500, openNow = true, topic = FoodTopic.Snacks))
        assertEquals(emptyList<String>(), lookedUp)
        assertEquals(listOf(AlongQuery(hue.location, bridge.location, FoodTopic.Snacks, null, 500, true)), asked)
        assertEquals(answer, s.result)
    }

    @Test
    fun unknownPlaceIsReportedOnItsField() {
        val s = find(AlongUiState(from = Lookup("đâu đó"), to = Lookup(bridge.label, bridge)), places = emptyList())
        assertEquals(R.string.along_address_not_found, s.from.errorRes)
        assertNull(s.to.errorRes)
        assertEquals(emptyList<AlongQuery>(), asked)
    }

    @Test
    fun withoutLocationAsksWhereToStart() {
        val s = find(AlongUiState(to = Lookup(bridge.label, bridge)), me = null)
        assertEquals(R.string.along_here_missing, s.from.errorRes)
        assertEquals(emptyList<AlongQuery>(), asked)
    }

    @Test
    fun typedDishNarrowsTheSearch() {
        val s = find(AlongUiState(to = Lookup(bridge.label, bridge), food = Lookup("pho")))
        assertEquals(pho, s.food.picked)
        assertEquals(7L, asked.single().foodId)
    }

    @Test
    fun severalDishesAskUnlessOneIsExactlyWhatWasTyped() {
        val to = Lookup(bridge.label, bridge)
        assertEquals(listOf(pho, phoCuon), find(AlongUiState(to = to, food = Lookup("ph")), dishes = listOf(pho, phoCuon)).food.options)
        assertEquals(emptyList<AlongQuery>(), asked)
        assertEquals(pho, find(AlongUiState(to = to, food = Lookup("pho")), dishes = listOf(phoCuon, pho)).food.picked)
        assertEquals(R.string.along_food_not_found, find(AlongUiState(to = to, food = Lookup("pizza")), dishes = emptyList()).food.errorRes)
    }

    @Test
    fun typingAgainDropsThePick() {
        assertEquals(Lookup<AddressHit>("Cầu"), Lookup(bridge.label, bridge).typed("Cầu"))
    }

    @Test
    fun bodySendsOnlyChosenFilters() {
        val from = mapOf("lat" to 16.0738, "lng" to 108.1499)
        val to = mapOf("lat" to 16.0612, "lng" to 108.2270)
        assertEquals(
            mapOf("from" to from, "to" to to, "radius_m" to 300, "open_now" to false),
            alongBody(AlongQuery(here, bridge.location, null, null, 300, false)),
        )
        assertEquals(
            mapOf("from" to from, "to" to to, "radius_m" to 1000, "open_now" to true, "topic" to "bun_pho_mi", "food_id" to 7L),
            alongBody(AlongQuery(here, bridge.location, FoodTopic.Noodles, 7, 1000, true)),
        )
    }

    @Test
    fun tellsHowManyStoresWereCutFromTheList() {
        val shown = listOf(AlongStore(1, "Mì Quảng Bà Mua", true, 1_840, 122, emptyList()))
        assertEquals(46, answer.copy(stores = shown, total = 47).hidden)
        assertEquals(0, answer.copy(stores = shown, total = 1).hidden)
        assertEquals(0, answer.copy(stores = shown, total = 0).hidden) // server không gửi total
    }

    @Test
    fun rideTimeRoundsUpToWholeMinutes() {
        assertEquals(21, rideMinutes(1_201))
        assertEquals(20, rideMinutes(1_200))
        assertEquals(1, rideMinutes(5))
    }
}
