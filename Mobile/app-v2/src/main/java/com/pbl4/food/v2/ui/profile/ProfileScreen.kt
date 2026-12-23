package com.pbl4.food.v2.ui.profile

import com.pbl4.food.v2.ui.i18n.translatedText
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.res.painterResource
import com.pbl4.food.v2.ui.components.ChevronRight
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.ui.text.TextStyle
import com.pbl4.food.v2.ui.theme.BumpFonts
import com.pbl4.food.v2.ui.components.scaled
import com.pbl4.food.v2.ui.components.ColorIcon
import com.pbl4.food.v2.ui.components.BumpScale
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.requiredWidth
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.foundation.layout.IntrinsicSize
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.unit.em
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material.icons.filled.Favorite
import androidx.compose.material.icons.filled.Menu
import androidx.compose.material.icons.filled.Settings
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Immutable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.rotate
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.drawscope.Stroke
import com.pbl4.food.v2.ui.i18n.pluralStringResource
import com.pbl4.food.v2.ui.i18n.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import com.pbl4.food.v2.ui.community.Reaction
import com.pbl4.food.v2.ui.community.ReactionIcon
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontStyle
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.coerceIn
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.max
import androidx.compose.ui.unit.sp
import com.pbl4.food.v2.R
import com.pbl4.food.v2.ui.common.RemoteImage
import com.pbl4.food.v2.ui.common.agoText
import com.pbl4.food.v2.ui.components.Avatar
import com.pbl4.food.v2.ui.components.BumpBottomNav
import com.pbl4.food.v2.ui.components.BumpHeader
import com.pbl4.food.v2.ui.components.BumpIcons
import com.pbl4.food.v2.ui.components.BumpTab
import com.pbl4.food.v2.ui.components.FoodSticker
import com.pbl4.food.v2.ui.components.HeaderAction
import com.pbl4.food.v2.ui.components.StallPicture
import com.pbl4.food.v2.ui.components.StampFrame
import com.pbl4.food.v2.ui.components.handBorder
import com.pbl4.food.v2.ui.components.paperGrain
import com.pbl4.food.v2.ui.components.percentOf
import com.pbl4.food.v2.ui.theme.BumpTheme
import com.pbl4.food.v2.ui.components.FittedLabel

/** 6 tab Hồ sơ đúng thứ tự spec 1.5 (ProfileTabs). */
enum class ProfileTab(val label: Int) {
    Posts(R.string.profile_tab_posts),
    Book(R.string.profile_tab_book),
    Scans(R.string.profile_tab_scans),
    Footprints(R.string.profile_tab_footprints),
    Saved(R.string.profile_tab_saved),
    Reposts(R.string.profile_tab_reposts),
}

private fun ProfileTab.icon(): Int = when (this) {
    ProfileTab.Posts -> BumpIcons.Grid
    ProfileTab.Book -> BumpIcons.Book
    ProfileTab.Scans -> BumpIcons.Camera
    ProfileTab.Footprints -> BumpIcons.Footprints
    ProfileTab.Saved -> BumpIcons.bookmark(false)
    ProfileTab.Reposts -> BumpIcons.Sync
}

@Immutable
data class ProfilePost(val id: String, val imageUrl: String?, /** số lượt theo loại API ("love" -> 3) */ val reactions: Map<String, Int>)

@Immutable
data class BookDish(val label: String, val name: String, val foodId: Long?, val tried: Boolean, val lang: String = "vi")

/**
 * 1 bưu thiếp = 1 quán đã check-in (Q1 17/11). [note] = ngày đến "17/11/2026"; [foodLabel] = món của lượt quét khi
 * check-in bằng quét, null khi check-in bằng QR -> tem hiện tranh quán [stallVariant] như mockup bump-trang-11-sach.
 */
@Immutable
data class Postcard(val storeName: String, val note: String, val foodLabel: String? = null, val stallVariant: Int = 0)

@Immutable
data class ScanItem(
    val id: Long, val foodName: String, val foodId: Long?, val createdAtMillis: Long?, val confidence: Float, val recognized: Boolean,
    val lang: String = "vi",
)

@Immutable
data class SavedItem(val id: Long, val name: String, val isStore: Boolean, val stallVariant: Int = 0, val lang: String = "vi")

