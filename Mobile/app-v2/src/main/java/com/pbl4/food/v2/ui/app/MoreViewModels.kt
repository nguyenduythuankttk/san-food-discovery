package com.pbl4.food.v2.ui.app

import android.content.Context
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.pbl4.food.v2.data.validComment
import com.pbl4.food.v2.data.mergeComments
import com.pbl4.food.v2.R
import com.pbl4.food.v2.data.AppGraph
import com.pbl4.food.v2.data.CheckinItem
import com.pbl4.food.v2.data.Comment
import com.pbl4.food.v2.data.Device
import com.pbl4.food.v2.data.ErrorMessages
import com.pbl4.food.v2.data.FoodBrief
import com.pbl4.food.v2.data.FoodRegion
import com.pbl4.food.v2.data.LatLng
import com.pbl4.food.v2.data.LocationReader
import com.pbl4.food.v2.data.Me
import com.pbl4.food.v2.data.Post
import com.pbl4.food.v2.data.Scan
import com.pbl4.food.v2.data.Store
import com.pbl4.food.v2.data.distanceMeters
import com.pbl4.food.v2.ui.community.Reaction
import com.pbl4.food.v2.ui.profile.ProfileTab
import com.pbl4.food.v2.ui.qr.QrTarget
import com.pbl4.food.v2.ui.qr.QrUiState
import com.pbl4.food.v2.ui.qr.parseQr
import kotlinx.coroutines.Job
import kotlinx.coroutines.async
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

/** Món + lịch sử quét: dùng chung cho Ba miền và Hồ sơ (cùng cách tính "đã thử"). */
private suspend fun loadTried(): Pair<List<FoodBrief>, List<String>> = coroutineScope {
    val foods = async { AppGraph.catalog.all() }
    val scans = async { AppGraph.scans.recent() }
    val f = foods.await()
    f to triedLabelsNewestFirst(scans.await(), f)
}

// ======================= Trang 10 Ba miền =======================

data class RegionsLoad(
    val loading: Boolean = true,
    val errorRes: Int? = null,
    val region: FoodRegion = FoodRegion.Central,
    val foods: List<FoodBrief> = emptyList(),
    val tried: List<String> = emptyList(),
)

class RegionsViewModel : ViewModel() {
    private val _state = MutableStateFlow(RegionsLoad())
    val state: StateFlow<RegionsLoad> = _state.asStateFlow()

    /** Đọc lại mỗi lần mở tab (có thể vừa quét thêm món). */
    fun load() {
        _state.update { it.copy(loading = it.foods.isEmpty(), errorRes = null) }
        viewModelScope.launch {
            try {
                val (foods, tried) = loadTried()
                _state.update { it.copy(loading = false, foods = foods, tried = tried) }
            } catch (e: Exception) {
                _state.update { it.copy(loading = false, errorRes = ErrorMessages.of(e)) }
            }
        }
    }

    fun setRegion(region: FoodRegion) = _state.update { it.copy(region = region) }
}

// ======================= Trang 11 Hồ sơ =======================

data class ProfileLoad(
    val loading: Boolean = true,
    val errorRes: Int? = null,
    val tab: ProfileTab = ProfileTab.Book,
    val me: Me? = null,
    val foods: List<FoodBrief> = emptyList(),
    val tried: List<String> = emptyList(),
    val scans: List<Scan> = emptyList(),
    val posts: List<Post> = emptyList(),
    val favoriteFoods: List<FoodBrief> = emptyList(),
    val favoriteStores: List<Store> = emptyList(),
    /** GET /checkins: bưu thiếp + Dấu chân (A5) */
    val checkins: List<CheckinItem> = emptyList(),
)

class ProfileViewModel : ViewModel() {
    private val _state = MutableStateFlow(ProfileLoad())
    val state: StateFlow<ProfileLoad> = _state.asStateFlow()

    fun setTab(tab: ProfileTab) = _state.update { it.copy(tab = tab) }

