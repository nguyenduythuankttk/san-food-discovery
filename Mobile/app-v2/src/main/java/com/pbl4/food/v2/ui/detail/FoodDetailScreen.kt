package com.pbl4.food.v2.ui.detail

import com.pbl4.food.v2.ui.components.BumpIcons
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.filled.Favorite
import androidx.compose.material.icons.filled.FavoriteBorder
import androidx.compose.material.icons.filled.LocationOn
import androidx.compose.material.icons.filled.Notifications
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.graphics.lerp
import androidx.compose.ui.platform.LocalDensity
import com.pbl4.food.v2.ui.i18n.stringResource
import com.pbl4.food.v2.ui.i18n.pluralStringResource
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.coerceIn
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.max
import androidx.compose.ui.unit.min
import androidx.compose.ui.unit.sp
import com.pbl4.food.v2.R
import com.pbl4.food.v2.ui.i18n.translatedText
import com.pbl4.food.v2.ui.components.AllergyBanner
import com.pbl4.food.v2.ui.components.BumpBottomNav
import com.pbl4.food.v2.ui.components.BumpButton
import com.pbl4.food.v2.ui.components.BumpHeader
import com.pbl4.food.v2.ui.components.BumpTab
import com.pbl4.food.v2.ui.components.ContentLang
import com.pbl4.food.v2.ui.components.FoodSticker
import com.pbl4.food.v2.ui.components.HeaderAction
import com.pbl4.food.v2.ui.components.LanguageChips
import com.pbl4.food.v2.ui.components.handBorder
import com.pbl4.food.v2.ui.components.paperGrain
import com.pbl4.food.v2.ui.stores.CardTone
import com.pbl4.food.v2.ui.stores.NearbyStore
import com.pbl4.food.v2.ui.stores.StoreRow
import com.pbl4.food.v2.ui.theme.BumpTheme

/**
 * Dữ liệu Trang 6 theo HOP-DONG-DA-NGON-NGU mục 4.2 (A7): GET /foods/:id?lang= trả tên, mô tả, thành phần theo ngôn ngữ
 * (thiếu thì lùi tiếng Việt), dị ứng là mã. [lang] là ngôn ngữ server thật đã trả: khác ngôn ngữ app (món chưa có bản dịch,
 * hoặc app dùng tiếng ngoài VI/EN/JA) thì màn hình dịch máy khi hiển thị (translatedText).
 * [stickerKey]: mã món (hoặc tên tiếng Việt) để chọn sticker, vì [name] có thể là tiếng Anh / Nhật.
 */
@Immutable
data class FoodDetailUiState(
    val foodId: Long,
    val name: String,
    val lang: ContentLang,
    val description: String?,
    val ingredients: List<String>,
    /** Tên chất gây dị ứng đã theo ngôn ngữ. Rỗng = chưa có thông tin: dải vẫn hiện "Chưa có thông tin dị ứng" (spec 1.15). */
    val allergens: List<String>,
    val isSaved: Boolean,
    /** Chữ chay / không chay đã theo ngôn ngữ (Q8). null = server chưa có thông tin: không hiện dòng này. */
    val vegetarian: String? = null,
    /** Ngôn ngữ app; null nếu ngôn ngữ máy không thuộc ba lối tắt VI/EN/JA. */
    val requestedLang: ContentLang? = lang,
    val stickerKey: String = name,
    /** Điểm trung bình đánh giá món; [ratingCount] null = chưa đọc được (hàng đánh giá chỉ ghi "Đánh giá"). */
    val rating: Float = 0f,
    val ratingCount: Int? = null,
    /** A11: tối đa 3 quán gợi ý theo thứ tự server (quán đang mở trước). Rỗng (chưa tải / lỗi / không quán bán) = ẩn khối. */
    val stores: List<NearbyStore> = emptyList(),
)

/** Chiều cao hàng chọn ngôn ngữ (vùng chạm tối thiểu 48dp, spec 1.4). */
private val ChipsHeight = 48.dp

