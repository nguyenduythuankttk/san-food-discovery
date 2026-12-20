package com.pbl4.food.v2.ui.home

import android.net.ConnectivityManager
import android.net.Network
import android.net.NetworkCapabilities
import android.view.Gravity
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.derivedStateOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.lerp
import androidx.compose.ui.graphics.toArgb
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import com.pbl4.food.v2.ui.i18n.stringResource
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.dp
import androidx.compose.ui.viewinterop.AndroidView
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleEventObserver
import androidx.lifecycle.compose.LocalLifecycleOwner
import com.pbl4.food.v2.BuildConfig
import com.pbl4.food.v2.R
import com.pbl4.food.v2.ui.components.FoodSticker
import com.pbl4.food.v2.ui.components.scaled
import com.pbl4.food.v2.ui.theme.BumpColors
import com.pbl4.food.v2.ui.theme.BumpTheme
import kotlinx.coroutines.delay
import vn.vietmap.vietmapsdk.Vietmap
import vn.vietmap.vietmapsdk.camera.CameraUpdateFactory
import vn.vietmap.vietmapsdk.geometry.LatLngBounds
import vn.vietmap.vietmapsdk.maps.MapView
import vn.vietmap.vietmapsdk.maps.Style
import vn.vietmap.vietmapsdk.maps.VietMapGL
import vn.vietmap.vietmapsdk.maps.VietMapGLOptions
import vn.vietmap.vietmapsdk.style.layers.BackgroundLayer
import vn.vietmap.vietmapsdk.style.layers.FillLayer
import vn.vietmap.vietmapsdk.style.layers.Layer
import vn.vietmap.vietmapsdk.style.layers.LineLayer
import vn.vietmap.vietmapsdk.style.layers.Property
import vn.vietmap.vietmapsdk.style.layers.PropertyFactory
import vn.vietmap.vietmapsdk.style.layers.SymbolLayer
import kotlin.math.roundToInt
import vn.vietmap.vietmapsdk.geometry.LatLng as VmLatLng

/** Có key Vietmap trong bản build (Mobile/local.properties) thì Trang chủ dùng bản đồ thật. */
internal val hasVietmapKey: Boolean get() = BuildConfig.VIETMAP_API_KEY.isNotEmpty()

// style vector của Vietmap (như tab Bản đồ app cũ): tile đã mã hoá, chỉ SDK Vietmap đọc được; lớp nào cũng tô lại được
internal const val STYLE_URL = "https://maps.vietmap.vn/maps/styles/tm/style.json?apikey="
private const val TRAIL_RADIUS_M = 200.0 // spec 1.8: vệt bán kính 150–300 m
private val DANANG = VmLatLng(16.0544, 108.2022) // chưa có vị trí lẫn quán: mở ở Đà Nẵng (nơi demo)
private const val ME_ZOOM = 14.5 // camera về vị trí của tôi
// thu nhỏ dưới mức này thì ẩn ghim "vị trí của tôi" (người dùng 25/11); zoom 13 ≈ 6–7 km bề ngang màn, chỉnh ở đây
private const val ME_MIN_ZOOM = 13.0
private const val OVERVIEW_MAX_ZOOM = 13f
private const val MAP_LOAD_TIMEOUT_MS = 12_000L

private enum class Framed { None, Pins, Me }

/**
 * Bản đồ Vietmap thật của Trang chủ (A6, spec 1.8). Style tô lại ngay khi nạp: nền chàm, mọi con đường một màu xám
 * chàm sáng hơn nền, ẩn địa điểm nền, tên đường từ zoom 15. Khi thu nhỏ giữ sông biển, địa giới và tên địa phương.
 * Vệt + ghim là Compose phủ trên bản đồ (cách tab Bản đồ app cũ), đặt theo projection và vẽ lại mỗi lần camera đổi,
 * nên dùng lại đúng ghim, sticker, vệt sơn xịt của khung minh hoạ.
 * Camera: có vị trí thì về vị trí của tôi; chưa có thì ôm các quán; không có gì thì Đà Nẵng.
 * Thu nhỏ bản đồ: ghim chồng nhau gom thành 1 ghim mang số quán (clusterPins), tính lại mỗi khi camera dừng;
 * bấm ghim gom thì phóng tới vừa các quán trong nhóm. Ghim "vị trí của tôi" ẩn khi zoom dưới [ME_MIN_ZOOM].
 * [HomeUiState.located] tăng (nút vị trí, rồi vị trí mới về) thì đưa camera về vị trí của tôi.
 */
