package com.pbl4.food.v2.ui.reviews

import android.content.Context
import android.net.Uri
import androidx.activity.compose.BackHandler
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.PickVisualMediaRequest
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.platform.LocalContext
import androidx.lifecycle.ViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewModelScope
import androidx.lifecycle.viewmodel.compose.viewModel
import com.pbl4.food.v2.R
import com.pbl4.food.v2.data.ApiException
import com.pbl4.food.v2.data.AppGraph
import com.pbl4.food.v2.data.ErrorMessages
import com.pbl4.food.v2.data.Review
import com.pbl4.food.v2.data.ReviewPage
import com.pbl4.food.v2.data.ReviewRepository
import com.pbl4.food.v2.data.ReviewTarget
import com.pbl4.food.v2.data.mergeReviews
import com.pbl4.food.v2.data.withMine
import com.pbl4.food.v2.ui.app.readJpeg
import com.pbl4.food.v2.ui.app.toast
import com.pbl4.food.v2.ui.common.StatusScreen
import com.pbl4.food.v2.ui.i18n.stringResource
import kotlinx.coroutines.async
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

/**
 * Trạng thái màn Đánh giá. [first] = trang đầu (điểm trung bình, số đánh giá theo sao, [ReviewPage.mine]); null = chưa tải
 * được. [others] = đánh giá của người khác đã tải qua [pages] trang. [draft] = màn Viết đánh giá khi [editorOpen];
 * [decoding] = số lần chọn ảnh còn đang đọc (nút Gửi chờ). [confirmDelete] = hộp "Xoá đánh giá?" đang mở; [deleting] = đang
 * xoá (hộp giữ vòng xoay). [messageRes] = câu báo bằng toast (đã gửi / đã lưu / đã xoá / lỗi xoá).
 */
data class ReviewsLoad(
    val loading: Boolean = true,
    val errorRes: Int? = null,
    val first: ReviewPage? = null,
    val others: List<Review> = emptyList(),
    val pages: Int = 0,
    val loadingMore: Boolean = false,
    val moreFailed: Boolean = false,
    val canWrite: Boolean = true,
    val editorOpen: Boolean = false,
    val draft: ReviewDraft = ReviewDraft(),
    val decoding: Int = 0,
    val sending: Boolean = false,
    val writeErrorRes: Int? = null,
    val confirmDelete: Boolean = false,
    val deleting: Boolean = false,
    val messageRes: Int? = null,
) {
    val hasMore: Boolean get() = first != null && pages * ReviewRepository.PAGE_SIZE < first.total
}

class ReviewsViewModel : ViewModel() {
    private val _state = MutableStateFlow(ReviewsLoad())
    val state: StateFlow<ReviewsLoad> = _state.asStateFlow()
    private var target = ReviewTarget.Store
    private var id = 0L
    private var loaded = false

    /** Tài khoản của dữ liệu đang giữ: đăng xuất rồi vào tài khoản khác thì không hiện "Của bạn" của người trước. */
    private var loadedFor: String? = null

    /**
     * "Vé" của lần đọc trang đầu mới nhất: mỗi lần đọc trang đầu lấy 1 vé, về muộn mà đã có vé mới hơn thì bỏ (vd lần đọc
     * ngầm lúc vào màn về sau khi vừa xoá: không đưa đánh giá đã xoá trở lại). Trang sau đang tải dở cũng bỏ khi có vé mới.
     */
    private var generation = 0

    /** Mỗi lần mở màn viết: ảnh chọn ở lần mở trước mà đọc xong muộn thì bỏ, không lọt vào nháp mới. */
    private var editorSession = 0

    /** Mỗi lần vào màn: bỏ màn viết / hộp xoá / câu báo còn sót của lần trước (ViewModel sống theo Activity). Đang gửi / xoá thì để yên. */
    fun enter() = _state.update {
        if (it.sending || it.deleting) it else it.copy(editorOpen = false, writeErrorRes = null, confirmDelete = false, messageRes = null)
    }

