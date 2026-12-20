package com.pbl4.food.v2.data

import android.app.LocaleManager
import android.content.Context
import androidx.core.content.edit
import android.content.res.Resources
import android.os.Build
import android.os.LocaleList
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import java.util.Locale

data class LanguageState(val selection: String = AppLanguage.SYSTEM, val tag: String = "vi")

/** One app-wide preference. An unset preference follows the device, including languages beyond VI/EN/JA. */
object AppLanguage {
    const val SYSTEM = "system"
    val supported = listOf("vi", "en", "ja")
    private val mutableState = MutableStateFlow(LanguageState())
    val state = mutableState.asStateFlow()

    fun init(context: Context) = refresh(context)

    fun current(context: Context): String = resolveLanguage(selection(context), systemTag(context))

    fun selection(context: Context): String {
        if (Build.VERSION.SDK_INT >= 33) {
            context.getSystemService(LocaleManager::class.java)?.let { manager ->
                return if (manager.applicationLocales.isEmpty) SYSTEM else manager.applicationLocales[0].toLanguageTag()
            }
        }
        return preferences(context).getString("selection", SYSTEM) ?: SYSTEM
    }

    fun refresh(context: Context) {
        val selected = selection(context)
        mutableState.value = LanguageState(selected, resolveLanguage(selected, systemTag(context)))
    }

    /**
     * Mã gửi server trong header `Accept-Language` (HOP-DONG-DA-NGON-NGU mục 4.1, 6): theo ngôn ngữ app, ngoài 3 thứ tiếng
     * thì "vi" (app dịch máy phần còn lại). Chọn riêng cho app thì lấy từ [state] (máy < Android 13 không đổi Locale của
     * tiến trình); theo hệ thống thì đọc Locale mặc định, nên tầng gọi mạng không cần Context.
     */
    fun requestCode(): String {
        val s = mutableState.value
        val tag = if (s.selection == SYSTEM) Locale.getDefault().toLanguageTag() else s.tag
        return Locale.forLanguageTag(tag).language.takeIf { it in supported } ?: "vi"
    }

    /** Works in-app on every supported Android version; never opens the device language settings. */
    fun set(context: Context, code: String): Boolean {
        val selected = if (code == SYSTEM) SYSTEM else normalizedLanguageTag(code)
        preferences(context).edit { putString("selection", selected) }
        mutableState.value = LanguageState(selected, resolveLanguage(selected, systemTag(context)))
        if (Build.VERSION.SDK_INT >= 33) {
            context.getSystemService(LocaleManager::class.java)?.applicationLocales =
                if (selected == SYSTEM) LocaleList.getEmptyLocaleList() else LocaleList.forLanguageTags(selected)
        }
        return true
    }

    private fun preferences(context: Context) = context.applicationContext.getSharedPreferences("app_language", Context.MODE_PRIVATE)

    private fun systemTag(context: Context): String {
        val locales = if (Build.VERSION.SDK_INT >= 33) {
            context.getSystemService(LocaleManager::class.java)?.systemLocales
        } else null
        return (locales ?: Resources.getSystem().configuration.locales).let {
            if (it.isEmpty) Locale.getDefault().toLanguageTag() else it[0].toLanguageTag()
        }
    }
}
