package com.pbl4.food.v2.ui.search

import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/** Trang 16: nhóm đang lọc rỗng thì ra màn Không tìm thấy thay vì vùng trắng (MOB-EXP-019). */
class SearchUiStateTest {
    private val food = listOf(SearchFood(2, "Bún bò Huế"))
    private val store = listOf(SearchStore(1, "Quán A", null, "1 Lê Lợi"))

    @Test
    fun storesFilterWithOnlyFoodsIsNothingShown() {
        assertTrue(SearchUiState("bun_bo_hue", showFoods = false, foods = food, searched = true).nothingShown)
        assertTrue(SearchUiState("x", showStores = false, stores = store, searched = true).nothingShown)
    }

    @Test
    fun visibleGroupWithItemsIsShown() {
        assertFalse(SearchUiState("bun_bo_hue", foods = food, searched = true).nothingShown)
        assertFalse(SearchUiState("x", showFoods = false, stores = store, searched = true).nothingShown)
    }

    @Test
    fun bothEmptyOnlyAfterSearch() {
        assertTrue(SearchUiState("abc", searched = true).nothingShown)
        assertFalse(SearchUiState("ab").nothingShown)
    }
}
