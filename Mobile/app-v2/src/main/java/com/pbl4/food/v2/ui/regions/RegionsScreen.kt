package com.pbl4.food.v2.ui.regions

import com.pbl4.food.v2.ui.i18n.translatedText
import com.pbl4.food.v2.ui.components.BumpIcons
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Menu
import androidx.compose.material.icons.filled.Notifications
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.rotate
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.drawscope.Stroke
import com.pbl4.food.v2.ui.i18n.pluralStringResource
import com.pbl4.food.v2.ui.i18n.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.coerceIn
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.max
import androidx.compose.ui.unit.min
import com.pbl4.food.v2.R
import com.pbl4.food.v2.data.FoodRegion
import com.pbl4.food.v2.ui.components.BumpBottomNav
import com.pbl4.food.v2.ui.components.BumpHeader
import com.pbl4.food.v2.ui.components.BumpScale
import com.pbl4.food.v2.ui.components.BumpTab
import com.pbl4.food.v2.ui.components.FoodSticker
import com.pbl4.food.v2.ui.components.HeaderAction
import com.pbl4.food.v2.ui.components.handBorder
import com.pbl4.food.v2.ui.components.paperGrain
import com.pbl4.food.v2.ui.theme.BumpTheme
import kotlin.math.PI
import kotlin.math.cos
import kotlin.math.hypot
import kotlin.math.sin

/** Một món trên chữ S. [foodId] null = món chưa có trong DB (chưa nhập), bấm không mở Trang 6. */
@Immutable
data class RegionDish(val label: String, val name: String, val foodId: Long?, val tried: Boolean, val lang: String = "vi")

/**
 * Dữ liệu Trang 10. [dishes]: các món của [region] theo thứ tự dọc chữ S (món đã thử lên trước).
 * [triedCount] / [total]: tiến độ của CẢ 30 món, không riêng miền đang xem (mockup "12/30").
 * [highlightLabel]: món vừa thử gần nhất trong miền này, khoanh vòng đỏ gạch (tự suy: mockup khoanh 1 món, không ghi nghĩa).
 */
@Immutable
data class RegionsUiState(
    val region: FoodRegion,
    val dishes: List<RegionDish>,
    val triedCount: Int,
    val total: Int,
    val highlightLabel: String? = null,
)

/**
 * Trang 10 — Ba miền (mockup bump-dot-C.png, khung trái). Bố cục theo bề ngang W (số đo ở khung-con-thieu.md):
 * nền kem; 3 nút miền cao 0,11W (40–52dp), nút chọn nền vàng tươi; dải chữ S (rộng 1,45 lần sticker như mockup) chiếm phần còn
 * lại, sticker 0,2W (44–88dp) rải đều dọc dải, món chưa thử mất màu + mờ (FoodSticker untried); thanh tiến độ 0,72W
 * + "12/30". Thanh dưới: la bàn sáng (người dùng chốt 13/11: la bàn = Ba miền).
 */