/**
 * Trang 6 — Chi tiết món (mockup bump-dot-A.png, khung phải). Bố cục theo bề ngang W (spec 1.14, số đo ở
 * khung-con-thieu.md): header = thanh trạng thái + 64dp (1 : 2 : 1); khối tranh 0,86W, không quá 42% chiều cao
 * màn, máy ngắn co tới 0,55W; hàng VI / EN / JA nằm vắt ngang mép dưới khối tranh như mockup; lề 5% W
 * (tối thiểu 16dp); khoảng dư chia đều; thanh dưới dính đáy; máy ngắn thì phần giữa cuộn được.
 * [onSelectLang]: đổi ngôn ngữ chung của toàn bộ app.
 */
@Composable
fun FoodDetailScreen(
    state: FoodDetailUiState,
    onBack: () -> Unit,
    onToggleSave: () -> Unit,
    onSelectLang: (ContentLang) -> Unit,
    onFindStores: () -> Unit,
    onSelectTab: (BumpTab) -> Unit,
    modifier: Modifier = Modifier,
    onNotifications: () -> Unit = {},
    hasNewNotification: Boolean = false,
    /** Nút "★ 4,3" cạnh "Tìm quán": mở màn Đánh giá món */
    onReviews: () -> Unit = {},
    /** Bấm 1 quán gợi ý: mở Thẻ quán (Trang 9) */
    onStore: (Long) -> Unit = {},
) {
    val c = BumpTheme.colors
    val d = BumpTheme.dimens
    BoxWithConstraints(modifier.fillMaxSize()) {
        val w = maxWidth
        val heroH = max(w * 0.55f, min(w * 0.86f, maxHeight * 0.42f))
        val side = max(w * 0.05f, 16.dp)
        Scaffold(
            containerColor = c.paper,
            contentWindowInsets = WindowInsets(0, 0, 0, 0),
            topBar = {
                BumpHeader(
                    title = translatedText(state.name, state.lang.code),
                    start = HeaderAction(BumpIcons.Back, stringResource(R.string.cd_back), onBack),
                    // Theo mockup (spec 1.15, 13/11): khối phải có 2 icon, tim lưu món + chuông thông báo
                    end = listOf(
                        HeaderAction(
                            BumpIcons.Heart,
                            stringResource(if (state.isSaved) R.string.cd_unsave_food else R.string.cd_save_food),
                            onToggleSave,
                            filled = state.isSaved,
                        ),
                        HeaderAction(
                            BumpIcons.Bell,
                            stringResource(R.string.cd_nav_notifications),
                            onNotifications,
                            badge = hasNewNotification,
                        ),
                    ),
                )
            },
            bottomBar = { BumpBottomNav(selected = BumpTab.Home, onSelect = onSelectTab) },
        ) { innerPadding ->
            BoxWithConstraints(
                Modifier
                    .padding(innerPadding)
                    .fillMaxSize()
                    .paperGrain(c.ink),
            ) {
                val viewportH = maxHeight
                Column(Modifier.verticalScroll(rememberScrollState())) {
                    // Khối tranh + hàng ngôn ngữ vắt ngang mép dưới (nửa trên nằm trên nền vàng)
                    Box {
                        Column {
                            Hero(state.name, state.stickerKey, heroH, state.lang.code)
                            Spacer(Modifier.height(ChipsHeight / 2))
                        }
                        LanguageChips(
                            selected = state.requestedLang,
                            onSelect = onSelectLang,
                            modifier = Modifier
                                .align(Alignment.BottomCenter)
                                .padding(horizontal = side),
                        )
                    }
                    Column(
                        Modifier
                            .fillMaxWidth()
                            .heightIn(min = (viewportH - heroH - ChipsHeight / 2).coerceAtLeast(0.dp))
                            .padding(horizontal = side, vertical = d.blockGap / 2),
                        verticalArrangement = Arrangement.SpaceEvenly,
                    ) {
                        val gap = Modifier.padding(vertical = d.blockGap / 2)
                        Column(gap) {
                            state.description?.let {
                                // mockup: chữ mô tả ~20sp, lớn hơn cỡ Body 16sp
                                Text(translatedText(it, state.lang.code), style = BumpTheme.typography.body.copy(fontSize = 20.sp, lineHeight = 26.sp), color = c.ink)
                            }
                        }
                        if (state.ingredients.isNotEmpty()) Ingredients(state.ingredients, state.lang.code, gap)
                        // Q8: 1 dòng chữ, kiểu chữ có sẵn (chưa có mockup riêng cho chay), ngay trên dải dị ứng
                        state.vegetarian?.let { Text(it, style = BumpTheme.typography.heading, color = c.moss, modifier = gap) }
                        // Không ẩn dải khi chưa có thông tin dị ứng (spec 1.15): dải hiện "Chưa có thông tin dị ứng"
                        AllergyBanner(state.allergens, gap)
                        // nút đánh giá cạnh nút chính (như "Chỉ đường" + ★ ở Thẻ quán): không thêm hàng, "Tìm quán" vẫn trong màn
                        Row(gap.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(d.blockGap)) {
                            BumpButton(
                                text = stringResource(R.string.detail_find_stores),
                                onClick = onFindStores,
                                icon = BumpIcons.Pin,
                                modifier = Modifier.weight(1f),
                            )
                            ReviewsButton(state.rating, state.ratingCount, onReviews)
                        }
                        // A11: quán gợi ý dưới nút "Tìm quán", thẻ quán và số đo như Trang 8; bấm mở Thẻ quán
                        if (state.stores.isNotEmpty()) Column(gap, verticalArrangement = Arrangement.spacedBy(max(w * 0.03f, 8.dp))) {
                            Text(
                                stringResource(R.string.stores_for_food, translatedText(state.name, state.lang.code)),
                                style = BumpTheme.typography.heading,
                                color = c.ink,
                            )
                            val cardH = (w * 0.23f).coerceIn(84.dp, 112.dp)
                            state.stores.forEachIndexed { i, store ->
                                StoreRow(store, CardTone.entries[i % CardTone.entries.size], cardH, w * 0.27f, seed = 300 + i) { onStore(store.id) }
                            }
                        }
                    }
                }
            }
        }
    }
}

