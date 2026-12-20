package com.pbl4.food.v2.ui.stores

import androidx.compose.ui.res.painterResource
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.filled.LocationOn
import androidx.compose.material.icons.filled.Notifications
import androidx.compose.material.icons.filled.Star
import androidx.compose.material3.Icon
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Immutable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.draw.rotate
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.StrokeCap
import com.pbl4.food.v2.ui.i18n.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.coerceIn
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.max
import androidx.compose.ui.unit.min
import androidx.compose.ui.unit.sp
import com.pbl4.food.v2.R
import com.pbl4.food.v2.ui.i18n.translatedText
import com.pbl4.food.v2.ui.components.BumpBottomNav
import com.pbl4.food.v2.ui.components.BumpHeader
import com.pbl4.food.v2.ui.components.BumpIcons
import com.pbl4.food.v2.ui.components.BumpTab
import com.pbl4.food.v2.ui.components.ColorIcon
import com.pbl4.food.v2.ui.components.HeaderAction
import com.pbl4.food.v2.ui.components.StallPicture
import com.pbl4.food.v2.ui.components.handBorder
import com.pbl4.food.v2.ui.components.paperGrain
import com.pbl4.food.v2.ui.theme.BumpTheme
import kotlin.math.roundToInt
import kotlin.random.Random

/** 3 nút lọc của Trang 8 (chọn 1): ghim = gần nhất, sao = đánh giá cao, đồng hồ = đang mở. */
enum class StoreFilter { Nearest, TopRated, OpenNow }

/**
 * Một quán trong danh sách. [distanceMeters] null = chưa có vị trí điện thoại (chưa cấp quyền): thẻ hiện địa chỉ thay
 * khoảng cách. [mapX], [mapY] là vị trí tương đối 0..1 trong khung bản đồ giữ chỗ (khi nối API: tính từ tọa độ quán).
 */
@Immutable
data class NearbyStore(
    val id: Long,
    val name: String,
    val address: String,
    val distanceMeters: Int?,
    val rating: Float,
    val ratingCount: Int,
    val isOpen: Boolean,
    val mapX: Float,
    val mapY: Float,
    val soldOut: Boolean = false,
)

/**
 * Dữ liệu Trang 8. Danh sách [stores] đã lọc + sắp xếp sẵn theo [filter] (ViewModel làm, màn chỉ hiển thị).
 * [foodName] khác null = đang tìm quán có món này (mở từ nút "Tìm quán" ở Trang 6), hiện dưới hàng lọc; [foodLang] = tiếng của nó.
 */
@Immutable
data class NearbyStoresUiState(
    val stores: List<NearbyStore>,
    val filter: StoreFilter,
    val foodName: String? = null,
    val foodLang: String = "vi",
    /** Vị trí của tôi trên bản đồ giữ chỗ (0..1); null = chưa có quyền vị trí */
    val me: Offset? = null,
)

/**
 * Trang 8 — Quán gần đây (mockup bump-dot-B.png, khung giữa). Bố cục theo bề ngang W (spec 1.14, số đo ở
 * khung-con-thieu.md): header chung; hàng 3 nút lọc cao 0,115W (40–52dp); bản đồ tràn ngang cao 0,68W nhưng không quá
 * 40% phần nội dung; danh sách thẻ quán cao 0,23W (84–112dp), màu xoay vòng đỏ gạch / vàng nghệ / kem, cuộn được.
 * Thanh dưới đúng 5 icon (mockup lặp la bàn, spec 1.11), tab la bàn sáng như Home.
 * KHUNG BẢN ĐỒ GIỮ CHỖ: vẽ bằng code, giai đoạn sau thay bằng Vietmap.
 */
