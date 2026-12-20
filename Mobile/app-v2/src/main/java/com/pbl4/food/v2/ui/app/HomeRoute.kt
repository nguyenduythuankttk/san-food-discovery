package com.pbl4.food.v2.ui.app

import android.Manifest
import android.content.Context
import android.content.Intent
import android.location.LocationManager
import android.provider.Settings
import androidx.activity.compose.LocalActivity
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.platform.LocalContext
import androidx.core.app.ActivityCompat
import androidx.core.location.LocationManagerCompat
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.ViewModel
import androidx.lifecycle.compose.LifecycleEventEffect
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewModelScope
import androidx.lifecycle.viewmodel.compose.viewModel
import com.pbl4.food.v2.data.AppGraph
import com.pbl4.food.v2.data.CheckinItem
import com.pbl4.food.v2.data.LatLng
import com.pbl4.food.v2.data.LocationReader
import com.pbl4.food.v2.data.Store
import com.pbl4.food.v2.ui.components.BumpTab
import com.pbl4.food.v2.ui.home.HomeScreen
import com.pbl4.food.v2.ui.home.buildHome
import com.pbl4.food.v2.ui.home.hasVietmapKey
import com.pbl4.food.v2.ui.phonescan.openAppSettings
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

/** Dữ liệu thô Trang chủ; đổi sang dữ liệu màn bằng buildHome (hàm thuần, có test). */
data class HomeLoadState(
    val stores: List<Store> = emptyList(),
    val checkins: List<CheckinItem> = emptyList(),
    val me: LatLng? = null,
    /** Đã thử đọc vị trí xong (có hay không): chỉ khi đó mới hiện câu nhắc bật vị trí, tránh nháy lúc đang đọc */
    val locateDone: Boolean = false,
    /** Đếm lần bấm nút vị trí + lần vị trí mới của nó về (HomeUiState.located) */
    val located: Int = 0,
)

/**
 * Trang chủ (A6, Q6 mục 1). Mỗi lần vào màn / quay lại app: đọc check-in (vệt) và mọi quán (GET /stores, mọi trang;
 * người dùng 23/11: bản đồ luôn hiện mọi quán, vị trí chỉ để đưa camera về và chọn quán gần nhất). Lỗi mạng: giữ dữ liệu đang có.
 * Không tự bật hộp xin quyền vị trí: chưa có vị trí thì màn hiện câu nhắc + nút "Cho phép".
 */
class HomeViewModel : ViewModel() {
    private val _state = MutableStateFlow(HomeLoadState())
    val state: StateFlow<HomeLoadState> = _state.asStateFlow()
    private var job: Job? = null

    fun refresh(context: Context) {
        if (job?.isActive == true) return
        val app = context.applicationContext
        job = viewModelScope.launch {
            launch { runCatching { AppGraph.checkins.list() }.onSuccess { c -> _state.update { it.copy(checkins = c) } } }
            launch { runCatching { AppGraph.stores.list() }.onSuccess { s -> _state.update { it.copy(stores = s) } } }
            val me = runCatching { LocationReader.current(app) }.getOrNull() // chưa có quyền / tắt định vị: null
            _state.update { it.copy(me = me, locateDone = true) }
        }
    }

    /**
     * Nút vị trí: đưa camera về vị trí đang có ngay, rồi đọc vị trí mới (người dùng có thể đã đi xa từ lần vào màn)
     * và đưa về lần nữa. Đọc hỏng thì giữ vị trí cũ.
     */
    fun locate(context: Context) {
        val app = context.applicationContext
        _state.update { it.copy(located = it.located + 1) }
        viewModelScope.launch {
            val me = runCatching { LocationReader.current(app) }.getOrNull() ?: return@launch
            _state.update { it.copy(me = me, locateDone = true, located = it.located + 1) }
        }
    }
}

@Composable
internal fun HomeRoute(
    onMenu: () -> Unit,
    onNotifications: () -> Unit,
    onSearch: () -> Unit,
    onTab: (BumpTab) -> Unit,
    onStore: (Long) -> Unit,
    onNearby: () -> Unit,
    onCamera: () -> Unit,
) {
    val vm: HomeViewModel = viewModel()
    val context = LocalContext.current
    val state by vm.state.collectAsStateWithLifecycle()
    // vào màn, và quay lại sau hộp xin quyền / màn cài đặt vị trí: đọc lại
    LifecycleEventEffect(Lifecycle.Event.ON_RESUME) { vm.refresh(context) }
    val activity = LocalActivity.current
    val rationale = { activity != null && ActivityCompat.shouldShowRequestPermissionRationale(activity, Manifest.permission.ACCESS_FINE_LOCATION) }
    var rationaleBefore by rememberSaveable { mutableStateOf(false) }
    var nearbyOnly by rememberSaveable { mutableStateOf(false) }
    val askLocation = rememberLauncherForActivityResult(ActivityResultContracts.RequestMultiplePermissions()) { result ->
        // MOB-EXP-004: đã từ chối vĩnh viễn thì hệ thống trả "từ chối" ngay, không hiện hộp -> mở trang quyền của app trong Cài đặt
        val granted = result.values.any { it }
        // Lượt tải quán ban đầu có thể chưa xong nên refresh() vẫn đang bị chặn.
        if (granted) vm.locate(context) else nearbyOnly = false
        if (permissionBlocked(granted, rationaleBefore, rationale())) openAppSettings(context)
    }
    val ui = remember(state, nearbyOnly) {
        buildHome(state.stores, state.checkins, state.me, locationMissing = state.locateDone && state.me == null, nearbyOnly = nearbyOnly)
            .copy(located = state.located)
    }
    HomeScreen(
        ui,
        onMenu = onMenu,
        onNotifications = onNotifications,
        onSearch = onSearch,
        onPin = { pin -> pin.storeId?.let(onStore) },
        onCart = onNearby, // spec 1.18: "Xe đẩy" mở Quán gần đây (Trang 8)
        onStore = { ui.nearestStoreId?.let(onStore) ?: onNearby() },
        onSelectTab = onTab,
        onCamera = onCamera,
        useVietmap = hasVietmapKey,
        onNearbyOnly = { nearbyOnly = it },
        onLocate = { vm.locate(context) },
        onEnableLocation = {
            val lm = context.getSystemService(LocationManager::class.java)
            when {
                !LocationReader.hasPermission(context) -> {
                    rationaleBefore = rationale()
                    askLocation.launch(arrayOf(Manifest.permission.ACCESS_FINE_LOCATION, Manifest.permission.ACCESS_COARSE_LOCATION))
                }
                lm != null && !LocationManagerCompat.isLocationEnabled(lm) ->
                    context.startActivity(Intent(Settings.ACTION_LOCATION_SOURCE_SETTINGS))
                else -> vm.refresh(context) // có quyền, định vị đang bật mà chưa đọc được (trong nhà, hết 8 giây): đọc lại
            }
        },
    )
}

/**
 * Hộp xin quyền không hiện (đã từ chối vĩnh viễn): bị từ chối mà trước và sau khi xin đều không cần giải thích.
 * Trước = true là lần xin thứ 2, hộp có hiện, người dùng vừa bấm từ chối -> không đẩy sang Cài đặt.
 * ponytail: lần xin đầu mà người dùng chạm ra ngoài hộp (không tính là từ chối) cũng ra true -> mở Cài đặt; chấp nhận.
 */
internal fun permissionBlocked(granted: Boolean, rationaleBefore: Boolean, rationaleAfter: Boolean) =
    !granted && !rationaleBefore && !rationaleAfter