/**
 * Nút đánh giá món (mở màn Đánh giá): cao bằng nút chính, nền kem viền mực như nút phụ; sao vàng nghệ + điểm trung bình,
 * chưa có / chưa đọc được đánh giá thì chỉ ngôi sao. Trình đọc màn hình đọc "4,3 · 12 đánh giá".
 */
@Composable
private fun ReviewsButton(rating: Float, count: Int?, onClick: () -> Unit) {
    val c = BumpTheme.colors
    val shape = BumpTheme.shapes.button
    val rated = count != null && count > 0
    val description = when {
        count == null -> stringResource(R.string.reviews_title)
        count == 0 -> stringResource(R.string.store_no_rating)
        else -> pluralStringResource(R.plurals.reviews_summary, count, rating, count)
    }
    val height = com.pbl4.food.v2.ui.components.buttonHeight()
    Row(
        Modifier
            .height(height)
            .widthIn(min = height)
            .clip(shape)
            .background(c.paper)
            .clickable(role = androidx.compose.ui.semantics.Role.Button, onClick = onClick)
            .handBorder(c.ink, shape, seed = 141)
            .clearAndSetSemantics { contentDescription = description }
            .padding(horizontal = 12.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(6.dp, Alignment.CenterHorizontally),
    ) {
        com.pbl4.food.v2.ui.components.ColorIcon(BumpIcons.Star, com.pbl4.food.v2.ui.components.BumpScale.dp(0.075f, 24f, 32f), fill = c.turmeric)
        if (rated) Text(stringResource(R.string.rating_value, rating), style = com.pbl4.food.v2.ui.components.buttonText(), color = c.ink, maxLines = 1)
    }
}

/**
 * Khối tranh: họa tiết rau củ pattern_herbs (K3, nền #EFC563 gần #EFC26D đo ở mockup) phủ kín, cắt giữa;
 * sticker món lớn ở giữa. Ảnh K3 chỉ liền mạch theo chiều ngang nên KHÔNG lặp dọc: 1 ô 1024px phóng theo bề ngang là đủ cao.
 */
@Composable
private fun Hero(foodName: String, stickerKey: String, height: androidx.compose.ui.unit.Dp, foodLang: String) {
    val c = BumpTheme.colors
    Box(
        Modifier
            .fillMaxWidth()
            .height(height)
            .clipToBounds()
            .background(lerp(c.paper, c.sun, 0.8f)),
        contentAlignment = Alignment.Center,
    ) {
        androidx.compose.foundation.Image(
            androidx.compose.ui.res.painterResource(R.drawable.pattern_herbs), contentDescription = null,
            contentScale = androidx.compose.ui.layout.ContentScale.Crop, modifier = Modifier.matchParentSize(),
        )
        FoodSticker(
            contentDescription = foodName, size = minOf(com.pbl4.food.v2.ui.components.BumpScale.w().dp * 0.7f, height * 0.95f),
            food = stickerKey, sourceLanguage = foodLang,
        )
    }
}

/**
 * Trải đều khi đủ chỗ. Danh sách dài hoặc chữ lớn cho phép vuốt ngang để xem đủ từng hình và tên.
 */
@Composable
private fun Ingredients(items: List<String>, sourceLanguage: String, modifier: Modifier = Modifier) {
    val translated = items.map { translatedText(it, sourceLanguage) }
    val label = stringResource(R.string.cd_ingredients, translated.joinToString(stringResource(R.string.list_separator)))
    val width = 64.dp * LocalDensity.current.fontScale.coerceIn(1f, 2f)
    val fits = width * items.size <= 320.dp
    Row(
        modifier
            .fillMaxWidth()
            .then(if (fits) Modifier else Modifier.horizontalScroll(rememberScrollState()))
            .semantics(mergeDescendants = true) { contentDescription = label },
        horizontalArrangement = if (fits) Arrangement.SpaceBetween else Arrangement.spacedBy(8.dp),
    ) {
        items.forEachIndexed { i, name ->
            Column(Modifier.width(width), horizontalAlignment = Alignment.CenterHorizontally) {
                androidx.compose.foundation.Image(
                    painter = androidx.compose.ui.res.painterResource(remember(name) { ingredientRes(name) }),
                    contentDescription = null,
                    modifier = Modifier.size(56.dp),
                )
                Text(
                    translated[i],
                    style = BumpTheme.typography.caption,
                    color = BumpTheme.colors.ink,
                    textAlign = TextAlign.Center,
                    modifier = Modifier.padding(top = 4.dp),
                )
            }
        }
    }
}

// ---------- dữ liệu giả cho @Preview (nội dung món là dữ liệu từ DB, không nằm trong strings.xml) ----------

internal val PreviewDetailVi = FoodDetailUiState(
    foodId = 1,
    name = "Bún bò Huế",
    lang = ContentLang.VI,
    description = "Đặc sản Huế, cay nồng sả ớt.",
    ingredients = listOf("bún", "thịt bò", "sả", "ớt", "mắm ruốc"),
    allergens = listOf("mắm ruốc", "hải sản"),
    isSaved = false,
    vegetarian = "Không chay",
    rating = 4.3f,
    ratingCount = 12,
)

// Nội dung EN / JA dưới đây chỉ dùng để kiểm tra bố cục trong Preview.
internal val PreviewDetailJa = PreviewDetailVi.copy(
    name = "ブンボーフエ",
    lang = ContentLang.JA,
    description = "フエの名物。レモングラスと唐辛子の辛いスープ。",
    ingredients = listOf("米麺", "牛肉", "レモングラス", "唐辛子", "エビ味噌"),
    allergens = listOf("エビ味噌", "魚介類"),
    isSaved = true,
)

internal val PreviewDetailEn = PreviewDetailVi.copy(
    name = "Hue beef noodle soup",
    lang = ContentLang.EN,
    description = "A Hue specialty, spicy with lemongrass and chili.",
    ingredients = listOf("rice noodles", "beef", "lemongrass", "chili", "shrimp paste"),
    allergens = listOf("shrimp paste", "seafood"),
)

/**
 * Bản bấm thử được: trong Android Studio chọn preview này, bấm "Start Interactive Mode" rồi bấm VI / EN / JA
 * và nút tim. Dữ liệu giả, không gọi API.
 */
@Preview(name = "Bấm thử (interactive) 393×852", widthDp = 393, heightDp = 852)
@Composable
private fun FoodDetailPreviewInteractive() {
    var lang by remember { mutableStateOf(ContentLang.VI) }
    var saved by remember { mutableStateOf(false) }
    val content = when (lang) {
        ContentLang.VI -> PreviewDetailVi
        ContentLang.EN -> PreviewDetailEn
        ContentLang.JA -> PreviewDetailJa
    }
    BumpTheme {
        FoodDetailScreen(
            content.copy(isSaved = saved),
            onBack = {},
            onToggleSave = { saved = !saved },
            onSelectLang = { lang = it },
            onFindStores = {},
            onSelectTab = {},
        )
    }
}

@Composable
private fun DetailPreview(state: FoodDetailUiState = PreviewDetailVi) {
    BumpTheme {
        FoodDetailScreen(state, onBack = {}, onToggleSave = {}, onSelectLang = {}, onFindStores = {}, onSelectTab = {})
    }
}

// Bộ máy kiểm tra bắt buộc (spec 1.14). Preview không có thanh trạng thái thật nên header chỉ cao 64dp.

@Preview(name = "1 · Nhỏ 360×640", widthDp = 360, heightDp = 640)
@Composable
private fun FoodDetailPreviewSmall() = DetailPreview()

@Preview(name = "2 · Phổ biến 393×852", widthDp = 393, heightDp = 852)
@Composable
private fun FoodDetailPreviewCommon() = DetailPreview()

@Preview(name = "3 · Lớn 412×915", widthDp = 412, heightDp = 915)
@Composable
private fun FoodDetailPreviewLarge() = DetailPreview()

@Preview(name = "4 · Rất rộng 480×1000", widthDp = 480, heightDp = 1000)
@Composable
private fun FoodDetailPreviewWide() = DetailPreview()

@Preview(name = "5 · Cỡ chữ 1,3 · 393×852", widthDp = 393, heightDp = 852, fontScale = 1.3f)
@Composable
private fun FoodDetailPreviewFontScale() = DetailPreview()

@Preview(name = "6a · Tiếng Nhật 393×852", locale = "ja", widthDp = 393, heightDp = 852)
@Composable
private fun FoodDetailPreviewJa() = DetailPreview(PreviewDetailJa)

@Preview(name = "6b · Tiếng Anh 393×852, 7 thành phần, chưa có thông tin dị ứng", locale = "en", widthDp = 393, heightDp = 852)
@Composable
private fun FoodDetailPreviewEn() = DetailPreview(
    PreviewDetailEn.copy(
        allergens = emptyList(),
        ingredients = PreviewDetailEn.ingredients + listOf("herbs", "lime"),
    ),
)

/** Dữ liệu nguồn tiếng Việt; lựa chọn JA sẽ được dịch tự động khi chạy app. */
internal val PreviewDetailMissing = PreviewDetailVi.copy(
    name = "Bánh tráng nướng Đà Lạt",
    requestedLang = ContentLang.JA,
    allergens = emptyList(),
)

@Preview(name = "7 · Chưa có bản dịch, chưa có thông tin dị ứng, tên dài 393×852", widthDp = 393, heightDp = 852)
@Composable
private fun FoodDetailPreviewMissing() = DetailPreview(PreviewDetailMissing)
