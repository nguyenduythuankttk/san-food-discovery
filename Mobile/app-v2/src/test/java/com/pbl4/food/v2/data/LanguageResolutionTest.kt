package com.pbl4.food.v2.data

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class LanguageResolutionTest {
    @Test
    fun systemDefaultPreservesDeviceLanguageAndRegionOutsideTheThreeShortcuts() {
        assertEquals("de-DE", resolveLanguage("system", "de-DE"))
        assertEquals("zh-Hant-TW", resolveLanguage("system", "zh-Hant-TW"))
        assertEquals("ar-EG", resolveLanguage("system", "ar-EG"))
    }

    @Test
    fun explicitSelectionOverridesDeviceAndReturningToSystemFollowsDeviceAgain() {
        assertEquals("ja", resolveLanguage("ja", "en-US"))
        assertEquals("pt-BR", resolveLanguage("pt_BR", "vi-VN"))
        assertEquals("en-US", resolveLanguage("system", "en-US"))
        assertEquals("fr-CA", resolveLanguage("system", "fr-CA"))
    }

    @Test
    fun displayKeyDropsRegionOnlyForTheThreeNamedLanguages() {
        assertEquals("vi", displayLanguageKey("vi-VN")) // chip "Ngôn ngữ hệ thống (Tiếng Việt)", không "(Tiếng Việt (Việt Nam))"
        assertEquals("en", displayLanguageKey("en-US"))
        assertEquals("ja", displayLanguageKey("ja"))
        assertEquals("system", displayLanguageKey("system"))
        assertEquals("de-DE", displayLanguageKey("de-DE"))
    }

    @Test
    fun malformedOrEmptyLocaleFallsBackToSourceLanguage() {
        assertEquals("vi", normalizedLanguageTag(""))
        assertEquals("vi", normalizedLanguageTag("???"))
        assertEquals("en-US", normalizedLanguageTag("EN_us"))
    }

    @Test
    fun translationSkipsSameLanguageAndNonLinguisticValues() {
        assertFalse(needsTranslation("Món ăn", "vi", "vi-VN"))
        assertFalse(needsTranslation("Food", "en-US", "en-GB"))
        assertFalse(needsTranslation("12:30 · 25% 🍜", "vi", "ja"))
        assertFalse(needsTranslation("", "vi", "en"))
        assertTrue(needsTranslation("Món ăn", "vi", "de-DE"))
        assertTrue(needsTranslation("料理", "ja", "en-US"))
    }
}