    fun load(target: ReviewTarget, id: Long, force: Boolean = false) {
        this.target = target
        this.id = id
        val user = AppGraph.auth.currentUserId()
        // vào lại màn cùng tài khoản: giữ danh sách đang hiện, đọc lại trang đầu ngầm
        val silent = loaded && !force && _state.value.first != null && user == loadedFor
        loaded = true
        loadedFor = user
        if (!silent) _state.value = ReviewsLoad(loading = true)
        val ticket = ++generation
        viewModelScope.launch {
            try {
                val canWrite = async { canWrite(target, id) }
                val first = AppGraph.reviews.page(target, id)
                val writable = canWrite.await() // trước khi hiện danh sách: nút "Viết đánh giá" không chớp với chủ quán
                if (ticket != generation) return@launch
                _state.update { it.copy(canWrite = writable) }
                showFirst(first)
            } catch (e: Exception) {
                if (silent || ticket != generation) return@launch // lỗi mạng lúc đọc lại: giữ danh sách cũ
                loaded = false
                _state.update { it.copy(loading = false, errorRes = ErrorMessages.of(e)) }
            }
        }
    }

    /** Chủ quán không tự đánh giá quán của mình (server trả 403): ẩn nút viết. Lỗi mạng thì vẫn cho viết, server chặn sau. */
    private suspend fun canWrite(target: ReviewTarget, id: Long): Boolean =
        target != ReviewTarget.Store || AppGraph.auth.currentRole() != "seller" ||
            runCatching { AppGraph.seller.myStore().store?.id != id }.getOrDefault(true)

    private fun showFirst(first: ReviewPage) = _state.update {
        it.copy(
            loading = false, errorRes = null, first = first, pages = 1, loadingMore = false, moreFailed = false,
            others = mergeReviews(emptyList(), first.items, first.mine?.id),
        )
    }

    /** Đọc lại trang đầu ngầm (sau khi gửi / sửa / xoá, màn đã đổi tại máy). Lỗi mạng hoặc có lần đọc mới hơn thì thôi. */
    private fun refresh() {
        val ticket = ++generation
        viewModelScope.launch {
            val page = runCatching { AppGraph.reviews.page(target, id) }.getOrNull() ?: return@launch
            if (ticket == generation) showFirst(page)
        }
    }

    /** Cuộn tới cuối danh sách: tải trang sau. Đang tải hoặc hết trang thì thôi. */
    fun loadMore() {
        val s = _state.value
        if (s.loadingMore || !s.hasMore) return
        val gen = generation
        val next = s.pages + 1
        _state.update { it.copy(loadingMore = true, moreFailed = false) }
        viewModelScope.launch {
            try {
                val page = AppGraph.reviews.page(target, id, next)
                if (gen != generation) {
                    _state.update { it.copy(loadingMore = false) }
                    return@launch
                }
                _state.update { it.copy(loadingMore = false, pages = next, others = mergeReviews(it.others, page.items, it.first?.mine?.id)) }
            } catch (e: Exception) {
                _state.update { it.copy(loadingMore = false, moreFailed = gen == generation) }
            }
        }
    }

    /** Mở màn viết: đã có đánh giá thì điền sẵn để sửa. */
    fun openEditor() {
        editorSession++
        val mine = _state.value.first?.mine
        val draft = if (mine == null) ReviewDraft() else ReviewDraft(mine.score, mine.comment.orEmpty(), mine.images.map { DraftPhoto(url = it) })
        _state.update { it.copy(editorOpen = true, draft = draft, writeErrorRes = null) }
    }

    /** ← / nút back ở màn viết. Đang gửi thì chưa cho đóng: lỗi gửi chỉ hiện trong màn viết, đóng thì mất cả lỗi lẫn nháp. */
    fun closeEditor() = _state.update { if (it.sending) it else it.copy(editorOpen = false, writeErrorRes = null) }

    fun setScore(score: Int) = _state.update { it.copy(draft = it.draft.copy(score = score), writeErrorRes = null) }

    fun setComment(text: String) = _state.update { it.copy(draft = it.draft.copy(comment = text)) }

    /**
     * Ảnh vừa chọn: đọc + nén JPEG trên IO (vài giây với 5 ảnh lớn), trong lúc đó nút Gửi quay để ảnh không bị gửi thiếu.
     * Quá 5 ảnh thì thôi đọc phần thừa và báo (máy cũ không giới hạn được số ảnh chọn). [context]: application context.
     */
    fun addPhotos(context: Context, uris: List<Uri>) {
        if (uris.isEmpty()) return
        val session = editorSession
        _state.update { it.copy(decoding = it.decoding + 1) }
        viewModelScope.launch {
            val (jpegs, tooMany) = readPicked(context, uris) { _state.value.draft.photos }
            _state.update {
                val current = session == editorSession && it.editorOpen && !it.sending
                val photos = if (current) addDraftPhotos(it.draft.photos, jpegs) else it.draft.photos
                it.copy(
                    decoding = it.decoding - 1, draft = it.draft.copy(photos = photos),
                    messageRes = if (current && tooMany) R.string.reviews_photos_limit else it.messageRes,
                )
            }
        }
    }