/** 1 mốc Dấu chân = 1 lần check-in quán ([dateText] đã định dạng "12/11"; [stallVariant] chọn tranh quán). */
@Immutable
data class Footprint(val storeId: Long, val storeName: String, val dateText: String, val stallVariant: Int = 0)

/**
 * Dữ liệu Trang 11. 3 số (người dùng chốt 13/11): [triedCount] món đã thử · [favoriteStores] quán đã bấm tim ·
 * [postCount] bài đã đăng. Mỗi tab 1 danh sách; [loading] = tab đang tải.
 * [postcards] và [footprints] lấy từ GET /checkins (A5). Chưa có API: Đăng lại -> danh sách rỗng, hiện câu trống tự suy.
 */
@Immutable
data class ProfileUiState(
    val name: String,
    val avatarUrl: String?,
    val triedCount: Int,
    val favoriteStores: Int,
    val postCount: Int,
    val tab: ProfileTab,
    val posts: List<ProfilePost> = emptyList(),
    val book: List<BookDish> = emptyList(),
    val postcards: List<Postcard> = emptyList(),
    val scans: List<ScanItem> = emptyList(),
    val saved: List<SavedItem> = emptyList(),
    /** GET /checkins (HOP-DONG-API mục 4.2), mới nhất trên cùng. */
    val footprints: List<Footprint> = emptyList(),
    val loading: Boolean = false,
    val errorRes: Int? = null,
)

/**
 * Trang 11 — Hồ sơ (mockup bump-trang-11-sach.png, bump-trang-11-bai.png). Bố cục theo W: header ☰ / "Hồ sơ" / bánh răng;
 * khối xanh rêu: ảnh đại diện 0,24W + tên; 3 ô số cao 0,22W (đỏ gạch / vàng nghệ / kem); hàng 6 tab chia đều cao 0,15W,
 * tab chọn: icon vàng nghệ + gạch chân + tên 12sp ngay dưới (spec 1.11: tên chỉ dưới tab đang chọn; bỏ thanh trống thừa).
 * Cả màn cuộn chung. Thanh dưới: tab người sáng.
 */
