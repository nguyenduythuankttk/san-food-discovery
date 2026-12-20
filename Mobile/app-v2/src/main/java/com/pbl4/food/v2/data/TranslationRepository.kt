package com.pbl4.food.v2.data

import android.content.Context
import androidx.core.content.edit
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import org.json.JSONArray
import org.json.JSONObject
import java.security.MessageDigest

/** API responses, never TSV/dictionaries. A key includes source text, source language and target locale. */
data class TranslationState(
    val values: Map<TranslationKey, String> = emptyMap(),
    val pending: Set<TranslationKey> = emptySet(),
    val failed: Set<TranslationKey> = emptySet(),
)

/** Storage and transport are injected so queue, retry and cache behavior can be tested on the JVM. */
internal interface TranslationCache {
    fun get(key: TranslationKey): String?
    fun putAll(values: Map<TranslationKey, String>)
}

class TranslationRepository internal constructor(
    private val cache: TranslationCache,
    private val transport: suspend (source: String, target: String, texts: List<String>) -> List<String?>?,
    private val scope: CoroutineScope,
) {
    constructor(context: Context, http: HttpClient) : this(
        cache = PreferencesTranslationCache(context),
        transport = { source, target, texts ->
            val response = http.call("POST", "/translations", JSONObject()
                .put("source", source).put("target", target).put("texts", JSONArray(texts))) as? JSONObject
            response?.optJSONArray("translations")?.let { results ->
                (0 until results.length()).map { index -> results.opt(index) as? String }
            }
        },
        scope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate),
    )
    private val mutableState = MutableStateFlow(TranslationState())
    val state = mutableState.asStateFlow()
    private val queue = linkedSetOf<TranslationKey>()
    private var worker: Job? = null
    private var activeTarget = "vi"

    fun activate(target: String) {
        activeTarget = target
        // Drop queued work for abandoned selections; an in-flight result can only populate its own key.
        val abandoned = queue.filter { it.target != target }.toSet()
        queue.removeAll(abandoned)
        mutableState.value = state.value.copy(pending = state.value.pending - abandoned)
    }

    /** Read-only lookup for the first frame: a cached label is shown before [request] runs. */
    fun cached(key: TranslationKey): String? = state.value.values[key] ?: cache.get(key)

    fun request(key: TranslationKey) {
        if (!needsTranslation(key.text, key.source, key.target)) return
        val current = state.value
        if (key in current.values || key in current.pending || key in current.failed) return
        // Template protection can expand an otherwise short source. Isolate an oversized item so it
        // cannot make the backend reject every valid sibling in the same batch.
        if (TranslationTemplate(key.text).protectedText.toByteArray(Charsets.UTF_8).size > MAX_TEXT_BYTES) {
            mutableState.value = current.copy(failed = current.failed + key)
            return
        }
        cache.get(key)?.let { cached ->
            publish(key, cached)
            return
        }
        queue += key
        mutableState.value = current.copy(pending = current.pending + key)
        startWorker()
    }

    fun retry() {
        val failed = state.value.failed.filter { it.target == activeTarget }.toSet()
        mutableState.value = state.value.copy(failed = state.value.failed - failed)
        failed.forEach(::request)
    }

    private fun startWorker() {
        if (worker?.isActive == true) return
        worker = scope.launch {
            delay(80) // Combine strings from the same frame, including accessibility labels.
            while (queue.isNotEmpty()) {
                val first = queue.firstOrNull { it.target == activeTarget } ?: queue.first()
                var byteCount = 0
                val batch = queue.filter { it.target == first.target && it.source == first.source }
                    .takeWhile { key ->
                        byteCount += TranslationTemplate(key.text).protectedText.toByteArray(Charsets.UTF_8).size
                        byteCount <= MAX_BATCH_BYTES
                    }.take(MAX_BATCH_TEXTS)
                if (batch.isEmpty()) {
                    queue.remove(first)
                    mutableState.value = state.value.copy(pending = state.value.pending - first, failed = state.value.failed + first)
                    continue
                }
                queue.removeAll(batch.toSet())
                val templates = batch.map { TranslationTemplate(it.text) }
                val results = try {
                    transport(first.source, first.target, templates.map { it.protectedText })
                } catch (cancelled: CancellationException) {
                    throw cancelled
                } catch (_: Exception) {
                    null
                }
                val successful = linkedMapOf<TranslationKey, String>()
                batch.forEachIndexed { index, key ->
                    val translated = if (results != null && results.size == batch.size) {
                        results[index]?.let { templates[index].restore(it) }
                    } else null
                    if (translated != null) {
                        // Unchanged answers (names, "Google"...) are stored too, otherwise every launch asks again;
                        // the disk cache re-asks them after a week in case a provider improves them.
                        successful[key] = translated
                        publish(key, translated)
                    } else {
                        mutableState.value = state.value.copy(pending = state.value.pending - key, failed = state.value.failed + key)
                    }
                }
                if (successful.isNotEmpty()) cache.putAll(successful)
            }
        }
    }

    private fun publish(key: TranslationKey, value: String) {
        val values = LinkedHashMap(state.value.values).apply {
            put(key, value)
            while (size > MAX_CACHE) remove(keys.first())
        }
        mutableState.value = state.value.copy(values = values, pending = state.value.pending - key, failed = state.value.failed - key)
    }

    companion object {
        internal const val MAX_CACHE = 2_000
        private const val MAX_TEXT_BYTES = 6_000
        private const val MAX_BATCH_BYTES = 24_000
        private const val MAX_BATCH_TEXTS = 12
    }
}

private class PreferencesTranslationCache(context: Context) : TranslationCache {
    // v2 (23/11): bỏ bản dịch MyMemory cũ đã lưu vĩnh viễn (vd "Enter new management password again."), dịch lại bằng Google.
    // ponytail: đổi tên là cách xoá cache duy nhất; bản dịch dự phòng xấu về sau vẫn bị lưu, thêm hạn dùng nếu còn gặp.
    private val preferences = context.applicationContext.run {
        deleteSharedPreferences("translations_v1")
        getSharedPreferences("translations_v2", Context.MODE_PRIVATE)
    }

    override fun get(key: TranslationKey): String? {
        val id = cacheId(key)
        preferences.getString(id, null)?.let { return it }
        // A same-as-source answer is stored as its date only and reused for a week.
        val day = preferences.getLong(UNCHANGED + id, -1)
        return key.text.takeIf { day >= 0 && today() - day < UNCHANGED_DAYS }
    }

    override fun putAll(values: Map<TranslationKey, String>) {
        val stored = preferences.all.keys
        preferences.edit {
            // Bound disk storage without a cliff: drop a random quarter instead of the whole cache.
            if (stored.size + values.size > TranslationRepository.MAX_CACHE) {
                val count = stored.size + values.size - TranslationRepository.MAX_CACHE * 3 / 4
                stored.shuffled().take(count).forEach { remove(it) }
            }
            values.forEach { (key, value) ->
                val id = cacheId(key)
                if (value == key.text) putLong(UNCHANGED + id, today()) else putString(id, value)
            }
        }
    }

    private fun today() = System.currentTimeMillis() / 86_400_000

    private fun cacheId(key: TranslationKey): String = MessageDigest.getInstance("SHA-256")
        .digest("${key.source}\u0000${key.target}\u0000${key.text}".toByteArray(Charsets.UTF_8))
        .joinToString("") { "%02x".format(it) }

    private companion object {
        const val UNCHANGED = "=" // key prefix; translation ids are hex, so they never collide
        const val UNCHANGED_DAYS = 7
    }
}