@Composable
fun RegionsScreen(
    state: RegionsUiState,
    onMenu: () -> Unit,
    onNotifications: () -> Unit,
    onRegion: (FoodRegion) -> Unit,
    onDish: (RegionDish) -> Unit,
    onSelectTab: (BumpTab) -> Unit,
    modifier: Modifier = Modifier,
    hasNewNotification: Boolean = false,
) {
    val c = BumpTheme.colors
    BoxWithConstraints(modifier.fillMaxSize()) {
        val w = maxWidth
        val side = max(w * 0.05f, 16.dp)
        val chipH = (w * 0.11f).coerceIn(40.dp, 52.dp)
        Scaffold(
            containerColor = c.paper,
            contentWindowInsets = WindowInsets(0, 0, 0, 0),
            topBar = {
                BumpHeader(
                    title = stringResource(R.string.regions_title),
                    start = HeaderAction(BumpIcons.Menu, stringResource(R.string.cd_menu), onMenu),
                    end = listOf(
                        HeaderAction(BumpIcons.Bell, stringResource(R.string.cd_nav_notifications), onNotifications, badge = hasNewNotification),
                    ),
                )
            },
            bottomBar = { BumpBottomNav(selected = BumpTab.Explore, onSelect = onSelectTab) },
        ) { innerPadding ->
            Column(
                Modifier
                    .padding(innerPadding)
                    .fillMaxSize()
                    .paperGrain(c.ink, alpha = 0.06f, seed = 501)
                    .padding(horizontal = side),
            ) {
                RegionChips(state.region, onRegion, chipH, Modifier.padding(top = w * 0.04f))
                BoxWithConstraints(Modifier.weight(1f).fillMaxWidth().padding(vertical = 8.dp)) {
                    val pathHeight = max(maxHeight, 220.dp)
                    Box(Modifier.verticalScroll(rememberScrollState())) {
                        SPath(
                            dishes = state.dishes,
                            highlightLabel = state.highlightLabel,
                            onDish = onDish,
                            modifier = Modifier.fillMaxWidth().height(pathHeight),
                        )
                    }
                }
                TriedProgress(state.triedCount, state.total, Modifier.padding(bottom = w * 0.04f))
            }
        }
    }
}

/** 3 nút Bắc / Trung / Nam chia đều: nút chọn nền vàng tươi, còn lại nền kem; viền mực, chữ đậm đen mực. */
@Composable
private fun RegionChips(selected: FoodRegion, onRegion: (FoodRegion) -> Unit, height: Dp, modifier: Modifier) {
    Row(modifier.fillMaxWidth().selectableGroup(), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
        RegionChip(R.string.region_north, selected == FoodRegion.North, height, 511) { onRegion(FoodRegion.North) }
        RegionChip(R.string.region_central, selected == FoodRegion.Central, height, 512) { onRegion(FoodRegion.Central) }
        RegionChip(R.string.region_south, selected == FoodRegion.South, height, 513) { onRegion(FoodRegion.South) }
    }
}

@Composable
private fun RowScope.RegionChip(label: Int, isSelected: Boolean, height: Dp, seed: Int, onClick: () -> Unit) {
    val c = BumpTheme.colors
    val shape = BumpTheme.shapes.small
    Box(
        Modifier
            .weight(1f)
            .heightIn(min = max(height, 48.dp))
            .selectable(selected = isSelected, role = Role.Tab, onClick = onClick),
        contentAlignment = Alignment.Center,
    ) {
        Box(
            Modifier
                .fillMaxWidth()
                .height(height)
                .clip(shape)
                .background(if (isSelected) c.sun else c.paper)
                .handBorder(c.ink, shape, seed = seed),
            contentAlignment = Alignment.Center,
        ) {
            Text(stringResource(label), style = BumpTheme.typography.heading, color = c.ink, maxLines = 1)
        }
    }
}

/**
 * Dải chữ S (giống dáng Việt Nam) và sticker rải đều theo độ dài dải. Nửa trên: bắt đầu góc trên phải, vòng qua trên,
 * sang trái, xuống giữa; nửa dưới: từ giữa vòng sang phải, xuống, về góc dưới trái (đúng thứ tự món trong mockup).
 * Hình dải co theo khung còn lại; sticker co theo cả bề ngang lẫn chiều cao để máy màn ngắn vẫn đủ 11 món.
 */