@Composable
fun ProfileScreen(
    state: ProfileUiState,
    onMenu: () -> Unit,
    onSettings: () -> Unit,
    onTab: (ProfileTab) -> Unit,
    onPost: (ProfilePost) -> Unit,
    onFood: (Long) -> Unit,
    onStore: (Long) -> Unit,
    onScan: (ScanItem) -> Unit,
    onSelectTab: (BumpTab) -> Unit,
    modifier: Modifier = Modifier,
    /** Chạm ảnh đại diện (có bút chì nhỏ) -> Sửa hồ sơ (spec 1.19 Q6) */
    onEditProfile: () -> Unit = {},
) {
    val c = BumpTheme.colors
    BoxWithConstraints(modifier.fillMaxSize()) {
        val w = maxWidth
        val side = max(w * 0.05f, 16.dp)
        Scaffold(
            containerColor = c.paper,
            contentWindowInsets = WindowInsets(0, 0, 0, 0),
            topBar = {
                BumpHeader(
                    title = stringResource(R.string.profile_title),
                    start = HeaderAction(BumpIcons.Menu, stringResource(R.string.cd_menu), onMenu),
                    end = listOf(HeaderAction(BumpIcons.Settings, stringResource(R.string.settings_title), onSettings)),
                )
            },
            bottomBar = { BumpBottomNav(selected = BumpTab.Profile, onSelect = onSelectTab) },
        ) { inner ->
            Column(
                Modifier
                    .padding(inner)
                    .fillMaxSize()
                    .verticalScroll(rememberScrollState()),
            ) {
                // ảnh đại diện + tên trên nền xanh rêu
                Column(
                    Modifier.fillMaxWidth().background(c.moss).paperGrain(c.paper, alpha = 0.06f, seed = 111).padding(vertical = w * 0.04f),
                    horizontalAlignment = Alignment.CenterHorizontally,
                    verticalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    val size = (w * 0.24f).coerceIn(72.dp, 120.dp)
                    val editDescription = stringResource(R.string.profile_edit_title)
                    Box(
                        Modifier
                            .clickable(role = androidx.compose.ui.semantics.Role.Button, onClick = onEditProfile)
                            .semantics { contentDescription = editDescription },
                    ) {
                        Avatar(state.name, size, url = state.avatarUrl)
                        // bút chì nhỏ (tự suy theo spec 1.19 Q6, cùng kiểu huy hiệu máy ảnh ở màn Sửa hồ sơ): tròn vàng nghệ viền mực
                        Box(
                            Modifier
                                .align(Alignment.BottomEnd)
                                .size(size * 0.34f)
                                .clip(androidx.compose.foundation.shape.CircleShape)
                                .background(c.turmeric)
                                .handBorder(c.ink, androidx.compose.foundation.shape.CircleShape, seed = 426, width = 2.dp, cornerJitter = 0.dp),
                            contentAlignment = Alignment.Center,
                        ) { ColorIcon(BumpIcons.Pencil, size * 0.22f, fill = c.paper) }
                    }
                    Text(state.name, style = BumpTheme.typography.title, color = c.paper, maxLines = 1, overflow = TextOverflow.Ellipsis)
                }
                StatsRow(state, w * 0.25f)
                TabsRow(state.tab, onTab, w * 0.2f)
                Box(Modifier.fillMaxWidth().paperGrain(c.ink, seed = 112).padding(horizontal = side, vertical = 14.dp)) {
                    when {
                        state.loading -> CircularProgressIndicator(color = c.turmeric, modifier = Modifier.align(Alignment.Center))
                        state.errorRes != null -> EmptyLine(stringResource(state.errorRes))
                        else -> when (state.tab) {
                            ProfileTab.Posts -> PostsGrid(state.posts, w, onPost)
                            ProfileTab.Book -> BookTab(state.book, state.triedCount, state.postcards, w, onFood)
                            ProfileTab.Scans -> ScansList(state.scans, w, onScan)
                            ProfileTab.Footprints -> FootprintsTimeline(state.footprints, w, onStore)
                            ProfileTab.Saved -> SavedGrid(state.saved, w, onFood, onStore)
                            // mẫu "Cộng đồng trống" (PROMPT-GEMINI-MAN-THIEU: tab Đăng lại trống): minh họa mờ + 1 câu
                            ProfileTab.Reposts -> com.pbl4.food.v2.ui.components.EmptyState(
                                text = stringResource(R.string.profile_reposts_empty),
                                picture = { ColorIcon(BumpIcons.Sync, w * 0.3f, stroke = c.ink.copy(alpha = 0.3f)) },
                                fillHeight = false,
                                modifier = Modifier.padding(vertical = w * 0.08f),
                            )
                        }
                    }
                }
            }
        }
    }
}

/** 3 ô số chia đều: đỏ gạch (tô), vàng nghệ (mái hiên), kem (máy ảnh). */
@Composable
private fun StatsRow(state: ProfileUiState, height: Dp) {
    val c = BumpTheme.colors
    val w = BumpScale.w().dp
    val line = with(LocalDensity.current) { (BumpScale.row() * 1.2f).toDp() }
    Row(Modifier.fillMaxWidth().height(maxOf(height, w * 0.15f + line + 8.dp))) {
        Stat(state.triedCount, c.brick, pluralStringResource(R.plurals.cd_stat_tried, state.triedCount, state.triedCount)) {
            FoodSticker("", size = w * 0.13f, food = "pho")
        }
        Stat(state.favoriteStores, c.turmeric, pluralStringResource(R.plurals.cd_stat_stores, state.favoriteStores, state.favoriteStores)) {
            androidx.compose.foundation.Image(painterResource(R.drawable.illus_cart), contentDescription = null, modifier = Modifier.size(w * 0.15f))
        }
        Stat(state.postCount, c.paper, pluralStringResource(R.plurals.cd_stat_posts, state.postCount, state.postCount)) {
            ColorIcon(BumpIcons.Camera, w * 0.13f, fill = c.turmeric)
        }
    }
}

@Composable
private fun RowScope.Stat(value: Int, bg: Color, description: String, picture: @Composable () -> Unit) {
    val c = BumpTheme.colors
    val fg = c.contentOn(bg)
    Column(
        Modifier
            .weight(1f)
            .fillMaxHeight()
            .background(bg)
            .paperGrain(c.ink, seed = 113)
            .semantics(mergeDescendants = true) { contentDescription = description },
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.Center,
    ) {
        Box(Modifier.height(BumpScale.w().dp * 0.15f), contentAlignment = Alignment.Center) { picture() }
        FittedLabel(value.toString(), scaled(BumpScale.row(), FontWeight.Bold).copy(color = fg))
    }
}