@Composable
internal fun HomeVietmap(
    state: HomeUiState,
    pinSize: Dp,
    onPin: (MapPin) -> Unit,
    modifier: Modifier,
    reload: Int,
    onLoadFailure: (Boolean) -> Unit,
) {
    val c = BumpTheme.colors
    val context = LocalContext.current
    val lifecycle = LocalLifecycleOwner.current.lifecycle
    val density = LocalDensity.current
    var map by remember { mutableStateOf<VietMapGL?>(null) }
    var fullyRendered by remember { mutableStateOf(false) }
    val reportFailure by rememberUpdatedState(onLoadFailure)
    var tick by remember { mutableIntStateOf(0) } // tăng mỗi lần camera đổi: vẽ lại vệt, đặt lại ghim
    var idle by remember { mutableIntStateOf(0) } // tăng mỗi lần camera dừng: gom lại ghim
    var framed by remember { mutableStateOf(Framed.None) }
    val view = remember {
        Vietmap.getInstance(context)
        // TextureView như app cũ: vẽ đúng dưới các lớp Compose phủ lên (ghim, tấm kéo lên).
        // foregroundLoadColor: nền chàm khi style chưa nạp / mất mạng (mặc định của SDK là kem sáng)
        val options = VietMapGLOptions.createFromAttributes(context).textureMode(true).foregroundLoadColor(c.indigo.toArgb())
        MapView(context, options).apply {
            onCreate(null)
            // Thông báo của SDK có thể chứa URL kèm key, không hiển thị hay ghi log nguyên văn.
            addOnDidFailLoadingMapListener { reportFailure(true) }
            addOnDidFinishRenderingFrameListener { fullyRendered = it }
            // Tô lại mỗi lần style nạp xong, không qua callback của setStyle: nạp lỗi (mất mạng) thì SDK bỏ callback
            // nhưng có mạng lại vẫn tự nạp, ra style gốc của Vietmap (thử 20/12)
            addOnDidFinishLoadingStyleListener { map?.getStyle { restyle(it, c) } }
            getMapAsync { m ->
                m.uiSettings.isRotateGesturesEnabled = false
                m.uiSettings.isTiltGesturesEnabled = false
                m.uiSettings.isCompassEnabled = false
                // spec 1.8: logo + nút ghi công Vietmap sang góc dưới phải (góc trái có 2 nút vuông của tấm kéo lên)
                m.uiSettings.setLogoGravity(Gravity.BOTTOM or Gravity.END)
                m.uiSettings.setLogoMargins(0, 0, px(density, 8), px(density, 8))
                m.uiSettings.setAttributionGravity(Gravity.BOTTOM or Gravity.END)
                m.uiSettings.setAttributionMargins(0, 0, px(density, 8), px(density, 34))
                m.moveCamera(CameraUpdateFactory.newLatLngZoom(DANANG, 12.0))
                m.addOnCameraMoveListener { tick++ }
                m.addOnCameraIdleListener {
                    tick++
                    idle++
                }
                map = m
            }
        }
    }
    DisposableEffect(lifecycle) {
        val observer = LifecycleEventObserver { _, event ->
            when (event) {
                Lifecycle.Event.ON_START -> view.onStart()
                Lifecycle.Event.ON_RESUME -> view.onResume()
                Lifecycle.Event.ON_PAUSE -> view.onPause()
                Lifecycle.Event.ON_STOP -> view.onStop()
                else -> Unit
            }
        }
        lifecycle.addObserver(observer)
        onDispose {
            lifecycle.removeObserver(observer)
            if (lifecycle.currentState.isAtLeast(Lifecycle.State.RESUMED)) view.onPause()
            if (lifecycle.currentState.isAtLeast(Lifecycle.State.STARTED)) view.onStop()
            view.onDestroy()
        }
    }
    val online = rememberOnline()
    LaunchedEffect(map, reload) {
        val m = map ?: return@LaunchedEffect
        // "Thử lại" khi vẫn mất mạng: giữ phần bản đồ đã có (gỡ style lúc này để lại màn đen), thông báo hiện lại ở dưới
        if (reload > 0 && !online) return@LaunchedEffect
        fullyRendered = false
        // SDK 4.1.1 giữ cả ô tải lỗi nếu nạp lại cùng nguồn. Gỡ nguồn cũ trước, giữ nguyên camera.
        if (reload > 0) m.setStyle(Style.Builder())
        m.setStyle(Style.Builder().fromUri(STYLE_URL + BuildConfig.VIETMAP_API_KEY))
    }
    // SDK có thể tải được style nhưng không báo lỗi khi các ô bản đồ thất bại.
    // Tính lại thời gian chờ khi camera dừng, bỏ thông báo nếu mạng phục hồi.
    // Mất mạng thì ô lỗi vẫn tính là "vẽ xong" (20/12: thu nhỏ ra bản đồ trống, không báo): báo theo mạng của máy.
    LaunchedEffect(map, reload, idle, fullyRendered, online) {
        if (map == null) return@LaunchedEffect
        if (!fullyRendered) delay(MAP_LOAD_TIMEOUT_MS)
        reportFailure(!fullyRendered || !online)
    }
    LaunchedEffect(map, state.meLatLng, state.pins) {
        val m = map ?: return@LaunchedEffect
        val me = state.meLatLng
        if (me != null && framed != Framed.Me) {
            m.animateCamera(CameraUpdateFactory.newLatLngZoom(VmLatLng(me.latitude, me.longitude), ME_ZOOM))
            framed = Framed.Me
        } else if (me == null && framed == Framed.None && state.pins.isNotEmpty()) {
            val points = state.pins.map { VmLatLng(it.lat, it.lng) }
            m.moveCamera(
                if (spreadOf(points) < 0.0005) CameraUpdateFactory.newLatLngZoom(points.first(), 15.0)
                else fitUpdate(points, density, state.locationMissing),
            )
            framed = Framed.Pins
        }
    }
    LaunchedEffect(map, state.located) {
        val m = map ?: return@LaunchedEffect
        val me = state.meLatLng ?: return@LaunchedEffect
        // đang phóng gần hơn thì giữ độ phóng, chỉ dời về tôi
        if (state.located > 0) m.animateCamera(CameraUpdateFactory.newLatLngZoom(VmLatLng(me.latitude, me.longitude), maxOf(m.cameraPosition.zoom, ME_ZOOM)))
    }

    val description = stringResource(R.string.cd_map_placeholder)
    val pinPx = with(density) { pinSize.toPx() }
    // 2 ghim cách nhau dưới 1 bề ngang khung ghim (như Pin: size × 0,19/0,15) thì chồng lên nhau: gom
    val clusterPx = pinPx * (0.19f / 0.15f)
    val groups = remember(map, state.pins, idle, clusterPx) {
        val proj = map?.projection ?: return@remember state.pins.map { listOf(it) }
        clusterPins(state.pins.map { proj.toScreenLocation(VmLatLng(it.lat, it.lng)).let { p -> Offset(p.x, p.y) } }, clusterPx)
            .map { g -> g.map { state.pins[it] } }
    }
    Box(modifier.clipToBounds()) {
        AndroidView({ view }, Modifier.fillMaxSize().semantics { contentDescription = description })
        val m = map ?: return@Box
        // SDK trả "mét / điểm ảnh logic" (dp của MapView), còn toScreenLocation và Canvas dùng px thật
        val pxPerMapDp = view.resources.displayMetrics.density
        Canvas(Modifier.fillMaxSize()) {
            if (tick < 0) return@Canvas // đọc tick: vẽ lại khi camera đổi
            val proj = m.projection
            state.trails.forEach { t ->
                val p = proj.toScreenLocation(VmLatLng(t.lat, t.lng))
                // bán kính theo mét; zoom rất gần thì chặn 0,3 bề ngang để vệt không phủ kín màn
                val r = (TRAIL_RADIUS_M / proj.getMetersPerPixelAtLatitude(t.lat) * pxPerMapDp).toFloat().coerceAtMost(size.width * 0.3f)
                drawTrail(Offset(p.x, p.y), r, trailColor(t.region, c), (t.lat * 1e4 + t.lng * 7e3).toInt())
            }
        }
        // nhóm đầu vẽ sau cùng để nằm trên; ghim nhóm đứng ở quán đầu nhóm
        groups.asReversed().forEach { g ->
            val pin = g.first()
            key(pin.storeId, pin.foodName) {
                Pin(
                    size = pinSize,
                    onClick = {
                        val points = g.map { VmLatLng(it.lat, it.lng) }
                        when {
                            g.size == 1 -> onPin(pin)
                            // các quán gần như trùng chỗ (~10 m): phóng mấy cũng không tách được, mở quán đầu nhóm
                            spreadOf(points) < 1e-4 -> onPin(pin)
                            else -> m.animateCamera(fitUpdate(points, density, state.locationMissing))
                        }
                    },
                    description = g.joinToString { it.foodName },
                    modifier = Modifier.offset { m.screenOffset(pin.lat, pin.lng, tick, pinPx / 2, pinPx) },
                ) { hole ->
                    if (g.size == 1) FoodSticker(contentDescription = "", size = hole, food = pin.foodName) else ClusterCount(g.size, hole)
                }
            }
        }
        // derivedStateOf: chỉ dựng lại khi qua ngưỡng zoom, không phải mỗi khung hình camera
        val showMe by remember(m) { derivedStateOf { tick >= 0 && m.cameraPosition.zoom >= ME_MIN_ZOOM } }
        if (showMe) state.meLatLng?.let { me ->
            Pin(
                size = pinSize * 0.8f,
                onClick = {},
                description = stringResource(R.string.cd_my_location),
                modifier = Modifier.offset { m.screenOffset(me.latitude, me.longitude, tick, pinPx * 0.4f, pinPx * 0.8f) },
            ) { hole -> LogoS(hole) }
        }
    }
}