    /** Tải song song; phần phụ (bài đăng, yêu thích) lỗi thì để trống, chỉ lỗi hồ sơ mới hiện màn lỗi. */
    fun load() {
        _state.update { it.copy(loading = it.me == null, errorRes = null) }
        viewModelScope.launch {
            try {
                coroutineScope {
                    val me = async { AppGraph.account.me() }
                    val foods = async { AppGraph.catalog.all() }
                    val scans = async { runCatching { AppGraph.scans.recent() }.getOrDefault(emptyList()) }
                    val favFoods = async { runCatching { AppGraph.favorites.foodIds() }.getOrDefault(emptyList()) }
                    val favStores = async { runCatching { AppGraph.favorites.storeIds() }.getOrDefault(emptyList()) }
                    val stores = async { runCatching { AppGraph.stores.list() }.getOrDefault(emptyList()) }
                    val checkins = async { runCatching { AppGraph.checkins.list() }.getOrDefault(emptyList()) }
                    val m = me.await()
                    val posts = async { runCatching { AppGraph.posts.byUser(m.id) }.getOrDefault(emptyList()) }
                    val f = foods.await()
                    val s = scans.await()
                    val storeIds = favStores.await().toSet()
                    val foodIds = favFoods.await().toSet()
                    _state.update {
                        it.copy(
                            loading = false,
                            me = m,
                            foods = f,
                            scans = s,
                            tried = triedLabelsNewestFirst(s, f),
                            posts = posts.await(),
                            favoriteFoods = f.filter { food -> food.id in foodIds },
                            favoriteStores = stores.await().filter { st -> st.id in storeIds },
                            checkins = checkins.await(),
                        )
                    }
                }
            } catch (e: Exception) {
                _state.update { it.copy(loading = false, errorRes = ErrorMessages.of(e)) }
            }
        }
    }
}

// ======================= Trang 12 Cộng đồng =======================

/** [myId] = mã người đang đăng nhập (null = khách): bài có `userId == myId` mới có nút ⋯ (lượt G). */
data class FeedLoad(
    val page: Int = 0,
    val hasMore: Boolean = false,
    val loadingMore: Boolean = false,
    val loading: Boolean = true,
    val errorRes: Int? = null,
    val posts: List<Post> = emptyList(),
    val posting: Boolean = false,
    val myId: String? = null,
)

class CommunityViewModel : ViewModel() {
    private val _state = MutableStateFlow(FeedLoad())
    val state: StateFlow<FeedLoad> = _state.asStateFlow()

    private var generation = 0
    fun load() {
        val request = ++generation
        _state.update { it.copy(loading = true, loadingMore = false, errorRes = null) }
        viewModelScope.launch {
            try {
                val result = AppGraph.posts.feedPage()
                if (request == generation) _state.update { it.copy(loading = false, posts = result.items, page = 1, hasMore = result.hasMore, myId = AppGraph.auth.currentUserId()) }
            } catch (e: Exception) {
                if (request == generation) _state.update { it.copy(loading = false, errorRes = ErrorMessages.of(e)) }
            }
        }
    }

    fun loadMore() {
        val state = _state.value
        if (state.loading || state.loadingMore || !state.hasMore) return
        val request = generation
        _state.update { it.copy(loadingMore = true, errorRes = null) }
        viewModelScope.launch {
            try {
                val result = AppGraph.posts.feedPage(state.page + 1)
                if (request == generation) _state.update { it.copy(posts = (it.posts + result.items).distinctBy { p -> p.id }, page = result.page, hasMore = result.hasMore, loadingMore = false) }
            } catch (e: Exception) {
                if (request == generation) _state.update { it.copy(loadingMore = false, errorRes = ErrorMessages.of(e)) }
            }
        }
    }