/** Hàng 6 tab: ô bằng nhau ngăn bởi vạch mực; tab chọn icon vàng nghệ + gạch chân + tên 12sp. */
@Composable
private fun TabsRow(selected: ProfileTab, onTab: (ProfileTab) -> Unit, height: Dp) {
    val c = BumpTheme.colors
    Row(
        Modifier
            .fillMaxWidth()
            .heightIn(min = height)
            .height(IntrinsicSize.Min)
            .background(c.paper)
            .selectableGroup(),
    ) {
        ProfileTab.entries.forEachIndexed { i, tab ->
            val isSelected = tab == selected
            val label = stringResource(tab.label)
            Column(
                Modifier
                    .weight(1f)
                    .fillMaxHeight()
                    .selectable(isSelected, role = Role.Tab) { onTab(tab) }
                    .semantics { contentDescription = label }
                    .padding(top = 8.dp),
                horizontalAlignment = Alignment.CenterHorizontally,
            ) {
                Icon(painterResource(tab.icon()), contentDescription = null, tint = if (isSelected) c.turmeric else c.ink, modifier = Modifier.size(BumpScale.w().dp * 0.075f))
                if (isSelected) {
                    // Khi phóng chữ, cho nhãn xuống dòng trong đúng ô 1/6 của nó.
                    androidx.compose.foundation.text.BasicText(
                        label,
                        style = scaled(BumpScale.tab(), FontWeight.SemiBold).copy(color = c.ink, textAlign = TextAlign.Center, lineHeight = 1.15.em),
                        maxLines = 3,
                        overflow = TextOverflow.Ellipsis,
                        autoSize = androidx.compose.foundation.text.TextAutoSize.StepBased(minFontSize = 8.sp, maxFontSize = BumpScale.tab()),
                        modifier = Modifier.padding(horizontal = 2.dp, vertical = 2.dp),
                    )
                    Box(Modifier.padding(top = 2.dp).fillMaxWidth(0.7f).height(3.dp).background(c.turmeric))
                }
            }
            if (i < ProfileTab.entries.lastIndex) Box(Modifier.width(1.5.dp).fillMaxHeight().background(c.ink))
        }
    }
    Box(Modifier.fillMaxWidth().height(1.5.dp).background(c.ink))
}

/** Tab Bài đã đăng: lưới 3 cột tem vàng nghệ, nền trong xen kẽ đỏ gạch / vàng nghệ, số lượt của từng loại cảm xúc đã có (chưa có: tim 0). */
@Composable
private fun PostsGrid(posts: List<ProfilePost>, w: Dp, onPost: (ProfilePost) -> Unit) {
    val c = BumpTheme.colors
    if (posts.isEmpty()) { EmptyLine(stringResource(R.string.profile_posts_empty), BumpIcons.Grid); return }
    Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
        posts.chunked(3).forEachIndexed { row, chunk ->
            Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                chunk.forEachIndexed { col, post ->
                    val inner = if ((row * 3 + col) % 2 == 0) c.turmeric else c.brick
                    Box(Modifier.weight(1f).clickable(role = Role.Button) { onPost(post) }) {
                        StampFrame(c.turmeric, Modifier.fillMaxWidth(), tilt = 0f) {
                            Column(Modifier.fillMaxSize().background(inner)) {
                                Box(Modifier.fillMaxWidth().weight(1f)) {
                                    if (post.imageUrl != null) RemoteImage(post.imageUrl, null, Modifier.fillMaxSize())
                                    else Box(Modifier.fillMaxSize().padding(10.dp), contentAlignment = Alignment.Center) { FoodSticker("", size = w * 0.18f) }
                                }
                                FlowRow(Modifier.padding(horizontal = 4.dp, vertical = 2.dp), horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                                    Reaction.entries.filter { (post.reactions[it.api] ?: 0) > 0 }.ifEmpty { listOf(Reaction.Love) }.forEach { r ->
                                        val label = stringResource(r.label)
                                        val count = post.reactions[r.api] ?: 0
                                        Row(Modifier.clearAndSetSemantics { contentDescription = "$label $count" }, verticalAlignment = Alignment.CenterVertically) {
                                            ReactionIcon(r, 14.dp)
                                            Text(" $count", style = BumpTheme.typography.caption, color = c.contentOn(inner))
                                        }
                                    }
                                }
                            }
                        }
                    }
                }
                repeat(3 - chunk.size) { Box(Modifier.weight(1f)) }
            }
        }
    }
}