/** Góc trên trái của ghim để đầu nhọn chỉ đúng toạ độ; [tick] chỉ để đọc state camera (đặt lại khi camera đổi). */
private fun VietMapGL.screenOffset(lat: Double, lng: Double, tick: Int, dx: Float, dy: Float): IntOffset {
    if (tick < 0) return IntOffset.Zero
    val p = projection.toScreenLocation(VmLatLng(lat, lng))
    return IntOffset((p.x - dx).roundToInt(), (p.y - dy).roundToInt())
}

private fun px(density: Density, dp: Int): Int = with(density) { dp.dp.roundToPx() }

/**
 * Máy có Internet thật không: mạng mặc định đã được Android kiểm tra (VALIDATED). Chỉ "đã nối" chưa đủ:
 * 4G hết lưu lượng vẫn báo nối mà không ra được mạng (Samsung 20/12).
 */
@Composable
private fun rememberOnline(): Boolean {
    val context = LocalContext.current
    val cm = remember(context) { context.getSystemService(ConnectivityManager::class.java) }
    var online by remember(cm) { mutableStateOf(cm.validated(cm.activeNetwork)) }
    DisposableEffect(cm) {
        val callback = object : ConnectivityManager.NetworkCallback() {
            override fun onCapabilitiesChanged(network: Network, caps: NetworkCapabilities) {
                online = caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_VALIDATED)
            }
            override fun onLost(network: Network) { online = false }
        }
        cm.registerDefaultNetworkCallback(callback)
        onDispose { cm.unregisterNetworkCallback(callback) }
    }
    return online
}