@Composable
fun NearbyStoresScreen(
    state: NearbyStoresUiState,
    onBack: () -> Unit,
    onNotifications: () -> Unit,
    onFilter: (StoreFilter) -> Unit,
    onStore: (NearbyStore) -> Unit,
    onSelectTab: (BumpTab) -> Unit,
    modifier: Modifier = Modifier,
    hasNewNotification: Boolean = false,
) {
    val c = BumpTheme.colors
    BoxWithConstraints(modifier.fillMaxSize()) {
        val w = maxWidth
        val side = max(w * 0.05f, 16.dp)
        val chipH = (w * 0.115f).coerceIn(40.dp, 52.dp)
        val cardH = (w * 0.23f).coerceIn(84.dp, 112.dp)
        Scaffold(
            containerColor = c.indigo,
            contentWindowInsets = WindowInsets(0, 0, 0, 0),
            topBar = {
                BumpHeader(
                    title = stringResource(R.string.stores_title),
                    start = HeaderAction(BumpIcons.Back, stringResource(R.string.cd_back), onBack),
                    end = listOf(
                        HeaderAction(BumpIcons.Bell, stringResource(R.string.cd_nav_notifications), onNotifications, badge = hasNewNotification),
                    ),
                )
            },
            bottomBar = { BumpBottomNav(selected = BumpTab.Explore, onSelect = onSelectTab) },
        ) { innerPadding ->
            BoxWithConstraints(
                Modifier
                    .padding(innerPadding)
                    .fillMaxSize(),
            ) {
                val mapH = min(w * 0.68f, maxHeight * 0.4f)
                Column(Modifier.fillMaxSize()) {
                    FilterRow(
                        selected = state.filter,
                        onFilter = onFilter,
                        height = chipH,
                        modifier = Modifier.padding(horizontal = side, vertical = w * 0.035f),
                    )
                    state.foodName?.let { food ->
                        Text(
                            stringResource(R.string.stores_for_food, translatedText(food, state.foodLang)),
                            style = BumpTheme.typography.label,
                            color = c.paper,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.padding(start = side, end = side, bottom = 8.dp),
                        )
                    }
                    StoreMapPlaceholder(state, onStore, Modifier.fillMaxWidth().height(mapH))
                    if (state.stores.isEmpty()) {
                        Box(Modifier.weight(1f).fillMaxWidth().padding(side), contentAlignment = Alignment.Center) {
                            Text(stringResource(R.string.stores_empty), style = BumpTheme.typography.body, color = c.paper)
                        }
                    } else {
                        LazyColumn(
                            Modifier.weight(1f).fillMaxWidth(),
                            contentPadding = PaddingValues(horizontal = side, vertical = 12.dp),
                            verticalArrangement = Arrangement.spacedBy(max(w * 0.03f, 8.dp)),
                        ) {
                            itemsIndexed(state.stores, key = { _, s -> s.id }) { i, store ->
                                StoreRow(store, CardColors[i % CardColors.size], cardH, w * 0.27f, seed = 300 + i) { onStore(store) }
                            }
                        }
                    }
                }
            }
        }
    }
}

/** Màu thẻ xoay vòng theo mockup: đỏ gạch, vàng nghệ, kem. */
internal enum class CardTone { Brick, Turmeric, Paper }

private val CardColors = CardTone.entries

/** Hàng 3 nút lọc hình viên thuốc: nút chọn nền vàng nghệ icon đen mực; nút còn lại chỉ viền kem, icon kem. */
@Composable
private fun FilterRow(selected: StoreFilter, onFilter: (StoreFilter) -> Unit, height: Dp, modifier: Modifier = Modifier) {
    Row(
        modifier.fillMaxWidth().selectableGroup(),
        horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        FilterChip(BumpIcons.Pin, R.string.stores_filter_nearest, selected == StoreFilter.Nearest, height, 251) { onFilter(StoreFilter.Nearest) }
        FilterChip(BumpIcons.Star, R.string.stores_filter_rating, selected == StoreFilter.TopRated, height, 252) { onFilter(StoreFilter.TopRated) }
        FilterChip(BumpIcons.Clock, R.string.stores_filter_open, selected == StoreFilter.OpenNow, height, 253) { onFilter(StoreFilter.OpenNow) }
    }
}