/** Tab Sách khám phá (mockup): 2 hàng × 5 sticker (món đã thử trước, chưa thử mất màu), "12/30" nhỏ, 2 bưu thiếp (cần check-in). */
@Composable
private fun BookTab(book: List<BookDish>, tried: Int, postcards: List<Postcard>, w: Dp, onFood: (Long) -> Unit) {
    val c = BumpTheme.colors
    Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
        book.take(10).chunked(5).forEach { chunk ->
            // 5 × 0,17W + 4 khe 0,03W = 0,97W: rộng hơn lề trang nên tràn đều 2 bên (SUA-LAN-2 mục 4)
            Row(horizontalArrangement = Arrangement.SpaceBetween, modifier = Modifier.requiredWidth(w * 0.97f)) {
                chunk.forEach { dish ->
                    val description = stringResource(if (dish.tried) R.string.cd_dish_tried else R.string.cd_dish_untried, translatedText(dish.name, dish.lang))
                    Box(
                        Modifier
                            .size(w * 0.17f)
                            .clickable(enabled = dish.foodId != null, role = Role.Button) { dish.foodId?.let(onFood) }
                            .semantics { contentDescription = description },
                        contentAlignment = Alignment.Center,
                    ) { FoodSticker("", size = w * 0.17f, untried = !dish.tried, food = dish.label) }
                }
                repeat(5 - chunk.size) { Box(Modifier.size(w * 0.17f)) }
            }
        }
        Text(
            stringResource(R.string.regions_progress, tried, book.size.coerceAtLeast(30)),
            style = BumpTheme.typography.caption.copy(fontStyle = FontStyle.Italic),
            color = c.ink,
            modifier = Modifier.fillMaxWidth(),
            textAlign = TextAlign.End,
        )
        if (postcards.isEmpty()) EmptyLine(stringResource(R.string.profile_postcards_empty))
        else {
            // tấm 1 xoay −4°, tấm 2 xoay +3°; mỗi tấm rộng 0,78W (SUA-LAN-2 Trang 11). Tấm 2 lệch xuống 0,46W (SUA-LAN-2 ghi 0,22W):
            // dòng kẻ viết chữ của khung nằm ở 65–90% chiều cao thiệp, lệch 0,22W thì tấm 2 che mất tên quán + ngày của tấm 1 (A5)
            val drop = if (postcards.size > 1) 0.46f else 0f
            Box(Modifier.fillMaxWidth().height(w * (0.78f / 1.418f + drop + 0.04f))) {
                postcards.take(2).forEachIndexed { i, card ->
                    PostcardView(
                        card, w * 0.78f,
                        Modifier.offset(x = if (i == 0) 0.dp else w * 0.1f, y = w * drop * i).rotate(if (i == 0) -4f else 3f),
                    )
                }
            }
        }
    }
}

/**
 * Bưu thiếp (asset-frame.png 2048² hình 3, 848×598, tỉ lệ 1,418): trong ô tem đỏ bên trái là sticker món (check-in bằng quét)
 * hoặc tranh quán (check-in bằng QR, như mockup); bên phải chữ viết tay Patrick Hand: tên quán, dòng dưới ngày đến.
 * Lòng ô tem đo lúc cắt: trái 0,111 trên 0,166 phải 0,654 dưới 0,370.
 */