    /** Bấm lại đúng cảm xúc đang chọn = gỡ; server trả bài mới thì thay vào danh sách. */
    fun react(postId: String, reaction: Reaction, onError: (Int) -> Unit = {}) {
        val post = _state.value.posts.firstOrNull { it.id == postId } ?: return
        val type = if (post.myReaction == reaction.api) null else reaction.api
        viewModelScope.launch {
            try {
                val updated = AppGraph.posts.react(postId, type) ?: AppGraph.posts.get(postId)
                replace(updated)
            } catch (e: Exception) {
                onError(ErrorMessages.of(e))
            }
        }
    }

    fun replace(post: Post) = _state.update { s -> s.copy(posts = s.posts.map { if (it.id == post.id) post else it }) }

    /** Bài vừa xoá ở màn chi tiết: bỏ khỏi bảng tin, không cần đọc lại. */
    fun remove(postId: String) {
        _state.update { s -> s.copy(posts = s.posts.filterNot { it.id == postId }) }
        load() // deletion shifts offset pages; reset the cursor before loading more
    }

    /** Sửa chú thích bài của mình ngay trên bảng tin (menu ⋯ -> Sửa, A4); giữ nguyên ảnh. */
    fun editCaption(postId: String, text: String, onError: (Int) -> Unit = {}) {
        val post = _state.value.posts.firstOrNull { it.id == postId } ?: return
        viewModelScope.launch {
            try {
                replace(AppGraph.posts.update(postId, text, post.images))
            } catch (e: Exception) {
                onError(ErrorMessages.of(e))
            }
        }
    }

    /** Xoá bài của mình (sau hộp "Xoá bài?"). Xong bỏ khỏi danh sách; [onDone] null = thành công, khác = câu lỗi. */
    fun deletePost(postId: String, onDone: (Int?) -> Unit) {
        viewModelScope.launch {
            try {
                AppGraph.posts.deletePost(postId)
                remove(postId)
                onDone(null)
            } catch (e: Exception) {
                onDone(ErrorMessages.of(e))
            }
        }
    }

    /** Đăng bài: tải ảnh lên (POST /uploads) rồi tạo bài; xong đọc lại bảng tin. */
    fun create(jpeg: ByteArray, caption: String, onDone: (Int?) -> Unit) {
        if (_state.value.posting) return
        _state.update { it.copy(posting = true) }
        viewModelScope.launch {
            try {
                val url = AppGraph.posts.upload(jpeg)
                AppGraph.posts.create(caption, url)
                _state.update { it.copy(posting = false) }
                onDone(null)
                load()
            } catch (e: Exception) {
                _state.update { it.copy(posting = false) }
                onDone(ErrorMessages.of(e))
            }
        }
    }
}

/** [myId]: bài / bình luận có `userId == myId` mới có nút ⋯. [deleted] = vừa xoá bài (giao diện quay lại bảng tin). */
data class PostDetailLoad(
    val commentPage: Int = 1,
    val hasMoreComments: Boolean = false,
    val loadingMore: Boolean = false,
    val post: Post? = null,
    val comments: List<Comment> = emptyList(),
    val loading: Boolean = true,
    val sending: Boolean = false,
    val errorRes: Int? = null,
    val myId: String? = null,
    val messageRes: Int? = null,
    val deleted: Boolean = false,
)

class PostDetailViewModel : ViewModel() {
    private val _state = MutableStateFlow(PostDetailLoad())
    val state: StateFlow<PostDetailLoad> = _state.asStateFlow()
    private var id: String? = null

    fun load(postId: String, initial: Post?) {
        id = postId
        val request = ++generation
        _state.value = PostDetailLoad(post = initial, loading = true)
        viewModelScope.launch {
            try {
                val (post, comments) = coroutineScope {
                    val p = async { AppGraph.posts.get(postId) }
                    AppGraph.posts.commentsPage(postId).let { p.await() to it }
                }
                if (request == generation) _state.value = PostDetailLoad(post = post, comments = comments.items, hasMoreComments = comments.hasMore, loading = false, myId = AppGraph.auth.currentUserId())
            } catch (e: Exception) {
                if (request == generation) _state.update { it.copy(loading = false, errorRes = ErrorMessages.of(e)) }
            }
        }
    }

