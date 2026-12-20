package com.pbl4.food.v2.ui.home

import com.pbl4.food.v2.ui.i18n.translatedText
import androidx.compose.ui.res.painterResource
import com.pbl4.food.v2.ui.components.BumpIcons
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.animation.core.animateDpAsState
import androidx.compose.foundation.selection.toggleable
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.semantics.clearAndSetSemantics
import com.pbl4.food.v2.ui.components.ColorIcon
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Menu
import androidx.compose.material.icons.filled.Notifications
import androidx.compose.material.icons.filled.Search
import androidx.compose.material3.Icon
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.StrokeCap
import com.pbl4.food.v2.ui.i18n.stringResource
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.coerceIn
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.max
import androidx.compose.ui.unit.min
import androidx.compose.ui.unit.sp
import com.pbl4.food.v2.R
import com.pbl4.food.v2.data.LatLng
import com.pbl4.food.v2.ui.components.BumpBottomNav
import com.pbl4.food.v2.ui.components.BumpButton
import com.pbl4.food.v2.ui.components.BumpHeader
import com.pbl4.food.v2.ui.components.BumpScale
import com.pbl4.food.v2.ui.components.BumpTab
import com.pbl4.food.v2.ui.components.FoodSticker
import com.pbl4.food.v2.ui.components.HeaderAction
import com.pbl4.food.v2.ui.components.HomeSheet
import com.pbl4.food.v2.ui.components.StoreCardInfo
import com.pbl4.food.v2.ui.components.handBorder
import com.pbl4.food.v2.ui.components.paperGrain
import com.pbl4.food.v2.ui.components.scaled
import com.pbl4.food.v2.ui.theme.BumpColors
import com.pbl4.food.v2.ui.theme.BumpTheme
import kotlin.random.Random

/** Miền của quán: quyết định màu vệt "đã đi qua" (spec 1.8). */
enum class Region { North, Central, South }

/**
 * Một ghim trên bản đồ. [x], [y]: vị trí tương đối 0..1 trong khung bản đồ minh hoạ (bản không có key Vietmap);
 * [lat], [lng]: toạ độ thật cho bản đồ Vietmap. [foodName]: khoá sticker + chữ cho TalkBack (ghim quán thật mang tên
 * quán nên ra hình bát trống; sticker món trong ghim làm sau, Q6 mục 3). [storeId] null = dữ liệu giả.
 */
@Immutable
data class MapPin(
    val foodName: String,
    val x: Float,
    val y: Float,
    val storeId: Long? = null,
    val lat: Double = 0.0,
    val lng: Double = 0.0,
)

/** Một vệt "đã đi qua" quanh một check-in; [radius] tương đối theo bề ngang khung minh hoạ; [lat], [lng] cho Vietmap. */
@Immutable
data class TrailMark(
    val x: Float,
    val y: Float,
    val region: Region,
    val radius: Float = 0.18f,
    val lat: Double = 0.0,
    val lng: Double = 0.0,
)

/** Dữ liệu Home: mọi quán từ GET /stores, vệt từ GET /checkins (buildHome). */
@Immutable
data class HomeUiState(
    val pins: List<MapPin>,
    val trails: List<TrailMark>,
    /** Vị trí của tôi (tương đối 0..1); null = chưa có quyền vị trí */
    val me: Offset?,
    val nearestStore: StoreCardInfo?,
    /** Quán của thẻ ở tấm kéo lên ([nearestStore]) để mở Trang 9; null = dữ liệu giả / chưa có quán */
    val nearestStoreId: Long? = null,
    /** Vị trí thật của tôi cho bản đồ Vietmap; null = chưa có */
    val meLatLng: LatLng? = null,
    /** Chưa lấy được vị trí: hiện câu nhắc + nút bật vị trí trên bản đồ (Q6 mục 1) */
    val locationMissing: Boolean = false,
    /** Chỉ bật "Trong 5 km" sau khi đã có vị trí và lọc ghim. */
    val nearbyOnly: Boolean = false,
    /** Tăng khi bấm nút vị trí và khi vị trí mới của lần bấm đó về: bản đồ Vietmap đưa camera về [meLatLng] */
    val located: Int = 0,
)

