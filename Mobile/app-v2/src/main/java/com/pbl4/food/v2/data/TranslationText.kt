package com.pbl4.food.v2.data

import java.util.Locale

fun normalizedLanguageTag(tag: String): String = Locale.forLanguageTag(tag.replace('_', '-')).toLanguageTag()
    .takeUnless { it == "und" } ?: "vi"

fun resolveLanguage(selection: String, systemTag: String): String =
    normalizedLanguageTag(if (selection == "system") systemTag else selection)

/** Tên hiển thị: "vi-VN" / "en-US" về "vi" / "en" (3 thứ tiếng có tên sẵn, không kèm vùng); thẻ khác giữ nguyên. */
fun displayLanguageKey(tag: String): String = Locale.forLanguageTag(tag).language.takeIf { it in AppLanguage.supported } ?: tag

data class TranslationKey(val source: String, val target: String, val text: String)

/**
 * Câu [prepared] lấy theo ngôn ngữ [target] vẫn là bản chép tiếng Việt, nên phải dịch máy?
 * - Ngôn ngữ không có values-<lang> riêng (ngoài vi/en/ja): Android lùi về values/ tiếng Việt, luôn dịch máy như trước.
 * - en/ja: câu giống mà không có chữ Việt có dấu ("Email", "Check-in", "%1$d m") là cố ý giống trong ui.tsv: dùng luôn,
 *   giao diện chạy không cần mạng.
 * ponytail: câu Việt không dấu còn trống ô en/ja ("Trong 5 km") sẽ hiện tiếng Việt tới khi điền ui.tsv, và câu cố ý
 * giống có dấu ("Phở") vẫn đi dịch máy. Cần đúng tuyệt đối thì cho i18n_build.py sinh danh sách ô en/ja trống.
 */
fun isVietnameseCopy(prepared: String, source: String, target: String): Boolean = prepared == source &&
    (hasVietnameseLetters(source) || Locale.forLanguageTag(target).language !in AppLanguage.supported)

/** đ/Đ, hoặc dấu mũ, móc, thanh (tách NFD ra dấu kết hợp U+0300..U+036F). */
fun hasVietnameseLetters(text: String): Boolean =
    java.text.Normalizer.normalize(text, java.text.Normalizer.Form.NFD).any { it == 'đ' || it == 'Đ' || it in '̀'..'ͯ' }

/** Protect placeholders BEFORE sending text: interpolated emails/keys never leave the app. */
class TranslationTemplate(val original: String) {
    // No space flag: user text like "50% hôm nay" must not lose the "h" to a "% h" placeholder (no app string uses it).
    // ponytail: "%" glued to a letter in user text ("100%ngon") still counts as a placeholder; protect only
    // string-resource templates if that shows up.
    private val placeholders = Regex("%(?:\\d+\\$)?[-#+0,(<]*\\d*(?:\\.\\d+)?(?:[tT][a-zA-Z]|[a-zA-Z%])")
    private val values = mutableListOf<String>()
    val protectedText: String = placeholders.replace(original) {
        val token = "ZXQPH${values.size}QXZ"
        values += it.value
        token
    }

    fun restore(translated: String): String? {
        // Implicit or relative argument indices depend on order, even when both placeholders are "%s".
        // Explicit positions (%1$s, %2$d) can safely move to match the target language's grammar.
        val requiresOriginalOrder = values.any { value ->
            '<' in value || (!Regex("^%\\d+\\$").containsMatchIn(value) && !value.endsWith('%') && value != "%n")
        }
        if (requiresOriginalOrder) {
            val markers = Regex("ZXQPH\\d+QXZ").findAll(translated).map { it.value }.toList()
            if (markers != values.indices.map { "ZXQPH${it}QXZ" }) return null
        }
        var result = translated
        values.forEachIndexed { index, value ->
            val token = "ZXQPH${index}QXZ"
            if (Regex(Regex.escape(token)).findAll(result).count() != 1) return null
            result = result.replace(token, value)
        }
        if (Regex("ZXQPH\\d+QXZ").containsMatchIn(result)) return null
        // Reject provider damage instead of crashing String.format or substituting the wrong value.
        if (placeholders.findAll(result).map { it.value }.toList().sorted() != values.sorted()) return null
        return result.takeIf { it.isNotBlank() }
    }
}

fun needsTranslation(text: String, source: String, target: String): Boolean =
    Locale.forLanguageTag(source).language != Locale.forLanguageTag(target).language && text.any { it.isLetter() }

/** Bound API payloads without splitting Unicode code points; preserve the original whitespace. */
internal fun splitTranslationText(text: String, maxBytes: Int = 4_000): List<String> {
    if (text.toByteArray(Charsets.UTF_8).size <= maxBytes) return listOf(text)
    val chunks = mutableListOf<String>()
    var start = 0
    while (start < text.length) {
        var end = start
        var bytes = 0
        var boundary = start
        while (end < text.length) {
            val codePoint = text.codePointAt(end)
            val length = Character.charCount(codePoint)
            val size = String(Character.toChars(codePoint)).toByteArray(Charsets.UTF_8).size
            if (bytes + size > maxBytes) break
            bytes += size
            end += length
            if (Character.isWhitespace(codePoint)) boundary = end
        }
        if (end < text.length && boundary > start) end = boundary
        if (end == start) end = start + Character.charCount(text.codePointAt(start))
        chunks += text.substring(start, end)
        start = end
    }
    return chunks
}