    private var generation = 0
    fun loadMoreComments() {
        val state = _state.value
        val postId = id ?: return
        if (state.loading || state.loadingMore || !state.hasMoreComments) return
        val request = generation
        _state.update { it.copy(loadingMore = true, errorRes = null) }
        viewModelScope.launch {
            try {
                val page = AppGraph.posts.commentsPage(postId, state.commentPage + 1)
                if (request == generation) _state.update { it.copy(comments = mergeComments(it.comments, page.items), commentPage = page.page, hasMoreComments = page.hasMore, loadingMore = false) }
            } catch (e: Exception) {
                if (request == generation) _state.update { it.copy(loadingMore = false, errorRes = ErrorMessages.of(e)) }
            }
        }
    }

    fun react(reaction: Reaction, onUpdated: (Post) -> Unit) {
        val post = _state.value.post ?: return
        val type = if (post.myReaction == reaction.api) null else reaction.api
        viewModelScope.launch {
            try {
                val updated = AppGraph.posts.react(post.id, type) ?: AppGraph.posts.get(post.id)
                _state.update { it.copy(post = updated, errorRes = null) }
                onUpdated(updated)
            } catch (e: Exception) {
                _state.update { it.copy(errorRes = ErrorMessages.of(e)) }
            }
        }
    }

    fun send(text: String, onSuccess: () -> Unit = {}) {
        val post = _state.value.post ?: return
        if (_state.value.sending || !validComment(text)) return
        val request = generation
        _state.update { it.copy(sending = true, errorRes = null) }
        viewModelScope.launch {
            try {
                val comment = AppGraph.posts.addComment(post.id, text.trim())
                if (request == generation) {
                    _state.update { it.copy(sending = false, comments = mergeComments(listOf(comment), it.comments), post = it.post?.copy(commentCount = it.post.commentCount + 1)) }
                    onSuccess()
                }
            } catch (e: Exception) {
                if (request == generation) _state.update { it.copy(sending = false, errorRes = ErrorMessages.of(e)) }
            }
        }
    }

    /** Sửa caption bài của mình (giữ nguyên ảnh); [onUpdated] để bảng tin thay bài cũ. */
    fun editCaption(text: String, onUpdated: (Post) -> Unit) {
        val post = _state.value.post ?: return
        viewModelScope.launch {
            try {
                val updated = AppGraph.posts.update(post.id, text, post.images)
                _state.update { it.copy(post = updated, errorRes = null) }
                onUpdated(updated)
            } catch (e: Exception) {
                _state.update { it.copy(errorRes = ErrorMessages.of(e)) }
            }
        }
    }

    /** Xoá bài đang xem (sau hộp "Xoá bài?"). */
    fun deletePost() {
        val post = _state.value.post ?: return
        viewModelScope.launch {
            try {
                AppGraph.posts.deletePost(post.id)
                _state.update { it.copy(deleted = true, messageRes = R.string.post_deleted) }
            } catch (e: Exception) {
                _state.update { it.copy(errorRes = ErrorMessages.of(e)) }
            }
        }
    }

    /** Sửa bình luận của mình; xong đọc lại danh sách bình luận. */
    fun editComment(commentId: String, text: String) {
        val post = _state.value.post ?: return
        if (text.isBlank()) return
        viewModelScope.launch {
            try {
                AppGraph.posts.updateComment(post.id, commentId, text)
                _state.update { it.copy(comments = it.comments.map { c -> if (c.id == commentId) c.copy(content = text.trim()) else c }, errorRes = null) }
            } catch (e: Exception) {
                _state.update { it.copy(errorRes = ErrorMessages.of(e)) }
            }
        }
    }