@Composable
private fun SPath(
    dishes: List<RegionDish>,
    highlightLabel: String?,
    onDish: (RegionDish) -> Unit,
    modifier: Modifier,
) {
    val c = BumpTheme.colors
    BoxWithConstraints(modifier, contentAlignment = Alignment.Center) {
        val boxH = maxHeight
        val boxW = maxWidth
        val layout = remember(boxW, boxH, dishes.size) {
            regionLayout(dishes.size, boxW.value, boxH.value)
        }
        val sticker = layout.sticker.dp
        val band = layout.band.dp
        val inset = band / 2
        Box(Modifier.size(boxW, boxH)) {
            val points = layout.points
            Canvas(Modifier.fillMaxSize()) {
                val path = sPath(size.width - inset.toPx() * 2, size.height - inset.toPx() * 2, inset.toPx())
                // viền mực 1,5dp nhạt 40% + nền dải #E2D6BD (màu người dùng chỉ định trong SUA-LAN-2)
                drawPath(path, c.ink.copy(alpha = 0.4f), style = Stroke(band.toPx() + 3.dp.toPx(), cap = StrokeCap.Round, join = StrokeJoin.Round))
                drawPath(path, BandBeige, style = Stroke(band.toPx(), cap = StrokeCap.Round, join = StrokeJoin.Round))
            }
            dishes.forEachIndexed { i, dish ->
                val (x, y) = points[i]
                val description = stringResource(if (dish.tried) R.string.cd_dish_tried else R.string.cd_dish_untried, translatedText(dish.name, dish.lang))
                Box(
                    Modifier
                        .offset(x = inset + x.dp - sticker / 2, y = inset + y.dp - sticker / 2)
                        .size(sticker)
                        .clickable(enabled = dish.foodId != null, role = Role.Button) { onDish(dish) }
                        .semantics { contentDescription = description },
                    contentAlignment = Alignment.Center,
                ) {
                    FoodSticker(contentDescription = "", size = sticker, untried = !dish.tried, food = dish.label)
                    if (dish.label == highlightLabel) HighlightRing(Modifier.fillMaxSize())
                }
            }
        }
    }
}

/** Nền dải chữ S (SUA-LAN-2 Trang 10). */
private val BandBeige = androidx.compose.ui.graphics.Color(0xFFE2D6BD)

/** Vòng đỏ gạch khoanh món vừa thử, hơi méo và nghiêng như khoanh bằng bút. */
@Composable
private fun HighlightRing(modifier: Modifier) {
    val c = BumpTheme.colors
    Canvas(modifier.rotate(-8f)) {
        val s = 2.5.dp.toPx()
        drawOval(
            c.brick,
            topLeft = Offset(-size.width * 0.12f, -size.height * 0.06f),
            size = androidx.compose.ui.geometry.Size(size.width * 1.24f, size.height * 1.12f),
            style = Stroke(s),
        )
    }
}

/** Thanh tiến độ "đã thử x / 30": nền kem viền mực, tô vàng nghệ; số bên phải. */
@Composable
private fun TriedProgress(tried: Int, total: Int, modifier: Modifier) {
    val c = BumpTheme.colors
    val shape = BumpTheme.shapes.small
    val description = pluralStringResource(R.plurals.cd_regions_progress, total, tried, total)
    val fraction = if (total > 0) (tried.toFloat() / total).coerceIn(0f, 1f) else 0f
    Row(
        modifier.fillMaxWidth().semantics(mergeDescendants = true) { contentDescription = description },
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Box(
            Modifier
                .weight(1f)
                .height(16.dp)
                .clip(shape)
                .background(c.paper)
                .handBorder(c.ink, shape, seed = 521, width = 2.dp),
        ) {
            Box(
                Modifier
                    .fillMaxHeight()
                    .fillMaxWidth(fraction)
                    .clip(shape)
                    .background(c.turmeric),
            )
        }
        Text(stringResource(R.string.regions_progress, tried, total), style = BumpTheme.typography.heading, color = c.ink)
    }
}

// ---------- hình học chữ S (đơn vị bất kỳ: dp khi rải sticker, px khi vẽ) ----------

internal data class RegionLayout(val sticker: Float, val band: Float, val points: List<Pair<Float, Float>>)

/** Hạ cỡ cả dải và hình món đến khi các tâm đủ xa, kể cả ở hai chỗ uốn của chữ S. */
internal fun regionLayout(count: Int, width: Float, height: Float): RegionLayout {
    for (size in 72 downTo 48 step 2) {
        val band = minOf(size * 1.38f, height * 0.235f).coerceAtLeast(size.toFloat())
        val positions = samplePositions(count, width - band, height - band)
        val fits = positions.indices.all { i ->
            val (x, y) = positions[i]
            (0 until i).all { j ->
                val (x2, y2) = positions[j]
                hypot(x - x2, y - y2) >= size * 1.06f
            }
        }
        if (fits || size == 48) return RegionLayout(size.toFloat(), band, positions)
    }
    error("No sticker size")
}