    fun removePhoto(index: Int) = _state.update {
        it.copy(draft = it.draft.copy(photos = it.draft.photos.filterIndexed { i, _ -> i != index }))
    }

    /**
     * Gửi (chưa có đánh giá) hoặc lưu (sửa). Ảnh mới tải lên lần lượt; ảnh nào tải xong thì nháp giữ link, gửi lại sau lỗi
     * không tải lại. Gửi xong: đổi màn tại máy bằng đánh giá server trả về, đóng màn viết + toast, đọc lại trang đầu ngầm.
     */
    fun submit() {
        val s = _state.value
        if (s.sending || s.decoding > 0) return
        val draft = s.draft
        if (draft.score !in 1..5) {
            _state.update { it.copy(writeErrorRes = R.string.reviews_need_stars) }
            return
        }
        val mine = s.first?.mine
        _state.update { it.copy(sending = true, writeErrorRes = null) }
        viewModelScope.launch {
            val saved = try {
                val urls = draft.photos.map { photo ->
                    photo.url ?: AppGraph.posts.upload(photo.jpeg!!).also { url ->
                        _state.update { st -> st.copy(draft = st.draft.copy(photos = st.draft.photos.map { if (it === photo) DraftPhoto(url = url, jpeg = photo.jpeg) else it })) }
                    }
                }
                if (mine == null) AppGraph.reviews.create(target, id, draft.score, draft.comment, urls)
                // ảnh không đổi thì không gửi lại danh sách ảnh (server giữ nguyên)
                else AppGraph.reviews.update(target, id, mine.id, draft.score, draft.comment, urls.takeIf { it != mine.images })
            } catch (e: Exception) {
                _state.update { it.copy(sending = false, writeErrorRes = ErrorMessages.of(e)) }
                // 409: đã đánh giá ở máy khác; 404: đánh giá đang sửa đã bị xoá. Đọc lại để màn viết thành Sửa / Viết cho đúng.
                if ((e as? ApiException)?.status in setOf(404, 409)) refresh()
                return@launch
            }
            _state.update {
                it.copy(
                    first = it.first?.withMine(saved), others = it.others.filter { o -> o.id != saved.id },
                    sending = false, editorOpen = false, messageRes = if (mine == null) R.string.reviews_sent else R.string.reviews_saved,
                )
            }
            refresh()
        }
    }

    fun askDelete() = _state.update { it.copy(confirmDelete = true) }

    fun cancelDelete() = _state.update { if (it.deleting) it else it.copy(confirmDelete = false) }

    /**
     * Xoá đánh giá của mình (nút Xoá của hộp "Xoá đánh giá?", hộp giữ vòng xoay tới khi xong). 404 = đã bị xoá rồi (mạng rớt
     * sau khi server xoá, hoặc admin xoá): coi như xoá xong, không để thẻ "Của bạn" kẹt lại.
     */
    fun delete() {
        val s = _state.value
        val mine = s.first?.mine ?: return
        if (s.deleting) return
        _state.update { it.copy(deleting = true) }
        viewModelScope.launch {
            try {
                AppGraph.reviews.delete(target, id, mine.id)
            } catch (e: Exception) {
                if ((e as? ApiException)?.status != 404) {
                    _state.update { it.copy(deleting = false, confirmDelete = false, messageRes = ErrorMessages.of(e)) }
                    return@launch
                }
            }
            _state.update {
                it.copy(first = it.first?.withMine(null), deleting = false, confirmDelete = false, messageRes = R.string.reviews_deleted)
            }
            refresh()
        }
    }

    fun consumeMessage() = _state.update { it.copy(messageRes = null) }
}

