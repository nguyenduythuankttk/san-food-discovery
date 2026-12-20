package com.pbl4.food.v2.ui.i18n

import android.content.Context
import android.content.res.Configuration
import android.content.res.Resources
import android.text.TextUtils
import android.view.View
import android.widget.Toast
import androidx.annotation.PluralsRes
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalInspectionMode
import androidx.compose.ui.platform.LocalLayoutDirection
import androidx.compose.ui.unit.LayoutDirection
import com.pbl4.food.v2.R
import com.pbl4.food.v2.data.AppGraph
import com.pbl4.food.v2.data.AppLanguage
import com.pbl4.food.v2.data.LanguageState
import com.pbl4.food.v2.data.TranslationKey
import com.pbl4.food.v2.data.isVietnameseCopy
import com.pbl4.food.v2.data.needsTranslation
import com.pbl4.food.v2.data.splitTranslationText
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.launch
import kotlinx.coroutines.withTimeoutOrNull
import java.util.Locale

private val LocalLanguage = staticCompositionLocalOf { LanguageState() }
private val LocalTranslationEnabled = staticCompositionLocalOf { false }

/** Keeps the existing navigation/form composition alive while all labels observe the same locale. */
@Composable
fun TranslationProvider(content: @Composable () -> Unit) {
    val language by AppLanguage.state.collectAsState()
    val translations by AppGraph.translations.state.collectAsState()
    val configuration = LocalConfiguration.current
    val locale = remember(language.tag) { Locale.forLanguageTag(language.tag) }
    val localizedConfiguration = remember(configuration, locale) {
        Configuration(configuration).apply { setLocale(locale) }
    }
    LaunchedEffect(language.tag) { AppGraph.translations.activate(language.tag) }
    CompositionLocalProvider(
        LocalLanguage provides language,
        LocalTranslationEnabled provides true,
        LocalConfiguration provides localizedConfiguration,
        LocalLayoutDirection provides if (TextUtils.getLayoutDirectionFromLocale(locale) == View.LAYOUT_DIRECTION_RTL)
            LayoutDirection.Rtl else LayoutDirection.Ltr,
    ) {
        Column(Modifier.fillMaxSize()) {
            Box(Modifier.weight(1f)) {
                content()
                if (translations.pending.any { it.target == language.tag }) {
                    LinearProgressIndicator(Modifier.align(Alignment.TopCenter).statusBarsPadding().fillMaxWidth())
                }
            }
            if (translations.failed.any { it.target == language.tag }) {
                // Always actionable when offline/quota-limited; no source text is marked as a successful translation.
                TextButton(
                    onClick = { AppGraph.translations.retry() },
                    modifier = Modifier.fillMaxWidth().navigationBarsPadding()
                        .background(MaterialTheme.colorScheme.surface),
                ) {
                    Text(when (locale.language) {
                        "vi" -> "Chưa tải được một số bản dịch · Thử lại"
                        "ja" -> "一部の翻訳を読み込めませんでした · 再試行"
                        else -> "Some translations are unavailable · Retry"
                    })
                }
            }
        }
    }
}

@Composable
fun currentAppLanguage(): String = LocalLanguage.current.tag

@Composable
fun languageSelection(): String = LocalLanguage.current.selection

/**
 * Bản dịch sẵn trong values-en/ja (sinh từ i18n/ui.tsv) đi trước: không cần mạng, đúng nghĩa ("Đăng nhập" là "Log in",
 * dịch máy ra "Logging in"). Chỉ câu values-* còn chép y tiếng Việt (ô en/ja trống), hoặc ngôn ngữ ngoài 3 thứ tiếng,
 * mới dịch máy cả câu. Tham số luôn điền tại máy, sau khi đã có câu.
 */
@Composable
fun stringResource(id: Int, vararg formatArgs: Any): String {
    val resources = rememberResources("vi")
    val source = resources.getString(id)
    val name = resources.getResourceEntryName(id)
    val target = currentAppLanguage()
    val prepared = rememberResources(target).getString(id)
    val template = if (isFixedLabel(name)) source else translatedLabel(source, prepared, target)
    return formatLabel(source, template, target, formatArgs)
}

/** /sizes trả tên tiếng Việt. Chỉ thay nhãn hiển thị, giữ mã gửi lên API và tên cỡ riêng của quán. */
@Composable
internal fun menuSizeNames(serverNames: Map<String, String>): Map<String, String> = serverNames + mapOf(
    "S" to stringResource(R.string.menu_size_small),
    "M" to stringResource(R.string.menu_size_medium),
    "L" to stringResource(R.string.menu_size_large),
)