    /** Xoá bình luận của mình (sau hộp xác nhận), bỏ khỏi danh sách + giảm số bình luận. */
    fun deleteComment(commentId: String) {
        val post = _state.value.post ?: return
        val request = generation
        viewModelScope.launch {
            try {
                AppGraph.posts.deleteComment(post.id, commentId)
                if (request != generation) return@launch
                _state.update { s -> s.copy(comments = s.comments.filterNot { it.id == commentId }, post = s.post?.copy(commentCount = (s.post.commentCount - 1).coerceAtLeast(0)), messageRes = R.string.comment_deleted, hasMoreComments = false) }
                // Deleting shifts offset pages, and can delete replies too. Refresh total and page cursor.
                try {
                    val refreshed = AppGraph.posts.get(post.id)
                    val first = AppGraph.posts.commentsPage(post.id)
                    if (request == generation) _state.update { it.copy(post = refreshed, comments = first.items, commentPage = 1, hasMoreComments = first.hasMore) }
                } catch (e: Exception) {
                    if (request == generation) _state.update { it.copy(errorRes = ErrorMessages.of(e)) }
                }
            } catch (e: Exception) {
                if (request == generation) _state.update { it.copy(errorRes = ErrorMessages.of(e)) }
            }
        }
    }

    fun consumeMessage() = _state.update { it.copy(messageRes = null) }
}

// ======================= Trang 15 Cài đặt =======================

data class SettingsLoad(
    val me: Me? = null,
    val camera: Device? = null,
    val newKey: String? = null,
    val messageRes: Int? = null,
)

class SettingsViewModel : ViewModel() {
    private val _state = MutableStateFlow(SettingsLoad())
    val state: StateFlow<SettingsLoad> = _state.asStateFlow()

    fun load() {
        viewModelScope.launch {
            val me = runCatching { AppGraph.account.me() }.getOrNull()
            val camera = runCatching { AppGraph.devices.list().firstOrNull() }.getOrNull()
            _state.update { it.copy(me = me ?: it.me, camera = camera) }
        }
    }

    fun rotateKey() {
        val camera = _state.value.camera ?: return
        viewModelScope.launch {
            try {
                val key = AppGraph.devices.rotateKey(camera.id)
                _state.update { it.copy(newKey = key) }
            } catch (e: Exception) {
                _state.update { it.copy(messageRes = ErrorMessages.of(e)) }
            }
        }
    }

    fun clearKey() = _state.update { it.copy(newKey = null) }
    fun showMessage(res: Int?) = _state.update { it.copy(messageRes = res) }
}

// ======================= Trang 16 Tìm kiếm =======================

data class SearchLoad(
    val query: String = "",
    val showFoods: Boolean = true,
    val showStores: Boolean = true,
    val foods: List<FoodBrief> = emptyList(),
    val stores: List<Pair<Store, Int?>> = emptyList(),
    val loading: Boolean = false,
    val errorRes: Int? = null,
    val searched: Boolean = false,
    /** Chip "Gần đây" (≤ 5 từ khoá khác nhau, mới nhất trước); khách = rỗng */
    val recent: List<String> = emptyList(),
)

class SearchViewModel : ViewModel() {
    private val _state = MutableStateFlow(SearchLoad())
    val state: StateFlow<SearchLoad> = _state.asStateFlow()
    private var job: Job? = null
    private var me: LatLng? = null

    /** Vị trí chỉ đọc nếu đã có quyền (không xin quyền ở màn này). */
    fun locate(context: Context) {
        if (!LocationReader.hasPermission(context)) return
        val app = context.applicationContext
        viewModelScope.launch { me = runCatching { LocationReader.current(app) }.getOrNull() }
    }