@Composable
private fun PostcardView(card: Postcard, width: Dp, modifier: Modifier) {
    val c = BumpTheme.colors
    val height = width / (848f / 598f)
    val hand = TextStyle(fontFamily = BumpFonts.Hand, fontSize = BumpScale.sp(0.05f, 16f, 20f), lineHeight = BumpScale.sp(0.06f, 19f, 24f))
    Box(modifier.size(width, height)) {
        Box(
            Modifier
                .padding(start = width * 0.111f, top = height * 0.166f, end = width * 0.654f, bottom = height * 0.370f)
                .fillMaxSize()
                .background(c.paper),
            contentAlignment = Alignment.Center,
        ) {
            // lòng ô tem rộng 0,235 bề ngang thiệp
            if (card.foodLabel != null) FoodSticker("", size = width * 0.22f, food = card.foodLabel)
            else StallPicture(Modifier.fillMaxSize().padding(3.dp), card.stallVariant)
        }
        androidx.compose.foundation.Image(painterResource(R.drawable.frame_postcard), contentDescription = null, modifier = Modifier.fillMaxSize())
        // tên quán và ngày đến: không dịch máy
        Column(Modifier.align(Alignment.CenterEnd).padding(end = width * 0.05f, top = height * 0.15f).width(width * 0.4f)) {
            Text(card.storeName, style = hand, color = c.ink, maxLines = 2, overflow = TextOverflow.Ellipsis)
            if (card.note.isNotEmpty()) Text(card.note, style = hand, color = c.ink, maxLines = 1)
        }
    }
}

