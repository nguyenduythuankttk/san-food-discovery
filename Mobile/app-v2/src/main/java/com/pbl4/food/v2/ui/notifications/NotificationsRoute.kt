package com.pbl4.food.v2.ui.notifications

import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.lifecycle.ViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewModelScope
import androidx.lifecycle.viewmodel.compose.viewModel
import com.pbl4.food.v2.R
import com.pbl4.food.v2.data.AppGraph
import com.pbl4.food.v2.data.ErrorMessages
import com.pbl4.food.v2.data.PhotoCall
import com.pbl4.food.v2.ui.components.BumpTab
import com.pbl4.food.v2.ui.i18n.currentAppLanguage
import com.pbl4.food.v2.ui.i18n.stringResource
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

data class PhotoCallsLoad(val calls: List<PhotoCall> = emptyList(), val loading: Boolean = true, val errorRes: Int? = null)

class NotificationsViewModel : ViewModel() {
    private val _state = MutableStateFlow(PhotoCallsLoad())
    val state: StateFlow<PhotoCallsLoad> = _state.asStateFlow()

    /** Đọc lại mỗi lần vào tab (số ảnh đã nhận đổi sau khi khách gửi). Đang có danh sách thì đọc ngầm, lỗi mạng thì giữ. */
    fun load() {
        _state.update { it.copy(loading = it.calls.isEmpty(), errorRes = null) }
        viewModelScope.launch {
            try {
                val calls = AppGraph.trainingPhotos.calls()
                _state.update { it.copy(calls = calls, loading = false) }
            } catch (e: Exception) {
                _state.update { it.copy(loading = false, errorRes = ErrorMessages.of(e)) }
            }
        }
    }
}

/** Tab chuông: server chưa có API thông báo chung, hiện chỉ có lời nhờ góp ảnh của quản trị viên. */
@Composable
fun NotificationsRoute(onMenu: () -> Unit, onTab: (BumpTab) -> Unit, onPhotoCall: (PhotoCall) -> Unit) {
    val vm: NotificationsViewModel = viewModel()
    LaunchedEffect(Unit) { vm.load() }
    val s by vm.state.collectAsStateWithLifecycle()
    val items = s.calls.map {
        NotificationItem(
            "photo-call-${it.foodId}", NotificationKind.PhotoCall,
            text = stringResource(R.string.photo_call_text, it.foodName),
            timeText = stringResource(R.string.photo_call_received, it.received, it.target),
            unread = false, lang = currentAppLanguage(), photoCall = it,
        )
    }
    NotificationsScreen(
        NotificationsUiState(items, s.loading, s.errorRes),
        onMenu = onMenu, onOpen = { it.photoCall?.let(onPhotoCall) }, onSelectTab = onTab, onRetry = vm::load,
    )
}