    /** Gõ xong 350 ms mới tìm (đỡ gọi API mỗi phím); ô trống thì xóa kết quả. */
    fun setQuery(q: String) {
        _state.update { it.copy(query = q) }
        job?.cancel()
        if (q.isBlank()) {
            _state.update { it.copy(foods = emptyList(), stores = emptyList(), loading = false, searched = false, errorRes = null) }
            return
        }
        job = viewModelScope.launch {
            delay(350)
            _state.update { it.copy(loading = true, errorRes = null) }
            try {
                coroutineScope {
                    val foods = async { AppGraph.catalog.search(q) }
                    val stores = async { AppGraph.stores.search(q) }
                    val here = me
                    val withDistance = stores.await()
                        .map { s -> s to here?.let { distanceMeters(it, LatLng(s.latitude, s.longitude)) } }
                        .sortedBy { it.second ?: Int.MAX_VALUE }
                    _state.update { it.copy(loading = false, foods = foods.await(), stores = withDistance, searched = true) }
                }
            } catch (e: Exception) {
                _state.update { it.copy(loading = false, errorRes = ErrorMessages.of(e)) }
            }
        }
    }

    /** Mở Tìm kiếm từ Trang chủ: ô trống, bỏ kết quả lần trước (giữ chip "Gần đây"). Quay lại từ 1 kết quả thì không gọi. */
    fun clear() {
        job?.cancel()
        _state.update { SearchLoad(recent = it.recent) }
    }

    /** Đọc chip "Gần đây" (lỗi mạng thì giữ danh sách cũ). */
    fun loadRecent() {
        viewModelScope.launch {
            runCatching { AppGraph.searchHistory.recent() }.onSuccess { r -> _state.update { it.copy(recent = r) } }
        }
    }

    /**
     * Ghi từ khoá đang gõ vào lịch sử. Tìm ngay khi gõ (không có nút Tìm) nên chỉ ghi khi người dùng BẤM 1 kết quả,
     * tránh lưu cả "b", "bú", "bún".
     */
    fun remember() {
        val q = _state.value.query.trim()
        if (q.isEmpty()) return
        viewModelScope.launch {
            runCatching { AppGraph.searchHistory.record(q) }
            loadRecent()
        }
    }

    fun removeRecent(keyword: String) {
        _state.update { s -> s.copy(recent = s.recent.filterNot { it.equals(keyword, ignoreCase = true) }) }
        viewModelScope.launch { runCatching { AppGraph.searchHistory.remove(keyword) } }
    }

    fun clearRecent() {
        _state.update { it.copy(recent = emptyList()) }
        viewModelScope.launch { runCatching { AppGraph.searchHistory.clear() } }
    }

    /** Lọc loại trừ: bấm "món" = chỉ hiện món; bấm lại = hiện cả hai (tương tự "quán"). */
    fun toggleFoods() = _state.update { if (it.showFoods && !it.showStores) it.copy(showStores = true) else it.copy(showFoods = true, showStores = false) }
    fun toggleStores() = _state.update { if (it.showStores && !it.showFoods) it.copy(showFoods = true) else it.copy(showStores = true, showFoods = false) }
}

// ======================= Trang 17 Quét mã =======================

class QrViewModel : ViewModel() {
    private val _state = MutableStateFlow(QrUiState())
    val state: StateFlow<QrUiState> = _state.asStateFlow()

    /** Mở được gì sau khi quét: quán (Trang 9) hoặc lượt quét kiosk vừa nhận (Trang 5 / Trang 7). */
    var target: QrTarget? = null
        private set

