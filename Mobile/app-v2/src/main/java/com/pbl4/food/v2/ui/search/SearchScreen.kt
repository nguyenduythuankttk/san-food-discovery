package com.pbl4.food.v2.ui.search

import com.pbl4.food.v2.ui.i18n.sourceString
import com.pbl4.food.v2.ui.i18n.translatedText
import com.pbl4.food.v2.ui.components.BumpTextLink
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.res.painterResource
import androidx.compose.foundation.background
import com.pbl4.food.v2.ui.components.scaled
import com.pbl4.food.v2.ui.components.ColorIcon
import com.pbl4.food.v2.ui.components.BumpScale
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.ime
import androidx.compose.foundation.layout.imePadding
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.layout.statusBarsPadding
import com.pbl4.food.v2.ui.components.BumpIconButton
import androidx.compose.foundation.lazy.items
import androidx.compose.ui.unit.sp
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.selection.toggleable
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.filled.LocationOn
import androidx.compose.material.icons.filled.Search
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Immutable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import com.pbl4.food.v2.ui.i18n.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.coerceIn
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.max
import com.pbl4.food.v2.R
import com.pbl4.food.v2.ui.components.BumpBottomNav
import com.pbl4.food.v2.ui.components.BumpHeader
import com.pbl4.food.v2.ui.components.BumpIcons
import com.pbl4.food.v2.ui.components.BumpTab
import com.pbl4.food.v2.ui.components.BumpTextField
import com.pbl4.food.v2.ui.components.FoodSticker
import com.pbl4.food.v2.ui.components.HeaderAction
import com.pbl4.food.v2.ui.components.StallPicture
import com.pbl4.food.v2.ui.components.StampFrame
import com.pbl4.food.v2.ui.components.handBorder
import com.pbl4.food.v2.ui.components.paperGrain
import com.pbl4.food.v2.ui.theme.BumpTheme

@Immutable
data class SearchFood(val id: Long, val name: String, val lang: String = "vi")

/** [distanceText] đã định dạng ("120 m"); null = chưa có vị trí, hiện địa chỉ. */
@Immutable
data class SearchStore(val id: Long, val name: String, val distanceText: String?, val address: String)

/**
 * Dữ liệu Trang 16. [showFoods] / [showStores]: 2 nút lọc bật / tắt độc lập (tự suy: mockup có 2 nút nhưng vẫn hiện cả
 * 2 nhóm; bỏ tiêu đề nhóm "MÓN", "QUÁN" theo spec 1.11 vì nút lọc đã thể hiện). [searched] = đã gõ đủ để tìm.
 */
@Immutable
data class SearchUiState(
    val query: String,
    val showFoods: Boolean = true,
    val showStores: Boolean = true,
    val foods: List<SearchFood> = emptyList(),
    val stores: List<SearchStore> = emptyList(),
    val loading: Boolean = false,
    val errorRes: Int? = null,
    val searched: Boolean = false,
    /** Chip "Gần đây" khi ô tìm trống (≤ 5, mới nhất trước; khách = rỗng) */
    val recent: List<String> = emptyList(),
) {
    /** Đã tìm nhưng nhóm đang hiện không có gì (kể cả lọc "quán" khi chỉ khớp món) -> màn Không tìm thấy, không để trắng. */
    val nothingShown: Boolean
        get() = searched && (!showFoods || foods.isEmpty()) && (!showStores || stores.isEmpty())
}

/**
 * Trang 16 — Tìm kiếm (mockup bump-dot-E.png, khung trái): header ← "Tìm kiếm" + nút QR (tự suy: lối vào Trang 17);
 * ô tìm (kính lúp, không chữ gợi ý); 2 nút lọc tô / mái hiên; danh sách món (sticker 0,13W + tên), vạch ngăn, danh sách
 * quán (tem nhỏ 0,18W + tên + ghim + khoảng cách). Thanh dưới: la bàn sáng (như mockup).
 */
