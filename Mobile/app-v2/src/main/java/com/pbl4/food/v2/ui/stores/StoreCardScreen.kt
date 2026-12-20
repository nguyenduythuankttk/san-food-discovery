package com.pbl4.food.v2.ui.stores

import androidx.compose.ui.text.font.FontWeight
import com.pbl4.food.v2.ui.components.scaled
import com.pbl4.food.v2.ui.components.BumpScale
import androidx.compose.ui.semantics.stateDescription
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.res.painterResource
import androidx.compose.foundation.Image
import androidx.compose.runtime.remember
import androidx.compose.ui.graphics.FilterQuality
import androidx.compose.ui.graphics.asImageBitmap
import com.pbl4.food.v2.ui.seller.formatPrice
import com.pbl4.food.v2.ui.seller.qrBitmap
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.filled.Favorite
import androidx.compose.material.icons.filled.FavoriteBorder
import androidx.compose.material.icons.filled.LocationOn
import androidx.compose.material.icons.filled.Star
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
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.foundation.layout.offset
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.coerceIn
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.max
import androidx.compose.ui.unit.min
import androidx.compose.ui.unit.sp
import com.pbl4.food.v2.R
import com.pbl4.food.v2.ui.common.RemoteImage
import com.pbl4.food.v2.ui.components.BumpButton
import com.pbl4.food.v2.ui.components.BumpHeader
import com.pbl4.food.v2.ui.components.BumpIconButton
import com.pbl4.food.v2.ui.components.BumpIcons
import com.pbl4.food.v2.ui.components.ColorIcon
import com.pbl4.food.v2.ui.components.FoodSticker
import com.pbl4.food.v2.ui.components.HeaderAction
import com.pbl4.food.v2.ui.components.StallPicture
import com.pbl4.food.v2.ui.components.StampFrame
import com.pbl4.food.v2.ui.components.handBorder
import com.pbl4.food.v2.ui.components.paperGrain
import com.pbl4.food.v2.ui.theme.BumpTheme
import com.pbl4.food.v2.ui.theme.LocalFrameHeight
import kotlin.math.roundToInt

@Immutable
data class StoreMenuRow(val dish: StoreDish, val size: String, val price: String)

@Immutable
/** Món ở Trang 9. [available] = false: mọi size đều hết (`is_available`) -> sticker mờ + nhãn "Tạm hết" (Claude chat duyệt 15/11). */
data class StoreDish(val foodId: Long, val name: String, val available: Boolean = true)

/**
 * Sticker món ở Trang 9. Hết mọi size ([StoreDish.available] = false): sticker mờ 45% + nhãn nhỏ "Tạm hết" (nền mực
 * chữ kem, đè mép dưới sticker) — Claude chat duyệt 15/11, không cần mockup. Vẫn bấm được để xem món.
 */
@Composable
private fun DishSticker(dish: StoreDish, size: androidx.compose.ui.unit.Dp, onClick: () -> Unit) {
    val c = BumpTheme.colors
    val soldOut = stringResource(R.string.store_sold_out)
    Box(
        Modifier.clickable(role = Role.Button, onClick = onClick)
            .semantics(mergeDescendants = true) { if (!dish.available) stateDescription = soldOut },
        contentAlignment = Alignment.BottomCenter,
    ) {
        FoodSticker(
            contentDescription = dish.name,
            size = size,
            modifier = if (dish.available) Modifier else Modifier.alpha(0.45f),
        )
        if (!dish.available) {
            Text(
                soldOut,
                style = scaled(BumpScale.sp(0.042f, 13f, 18f), FontWeight.Bold),
                color = c.paper,
                maxLines = 1,
                modifier = Modifier
                    .clip(BumpTheme.shapes.small)
                    .background(c.ink)
                    .padding(horizontal = size * 0.08f, vertical = size * 0.02f),
            )
        }
    }
}

/**
 * Dữ liệu Trang 9. [openHours] đã định dạng sẵn ("6h – 22h"). [imageUrl] null = quán chưa có ảnh, khung tem dùng tranh
 * mặc định. [isFavorite] = tim ở header (API /users/me/favorites/stores). [isCollected] = nút ruy băng "sưu tầm thẻ"
 * (lưu trên máy theo từng tài khoản).
 */