    fun onScanned(raw: String, latitude: Double? = null, longitude: Double? = null) {
        val t = parseQr(raw)
        target = t
        when (t) {
            null -> _state.value = QrUiState(errorRes = R.string.qr_unknown)
            // QR dán tại quán: check-in ngay (spec 1.18), lần đầu -> khoảnh khắc đóng dấu, rồi mở Trang 9
            is QrTarget.StoreCheckin -> {
                _state.value = QrUiState(busy = true)
                viewModelScope.launch {
                    val name = storeName(t.id)
                    if (!AppGraph.fakeApi && (latitude == null || longitude == null)) {
                        _state.value = QrUiState(resultName = name, noteRes = R.string.error_location_required)
                        return@launch
                    }
                    _state.value = try {
                        val r = AppGraph.checkins.checkin(
                            com.pbl4.food.v2.data.CheckinRequest(t.id, com.pbl4.food.v2.data.CheckinMethod.Qr, qrToken = t.token, latitude = latitude, longitude = longitude),
                        )
                        if (r.firstTime) QrUiState(resultName = name, momentStore = name)
                        else QrUiState(resultName = name, alreadyStore = t.id) // mockup: mở thẳng Trang 9 + dấu "ĐÃ ĐẾN"
                    } catch (e: Exception) {
                        val err = ErrorMessages.of(e)
                        // ở xa quán -> màn riêng (mockup bump-man-moi-2 màn 1); lỗi khác (mã cũ…) vẫn cho mở trang quán
                        if (err == R.string.error_too_far) QrUiState(resultName = name, tooFar = tooFarInfo(t.id, name, latitude, longitude))
                        else QrUiState(resultName = name, noteRes = err)
                    }
                }
            }
            is QrTarget.Store -> {
                _state.value = QrUiState(busy = true)
                viewModelScope.launch {
                    _state.value = try {
                        QrUiState(resultName = AppGraph.stores.get(t.id).name)
                    } catch (e: Exception) {
                        QrUiState(errorRes = ErrorMessages.of(e))
                    }
                }
            }
            // QR trên màn kiosk: lượt quét vào lịch sử tài khoản, mở thẳng kết quả (không qua thẻ như quán)
            is QrTarget.ScanClaim -> {
                _state.value = QrUiState(busy = true)
                viewModelScope.launch {
                    _state.value = try {
                        QrUiState(claimed = AppGraph.scans.claim(t.code))
                    } catch (e: Exception) {
                        QrUiState(errorRes = ErrorMessages.of(e))
                    }
                }
            }
        }
    }

    fun showError(res: Int) {
        _state.value = QrUiState(errorRes = res)
    }

    /** Vào màn: bỏ kết quả lần quét trước (ViewModel sống theo Activity). */
    fun reset() {
        target = null
        _state.value = QrUiState()
    }

    /** Đã mở Trang 5 / Trang 7 cho lượt quét kiosk vừa nhận. */
    fun consumeClaimed() {
        _state.value = _state.value.copy(claimed = null)
    }

    fun momentDone() {
        _state.value = _state.value.copy(momentStore = null)
    }

    /** Đã mở Trang 9 cho quán check-in từ trước / đóng màn "ở xa quán": về trạng thái trống của Trang 17. */
    fun consumeAlready() {
        _state.value = _state.value.copy(alreadyStore = null)
    }

    fun tooFarDone() {
        _state.value = QrUiState()
    }

    /**
     * Khoảng cách tới quán cho màn "ở xa quán" (server 403 không kèm số): bản giả lấy tọa độ giả của quán + điện thoại;
     * bản thật lấy tọa độ quán từ GET /stores/:id và vị trí đã đọc lúc quét.
     */
    private suspend fun tooFarInfo(id: Long, name: String, latitude: Double?, longitude: Double?): com.pbl4.food.v2.ui.qr.TooFarInfo {
        val fake = AppGraph.checkins as? com.pbl4.food.v2.data.FakeCheckinRepo
        val store = fake?.storeLocation(id) ?: runCatching { AppGraph.stores.get(id) }.getOrNull()?.let { it.latitude to it.longitude }
        val me = fake?.phoneLocation() ?: if (latitude != null && longitude != null) latitude to longitude else null
        val d = if (store != null && me != null) com.pbl4.food.v2.data.distanceM(me.first, me.second, store.first, store.second) else null
        return com.pbl4.food.v2.ui.qr.TooFarInfo(id, name, d, store?.first, store?.second)
    }

    /** Tên quán cho thẻ kết quả: hỏi server; bản giả (quán chưa có ở server) lấy tên trong dữ liệu giả. */
    private suspend fun storeName(id: Long): String =
        runCatching { AppGraph.stores.get(id).name }.getOrNull()
            ?: (AppGraph.checkins as? com.pbl4.food.v2.data.FakeCheckinRepo)?.storeName(id)
            ?: "#$id"
}