/** Tâm 2 nửa chữ S: elip trên và elip dưới, nối nhau ở giữa khung. */
private fun sPoint(t: Float, w: Float, h: Float): Offset {
    val cx = w / 2
    val rx = w / 2
    val ry = h / 4
    // t 0..0.5: nửa trên, góc -30° giảm dần tới -270° (trên phải -> trên -> trái -> giữa)
    // t 0.5..1: nửa dưới, góc -90° tăng tới 150° (giữa -> phải -> dưới -> dưới trái)
    return if (t <= 0.5f) {
        val a = (-30f - 240f * (t / 0.5f)) * PI.toFloat() / 180f
        Offset(cx + rx * cos(a), ry + ry * sin(a))
    } else {
        val a = (-90f + 240f * ((t - 0.5f) / 0.5f)) * PI.toFloat() / 180f
        Offset(cx + rx * cos(a), 3 * ry + ry * sin(a))
    }
}

private fun sPath(w: Float, h: Float, offset: Float): Path = Path().apply {
    val steps = 120
    for (i in 0..steps) {
        val p = sPoint(i / steps.toFloat(), w, h)
        if (i == 0) moveTo(p.x + offset, p.y + offset) else lineTo(p.x + offset, p.y + offset)
    }
}

/** [n] vị trí cách đều theo độ dài cung của chữ S (lấy mẫu 240 điểm rồi nội suy). */
internal fun samplePositions(n: Int, w: Float, h: Float): List<Pair<Float, Float>> {
    if (n <= 0) return emptyList()
    val steps = 240
    val pts = (0..steps).map { sPoint(it / steps.toFloat(), w, h) }
    val cum = FloatArray(pts.size)
    for (i in 1 until pts.size) cum[i] = cum[i - 1] + hypot(pts[i].x - pts[i - 1].x, pts[i].y - pts[i - 1].y)
    val length = cum.last()
    return (0 until n).map { k ->
        val target = length * (k + 0.5f) / n
        val i = cum.indexOfFirst { it >= target }.coerceAtLeast(1)
        val f = (target - cum[i - 1]) / (cum[i] - cum[i - 1]).coerceAtLeast(1e-6f)
        val p = pts[i - 1] + (pts[i] - pts[i - 1]) * f
        p.x to p.y
    }
}

// ---------- dữ liệu giả cho @Preview và màn debug ----------

private val PreviewNames = mapOf(
    "pho" to "Phở", "bun_dau_mam_tom" to "Bún đậu mắm tôm", "bun_rieu" to "Bún riêu", "banh_cuon" to "Bánh cuốn",
    "banh_chung" to "Bánh chưng", "banh_duc" to "Bánh đúc", "banh_gio" to "Bánh giò", "xoi_xeo" to "Xôi xéo",
    "chao_long" to "Cháo lòng",
    "bun_bo_hue" to "Bún bò Huế", "mi_quang" to "Mì Quảng", "cao_lau" to "Cao lầu", "banh_beo" to "Bánh bèo",
    "banh_bot_loc" to "Bánh bột lọc", "banh_can" to "Bánh căn", "banh_xeo" to "Bánh xèo", "banh_canh" to "Bánh canh",
    "nem_chua" to "Nem chua", "banh_trang_nuong" to "Bánh tráng nướng",
    "com_tam" to "Cơm tấm", "hu_tieu" to "Hủ tiếu", "banh_mi" to "Bánh mì", "bun_mam" to "Bún mắm",
    "canh_chua" to "Canh chua", "ca_kho_to" to "Cá kho tộ", "banh_khot" to "Bánh khọt", "banh_pia" to "Bánh pía",
    "banh_tet" to "Bánh tét", "bun_thit_nuong" to "Bún thịt nướng", "goi_cuon" to "Gỏi cuốn",
)

