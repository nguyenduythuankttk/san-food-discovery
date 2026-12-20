package com.pbl4.food.v2.ui.app

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.pbl4.food.v2.data.AppGraph
import com.pbl4.food.v2.data.ErrorMessages
import com.pbl4.food.v2.data.Food
import kotlinx.coroutines.Job
import kotlinx.coroutines.async
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

/** Trạng thái Trang 6: đang tải / lỗi / có món. [reviews] = trang đầu đánh giá món (chỉ dùng phần tóm tắt), null = chưa đọc được. */
data class FoodUiState(
    val loading: Boolean = true,
    val errorRes: Int? = null,
    val food: Food? = null,
    val isSaved: Boolean = false,
    val reviews: com.pbl4.food.v2.data.ReviewPage? = null,
)

class FoodDetailViewModel : ViewModel() {
    private val _state = MutableStateFlow(FoodUiState())
    val state: StateFlow<FoodUiState> = _state.asStateFlow()
    private var loadedId: Long? = null
    private var job: Job? = null

    /** [lang] = ngôn ngữ nội dung chọn ở hàng VI / EN / JA (A7): đổi thì gọi lại API với ?lang=. */
    fun load(foodId: Long, lang: String? = null, force: Boolean = false) {
        // vào lại món đã mở (ViewModel sống theo Activity) hoặc đổi ngôn ngữ nội dung: giữ món đang hiện, đọc lại ngầm
        val silent = !force && loadedId == foodId && _state.value.food != null
        loadedId = foodId
        if (!silent) _state.value = FoodUiState(loading = true)
        val old = _state.value
        job?.cancel() // bấm VI -> EN -> JA nhanh: chỉ giữ lần gọi cuối, không để bản cũ về sau đè bản mới
        job = viewModelScope.launch {
            try {
                val saved = async { runCatching { AppGraph.favorites.isFood(foodId) }.getOrDefault(old.isSaved) }
                // nút "★ 4,3": chỉ cần phần tóm tắt nên đọc trang 1 cỡ 1; lỗi thì nút chỉ có ngôi sao
                val reviews = async {
                    runCatching { AppGraph.reviews.page(com.pbl4.food.v2.data.ReviewTarget.Food, foodId, size = 1) }.getOrDefault(old.reviews)
                }
                _state.value = FoodUiState(loading = false, food = AppGraph.foods.get(foodId, lang), isSaved = saved.await(), reviews = old.reviews)
                // đánh giá nằm ở MongoDB: chậm / lỗi thì không giữ món ở màn "Đang tải", điểm hiện sau
                _state.update { it.copy(reviews = reviews.await()) }
            } catch (e: Exception) {
                // bị huỷ vì lần gọi mới (bấm VI / EN / JA, vào lại món): không phải lỗi, không được đè món bằng màn lỗi
                if (e is kotlinx.coroutines.CancellationException) throw e
                if (!silent) _state.value = FoodUiState(loading = false, errorRes = ErrorMessages.of(e))
            }
        }
    }

    /** Tim lưu món (API /users/me/favorites/foods): đổi ngay trên màn, lỗi thì trả về như cũ. */
    fun toggleSave() {
        val food = _state.value.food ?: return
        val target = !_state.value.isSaved
        _state.update { it.copy(isSaved = target) }
        viewModelScope.launch {
            try {
                AppGraph.favorites.setFood(food.id, target)
            } catch (e: Exception) {
                _state.update { it.copy(isSaved = !target) }
            }
        }
    }
}