private fun ConnectivityManager.validated(network: Network?): Boolean =
    getNetworkCapabilities(network)?.hasCapability(NetworkCapabilities.NET_CAPABILITY_VALIDATED) == true

/** Độ trải (độ vĩ + độ kinh) của 1 nhóm điểm; 1e-4 ≈ 10 m. */
private fun spreadOf(points: List<VmLatLng>): Double =
    points.maxOf { it.latitude } - points.minOf { it.latitude } + points.maxOf { it.longitude } - points.minOf { it.longitude }

/**
 * Camera vừa các điểm: chừa trên cho thân ghim (đầu nhọn ở toạ độ, thân ở phía trên) và câu nhắc vị trí nếu đang hiện
 * ([hint]), chừa đáy cho hàng nút vuông và nút vị trí phía trên cần gạt (đỉnh nút ~160dp trên đáy bản đồ ở bề ngang 360).
 */
private fun fitUpdate(points: List<VmLatLng>, density: Density, hint: Boolean) =
    CameraUpdateFactory.newLatLngBounds(
        LatLngBounds.Builder().includes(points).build(),
        px(density, 48), px(density, if (hint) 176 else 96), px(density, 48), px(density, 168),
    )

/** Lòng ghim gom: số quán, chữ đậm màu mực trên nền kem (không có mockup: giữ khung ghim, thay sticker bằng số). */
@Composable
private fun ClusterCount(count: Int, size: Dp) {
    val c = BumpTheme.colors
    Box(Modifier.size(size).background(c.paper, CircleShape), contentAlignment = Alignment.Center) {
        Text(count.toString(), style = scaled(with(LocalDensity.current) { (size * 0.5f).toSp() }, FontWeight.Bold), color = c.ink, maxLines = 1)
    }
}