@Immutable
data class StoreCardUiState(
    val id: Long,
    val name: String,
    val address: String,
    val openHours: String,
    val isOpen: Boolean,
    val rating: Float,
    val ratingCount: Int,
    val imageUrl: String?,
    val dishes: List<StoreDish>,
    val isFavorite: Boolean = false,
    val isCollected: Boolean = false,
    /** Đã check-in quán này -> dấu "ĐÃ ĐẾN" góc khung tem (mockup bump-man-moi-2 màn 2) */
    val visited: Boolean = false,
    /** Thanh thông báo tối ở đáy (vd "Bạn đã check-in quán này từ trước"); null = không hiện */
    val notice: String? = null,
    val menu: List<StoreMenuRow> = emptyList(),
)

/**
 * Trang 9 — Thẻ quán (mockup bump-trang-9.png, chuẩn theo spec 1.11). Bố cục theo bề ngang W (số đo ở khung-con-thieu.md):
 * nền xanh rêu; header tên quán (tự co tới 18sp) + tim; khung tem vàng nghệ rộng 0,87W nghiêng -2°, ảnh quán cao 0,62W (tối đa
 * 34% chiều cao) với logo S ở góc + hàng sao; thẻ kem 0,87W có ô QR 0,22W, địa chỉ, giờ mở cửa; 3 sticker món 0,22W;
 * hàng nút "Chỉ đường" + ruy băng dính đáy. Mockup KHÔNG có thanh điều hướng 5 icon: làm theo mockup.
 * Nút tròn con dấu check-in (spec 1.11, bump-checkin.png) chưa thêm: chờ API check-in.
 */