/** Đọc + nén ảnh vừa chọn; nháp ([current]) đủ [REVIEW_MAX_PHOTOS] ảnh thì thôi đọc phần thừa, trả second = true. */
internal suspend fun readPicked(context: Context, uris: List<Uri>, current: () -> List<DraftPhoto>): Pair<List<ByteArray>, Boolean> {
    val jpegs = mutableListOf<ByteArray>()
    for (uri in uris) {
        if (addDraftPhotos(current(), jpegs).size >= REVIEW_MAX_PHOTOS) return jpegs to true
        readJpeg(context, uri)?.let(jpegs::add)
    }
    return jpegs to false
}

/**
 * Bộ chọn ảnh của máy, trả hàm mở bộ chọn. [left] = số ảnh còn thiếu: bộ chọn chỉ cho chọn từng đó; máy không có Photo
 * Picker thì chọn được nhiều hơn, [readPicked] bỏ phần thừa.
 */
@Composable
internal fun rememberPhotoPicker(left: Int, onPicked: (List<Uri>) -> Unit): () -> Unit {
    val many = rememberLauncherForActivityResult(ActivityResultContracts.PickMultipleVisualMedia(REVIEW_MAX_PHOTOS), onPicked)
    // còn 1 chỗ: bộ chọn nhiều ảnh bắt buộc giới hạn từ 2 trở lên
    val one = rememberLauncherForActivityResult(ActivityResultContracts.PickVisualMedia()) { onPicked(listOfNotNull(it)) }
    return {
        val images = ActivityResultContracts.PickVisualMedia.ImageOnly
        if (left > 1) many.launch(PickVisualMediaRequest(images, maxItems = left)) else one.launch(PickVisualMediaRequest(images))
    }
}

/**
 * Màn Đánh giá của 1 quán / món ([sticker] khác null = món; [name] tiếng [nameLang]). Bấm "Viết đánh giá" hoặc ⋯ -> Sửa:
 * thay bằng màn Viết đánh giá (← về danh sách, nháp bỏ đi như màn Viết bài).
 */
@Composable
fun ReviewsRoute(
    target: ReviewTarget,
    id: Long,
    name: String,
    onBack: () -> Unit,
    sticker: String? = null,
    nameLang: String = "vi",
) {
    val vm: ReviewsViewModel = viewModel(key = "reviews-${target.path}-$id")
    remember { vm.enter(); true } // trước collectAsState: không hiện màn viết / hộp / toast còn sót của lần vào trước
    LaunchedEffect(target, id) { vm.load(target, id) }
    val s by vm.state.collectAsStateWithLifecycle()
    val context = LocalContext.current
    LaunchedEffect(s.messageRes) { s.messageRes?.let { toast(context, it); vm.consumeMessage() } }
    val pick = rememberPhotoPicker(REVIEW_MAX_PHOTOS - s.draft.photos.size) { vm.addPhotos(context.applicationContext, it) }
    val title = stringResource(R.string.reviews_title)
    val first = s.first
    if (first == null) {
        if (s.loading) StatusScreen(title, null, loading = true, onBack = onBack)
        else StatusScreen(title, s.errorRes?.let { stringResource(it) }, onBack = onBack, onRetry = { vm.load(target, id, force = true) })
        return
    }
    if (s.editorOpen) {
        BackHandler(onBack = vm::closeEditor)
        WriteReviewScreen(
            name, sticker, s.draft, editing = first.mine != null, sending = s.sending, errorRes = s.writeErrorRes,
            onBack = vm::closeEditor,
            onScore = vm::setScore,
            onComment = vm::setComment,
            onAddPhotos = pick,
            onRemovePhoto = vm::removePhoto,
            onSubmit = vm::submit,
            nameLang = nameLang,
            decoding = s.decoding > 0,
        )
        return
    }
    ReviewsScreen(
        ReviewsUiState(
            name = name, nameLang = nameLang, sticker = sticker,
            rating = first.rating, ratingCount = first.ratingCount, scoreCounts = first.scoreCounts,
            mine = first.mine, others = s.others, canWrite = s.canWrite, hasMore = s.hasMore, moreFailed = s.moreFailed,
            confirmDelete = s.confirmDelete, deleting = s.deleting,
        ),
        onBack = onBack,
        onWrite = vm::openEditor,
        onDelete = vm::delete,
        onLoadMore = vm::loadMore,
        onAskDelete = vm::askDelete,
        onCancelDelete = vm::cancelDelete,
    )
}