@Composable
private fun androidx.compose.foundation.layout.RowScope.FilterChip(
    icon: Int,
    label: Int,
    isSelected: Boolean,
    height: Dp,
    seed: Int,
    onClick: () -> Unit,
) {
    val c = BumpTheme.colors
    val shape = RoundedCornerShape(50)
    val description = stringResource(label)
    Box(
        Modifier
            .weight(1f)
            .heightIn(min = 48.dp) // vùng chạm 48dp dù nút vẽ thấp hơn
            .selectable(selected = isSelected, role = Role.RadioButton, onClick = onClick)
            .semantics { contentDescription = description },
        contentAlignment = Alignment.Center,
    ) {
        Box(
            Modifier
                .fillMaxWidth()
                .height(height)
                .clip(shape)
                .background(if (isSelected) c.turmeric else Color.Transparent)
                .handBorder(if (isSelected) c.ink else c.paper, shape, seed = seed),
            contentAlignment = Alignment.Center,
        ) {
            Icon(painterResource(icon), contentDescription = null, tint = if (isSelected) c.ink else c.paper, modifier = Modifier.size(24.dp))
        }
    }
}

/**
 * Thẻ quán: tranh bên trái 0,27W, tên quán chữ tiêu đề, dòng ghim + khoảng cách + sao.
 * Chưa có quyền vị trí thì dòng 2 là địa chỉ. Quán đóng cửa thêm chữ "Đóng cửa". Dùng lại ở khối quán gợi ý Trang 6.
 */
@Composable
internal fun StoreRow(store: NearbyStore, tone: CardTone, height: Dp, pictureW: Dp, seed: Int, onClick: () -> Unit) {
    val c = BumpTheme.colors
    val bg = when (tone) {
        CardTone.Brick -> c.brick
        CardTone.Turmeric -> c.turmeric
        CardTone.Paper -> c.paper
    }
    val fg = c.contentOn(bg)
    // ghim và sao theo mockup: trên đỏ gạch dùng vàng; trên vàng nghệ ghim đỏ, sao kem; trên kem ghim đỏ, sao vàng nghệ
    val pinColor = if (tone == CardTone.Brick) c.sun else c.brick
    val starColor = when (tone) {
        CardTone.Brick -> c.sun
        CardTone.Turmeric -> c.paper
        CardTone.Paper -> c.turmeric
    }
    val shape = BumpTheme.shapes.card
    val distance = store.distanceMeters?.let { distanceText(it) }
    val ratingText = stringResource(R.string.rating_value, store.rating)
    val closed = stringResource(R.string.stores_closed)
    val soldOut = stringResource(R.string.store_sold_out)
    val description = buildString {
        append(store.name).append(", ").append(distance ?: store.address)
        if (store.ratingCount > 0) append(", ").append(stringResource(R.string.cd_store_rating, ratingText))
        if (store.soldOut) append(", ").append(soldOut)
        if (!store.isOpen) append(", ").append(closed)
    }
    Row(
        Modifier
            .fillMaxWidth()
            .heightIn(min = height) // thẻ tự cao thêm khi có dòng địa chỉ / "Đóng cửa"
            .clip(shape)
            .background(bg)
            .paperGrain(c.ink, seed = seed)
            .clickable(role = Role.Button, onClick = onClick)
            .handBorder(c.ink, shape, seed = seed)
            .semantics(mergeDescendants = true) { contentDescription = description }
            .padding(horizontal = 10.dp, vertical = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(10.dp),
    ) {
        Box(Modifier.width(pictureW), contentAlignment = Alignment.Center) {
            StallPicture(Modifier.fillMaxWidth().height(height - 16.dp), variant = tone.ordinal)
            if (store.soldOut) {
                Text(
                    soldOut, style = BumpTheme.typography.label, color = c.paper,
                    modifier = Modifier.clip(BumpTheme.shapes.small).background(c.ink)
                        .padding(horizontal = 8.dp, vertical = 4.dp),
                )
            }
        }
        Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
            Text(
                store.name,
                style = BumpTheme.typography.title,
                color = fg,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            val stars = if (store.ratingCount > 0) store.rating.roundToInt().coerceIn(0, 5) else 0
            // Có khoảng cách: 1 dòng "ghim 120 m ★★★★" như mockup. Không có: địa chỉ dài nên đứng riêng 1 dòng, sao xuống dòng dưới.
            Row(verticalAlignment = Alignment.CenterVertically) {
                ColorIcon(BumpIcons.Pin, 20.dp, fill = pinColor)
                Text(
                    distance ?: store.address,
                    style = BumpTheme.typography.label.copy(fontSize = 15.sp),
                    color = fg,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.padding(start = 2.dp, end = 10.dp).weight(1f, fill = distance == null),
                )
                if (distance != null) Stars(stars, starColor)
            }
            if (distance == null || !store.isOpen) {
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    if (distance == null) Stars(stars, starColor)
                    if (!store.isOpen) Text(closed, style = BumpTheme.typography.caption, color = fg, maxLines = 1)
                }
            }
        }
    }
}

