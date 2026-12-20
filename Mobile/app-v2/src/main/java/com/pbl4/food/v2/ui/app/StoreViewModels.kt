package com.pbl4.food.v2.ui.app

import android.content.Context
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.pbl4.food.v2.data.AppGraph
import com.pbl4.food.v2.data.ErrorMessages
import com.pbl4.food.v2.data.LatLng
import com.pbl4.food.v2.data.LocationReader
import com.pbl4.food.v2.data.MenuItem
import com.pbl4.food.v2.data.Store
import com.pbl4.food.v2.ui.stores.StoreFilter
import kotlinx.coroutines.async
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

/**
 * Trạng thái Trang 8. [filter] null = người dùng chưa bấm nút lọc: có vị trí thì "Gần nhất", chưa có thì "Đánh giá cao".
 * Danh sách quán + vị trí giữ thô ở đây; đổi sang dữ liệu màn bằng buildNearbyStores (hàm thuần, có test).
 */
data class StoresLoadState(
    val loading: Boolean = true,
    val errorRes: Int? = null,
    val stores: List<Store> = emptyList(),
    val me: LatLng? = null,
    val filter: StoreFilter? = null,
) {
    val effectiveFilter: StoreFilter get() = filter ?: if (me != null) StoreFilter.Nearest else StoreFilter.TopRated
}

class NearbyStoresViewModel : ViewModel() {
    private val _state = MutableStateFlow(StoresLoadState())
    val state: StateFlow<StoresLoadState> = _state.asStateFlow()
    private var loaded = false

    /** Đã hỏi quyền vị trí trong lần mở app này chưa (từ chối thì không hỏi lại mỗi lần vào màn). */
    var permissionAsked = false

    /** [foodId] khác null: chỉ quán có bán món này (mở từ "Tìm quán" ở Trang 6 / Trang 5). */
    fun load(foodId: Long?, force: Boolean = false) {
        // vào lại màn: giữ danh sách đang hiện, đọc lại ngầm (nhãn "Đóng cửa" server tính theo giờ lúc gọi)
        val silent = loaded && !force && _state.value.stores.isNotEmpty()
        loaded = true
        if (!silent) _state.update { it.copy(loading = true, errorRes = null) }
        viewModelScope.launch {
            try {
                val stores = if (foodId != null) AppGraph.stores.withFood(foodId) else AppGraph.stores.list()
                _state.update { it.copy(loading = false, stores = stores) }
            } catch (e: Exception) {
                if (silent) return@launch // lỗi mạng lúc đọc lại: giữ danh sách cũ
                loaded = false
                _state.update { it.copy(loading = false, errorRes = ErrorMessages.of(e)) }
            }
        }
    }

    /** Đọc vị trí 1 lần (đã có quyền). Không đọc được thì giữ null: màn xếp theo đánh giá, thẻ hiện địa chỉ. */
    fun locate(context: Context) {
        val app = context.applicationContext
        // vị trí cũ có ngay -> mở màn đã xếp "Gần nhất", khỏi nhảy thứ tự khi vị trí mới về sau vài giây
        LocationReader.lastKnown(app)?.let { me -> _state.update { it.copy(me = me) } }
        viewModelScope.launch {
            val me = runCatching { LocationReader.current(app) }.getOrNull()
            if (me != null) _state.update { it.copy(me = me) }
        }
    }

    fun setFilter(filter: StoreFilter) = _state.update { it.copy(filter = filter) }
}

/** Trạng thái Trang 9. Menu và trạng thái yêu thích lỗi thì bỏ qua (vẫn hiện thẻ quán). */
data class StoreCardLoadState(
    val loading: Boolean = true,
    val errorRes: Int? = null,
    val store: Store? = null,
    val menu: List<MenuItem> = emptyList(),
    val sizeNames: Map<String, String> = emptyMap(),
    val isFavorite: Boolean = false,
    val visited: Boolean = false,
)

class StoreCardViewModel : ViewModel() {
    private val _state = MutableStateFlow(StoreCardLoadState())
    val state: StateFlow<StoreCardLoadState> = _state.asStateFlow()
    private var loadedId: Long? = null

    fun load(storeId: Long, force: Boolean = false) {
        // vào lại quán đã mở (ViewModel sống theo Activity): giữ thẻ đang hiện, đọc lại ngầm
        // (vừa check-in bằng quét điện thoại -> dấu "ĐÃ ĐẾN" phải hiện ngay)
        val silent = !force && loadedId == storeId && _state.value.store != null
        loadedId = storeId
        if (!silent) _state.value = StoreCardLoadState(loading = true)
        val old = _state.value
        viewModelScope.launch {
            try {
                // lỗi từng phần thì giữ giá trị đang có (lần đầu: rỗng / false)
                val menu = async { runCatching { AppGraph.stores.menu(storeId) }.getOrDefault(old.menu) }
                val sizes = async { old.sizeNames.ifEmpty { runCatching { AppGraph.seller.sizeNames() }.getOrDefault(emptyMap()) } }
                val favorite = async { runCatching { AppGraph.stores.isFavorite(storeId) }.getOrDefault(old.isFavorite) }
                // đã check-in quán này chưa -> dấu "ĐÃ ĐẾN" (GET /checkins; server chưa có thì coi như chưa)
                val visited = async { runCatching { AppGraph.checkins.list().any { it.storeId == storeId } }.getOrDefault(old.visited) }
                val store = AppGraph.stores.get(storeId)
                _state.value = StoreCardLoadState(loading = false, store = store, menu = menu.await(), sizeNames = sizes.await(), isFavorite = favorite.await(), visited = visited.await())
            } catch (e: Exception) {
                if (!silent) _state.value = StoreCardLoadState(loading = false, errorRes = ErrorMessages.of(e))
            }
        }
    }

    /** Đổi tim ngay trên màn rồi mới gọi API; API lỗi thì trả tim về như cũ. */
    fun toggleFavorite() {
        val store = _state.value.store ?: return
        val target = !_state.value.isFavorite
        _state.update { it.copy(isFavorite = target) }
        viewModelScope.launch {
            try {
                AppGraph.stores.setFavorite(store.id, target)
            } catch (e: Exception) {
                _state.update { it.copy(isFavorite = !target) }
            }
        }
    }
}