/** Tab Lịch sử quét: sticker + tên + thời gian + vòng % (đỏ gạch; dưới ngưỡng: tên "Chưa rõ món"). */
@Composable
private fun ScansList(scans: List<ScanItem>, w: Dp, onScan: (ScanItem) -> Unit) {
    val c = BumpTheme.colors
    if (scans.isEmpty()) { EmptyLine(stringResource(R.string.profile_scans_empty), BumpIcons.Camera); return }
    Column {
        scans.forEachIndexed { i, scan ->
            val name = if (scan.recognized) translatedText(scan.foodName, scan.lang) else stringResource(R.string.profile_scan_unknown)
            Row(
                Modifier.fillMaxWidth().clickable(role = Role.Button) { onScan(scan) }.padding(vertical = 10.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                FoodSticker("", size = (w * 0.13f).coerceIn(44.dp, 60.dp), untried = !scan.recognized, food = scan.foodName)
                Column(Modifier.weight(1f)) {
                    Text(name, style = BumpTheme.typography.heading, color = c.ink, maxLines = 1, overflow = TextOverflow.Ellipsis)
                    Text(agoText(scan.createdAtMillis), style = BumpTheme.typography.label, color = c.ink.copy(alpha = 0.7f))
                }
                PercentRing(scan.confidence)
            }
            if (i < scans.lastIndex) Box(Modifier.fillMaxWidth().height(1.dp).background(c.ink.copy(alpha = 0.25f)))
        }
    }
}

/** Vòng phần trăm nhỏ (mockup đợt C): vòng kem viền mực, cung đỏ gạch tới giá trị, số ở giữa. */
@Composable
private fun PercentRing(confidence: Float) {
    val c = BumpTheme.colors
    val pct = percentOf(confidence)
    Box(Modifier.size(46.dp), contentAlignment = Alignment.Center) {
        Canvas(Modifier.fillMaxSize()) {
            val s = 4.dp.toPx()
            drawCircle(c.ink.copy(alpha = 0.2f), size.minDimension / 2 - s / 2, style = Stroke(s))
            drawArc(c.brick, -90f, 360f * pct / 100f, false, style = Stroke(s, cap = StrokeCap.Round),
                topLeft = Offset(s / 2, s / 2), size = androidx.compose.ui.geometry.Size(size.width - s, size.height - s))
        }
        Text(stringResource(R.string.profile_percent, pct), style = BumpTheme.typography.caption.copy(fontSize = 11.sp), color = c.ink)
    }
}

/**
 * Tab Dấu chân (mockup bump-man-thieu-2.png màn trái): dòng thời gian dọc, nét đứt mực nối các mốc; mỗi mốc: ngày nhỏ,
 * chấm mực, tem nhỏ (tranh quán) 0,17W, tên quán. Bấm mốc mở Trang 9.
 */
@Composable
private fun FootprintsTimeline(items: List<Footprint>, w: Dp, onStore: (Long) -> Unit) {
    val c = BumpTheme.colors
    if (items.isEmpty()) { EmptyLine(stringResource(R.string.profile_footprints_empty), BumpIcons.Footprints); return }
    val rowH = w * 0.26f
    val dateW = w * 0.12f // cột ngày; chấm mực 0,03W nằm ngay sau
    val dot = w * 0.03f
    Column(
        Modifier.fillMaxWidth().drawBehind {
            // nét đứt dọc nối chấm đầu và chấm cuối (đường thẳng: quy tắc 0A cho phép vẽ code)
            val x = (dateW + dot / 2).toPx()
            val top = rowH.toPx() / 2
            val bottom = size.height - rowH.toPx() / 2
            if (bottom > top) drawLine(
                c.ink, Offset(x, top), Offset(x, bottom), strokeWidth = 2.dp.toPx(),
                pathEffect = androidx.compose.ui.graphics.PathEffect.dashPathEffect(floatArrayOf(10f, 8f)),
            )
        },
    ) {
        items.forEachIndexed { i, f ->
            Row(
                Modifier.fillMaxWidth().height(rowH).clickable(role = Role.Button) { onStore(f.storeId) },
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Text(f.dateText, style = scaled(BumpScale.sp(0.05f, 16f, 20f), FontWeight.SemiBold), color = c.ink, modifier = Modifier.width(dateW))
                Box(Modifier.size(dot).background(c.ink, CircleShape))
                Box(Modifier.padding(start = w * 0.045f).width(w * 0.17f)) {
                    StampFrame(c.turmeric, Modifier.fillMaxWidth(), tilt = if (i % 2 == 0) -3f else 2f) {
                        StallPicture(Modifier.fillMaxSize().background(c.paper).padding(3.dp), f.stallVariant)
                    }
                }
                Text(
                    f.storeName, style = scaled(BumpScale.sp(0.058f, 18f, 24f), FontWeight.SemiBold), color = c.ink,
                    maxLines = 2, overflow = TextOverflow.Ellipsis, modifier = Modifier.padding(start = w * 0.04f).weight(1f),
                )
            }
        }
    }
}

/**
 * Tab Đã lưu (mockup bump-man-thieu-2.png màn giữa): lưới 2 cột thẻ tem vàng nghệ; trong tem: sticker món hoặc tranh quán
 * + tên; góc phải trên mỗi thẻ 1 dấu kẹp sách đỏ gạch tô đặc. Thẻ rộng 0,4W, cách nhau 0,05W.
 */
@Composable
private fun SavedGrid(saved: List<SavedItem>, w: Dp, onFood: (Long) -> Unit, onStore: (Long) -> Unit) {
    val c = BumpTheme.colors
    if (saved.isEmpty()) { EmptyLine(stringResource(R.string.profile_saved_empty), BumpIcons.bookmark(false)); return }
    val cell = w * 0.4f
    Column(Modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(w * 0.04f), horizontalAlignment = Alignment.CenterHorizontally) {
        saved.chunked(2).forEach { pair ->
            Row(horizontalArrangement = Arrangement.spacedBy(w * 0.05f)) {
                pair.forEachIndexed { i, item ->
                    Box(Modifier.width(cell).clickable(role = Role.Button) { if (item.isStore) onStore(item.id) else onFood(item.id) }) {
                        StampFrame(c.turmeric, Modifier.fillMaxWidth(), tilt = 0f) {
                            Column(Modifier.fillMaxSize().background(c.paper), horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.SpaceEvenly) {
                                if (item.isStore) StallPicture(Modifier.size(cell * 0.62f), item.stallVariant)
                                else FoodSticker("", size = cell * 0.62f, food = item.name)
                                Text(if (item.isStore) item.name else translatedText(item.name, item.lang), style = scaled(BumpScale.sp(0.05f, 15f, 20f), FontWeight.SemiBold), color = c.ink, maxLines = 1, overflow = TextOverflow.Ellipsis, textAlign = TextAlign.Center)
                            }
                        }
                        ColorIcon(BumpIcons.Bookmark, w * 0.075f, Modifier.align(Alignment.TopEnd).offset(x = -(w * 0.02f), y = -(w * 0.01f)), fill = c.brick)
                    }
                }
                if (pair.size == 1) Box(Modifier.width(cell))
            }
        }
    }
}

/** Câu trống tự suy (chưa có mockup màn trống, spec 1.13): icon mờ + 1 dòng chữ. */
@Composable
private fun EmptyLine(text: String, icon: Int? = null) {
    val c = BumpTheme.colors
    Column(Modifier.fillMaxWidth().padding(vertical = 24.dp), horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(8.dp)) {
        if (icon != null) Icon(painterResource(icon), contentDescription = null, tint = c.ink.copy(alpha = 0.35f), modifier = Modifier.size(40.dp))
        Text(text, style = BumpTheme.typography.body, color = c.ink.copy(alpha = 0.7f), textAlign = TextAlign.Center)
    }
}

// ---------- dữ liệu giả cho @Preview và màn debug ----------

private val PreviewBookLabels = listOf(
    "pho" to true, "bun_bo_hue" to true, "banh_xeo" to true, "mi_quang" to true, "com_tam" to false,
    "goi_cuon" to false, "banh_mi" to false, "cao_lau" to false, "hu_tieu" to false, "banh_beo" to false,
)

internal val PreviewProfile = ProfileUiState(
    name = "Minh Anh",
    avatarUrl = null,
    triedCount = 12,
    favoriteStores = 8,
    postCount = 24,
    tab = ProfileTab.Book,
    posts = (1..6).map { ProfilePost("p$it", null, mapOf("love" to listOf(24, 18, 0, 31, 12, 0)[it - 1], "wow" to it - 1, "like" to it % 3)) },
    book = PreviewBookLabels.mapIndexed { i, (l, t) -> BookDish(l, l, i + 1L, t) } +
        (11..30).map { BookDish("x$it", "Món $it", null, false) },
    // tấm 1 check-in bằng quét (sticker món), tấm 2 bằng QR (tranh gánh hàng như mockup)
    postcards = listOf(Postcard("Bún bò mụ Rơi", "17/11/2026", "bun_bo_hue"), Postcard("Gánh bún cô Ba", "12/11/2026", null, 1)),
    scans = listOf(
        ScanItem(3, "Bún bò Huế", 1, System.currentTimeMillis() - 3_600_000, 0.87f, true),
        ScanItem(2, "Bánh xèo", 2, System.currentTimeMillis() - 26 * 3_600_000L, 0.92f, true),
        ScanItem(1, "Mì Quảng", 3, System.currentTimeMillis() - 3 * 24 * 3_600_000L, 0.78f, true),
        ScanItem(0, "Phở", 4, System.currentTimeMillis() - 4 * 24 * 3_600_000L, 0.42f, false),
    ),
    // chữ đúng mockup bump-man-thieu-2
    saved = listOf(SavedItem(4, "Phở", false), SavedItem(2, "Bánh xèo", false), SavedItem(1, "Bún bò mụ Rơi", true, 0), SavedItem(2, "Quán Huế xưa", true, 2)),
    footprints = listOf(
        Footprint(1, "Bún bò mụ Rơi", "12/11", 0),
        Footprint(2, "Quán Huế xưa", "10/11", 2),
        Footprint(3, "Gánh bún cô Ba", "08/11", 1),
    ),
)

@Composable
private fun ProfilePreview(state: ProfileUiState = PreviewProfile) {
    BumpTheme { ProfileScreen(state, {}, {}, {}, {}, {}, {}, {}, {}) }
}

@Preview(name = "11 · Sách khám phá · 393×852", widthDp = 393, heightDp = 852)
@Composable
private fun ProfilePreviewBook() = ProfilePreview()

@Preview(name = "11 · Bài đã đăng · 393×852", widthDp = 393, heightDp = 852)
@Composable
private fun ProfilePreviewPosts() = ProfilePreview(PreviewProfile.copy(tab = ProfileTab.Posts))

@Preview(name = "11 · Lịch sử quét · nhỏ 360×640", widthDp = 360, heightDp = 640)
@Composable
private fun ProfilePreviewScans() = ProfilePreview(PreviewProfile.copy(tab = ProfileTab.Scans))

@Preview(name = "11 · Dấu chân (trống) · tiếng Nhật", locale = "ja", widthDp = 393, heightDp = 852)
@Composable
private fun ProfilePreviewEmpty() = ProfilePreview(PreviewProfile.copy(tab = ProfileTab.Footprints))

@Preview(name = "11 · Đã lưu · cỡ chữ 1,3", widthDp = 393, heightDp = 852, fontScale = 1.3f)
@Composable
private fun ProfilePreviewSaved() = ProfilePreview(PreviewProfile.copy(tab = ProfileTab.Saved))

@Preview(name = "11 · Rất rộng 480×1000", widthDp = 480, heightDp = 1000)
@Composable
private fun ProfilePreviewWide() = ProfilePreview()