@Composable
private fun Stars(count: Int, color: Color) {
    Row {
        repeat(count) { ColorIcon(BumpIcons.Star, 18.dp, fill = color, stroke = BumpTheme.colors.ink) }
    }
}

/** "120 m" dưới 1 km, "1,2 km" từ 1 km (dấu thập phân theo ngôn ngữ máy). */
@Composable
private fun distanceText(meters: Int): String =
    roundMeters(meters)?.let { stringResource(R.string.stores_distance_m, it) }
        ?: stringResource(R.string.stores_distance_km, meters / 1000f)

/**
 * Làm tròn khoảng cách như mockup: dưới 1 km làm tròn tới 10 m. null = hiện km: so 1 km SAU khi làm tròn,
 * để 995–999 m ra "1,0 km" chứ không "1000 m" (MOB-EXP-043).
 */
internal fun roundMeters(meters: Int): Int? = ((meters + 5) / 10 * 10).takeIf { it < 1000 }

/**
 * TODO(map): khung giữ chỗ cho bản đồ Vietmap: ảnh nền graffiti (asset-bg-graffiti.png) + chữ SAN (ảnh wordmark_bump, xoay −8°).
 * Quán đầu danh sách: ghim lớn đỏ gạch; quán khác: ghim nhỏ vàng nghệ. Bấm ghim = mở Thẻ quán.
 */
@Composable
private fun StoreMapPlaceholder(state: NearbyStoresUiState, onStore: (NearbyStore) -> Unit, modifier: Modifier) {
    val c = BumpTheme.colors
    val description = stringResource(R.string.cd_map_stores)
    BoxWithConstraints(
        modifier
            .clipToBounds()
            .background(c.ink)
            .semantics { contentDescription = description },
    ) {
        val mapW = maxWidth
        val mapH = maxHeight
        // TODO(map): Vietmap. Tạm: ảnh nền graffiti asset-bg-graffiti.png cắt theo khung (SUA-LAN-2 5B: không vẽ đa giác)
        androidx.compose.foundation.Image(
            androidx.compose.ui.res.painterResource(R.drawable.bg_graffiti), contentDescription = null,
            contentScale = androidx.compose.ui.layout.ContentScale.Crop, modifier = Modifier.fillMaxSize(),
        )
        // chữ graffiti SAN: ảnh wordmark_bump (quy tắc 0A, spec 1.17)
        androidx.compose.foundation.Image(
            androidx.compose.ui.res.painterResource(R.drawable.wordmark_bump), contentDescription = null, contentScale = androidx.compose.ui.layout.ContentScale.FillWidth, 
            modifier = Modifier
                .offset(x = mapW * 0.04f, y = mapH * 0.34f)
                .width(mapW * 0.42f)
                .rotate(-8f),
        )
        state.stores.forEachIndexed { i, store ->
            val big = i == 0
            val pin = if (big) 52.dp else 32.dp
            Box(
                Modifier
                    .offset(x = mapW * store.mapX - pin / 2, y = mapH * store.mapY - pin)
                    .size(pin)
                    .clickable(role = Role.Button) { onStore(store) }
                    .semantics { contentDescription = store.name },
            ) {
                // ghim màu ic_pin_color / ic_pin_color_yellow (lượt C, ColorIcon tự chọn theo màu lòng)
                ColorIcon(BumpIcons.Pin, pin, fill = if (big) c.brick else c.turmeric)
            }
        }
        state.me?.let { me ->
            val meDescription = stringResource(R.string.cd_my_location)
            Box(
                Modifier
                    .offset(x = mapW * me.x - 10.dp, y = mapH * me.y - 10.dp)
                    .size(20.dp)
                    .background(c.paper, RoundedCornerShape(50))
                    .padding(4.dp)
                    .background(c.moss, RoundedCornerShape(50))
                    .semantics { contentDescription = meDescription },
            )
        }
    }
}

