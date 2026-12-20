package com.pbl4.food.v2.ui.app

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.pbl4.food.v2.data.AppGraph
import com.pbl4.food.v2.data.ErrorMessages
import com.pbl4.food.v2.data.RecommendRepo
import com.pbl4.food.v2.data.RecommendedStore
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch

/**
 * Trạng thái khối "3 quán gợi ý" (A11) cho món [foodId]. [stores] rỗng + không lỗi = không quán nào bán món này
 * (giao diện ẩn khối hoặc hiện câu trống, chờ mockup). [located] = đã gửi vị trí (có khoảng cách).
 */
data class RecommendUiState(
    val foodId: Long? = null,
    val loading: Boolean = false,
    val stores: List<RecommendedStore> = emptyList(),
    val located: Boolean = false,
    val errorRes: Int? = null,
)

/**
 * Có cần gọi lại API không: món khác, có vị trí mới (lần trước chưa có), lần trước lỗi, hoặc [force] (kéo làm mới).
 * Đang tải cùng món thì không gọi chồng. Tách hàm thuần để test không cần Dispatchers.Main.
 */
internal fun needsRecommendLoad(state: RecommendUiState, foodId: Long, located: Boolean, force: Boolean): Boolean = when {
    force -> true
    state.foodId != foodId -> true
    state.loading -> false
    state.errorRes != null -> true
    located && !state.located -> true
    else -> false
}

/**
 * ViewModel phần dữ liệu A11. Màn gọi [load] khi có món hạng 1 / món đã xác nhận (Trang 5) hoặc mở Thẻ món, kèm vị trí nếu
 * đã có quyền. Giao diện: khối quán gợi ý cuối Trang 6 (FoodDetailRoute); Trang 5 chưa dùng.
 */
class RecommendViewModel(private val repo: () -> RecommendRepo = { AppGraph.recommendations }) : ViewModel() {
    private val _state = MutableStateFlow(RecommendUiState())
    val state: StateFlow<RecommendUiState> = _state.asStateFlow()
    private var job: Job? = null

    fun load(foodId: Long, latitude: Double? = null, longitude: Double? = null, force: Boolean = false) {
        val located = latitude != null && longitude != null
        if (!needsRecommendLoad(_state.value, foodId, located, force)) return
        // cùng món, chỉ thêm vị trí: giữ danh sách cũ trên màn trong lúc đọc lại
        val keep = _state.value.takeIf { it.foodId == foodId }?.stores.orEmpty()
        _state.value = RecommendUiState(foodId = foodId, loading = true, stores = keep, located = located)
        job?.cancel() // đổi món nhanh: chỉ giữ lần gọi cuối
        job = viewModelScope.launch {
            _state.value = try {
                val r = repo().recommend(foodId, latitude, longitude)
                RecommendUiState(foodId = foodId, stores = r.stores, located = located)
            } catch (e: CancellationException) {
                throw e // bị huỷ vì đổi món: không ghi đè trạng thái của lần gọi mới
            } catch (e: Exception) {
                RecommendUiState(foodId = foodId, stores = keep, located = located, errorRes = ErrorMessages.of(e))
            }
        }
    }
}