@Composable
fun StoreCardScreen(
    state: StoreCardUiState,
    onBack: () -> Unit,
    onToggleFavorite: () -> Unit,
    onDirections: () -> Unit,
    onToggleCollect: () -> Unit,
    onDish: (StoreDish) -> Unit,
    modifier: Modifier = Modifier,
    /** chủ quán xem quán chưa có chủ: nút "Đây là quán của tôi" trên hàng Chỉ đường; null = không hiện */
    onClaim: (() -> Unit)? = null,
    /** nút ngôi sao giữa "Chỉ đường" và ruy băng: mở màn Đánh giá quán */
    onReviews: () -> Unit = {},
) {
    val c = BumpTheme.colors
    val d = BumpTheme.dimens
    BoxWithConstraints(modifier.fillMaxSize()) {
        val w = maxWidth
        val side = max(w * 0.05f, 16.dp)
        val blockW = w * 0.87f
        val stampW = min(w * 0.70f, LocalFrameHeight.current.dp * 0.38f)
        val sticker = w * 0.24f
        val qr = (w * 0.22f).coerceIn(72.dp, 104.dp)
        Scaffold(
            containerColor = c.moss,
            contentWindowInsets = WindowInsets(0, 0, 0, 0),
            topBar = {
                BumpHeader(
                    title = state.name,
                    start = HeaderAction(BumpIcons.Back, stringResource(R.string.cd_back), onBack),
                    end = listOf(
                        HeaderAction(
                            BumpIcons.Heart,
                            stringResource(if (state.isFavorite) R.string.cd_unfavorite_store else R.string.cd_favorite_store),
                            onToggleFavorite,
                            filled = state.isFavorite,
                        ),
                    ),
                )
            },
            bottomBar = {
                androidx.compose.foundation.layout.Column(
                    Modifier
                        .fillMaxWidth()
                        .background(c.moss)
                        .navigationBarsPadding()
                        .padding(horizontal = side, vertical = d.blockGap),
                    verticalArrangement = Arrangement.spacedBy(d.blockGap),
                ) {
                    if (onClaim != null) {
                        com.pbl4.food.v2.ui.components.BumpOutlineButton(stringResource(R.string.claim_button), onClaim, Modifier.fillMaxWidth())
                    }
                    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(d.blockGap)) {
                        BumpButton(stringResource(R.string.store_directions), onDirections, Modifier.weight(1f))
                        // nút phụ tròn (spec 1.5) như ruy băng: sao vàng nghệ như hàng sao trong khung tem
                        BumpIconButton(BumpIcons.Star, stringResource(R.string.cd_reviews_store), onReviews, fill = c.turmeric, seed = 33)
                        BumpIconButton(
                            BumpIcons.Bookmark,
                            stringResource(if (state.isCollected) R.string.cd_uncollect_store else R.string.cd_collect_store),
                            onToggleCollect,
                            fill = if (state.isCollected) c.brick else null,
                        )
                    }
                }
            },
        ) { innerPadding ->
            BoxWithConstraints(
                Modifier
                    .padding(innerPadding)
                    .fillMaxSize()
                    .paperGrain(c.ink, alpha = 0.06f, seed = 411),
            ) {
                Column(
                    Modifier
                        .verticalScroll(rememberScrollState())
                        .fillMaxWidth()
                        .heightIn(min = maxHeight)
                        .padding(vertical = d.blockGap),
                    verticalArrangement = Arrangement.SpaceEvenly,
                    horizontalAlignment = Alignment.CenterHorizontally,
                ) {
                    // mockup nghiêng ~2° ngược chiều kim đồng hồ (spec 1.5 ghi 1°; theo mockup)
                    Box {
                        StampFrame(c.turmeric, Modifier.width(stampW), tilt = -3f) {
                            StampContent(state, stampW / 0.70f)
                        }
                        // mockup: con dấu đè góc trên phải khung tem, lấn ra ngoài một chút
                        if (state.visited) {
                            com.pbl4.food.v2.ui.checkin.VisitedSeal(
                                w * 0.38f, // đo 15/11: vòng dấu mockup 0,333W; 0,34W cho 0,289W -> 0,38W
                                Modifier.align(Alignment.TopEnd).offset(x = w * 0.08f, y = -(w * 0.05f)),
                            )
                        }
                    }
                    InfoCard(state, qr, Modifier.padding(top = d.blockGap).width(blockW))
                    if (state.dishes.isNotEmpty()) {
                        Row(
                            Modifier.padding(top = d.blockGap).width(blockW),
                            horizontalArrangement = Arrangement.SpaceEvenly,
                        ) {
                            state.dishes.take(3).forEach { dish -> DishSticker(dish, sticker) { onDish(dish) } }
                        }
                    }
                    if (state.menu.isNotEmpty()) {
                        StoreMenu(state.menu, onDish, Modifier.padding(top = d.blockGap).width(blockW))
                    }
                }
                state.notice?.let {
                    com.pbl4.food.v2.ui.checkin.CheckinNotice(
                        it,
                        Modifier.align(Alignment.BottomCenter).padding(horizontal = side, vertical = d.blockGap / 2)
                            .semantics { liveRegion = LiveRegionMode.Polite },
                    )
                }
            }
        }
    }
}