private fun previewDishes(labels: List<String>, tried: Set<String>) =
    labels.sortedByDescending { it in tried }.mapIndexed { i, l -> RegionDish(l, PreviewNames[l] ?: l, i + 1L, l in tried) }

/** Như mockup: miền Trung, 6 món đã thử (vừa thử bánh xèo), cả app 12/30. */
internal val PreviewRegions = RegionsUiState(
    region = FoodRegion.Central,
    dishes = previewDishes(
        com.pbl4.food.v2.data.FoodRegions.byRegion.getValue(FoodRegion.Central),
        setOf("bun_bo_hue", "mi_quang", "cao_lau", "banh_beo", "banh_bot_loc", "banh_xeo"),
    ),
    triedCount = 12,
    total = 30,
    highlightLabel = "banh_xeo",
)

/** Miền Nam 11 món (nhiều nhất), chưa thử món nào. */
internal val PreviewRegionsSouthEmpty = RegionsUiState(
    region = FoodRegion.South,
    dishes = previewDishes(com.pbl4.food.v2.data.FoodRegions.byRegion.getValue(FoodRegion.South), emptySet()),
    triedCount = 0,
    total = 30,
)

/** Màn debug: bấm nút miền đổi dữ liệu giả (Bắc: đã thử 4 món; Nam: chưa thử món nào). */
internal fun previewRegionsFor(region: FoodRegion): RegionsUiState = when (region) {
    FoodRegion.Central -> PreviewRegions
    // tiến độ tính trên cả 30 món: đổi miền vẫn giữ 12/30
    FoodRegion.South -> PreviewRegionsSouthEmpty.copy(triedCount = PreviewRegions.triedCount)
    FoodRegion.North -> PreviewRegions.copy(
        region = FoodRegion.North,
        dishes = previewDishes(
            com.pbl4.food.v2.data.FoodRegions.byRegion.getValue(FoodRegion.North),
            setOf("pho", "banh_cuon", "xoi_xeo", "bun_rieu"),
        ),
        highlightLabel = "pho",
    )
}

@Composable
private fun RegionsPreview(state: RegionsUiState = PreviewRegions) {
    BumpTheme {
        RegionsScreen(state, onMenu = {}, onNotifications = {}, onRegion = {}, onDish = {}, onSelectTab = {}, hasNewNotification = true)
    }
}

// Bộ máy kiểm tra bắt buộc (spec 1.14). Preview không có thanh trạng thái thật nên header thấp hơn trên máy thật.

@Preview(name = "1 · Nhỏ 360×640", widthDp = 360, heightDp = 640)
@Composable
private fun RegionsPreviewSmall() = RegionsPreview()

@Preview(name = "1b · Nhỏ 360×640 · miền Nam 11 món, chưa thử", widthDp = 360, heightDp = 640)
@Composable
private fun RegionsPreviewSmallSouth() = RegionsPreview(PreviewRegionsSouthEmpty)

@Preview(name = "2 · Phổ biến 393×852", widthDp = 393, heightDp = 852)
@Composable
private fun RegionsPreviewCommon() = RegionsPreview()

@Preview(name = "3 · Lớn 412×915", widthDp = 412, heightDp = 915)
@Composable
private fun RegionsPreviewLarge() = RegionsPreview()

@Preview(name = "4 · Rất rộng 480×1000", widthDp = 480, heightDp = 1000)
@Composable
private fun RegionsPreviewWide() = RegionsPreview()

@Preview(name = "5 · Cỡ chữ 1,3 · 393×852", widthDp = 393, heightDp = 852, fontScale = 1.3f)
@Composable
private fun RegionsPreviewFontScale() = RegionsPreview()

@Preview(name = "6a · Tiếng Nhật 393×852", locale = "ja", widthDp = 393, heightDp = 852)
@Composable
private fun RegionsPreviewJa() = RegionsPreview()

@Preview(name = "6b · Tiếng Anh 393×852", locale = "en", widthDp = 393, heightDp = 852)
@Composable
private fun RegionsPreviewEn() = RegionsPreview()
