package com.pbl4.food.v2.ui.detail

import com.pbl4.food.v2.R
import java.io.File
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotEquals
import org.junit.Test

class IngredientIconsTest {
    @Test
    fun everyCatalogIngredientHasAnIllustration() {
        val rows = File("../../i18n/foods.tsv").readLines()
        val column = rows.first().split('\t').indexOf("ingredients")
        val missing = rows.drop(1).filter { it.isNotBlank() }
            .flatMap { it.split('\t')[column].split(';') }
            .map { it.trim() }.filter { it.isNotEmpty() }.distinct()
            .filter { ingredientRes(it) == R.drawable.ing_other }
        assertEquals(emptyList<String>(), missing)
    }

    @Test
    fun phoUsesTheSameEightIllustrationsInAllThreeLanguages() {
        val expected = listOf(
            R.drawable.ing_banh_pho, R.drawable.ing_xuong_bo, R.drawable.ing_que, R.drawable.ing_hoi,
            R.drawable.ing_gung, R.drawable.ing_thit_bo, R.drawable.ing_hanh_la, R.drawable.ing_rau_thom,
        )
        for (names in listOf(
            "bánh phở;xương bò;quế;hồi;gừng nướng;thịt bò;hành;rau thơm",
            "flat rice noodles;beef bones;cinnamon;star anise;charred ginger;beef;scallions;fresh herbs",
            "平たい米麺;牛骨;シナモン;八角;焼きショウガ;牛肉;ネギ;香草",
        )) {
            assertEquals(expected, names.split(';').map(::ingredientRes))
        }
    }

    @Test
    fun matchingDoesNotDependOnTranslationOrderOrLatinSpelling() {
        assertEquals(R.drawable.ing_tom, ingredientRes(" Shrimp "))
        assertEquals(R.drawable.ing_dau_phong, ingredientRes("dau phong"))
        assertEquals(R.drawable.ing_gung, ingredientRes("焼きｼｮｳｶﾞ"))
        assertNotEquals(ingredientRes("エビ"), ingredientRes("カニ"))
        assertEquals(R.drawable.ing_other, ingredientRes("成分未登録"))
        assertEquals(R.drawable.ing_other, ingredientRes(""))
    }
}