/** Menu đầy đủ theo từng cỡ, kể cả những món không nằm trong ba sticker đầu. */
@Composable
private fun StoreMenu(rows: List<StoreMenuRow>, onDish: (StoreDish) -> Unit, modifier: Modifier) {
    val c = BumpTheme.colors
    val shape = BumpTheme.shapes.card
    Column(modifier.clip(shape).background(c.paper).handBorder(c.ink, shape, seed = 412).padding(vertical = 12.dp)) {
        Text(
            stringResource(R.string.mystore_menu), Modifier.padding(horizontal = 16.dp),
            style = BumpTheme.typography.title, color = c.ink,
        )
        rows.forEach { row ->
            Row(
                Modifier.fillMaxWidth().clickable(role = Role.Button) { onDish(row.dish) }
                    .heightIn(min = 48.dp).padding(horizontal = 16.dp, vertical = 6.dp),
                horizontalArrangement = Arrangement.spacedBy(8.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Column(Modifier.weight(1f)) {
                    Text(row.dish.name, style = scaled(BumpScale.small(), FontWeight.Bold), color = c.ink)
                    if (row.size.isNotBlank()) Text(row.size, style = scaled(BumpScale.sp(0.042f, 14f, 17f), FontWeight.Normal), color = c.ink)
                }
                Column(horizontalAlignment = Alignment.End) {
                    Text(formatPrice(row.price), style = scaled(BumpScale.small(), FontWeight.Bold), color = c.ink)
                    if (!row.dish.available) {
                        Text(stringResource(R.string.store_sold_out), style = scaled(BumpScale.sp(0.042f, 14f, 17f), FontWeight.Normal), color = c.brick)
                    }
                }
            }
        }
    }
}

/** Bên trong khung tem: nền kem, ảnh quán (cắt giữa) + logo S góc trên trái, hàng sao dưới ảnh. */
@Composable
private fun StampContent(state: StoreCardUiState, w: Dp) {
    val c = BumpTheme.colors
    val stars = if (state.ratingCount > 0) state.rating.roundToInt().coerceIn(0, 5) else 0
    val ratingDescription = if (state.ratingCount > 0) {
        stringResource(R.string.cd_store_rating, stringResource(R.string.rating_value, state.rating))
    } else {
        stringResource(R.string.store_no_rating)
    }
    Column(
        Modifier
            .fillMaxSize()
            .background(c.paper)
            .padding(w * 0.025f),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Box(Modifier.fillMaxWidth().weight(1f).clip(RoundedCornerShape(2.dp))) {
            val photo = stringResource(R.string.cd_store_photo, state.name)
            if (state.imageUrl != null) {
                RemoteImage(state.imageUrl, photo, Modifier.fillMaxSize())
            } else {
                // quán chưa có ảnh: tranh mặc định (spec 1.5 StampFrame)
                Box(Modifier.fillMaxSize().background(c.indigo).padding(16.dp).semantics { contentDescription = photo }) {
                    StallPicture(Modifier.fillMaxSize())
                }
            }
            LogoBadge(Modifier.padding(w * 0.02f).size(w * 0.16f))
        }
        Row(
            Modifier
                .padding(top = w * 0.02f)
                .heightIn(min = 28.dp)
                .semantics(mergeDescendants = true) { contentDescription = ratingDescription },
            horizontalArrangement = Arrangement.spacedBy(6.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            repeat(stars) {
                ColorIcon(BumpIcons.Star, (w * 0.075f).coerceIn(24.dp, 36.dp), fill = c.turmeric) // sao tô đặc vàng như mockup
            }
        }
    }
}

/** Logo chữ S ở góc thẻ tem (bump-logo.png, spec 1.9). */
@Composable
private fun LogoBadge(modifier: Modifier) {
    androidx.compose.foundation.Image(androidx.compose.ui.res.painterResource(R.drawable.bump_logo), contentDescription = null, modifier = modifier)
}

/** Thẻ kem viền mực: ô QR bên trái; ghim đỏ + địa chỉ, đồng hồ vàng + giờ mở cửa bên phải. */
@Composable
private fun InfoCard(state: StoreCardUiState, qrSize: Dp, modifier: Modifier) {
    val c = BumpTheme.colors
    val shape = BumpTheme.shapes.card
    Row(
        modifier
            .clip(shape)
            .background(c.paper)
            .handBorder(c.ink, shape, seed = 431)
            .padding(12.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        StoreQr(state.id, Modifier.size(qrSize))
        Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            InfoLine(BumpIcons.Pin, c.brick, state.address)
            InfoLine(BumpIcons.Clock, c.turmeric, state.openHours)
            if (!state.isOpen) {
                Text(stringResource(R.string.stores_closed), style = BumpTheme.typography.label, color = c.brick)
            }
        }
    }
}

@Composable
private fun InfoLine(icon: Int, tint: androidx.compose.ui.graphics.Color, text: String) {
    val c = BumpTheme.colors
    Row(verticalAlignment = Alignment.CenterVertically) {
        Icon(painterResource(icon), contentDescription = null, tint = tint, modifier = Modifier.size(22.dp))
        Text(
            text,
            style = BumpTheme.typography.body.copy(fontWeight = androidx.compose.ui.text.font.FontWeight.SemiBold),
            color = c.ink,
            modifier = Modifier.padding(start = 6.dp),
        )
    }
}

/**
 * Mã QR mở Thẻ quán: "pbl4://stores/<id>", màn Quét mã (Trang 17) đọc được. KHÔNG phải mã check-in (san://store/<id>?t=…):
 * mã đó chủ quán in dán tại quán, để lộ trong app thì ai cũng check-in được.
 */
@Composable
private fun StoreQr(storeId: Long, modifier: Modifier) {
    val bitmap = remember(storeId) { qrBitmap("pbl4://stores/$storeId", 300).asImageBitmap() }
    // FilterQuality.None: phóng ảnh không làm nhòe cạnh ô, máy quét đọc chắc hơn
    Image(bitmap, stringResource(R.string.cd_store_qr), modifier, filterQuality = FilterQuality.None)
}

// ---------- dữ liệu giả cho @Preview và màn debug ----------

internal val PreviewStoreCard = StoreCardUiState(
    id = 1,
    name = "Bún bò mụ Rơi",
    address = "18 Nguyễn Huệ",
    openHours = "6h – 22h",
    isOpen = true,
    rating = 4.2f,
    ratingCount = 120,
    imageUrl = null,
    dishes = listOf(StoreDish(1, "Bún bò Huế"), StoreDish(2, "Bánh bèo"), StoreDish(3, "Bánh xèo")),
)

/** Tên dài, địa chỉ dài, đóng cửa, chưa có đánh giá, chỉ 1 món. */
internal val PreviewStoreCardLong = PreviewStoreCard.copy(
    name = "Bánh xèo bà Dưỡng Hoàng Diệu",
    address = "K280/23 Hoàng Diệu, Hải Châu, Đà Nẵng",
    isOpen = false,
    ratingCount = 0,
    dishes = listOf(StoreDish(3, "Bánh xèo", available = false)),
    isFavorite = true,
    isCollected = true,
)

@Composable
private fun StoreCardPreview(state: StoreCardUiState = PreviewStoreCard) {
    BumpTheme {
        StoreCardScreen(state, onBack = {}, onToggleFavorite = {}, onDirections = {}, onToggleCollect = {}, onDish = {})
    }
}

// Bộ máy kiểm tra bắt buộc (spec 1.14). Preview không có thanh trạng thái thật nên header thấp hơn trên máy thật.

@Preview(name = "1 · Nhỏ 360×640", widthDp = 360, heightDp = 640)
@Composable
private fun StoreCardPreviewSmall() = StoreCardPreview()

@Preview(name = "2 · Phổ biến 393×852", widthDp = 393, heightDp = 852)
@Composable
private fun StoreCardPreviewCommon() = StoreCardPreview()

@Preview(name = "2b · Tên dài, đóng cửa, chưa đánh giá · 393×852", widthDp = 393, heightDp = 852)
@Composable
private fun StoreCardPreviewLong() = StoreCardPreview(PreviewStoreCardLong)

@Preview(name = "3 · Lớn 412×915", widthDp = 412, heightDp = 915)
@Composable
private fun StoreCardPreviewLarge() = StoreCardPreview()

@Preview(name = "4 · Rất rộng 480×1000", widthDp = 480, heightDp = 1000)
@Composable
private fun StoreCardPreviewWide() = StoreCardPreview()

@Preview(name = "5 · Cỡ chữ 1,3 · 393×852", widthDp = 393, heightDp = 852, fontScale = 1.3f)
@Composable
private fun StoreCardPreviewFontScale() = StoreCardPreview()

@Preview(name = "6a · Tiếng Nhật 393×852", locale = "ja", widthDp = 393, heightDp = 852)
@Composable
private fun StoreCardPreviewJa() = StoreCardPreview()

@Preview(name = "6b · Tiếng Anh 393×852", locale = "en", widthDp = 393, heightDp = 852)
@Composable
private fun StoreCardPreviewEn() = StoreCardPreview()