// ---------- dữ liệu giả cho @Preview và màn debug ----------

internal val PreviewStores = NearbyStoresUiState(
    stores = listOf(
        NearbyStore(1, "Bún bò mụ Rơi", "18 Nguyễn Huệ", 118, 4.6f, 120, true, 0.5f, 0.5f),
        NearbyStore(2, "Quán Huế xưa", "42 Lê Lợi", 342, 3.4f, 48, true, 0.66f, 0.27f),
        NearbyStore(3, "Gánh bún cô Ba", "7 Hùng Vương", 612, 1.2f, 3, true, 0.62f, 0.75f),
        NearbyStore(4, "Bánh xèo bà Dưỡng", "K280/23 Hoàng Diệu", 1480, 4.4f, 860, false, 0.2f, 0.2f),
    ),
    filter = StoreFilter.Nearest,
    me = Offset(0.4f, 0.62f),
)

/** Chưa cấp quyền vị trí: không có khoảng cách, xếp theo đánh giá, thẻ hiện địa chỉ. */
internal val PreviewStoresNoLocation = PreviewStores.copy(
    stores = PreviewStores.stores.map { it.copy(distanceMeters = null) }.sortedByDescending { it.rating },
    filter = StoreFilter.TopRated,
    foodName = "Bún bò Huế",
    me = null,
)

@Composable
private fun StoresPreview(state: NearbyStoresUiState = PreviewStores) {
    BumpTheme {
        NearbyStoresScreen(state, onBack = {}, onNotifications = {}, onFilter = {}, onStore = {}, onSelectTab = {}, hasNewNotification = true)
    }
}

// Bộ máy kiểm tra bắt buộc (spec 1.14). Preview không có thanh trạng thái thật nên header thấp hơn trên máy thật.

@Preview(name = "1 · Nhỏ 360×640", widthDp = 360, heightDp = 640)
@Composable
private fun StoresPreviewSmall() = StoresPreview()

@Preview(name = "2 · Phổ biến 393×852", widthDp = 393, heightDp = 852)
@Composable
private fun StoresPreviewCommon() = StoresPreview()

@Preview(name = "2b · Chưa có vị trí, tìm theo món · 393×852", widthDp = 393, heightDp = 852)
@Composable
private fun StoresPreviewNoLocation() = StoresPreview(PreviewStoresNoLocation)

@Preview(name = "2c · Không có quán · 393×852", widthDp = 393, heightDp = 852)
@Composable
private fun StoresPreviewEmpty() = StoresPreview(PreviewStores.copy(stores = emptyList()))

@Preview(name = "3 · Lớn 412×915", widthDp = 412, heightDp = 915)
@Composable
private fun StoresPreviewLarge() = StoresPreview()

@Preview(name = "4 · Rất rộng 480×1000", widthDp = 480, heightDp = 1000)
@Composable
private fun StoresPreviewWide() = StoresPreview()

@Preview(name = "5 · Cỡ chữ 1,3 · 393×852", widthDp = 393, heightDp = 852, fontScale = 1.3f)
@Composable
private fun StoresPreviewFontScale() = StoresPreview()

@Preview(name = "6a · Tiếng Nhật 393×852", locale = "ja", widthDp = 393, heightDp = 852)
@Composable
private fun StoresPreviewJa() = StoresPreview()

@Preview(name = "6b · Tiếng Anh 393×852", locale = "en", widthDp = 393, heightDp = 852)
@Composable
private fun StoresPreviewEn() = StoresPreview()