@Composable
fun SearchScreen(
    state: SearchUiState,
    onBack: () -> Unit,
    onQuery: (String) -> Unit,
    onToggleFoods: () -> Unit,
    onToggleStores: () -> Unit,
    onFood: (SearchFood) -> Unit,
    onStore: (SearchStore) -> Unit,
    onScanQr: () -> Unit,
    onSelectTab: (BumpTab) -> Unit,
    modifier: Modifier = Modifier,
    onClearRecent: () -> Unit = {},
    /** Không ra món: mở Gợi ý món với từ khoá đang gõ */
    onSuggest: (String) -> Unit = {},
) {
    val c = BumpTheme.colors
    BoxWithConstraints(modifier.fillMaxSize().imePadding()) {
        val w = maxWidth
        val side = max(w * 0.05f, 16.dp)
        val sticker = w * 0.20f // cỡ M (SUA-LAN-2 mục 4)
        val stamp = w * 0.28f // tem ngang 0,28W × ~0,21W
        val keyboardOpen = WindowInsets.ime.getBottom(LocalDensity.current) > 0
        val compactIme = keyboardOpen && maxHeight < 380.dp
        Scaffold(
            containerColor = c.paper,
            contentWindowInsets = WindowInsets(0, 0, 0, 0),
            topBar = {
                if (compactIme) {
                    Box(Modifier.fillMaxWidth().background(c.indigo).statusBarsPadding())
                } else BumpHeader(
                    title = stringResource(R.string.search_title),
                    start = HeaderAction(BumpIcons.Back, stringResource(R.string.cd_back), onBack),
                )
            },
            bottomBar = { if (!keyboardOpen) BumpBottomNav(selected = BumpTab.Explore, onSelect = onSelectTab) },
        ) { inner ->
            Column(Modifier.padding(inner).fillMaxSize().paperGrain(c.ink, seed = 161)) {
                Row(
                    Modifier.fillMaxWidth().padding(horizontal = side).padding(top = if (compactIme) 6.dp else w * 0.04f),
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    if (compactIme) {
                        BumpIconButton(BumpIcons.Back, stringResource(R.string.cd_back), onBack, Modifier.size(48.dp))
                    }
                    BumpTextField(
                        state.query, onQuery,
                        Modifier.weight(1f),
                        icon = BumpIcons.Search,
                        keyboardOptions = KeyboardOptions(imeAction = ImeAction.Search),
                        seed = 162,
                        height = w * 0.14f,
                        textStyle = scaled(BumpScale.row(), FontWeight.Bold),
                        iconSize = w * 0.08f,
                        trailingIcon = BumpIcons.Viewfinder,
                        trailingDescription = stringResource(R.string.cd_scan_qr),
                        onTrailing = onScanQr,
                    )
                }
                val filters: @Composable () -> Unit = {
                    // lọc loại trừ: chỉ nút đang lọc mới vàng; mặc định không nút nào sáng = hiện cả hai nhóm
                    Row(Modifier.fillMaxWidth().padding(vertical = if (compactIme) 6.dp else w * 0.035f), horizontalArrangement = Arrangement.spacedBy(w * 0.04f, Alignment.CenterHorizontally)) {
                        ToggleChip(BumpIcons.Bowl, c.ink, R.string.search_filter_foods, state.showFoods && !state.showStores, onToggleFoods, 163, w)
                        ToggleChip(BumpIcons.Storefront, c.brick, R.string.search_filter_stores, state.showStores && !state.showFoods, onToggleStores, 164, w)
                    }
                }
                // Khi bàn phím chiếm gần hết màn hình, cuộn bộ lọc cùng danh sách.
                if (!compactIme) filters()
                val recent = state.query.isBlank() && state.recent.isNotEmpty()
                val showResults = !state.loading && state.errorRes == null && !state.nothingShown && !recent
                LazyColumn(
                    Modifier.weight(1f).fillMaxWidth(),
                    contentPadding = if (showResults) PaddingValues(horizontal = side, vertical = 4.dp) else PaddingValues(0.dp),
                ) {
                    if (compactIme) item(key = "filters") { filters() }
                    when {
                        state.loading -> item {
                            Box(Modifier.fillMaxWidth().padding(24.dp), contentAlignment = Alignment.Center) {
                                CircularProgressIndicator(color = c.turmeric)
                            }
                        }
                        state.errorRes != null -> item { Message(stringResource(state.errorRes)) }
                        state.nothingShown -> item { NotFound(w, onQuery, { onSuggest(state.query.trim()) }, Modifier.fillMaxWidth()) }
                        recent -> item { Recent(state.recent, w, onQuery, onClearRecent) }
                        else -> {
                            // tiêu đề nhóm "MÓN", "QUÁN" như mockup (SUA-TRANG-10-17 bỏ quy tắc cũ cho màn này)
                            if (state.showFoods && state.foods.isNotEmpty()) item { GroupTitle(R.string.search_group_foods) }
                            if (state.showFoods) items(state.foods, key = { "f${it.id}" }) { food -> FoodRow(food, sticker, w) { onFood(food) } }
                            if (state.showFoods && state.showStores && state.foods.isNotEmpty() && state.stores.isNotEmpty()) {
                                item { Box(Modifier.padding(vertical = 8.dp).fillMaxWidth().height(2.dp).background(c.ink)) }
                            }
                            if (state.showStores && state.stores.isNotEmpty()) item { GroupTitle(R.string.search_group_stores) }
                            if (state.showStores) itemsIndexed(state.stores, key = { _, st -> "s${st.id}" }) { i, store -> StoreRow(store, stamp, i, w) { onStore(store) } }
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun GroupTitle(label: Int) {
    // tiêu đề mục 0,085W Bold IN HOA (SUA-LAN-2 mục 2)
    Text(stringResource(label).uppercase(), style = scaled(BumpScale.section(), FontWeight.Bold), color = BumpTheme.colors.ink, modifier = Modifier.padding(top = 6.dp, bottom = 2.dp))
}

@Composable
private fun Message(text: String) {
    Box(Modifier.fillMaxWidth().padding(24.dp), contentAlignment = Alignment.Center) {
        Text(text, style = BumpTheme.typography.body, color = BumpTheme.colors.ink)
    }
}

/**
 * Tìm không thấy (mockup bump-man-thieu-2.png màn phải): kính lúp vàng nghệ có dấu "?" trong mặt kính, câu
 * "Không tìm thấy món hay quán", dòng "Thử:" + 3 thẻ gợi ý viền mực (bấm = tìm từ đó).
 * Kính lúp = `illus_search_none` (lượt E, đã cắt phần phích dính + xóa ✦).
 */
@OptIn(androidx.compose.foundation.layout.ExperimentalLayoutApi::class)
@Composable
private fun NotFound(w: androidx.compose.ui.unit.Dp, onQuery: (String) -> Unit, onSuggest: () -> Unit, modifier: Modifier = Modifier) {
    val c = BumpTheme.colors
    Column(modifier.padding(top = w * 0.12f, bottom = w * 0.06f), horizontalAlignment = Alignment.CenterHorizontally) {
        androidx.compose.foundation.Image(
            androidx.compose.ui.res.painterResource(R.drawable.illus_search_none), contentDescription = null,
            modifier = Modifier.size(w * 0.59f), // đo 15/11: phần nhìn thấy = 0,862 × cỡ đặt -> 0,59W ≈ mockup 0,506W
        )
        Text(
            stringResource(R.string.search_none),
            style = scaled(BumpScale.row(), FontWeight.SemiBold), color = c.ink,
            textAlign = androidx.compose.ui.text.style.TextAlign.Center,
            modifier = Modifier.padding(top = w * 0.06f, start = w * 0.2f, end = w * 0.2f),
        )
        Column(Modifier.fillMaxWidth().padding(start = w * 0.06f, end = w * 0.06f, top = w * 0.1f)) {
            Text(stringResource(R.string.search_try), style = scaled(BumpScale.field(), FontWeight.SemiBold), color = c.ink)
            androidx.compose.foundation.layout.FlowRow(
                Modifier.fillMaxWidth().padding(top = w * 0.02f),
                horizontalArrangement = Arrangement.spacedBy(w * 0.025f),
                verticalArrangement = Arrangement.spacedBy(w * 0.025f),
            ) {
                listOf(R.string.search_try_1, R.string.search_try_2, R.string.search_try_3).forEachIndexed { i, res ->
                    val q = stringResource(res)
                    // The catalog searches Vietnamese names; the translated label must not change its query.
                    val sourceQuery = sourceString(res)
                    Box(
                        Modifier
                            .clip(BumpTheme.shapes.small)
                            .background(c.paper)
                            .clickable(role = androidx.compose.ui.semantics.Role.Button) { onQuery(sourceQuery) }
                            .handBorder(c.ink, BumpTheme.shapes.small, seed = 166 + i, width = 2.dp)
                            .padding(horizontal = w * 0.025f, vertical = w * 0.012f),
                    ) { Text(q, style = scaled(BumpScale.sp(0.065f, 20f, 26f), FontWeight.Normal), color = c.ink, maxLines = 1) }
                }
            }
        }
        // chưa có món này trong SAN: gợi ý để admin thêm (màn Gợi ý món, điền sẵn từ khoá)
        com.pbl4.food.v2.ui.components.BumpTextLink(stringResource(R.string.search_suggest), onSuggest, Modifier.padding(top = w * 0.06f))
    }
}

/**
 * Chip "Gần đây" (BAO-CAO-CLAUDE-CHAT-GUI-CLAUDE-CODE-15-11 mục 4d, Claude chat duyệt không cần mockup): khi ô tìm trống,
 * dòng "Gần đây" + link "Xoá" (xoá hết) ở mép phải, dưới là các thẻ từ khoá cùng kiểu thẻ "Thử:" của màn Tìm không thấy
 * (viền mực, chữ 0,065W), tự xuống dòng. Bấm thẻ = tìm lại từ đó. Bỏ "sửa từ khoá" của app cũ.
 */
@OptIn(androidx.compose.foundation.layout.ExperimentalLayoutApi::class)
@Composable
private fun Recent(keywords: List<String>, w: androidx.compose.ui.unit.Dp, onQuery: (String) -> Unit, onClear: () -> Unit) {
    val c = BumpTheme.colors
    Column(Modifier.fillMaxWidth().padding(start = w * 0.06f, end = w * 0.06f, top = w * 0.02f)) {
        Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
            Text(
                stringResource(R.string.search_recent), style = scaled(BumpScale.field(), FontWeight.SemiBold), color = c.ink,
                modifier = Modifier.weight(1f).semantics { heading() },
            )
            BumpTextLink(stringResource(R.string.search_recent_clear), onClear, color = c.brick, weight = FontWeight.Normal)
        }
        androidx.compose.foundation.layout.FlowRow(
            Modifier.fillMaxWidth().padding(top = w * 0.02f),
            horizontalArrangement = Arrangement.spacedBy(w * 0.025f),
            verticalArrangement = Arrangement.spacedBy(w * 0.025f),
        ) {
            keywords.forEachIndexed { i, q ->
                Box(
                    Modifier
                        .heightIn(min = 48.dp)
                        .clip(BumpTheme.shapes.small)
                        .background(c.paper)
                        .clickable(role = androidx.compose.ui.semantics.Role.Button) { onQuery(q) }
                        .handBorder(c.ink, BumpTheme.shapes.small, seed = 171 + i, width = 2.dp)
                        .padding(horizontal = w * 0.025f, vertical = w * 0.012f),
                    contentAlignment = Alignment.Center,
                ) { Text(q, style = scaled(BumpScale.sp(0.065f, 20f, 26f), FontWeight.Normal), color = c.ink, maxLines = 1) }
            }
        }
    }
}

/**
 * Nút lọc viên thuốc rộng 0,27W, cao 0,13W, icon 0,1W: đang lọc = nền vàng nghệ; không = nền kem viền mực.
 * Icon bát lòng mực đặc, icon quán lòng đỏ gạch (SUA-LAN-2 Trang 16).
 */
@Composable
private fun ToggleChip(icon: Int, fill: androidx.compose.ui.graphics.Color, label: Int, on: Boolean, onToggle: () -> Unit, seed: Int, w: Dp) {
    val c = BumpTheme.colors
    val shape = RoundedCornerShape(50)
    val description = stringResource(label)
    Box(
        Modifier
            .size(width = w * 0.27f, height = w * 0.13f)
            .clip(shape)
            .background(if (on) c.turmeric else c.paper)
            .toggleable(value = on, role = Role.Switch, onValueChange = { onToggle() })
            .handBorder(c.ink, shape, seed = seed, width = 2.dp)
            .semantics { contentDescription = description },
        contentAlignment = Alignment.Center,
    ) {
        ColorIcon(icon, w * 0.1f, fill = fill)
    }
}

/** Món: sticker cỡ M 0,20W trên đĩa nền be #E9DFC8 rộng 1,1 lần, tên 0,08W SemiBold, hàng cao 0,24W. */
@Composable
private fun FoodRow(food: SearchFood, sticker: Dp, w: Dp, onClick: () -> Unit) {
    Row(
        Modifier
            .fillMaxWidth()
            .heightIn(min = w * 0.24f)
            .clickable(role = Role.Button, onClick = onClick),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(w * 0.04f),
    ) {
        Box(Modifier.size(sticker * 1.1f).background(PlateBeige, CircleShape), contentAlignment = Alignment.Center) {
            FoodSticker(contentDescription = "", size = sticker, food = food.name)
        }
        Text(translatedText(food.name, food.lang), style = scaled(BumpScale.sp(0.08f, 26f, 32f), FontWeight.SemiBold), color = BumpTheme.colors.ink)
    }
}

/** Đĩa nền be sau sticker (SUA-LAN-2 mục 4, ngoài bảng 7 màu, người dùng chỉ định). */
private val PlateBeige = androidx.compose.ui.graphics.Color(0xFFE9DFC8)

/**
 * Quán: tem ngang đỏ gạch 0,28W (asset-frame hình 2), lòng tem nền đỏ gạch / vàng nghệ xen kẽ + tranh quán giữa;
 * tên 0,075W; ghim đỏ gạch 0,07W ở góc phải trên, khoảng cách căn phải dưới ghim.
 */
@Composable
private fun StoreRow(store: SearchStore, stamp: Dp, index: Int, w: Dp, onClick: () -> Unit) {
    val c = BumpTheme.colors
    Row(
        Modifier
            .fillMaxWidth()
            .clickable(role = Role.Button, onClick = onClick)
            .padding(vertical = w * 0.02f),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(w * 0.04f),
    ) {
        StampFrame(c.brick, Modifier.width(stamp), tilt = 0f, horizontal = true) {
            Box(Modifier.fillMaxSize().background(if (index % 2 == 0) c.brick else c.turmeric), contentAlignment = Alignment.Center) {
                StallPicture(Modifier.fillMaxSize().padding(4.dp), variant = index)
            }
        }
        Column(Modifier.weight(1f)) {
            Row(verticalAlignment = Alignment.Top) {
                Text(store.name, style = scaled(BumpScale.row(), FontWeight.SemiBold), color = c.ink, maxLines = 2, overflow = TextOverflow.Ellipsis, modifier = Modifier.weight(1f))
                ColorIcon(BumpIcons.Pin, BumpScale.pinIcon(), fill = c.brick)
            }
            Text(
                store.distanceText ?: store.address,
                style = scaled(BumpScale.small(), FontWeight.Normal),
                color = c.ink, maxLines = 1, overflow = TextOverflow.Ellipsis,
                textAlign = androidx.compose.ui.text.style.TextAlign.End, modifier = Modifier.fillMaxWidth(),
            )
        }
    }
}

// ---------- @Preview ----------

internal val PreviewSearch = SearchUiState(
    query = "bún",
    foods = listOf(SearchFood(1, "Bún bò Huế"), SearchFood(2, "Bún riêu"), SearchFood(3, "Bún thịt nướng")),
    stores = listOf(SearchStore(1, "Bún bò mụ Rơi", "120 m", "18 Nguyễn Huệ"), SearchStore(3, "Gánh bún cô Ba", "610 m", "7 Hùng Vương")),
    searched = true,
)

@Composable
private fun SearchPreview(state: SearchUiState = PreviewSearch) {
    BumpTheme { SearchScreen(state, {}, {}, {}, {}, {}, {}, {}, {}) }
}

@Preview(name = "16 · Nhỏ 360×640", widthDp = 360, heightDp = 640)
@Composable
private fun SearchPreviewSmall() = SearchPreview()

@Preview(name = "16 · Phổ biến 393×852", widthDp = 393, heightDp = 852)
@Composable
private fun SearchPreviewCommon() = SearchPreview()

@Preview(name = "16 · Không thấy · tiếng Anh", locale = "en", widthDp = 393, heightDp = 852)
@Composable
private fun SearchPreviewNone() = SearchPreview(SearchUiState("pizza", searched = true))

@Preview(name = "Ô trống + chip Gần đây · 360×800", widthDp = 360, heightDp = 800)
@Composable
private fun SearchPreviewRecent() = SearchPreview(SearchUiState("", recent = listOf("bún bò", "phở", "mì quảng", "bánh xèo", "cao lầu")))

@Preview(name = "16 · Cỡ chữ 1,3", widthDp = 393, heightDp = 852, fontScale = 1.3f)
@Composable
private fun SearchPreviewFont() = SearchPreview()