/** Style tm không có đường dưới zoom 6. Giữ các lớp tổng quan đến khi phóng vào khu phố. */
private fun restyle(style: Style, c: BumpColors) {
    val layers = style.layers
    // Nếu nhà cung cấp đổi cấu trúc style, giữ bản đồ gốc thay vì ẩn hết các lớp.
    if (layers.none { it is LineLayer && it.sourceLayer == "road" }) return
    val road = lerp(c.indigo, c.paper, 0.14f).toArgb()
    val water = lerp(c.indigo, c.moss, 0.55f).toArgb()
    layers.forEach { layer ->
        when {
            layer is BackgroundLayer -> layer.setProperties(PropertyFactory.backgroundColor(c.indigo.toArgb()))
            layer is LineLayer && layer.sourceLayer == "road" -> layer.setProperties(PropertyFactory.lineColor(road))
            layer is FillLayer && layer.sourceLayer in listOf("water", "island") -> {
                layer.overviewOnly()
                layer.setProperties(PropertyFactory.fillColor(if (layer.sourceLayer == "water") water else c.indigo.toArgb()))
            }
            layer is LineLayer && layer.sourceLayer == "admin_line" -> {
                layer.overviewOnly()
                layer.setProperties(PropertyFactory.lineColor(c.paper.copy(alpha = 0.35f).toArgb()))
            }
            layer is SymbolLayer && layer.sourceLayer in listOf("road", "admin_point", "place") -> {
                if (layer.sourceLayer == "road") layer.minZoom = 15f
                else layer.overviewOnly()
                layer.setProperties(
                    PropertyFactory.textColor(c.paper.copy(alpha = 0.6f).toArgb()),
                    PropertyFactory.textHaloColor(c.indigo.toArgb()),
                )
            }
            else -> layer.setProperties(PropertyFactory.visibility(Property.NONE))
        }
    }
}

private fun Layer.overviewOnly() {
    if (minZoom >= OVERVIEW_MAX_ZOOM) setProperties(PropertyFactory.visibility(Property.NONE))
    else maxZoom = minOf(maxZoom, OVERVIEW_MAX_ZOOM)
}