/**
 * Home — Bản đồ (mockup bump-home.png, 2 trạng thái thu gọn / kéo lên). Bố cục theo bề ngang W (spec 1.14,
 * số đo ở khung-con-thieu.md): header = thanh trạng thái + 64dp hàng tiêu đề + 52dp ô tìm kiếm vắt ngang 3 khối;
 * bản đồ phủ phần còn lại; nút vuông 0,19W (52–72dp); thẻ trong tấm kéo lên cao 0,4W; thanh dưới luôn hiện,
 * tấm kéo lên nằm trên thanh (spec 1.11). Tab sáng: nhà (người dùng chốt 13/11; mockup tô la bàn).
 * Bản đồ: [useVietmap] = bản đồ Vietmap thật (A6, có key); không thì khung minh hoạ vẽ bằng code (preview, bản không key).
 */
@Composable
fun HomeScreen(
    state: HomeUiState,
    onMenu: () -> Unit,
    onNotifications: () -> Unit,
    onSearch: () -> Unit,
    onPin: (MapPin) -> Unit,
    onCart: () -> Unit,
    onStore: () -> Unit,
    onSelectTab: (BumpTab) -> Unit,
    modifier: Modifier = Modifier,
    hasNewNotification: Boolean = false,
    initiallyExpanded: Boolean = false,
    onCamera: (() -> Unit)? = null,
    useVietmap: Boolean = false,
    onEnableLocation: () -> Unit = {},
    onNearbyOnly: (Boolean) -> Unit = {},
    /** Nút vị trí: đọc lại vị trí, tăng [HomeUiState.located] */
    onLocate: () -> Unit = {},
) {
    val c = BumpTheme.colors
    var expanded by remember { mutableStateOf(initiallyExpanded) }
    BoxWithConstraints(modifier.fillMaxSize()) {
        val w = maxWidth
        val side = max(w * 0.05f, 16.dp)
        val square = (w * 0.19f).coerceIn(52.dp, 72.dp)
        val cardH = (w * 0.4f).coerceIn(140.dp, 200.dp)
        val pinSize = (w * 0.15f).coerceIn(40.dp, 56.dp)
        Scaffold(
            containerColor = c.indigo,
            contentWindowInsets = WindowInsets(0, 0, 0, 0),
            topBar = {
                BumpHeader(
                    title = stringResource(R.string.home_title),
                    start = HeaderAction(BumpIcons.Menu, stringResource(R.string.cd_menu), onMenu),
                    end = listOf(
                        HeaderAction(BumpIcons.Bell, stringResource(R.string.cd_nav_notifications), onNotifications, badge = hasNewNotification),
                    ),
                    bottomHeight = 60.dp,
                    bottom = { SearchField(onSearch, Modifier.padding(horizontal = side * 1.2f)) },
                )
            },
            // Tab nhà sáng (người dùng chốt 13/11: la bàn = Ba miền; mockup Home tô la bàn)
            bottomBar = { BumpBottomNav(selected = BumpTab.Home, onSelect = onSelectTab) },
        ) { innerPadding ->
            Box(
                Modifier
                    .padding(innerPadding)
                    .fillMaxSize(),
            ) {
                var mapFailed by remember(useVietmap) { mutableStateOf(false) }
                var reload by remember(useVietmap) { mutableIntStateOf(0) }
                if (useVietmap) {
                    HomeVietmap(state, pinSize, onPin, Modifier.fillMaxSize(), reload, onLoadFailure = { mapFailed = it })
                } else MapPlaceholder(state, pinSize, onPin, Modifier.fillMaxSize())
                if (mapFailed || state.locationMissing) {
                    Column(
                        Modifier.align(Alignment.TopCenter).padding(horizontal = side, vertical = 12.dp),
                        verticalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        if (mapFailed) {
                            MapHint(stringResource(R.string.home_map_error), stringResource(R.string.common_retry)) {
                                mapFailed = false
                                reload++
                            }
                        }
                        if (state.locationMissing) {
                            MapHint(stringResource(R.string.error_location_required), stringResource(R.string.location_allow), onEnableLocation)
                        }
                    }
                }
                HomeSheet(
                    expanded = expanded,
                    onExpandedChange = { expanded = it },
                    store = state.nearestStore,
                    onCart = onCart,
                    onStore = onStore,
                    squareSize = square,
                    cardHeight = cardH,
                    sidePadding = side,
                    modifier = Modifier.align(Alignment.BottomCenter),
                    onCamera = onCamera,
                ) {
                    // thiếu quyền / tắt định vị: nút vị trí và bật cần gạt (lọc cần vị trí) mở luồng bật vị trí;
                    // cần gạt vẫn nhận lựa chọn, vị trí về thì lọc
                    MapControls(
                        nearbyOnly = state.nearbyOnly,
                        rowHeight = square,
                        onLocate = { if (state.locationMissing) onEnableLocation() else onLocate() },
                        onNearbyOnly = {
                            onNearbyOnly(it)
                            if (it && state.locationMissing) onEnableLocation()
                        },
                    )
                }
            }
        }
    }
}