/** Cùng ngôn ngữ với stringResource, kể cả khi máy trước Android 13 dùng lựa chọn riêng của SAN. */
@Composable
fun pluralStringResource(@PluralsRes id: Int, quantity: Int, vararg formatArgs: Any): String {
    if (!LocalTranslationEnabled.current) {
        return androidx.compose.ui.res.pluralStringResource(id, quantity, *formatArgs)
    }
    val target = currentAppLanguage()
    val source = rememberResources("vi").getQuantityString(id, quantity)
    val prepared = rememberResources(target).getQuantityString(id, quantity)
    return formatLabel(source, translatedLabel(source, prepared, target), target, formatArgs)
}

@Composable
private fun translatedLabel(source: String, prepared: String, target: String): String =
    if (isVietnameseCopy(prepared, source, target)) translatedText(source) else prepared

private fun formatLabel(source: String, template: String, target: String, formatArgs: Array<out Any>): String {
    return if (formatArgs.isEmpty()) template else {
        val locale = Locale.forLanguageTag(target)
        runCatching { String.format(locale, template, *formatArgs) }
            .getOrElse { String.format(locale, source, *formatArgs) }
    }
}

/** Use on public display copy only, never text fields, usernames, emails, addresses or credentials. */
@Composable
fun translatedText(text: String, sourceLanguage: String = "vi"): String {
    val target = currentAppLanguage()
    if (!LocalTranslationEnabled.current || LocalInspectionMode.current || !needsTranslation(text, sourceLanguage, target)) return text
    val repository = AppGraph.translations
    val state by repository.state.collectAsState()
    val keys = remember(text, sourceLanguage, target) {
        splitTranslationText(text).map { TranslationKey(sourceLanguage, target, it) }
    }
    // Seeded from the cache while composing, so a cached label never flashes the source text first.
    // Also keeps visible labels stable if the shared bounded memory cache evicts an older entry.
    val displayed = remember(keys) {
        mutableMapOf<TranslationKey, String>().apply { keys.forEach { key -> repository.cached(key)?.let { put(key, it) } } }
    }
    LaunchedEffect(keys) { keys.forEach(repository::request) }
    return keys.joinToString("") { key ->
        (state.values[key]?.also { displayed[key] = it } ?: displayed[key])?.let { value ->
            // Providers may trim whitespace separating chunks. Keep original boundaries.
            key.text.takeWhile(Char::isWhitespace) + value.trim() + key.text.takeLastWhile(Char::isWhitespace)
        } ?: key.text
    }
}

/** Untranslated Vietnamese source text, e.g. a query the Vietnamese catalog must match. */
@Composable
fun sourceString(id: Int): String = rememberResources("vi").getString(id)

/** Keyed on the configuration, so a configuration change is picked up. */
@Composable
private fun rememberResources(tag: String): Resources {
    val context = LocalContext.current
    val config = LocalConfiguration.current
    return remember(context, config, tag) { localeResources(context, tag) }
}

private fun localeResources(context: Context, tag: String): Resources = context.createConfigurationContext(
    Configuration(context.resources.configuration).apply { setLocale(Locale.forLanguageTag(tag)) },
).resources

// Language and brand names stay as written ("Google" must not become "グーグル").
// list_separator is not fixed any more: values-ja has "、", and ", " has no letter, so it is never machine-translated.
private fun isFixedLabel(name: String) = name == "app_name" || name in setOf("lang_vi", "lang_en", "lang_ja", "login_google") ||
    name.startsWith("lang_short_") || name.startsWith("showcase_sample_")

private val toastScope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)
fun localizedToast(context: Context, id: Int, long: Boolean = false) {
    val application = context.applicationContext
    toastScope.launch {
        val source = localeResources(application, "vi").getString(id)
        val target = AppLanguage.current(application)
        val prepared = localeResources(application, target).getString(id) // như stringResource: bản dịch sẵn đi trước
        val copy = isVietnameseCopy(prepared, source, target)
        val repository = AppGraph.translations
        val key = TranslationKey("vi", target, source)
        if (copy && needsTranslation(source, "vi", target)) {
            repository.request(key)
            withTimeoutOrNull(2_000) { repository.state.first { key in it.values || key in it.failed } }
        }
        // A rapid language switch must not show a toast translated for the previous language.
        // (A prepared string never waits, so its language cannot change before it shows.)
        val latest = key.copy(target = AppLanguage.current(application))
        val text = if (!copy) prepared else repository.state.value.values[latest] ?: source
        Toast.makeText(application, text, if (long) Toast.LENGTH_LONG else Toast.LENGTH_SHORT).show()
    }
}