/** Ô tìm kiếm trong header: nền kem viền đen mực, kính lúp, KHÔNG có chữ gợi ý (spec 1.6). Bấm mở màn tìm kiếm. */
@Composable
private fun SearchField(onClick: () -> Unit, modifier: Modifier = Modifier) {
    val c = BumpTheme.colors
    val shape = RoundedCornerShape(12.dp)
    val description = stringResource(R.string.cd_search)
    Row(
        modifier
            .fillMaxWidth()
            .height(44.dp)
            .clip(shape)
            .background(c.paper)
            .clickable(role = Role.Button, onClick = onClick)
            .handBorder(c.ink, shape, seed = 241)
            .semantics { contentDescription = description }
            .padding(horizontal = 12.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Icon(painterResource(BumpIcons.Search), contentDescription = null, tint = c.ink, modifier = Modifier.size(24.dp))
    }
}

/** Lỗi tải bản đồ và thiếu quyền vị trí có cách xử lý riêng. */
@Composable
private fun MapHint(message: String, action: String, onClick: () -> Unit) {
    val c = BumpTheme.colors
    Row(
        Modifier
            .fillMaxWidth()
            .background(c.ink.copy(alpha = 0.92f), RoundedCornerShape(14.dp))
            .padding(start = 14.dp, end = 8.dp, top = 8.dp, bottom = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text(
            message,
            style = scaled(BumpScale.sp(0.042f, 14f, 18f), FontWeight.Normal),
            color = c.paper,
            modifier = Modifier.weight(1f).padding(end = 8.dp),
        )
        BumpButton(action, onClick, Modifier.height(44.dp), textSize = 16.sp, horizontalPadding = 12.dp)
    }
}

/**
 * Góc dưới phải, ngang hàng nút vuông (người dùng 25/11, không có mockup): cần gạt lọc quán "Tất cả quán" /
 * "Trong 5 km", nút về vị trí của tôi ở trên. Thay 2 nút viên thuốc giữa mép trên bản đồ (23/11).
 */
@Composable
private fun MapControls(nearbyOnly: Boolean, rowHeight: Dp, onLocate: () -> Unit, onNearbyOnly: (Boolean) -> Unit) {
    Column(horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(8.dp)) {
        LocateButton(onLocate)
        Box(Modifier.height(rowHeight), contentAlignment = Alignment.Center) { NearbySwitch(nearbyOnly, onNearbyOnly) }
    }
}

/** Nút tròn nền kem 48dp, ghim đỏ gạch, bóng như nút vuông. */
@Composable
private fun LocateButton(onClick: () -> Unit) {
    val c = BumpTheme.colors
    val description = stringResource(R.string.cd_my_location)
    Box(
        Modifier
            .size(48.dp)
            .shadow(6.dp, CircleShape, ambientColor = c.ink, spotColor = c.ink)
            .clip(CircleShape)
            .background(c.paper)
            .clickable(role = Role.Button, onClick = onClick)
            .handBorder(c.ink, CircleShape, seed = 263)
            .semantics { contentDescription = description },
        contentAlignment = Alignment.Center,
    ) { ColorIcon(BumpIcons.Pin, 28.dp, fill = c.brick) }
}

/**
 * Cần gạt nhỏ 48×28dp: bật ("Trong 5 km") = rãnh vàng nghệ, núm mực bên phải; tắt ("Tất cả quán") = rãnh mực, núm kem
 * bên trái (màu như nút lọc Trang 8). Dưới rãnh là nhãn chế độ đang chọn trên nền mực để đọc được trên vệt sơn.
 */
@Composable
private fun NearbySwitch(on: Boolean, onChange: (Boolean) -> Unit) {
    val c = BumpTheme.colors
    val description = stringResource(R.string.home_filter_near)
    val pill = RoundedCornerShape(50)
    val thumbX by animateDpAsState(if (on) 22.dp else 2.dp, label = "nearbyThumb")
    Column(
        Modifier
            .toggleable(value = on, role = Role.Switch, onValueChange = onChange)
            .semantics { contentDescription = description }
            .padding(vertical = 4.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(3.dp),
    ) {
        Box(
            Modifier
                .size(width = 48.dp, height = 28.dp)
                .clip(pill)
                .background(if (on) c.turmeric else c.ink.copy(alpha = 0.92f))
                .handBorder(if (on) c.ink else c.paper, pill, seed = 261, width = 2.dp),
        ) {
            Box(Modifier.offset { IntOffset(thumbX.roundToPx(), 2.dp.roundToPx()) }.size(24.dp).background(if (on) c.ink else c.paper, CircleShape))
        }
        Text(
            stringResource(if (on) R.string.home_filter_near else R.string.home_filter_all),
            style = scaled(12.sp, FontWeight.Bold),
            color = c.paper,
            maxLines = 1,
            modifier = Modifier
                .clearAndSetSemantics {} // TalkBack đọc tên + trạng thái của cần gạt, không đọc nhãn
                .background(c.ink.copy(alpha = 0.92f), pill)
                .padding(horizontal = 6.dp, vertical = 1.dp),
        )
    }
}

/** Màu vệt theo miền (spec 1.8). */
internal fun trailColor(region: Region, c: BumpColors): Color = when (region) {
    Region.North -> c.brick
    Region.Central -> c.turmeric
    Region.South -> c.moss
}

/**
 * Vệt đã đi qua kiểu SƠN XỊT (SUA-LAN-2 5B, được vẽ code: hình tròn + nhiễu): 4 vòng lệch tâm + hạt sơn bắn quanh
 * mép, độ đậm 35%. [seed] cố định theo vệt để hạt sơn không nhảy khi vẽ lại.
 */
internal fun DrawScope.drawTrail(center: Offset, r: Float, color: Color, seed: Int) {
    val spray = Random(seed)
    repeat(4) {
        val o = Offset((spray.nextFloat() - 0.5f) * r * 0.6f, (spray.nextFloat() - 0.5f) * r * 0.6f)
        drawCircle(color.copy(alpha = 0.35f / 2.2f), radius = r * (0.55f + spray.nextFloat() * 0.25f), center = center + o)
    }
    repeat(70) {
        val ang = spray.nextFloat() * 6.2832f
        val dist = r * (0.75f + spray.nextFloat() * 0.45f)
        drawCircle(color.copy(alpha = 0.35f), radius = (0.6f + spray.nextFloat() * 1.8f).dp.toPx(), center = center + Offset(kotlin.math.cos(ang) * dist, kotlin.math.sin(ang) * dist))
    }
}

/**
 * Khung bản đồ minh hoạ khi KHÔNG có key Vietmap (CI, preview, máy mới clone): nền chàm, đường phố nét kem mờ,
 * vệt "đã đi qua", ghim quán, ghim "S" vị trí của tôi, đặt theo vị trí tương đối x, y.
 */
@Composable
private fun MapPlaceholder(state: HomeUiState, maxPinSize: Dp, onPin: (MapPin) -> Unit, modifier: Modifier) {
    val c = BumpTheme.colors
    val description = stringResource(R.string.cd_map_placeholder)
    BoxWithConstraints(modifier.clipToBounds().semantics { contentDescription = description }) {
        val mapW = maxWidth
        val mapH = maxHeight
        // Trên bản đồ thấp, thu ghim theo chiều cao để các hàng trên cùng không che nhau.
        val pinSize = minOf(maxPinSize, mapH * 0.125f)
        // Khung ghim có đỉnh cao hơn điểm neo 1,6 lần kích thước danh nghĩa.
        fun pinOffset(x: Float, y: Float, size: Dp): Modifier {
            val half = size * 0.64f
            val left = (mapW * x).coerceIn(half, max(half, mapW - half))
            val bottom = (mapH * y).coerceIn(size * 1.6f, max(size * 1.6f, mapH))
            return Modifier.offset(x = left - size / 2, y = bottom - size)
        }
        Canvas(Modifier.fillMaxSize()) {
            // đường phố: nét kem 12% độ đặc, dày mỏng khác nhau, cố định theo seed
            val random = Random(17)
            repeat(26) {
                val horizontal = random.nextBoolean()
                val a = Offset(
                    if (horizontal) -20f else random.nextFloat() * size.width,
                    if (horizontal) random.nextFloat() * size.height else -20f,
                )
                val b = Offset(
                    if (horizontal) size.width + 20f else a.x + (random.nextFloat() - 0.5f) * size.width * 0.8f,
                    if (horizontal) a.y + (random.nextFloat() - 0.5f) * size.height * 0.5f else size.height + 20f,
                )
                drawLine(c.paper.copy(alpha = 0.12f), a, b, strokeWidth = (2 + random.nextFloat() * 6).dp.toPx(), cap = StrokeCap.Round)
            }
            state.trails.forEach { t ->
                drawTrail(Offset(t.x * size.width, t.y * size.height), t.radius * size.width, trailColor(t.region, c), (t.x * 1000 + t.y * 7).toInt())
            }
        }
        state.pins.forEach { pin ->
            Pin(
                size = pinSize,
                onClick = { onPin(pin) },
                description = translatedText(pin.foodName),
                modifier = pinOffset(pin.x, pin.y, pinSize),
            ) { hole -> FoodSticker(contentDescription = "", size = hole, food = pin.foodName) }
        }
        state.me?.let { me ->
            Pin(
                size = pinSize * 0.8f,
                onClick = {},
                description = stringResource(R.string.cd_my_location),
                modifier = pinOffset(me.x, me.y, pinSize * 0.8f),
            ) { hole -> LogoS(hole) }
        }
    }
}

/**
 * Ghim: khung pin_frame (lượt D, 305×384), [content] nhận cỡ lòng tròn (tâm 0,497 × 0,398 ảnh, đường kính 0,570 bề ngang ảnh).
 * Khung rộng = size × 0,19/0,15 (mockup Home: ghim 0,19W khi size = 0,15W); đầu nhọn chỉ đúng điểm
 * (mép trái nơi gọi + size/2, mép trên nơi gọi + size) như ghim cũ nên nơi gọi không đổi offset.
 */
@Composable
internal fun Pin(size: Dp, onClick: () -> Unit, description: String, modifier: Modifier, content: @Composable (hole: Dp) -> Unit) {
    val fw = size * (0.19f / 0.15f)
    val fh = fw * (384f / 305f)
    val hole = fw * 0.570f
    Box(
        modifier
            .offset(x = (size - fw) / 2, y = size - fh)
            .size(width = fw, height = fh)
            .clickable(role = Role.Button, onClick = onClick)
            .semantics(mergeDescendants = true) { contentDescription = description },
    ) {
        androidx.compose.foundation.Image(androidx.compose.ui.res.painterResource(R.drawable.pin_frame), contentDescription = null, modifier = Modifier.fillMaxSize())
        Box(
            Modifier.offset(x = fw * 0.497f - hole / 2, y = fh * 0.398f - hole / 2).size(hole),
            contentAlignment = Alignment.Center,
        ) { content(hole) }
    }
}

/** Ghim "vị trí của tôi": logo chữ S (bump-logo.png cắt tròn, spec 1.8, 1.9). */
@Composable
internal fun LogoS(size: Dp) {
    androidx.compose.foundation.Image(androidx.compose.ui.res.painterResource(R.drawable.bump_logo), contentDescription = null, modifier = Modifier.size(size))
}

// ---------- dữ liệu giả cho @Preview ----------

internal val PreviewHome = HomeUiState(
    pins = listOf(
        MapPin("Bún bò Huế", 0.45f, 0.18f),
        MapPin("Bánh mì", 0.82f, 0.16f),
        MapPin("Mì Quảng", 0.83f, 0.42f),
        MapPin("Bánh xèo", 0.28f, 0.58f),
    ),
    trails = listOf(
        TrailMark(0.32f, 0.2f, Region.Central),
        TrailMark(0.76f, 0.1f, Region.North, 0.13f),
        TrailMark(0.22f, 0.58f, Region.South, 0.14f),
    ),
    me = Offset(0.53f, 0.43f),
    nearestStore = StoreCardInfo("Phở bò Gốc Đa", "32 Hàng Chiếu", 4.9f),
)

@Composable
private fun HomePreview(expanded: Boolean = false) {
    BumpTheme {
        HomeScreen(
            PreviewHome, onMenu = {}, onNotifications = {}, onSearch = {}, onPin = {}, onCart = {}, onStore = {},
            onSelectTab = {}, hasNewNotification = true, initiallyExpanded = expanded,
        )
    }
}

// Bộ máy kiểm tra bắt buộc (spec 1.14). Preview không có thanh trạng thái thật nên header thấp hơn trên máy thật.

@Preview(name = "1 · Nhỏ 360×640 · thu gọn", widthDp = 360, heightDp = 640)
@Composable
private fun HomePreviewSmall() = HomePreview()

@Preview(name = "2 · Phổ biến 393×852 · thu gọn", widthDp = 393, heightDp = 852)
@Composable
private fun HomePreviewCommon() = HomePreview()

@Preview(name = "2b · Phổ biến 393×852 · kéo lên", widthDp = 393, heightDp = 852)
@Composable
private fun HomePreviewCommonExpanded() = HomePreview(expanded = true)

@Preview(name = "3 · Lớn 412×915 · kéo lên", widthDp = 412, heightDp = 915)
@Composable
private fun HomePreviewLarge() = HomePreview(expanded = true)

@Preview(name = "4 · Rất rộng 480×1000 · kéo lên", widthDp = 480, heightDp = 1000)
@Composable
private fun HomePreviewWide() = HomePreview(expanded = true)

@Preview(name = "5 · Cỡ chữ 1,3 · 393×852 · kéo lên", widthDp = 393, heightDp = 852, fontScale = 1.3f)
@Composable
private fun HomePreviewFontScale() = HomePreview(expanded = true)

@Preview(name = "6a · Tiếng Nhật 393×852 · kéo lên", locale = "ja", widthDp = 393, heightDp = 852)
@Composable
private fun HomePreviewJa() = HomePreview(expanded = true)

@Preview(name = "6b · Tiếng Anh 393×852 · thu gọn", locale = "en", widthDp = 393, heightDp = 852)
@Composable
private fun HomePreviewEn() = HomePreview()
