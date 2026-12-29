package com.pbl4.food.v2.ui.unknown

import androidx.compose.ui.res.painterResource
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.IntrinsicSize
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.filled.Edit
import androidx.compose.material.icons.filled.Notifications
import androidx.compose.material3.Icon
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Immutable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.drawscope.Stroke
import com.pbl4.food.v2.ui.i18n.stringResource
import com.pbl4.food.v2.ui.i18n.translatedText
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.max
import androidx.compose.ui.unit.min
import androidx.compose.ui.unit.sp
import com.pbl4.food.v2.R
import com.pbl4.food.v2.ui.components.BumpButton
import com.pbl4.food.v2.ui.components.BumpOutlineButton
import com.pbl4.food.v2.ui.components.BumpScale
import com.pbl4.food.v2.ui.components.BumpHeader
import com.pbl4.food.v2.ui.components.Candidate
import com.pbl4.food.v2.ui.components.ColorIcon
import com.pbl4.food.v2.ui.components.BumpIcons
import com.pbl4.food.v2.ui.components.ConfidenceBar
import com.pbl4.food.v2.ui.components.FoodSticker
import com.pbl4.food.v2.ui.components.HeaderAction
import com.pbl4.food.v2.ui.components.handBorder
import com.pbl4.food.v2.ui.components.paperGrain
import com.pbl4.food.v2.ui.components.percentOf
import com.pbl4.food.v2.ui.components.percentVsThreshold
import com.pbl4.food.v2.ui.theme.BumpTheme

/**
 * Dữ liệu Trang 7 — Chưa rõ món: scan có recognized = false (docs/api-thay-doi-11-2026.txt).
 * [confidence]: độ tin cậy của món đứng đầu; [threshold]: trường `threshold` API trả về (không ghi cứng 0,6).
 * Luồng stream chỉ gửi kết quả khi đã chốt, nên màn này chỉ có dữ liệu từ luồng chụp 1 ảnh (PROMPT mục 8, vấn đề 2).
 * [suggestions]: món AI nghi nhất khi quét điện thoại hết giờ, chắc nhất trước; rỗng thì màn như mockup.
 */
@Immutable
data class UnknownUiState(
    val confidence: Float,
    val threshold: Float,
    val suggestions: List<Candidate> = emptyList(),
)

/**
 * Trang 7 — Chưa rõ món (mockup bump-dot-B.png, khung trái). Bố cục theo bề ngang W (spec 1.14, số đo ở
 * khung-con-thieu.md): nền chàm; tranh minh họa cao 0,86W (tối đa 49% chiều cao); thanh độ tin cậy rộng 88% W;
 * 3 thẻ mẹo vuông 0,27W (tối đa 108dp) có nhãn dưới; nút "Quét lại" rộng 0,7W dính đáy (bút chì đã bỏ, spec 1.19).
 * Có món gợi ý: thêm khối "Có phải món này?" ngay dưới tranh (29/12, sau mockup), tranh nhường chỗ; bấm món -> [onDish] (Trang 6).
 * [onSendPhoto] khác null (lượt quét có ảnh): thêm nút viền "Gửi ảnh cho SAN học" dưới "Quét lại" (29/12, sau mockup).
 * Mockup KHÔNG có thanh điều hướng 5 icon ở màn này: làm theo mockup.
 */
@Composable
fun UnknownScreen(
    state: UnknownUiState,
    onBack: () -> Unit,
    onNotifications: () -> Unit,
    onRescan: () -> Unit,
    onDish: (Long) -> Unit,
    modifier: Modifier = Modifier,
    hasNewNotification: Boolean = false,
    onSendPhoto: (() -> Unit)? = null,
) {
    val c = BumpTheme.colors
    val d = BumpTheme.dimens
    BoxWithConstraints(modifier.fillMaxSize()) {
        val w = maxWidth
        val side = max(w * 0.05f, 16.dp)
        Scaffold(
            containerColor = c.indigo,
            contentWindowInsets = WindowInsets(0, 0, 0, 0),
            topBar = {
                BumpHeader(
                    title = stringResource(R.string.unknown_title),
                    start = HeaderAction(BumpIcons.Back, stringResource(R.string.cd_back), onBack),
                    end = listOf(
                        HeaderAction(BumpIcons.Bell, stringResource(R.string.cd_nav_notifications), onNotifications, badge = hasNewNotification),
                    ),
                )
            },
            bottomBar = {
                // Nút dính đáy, chừa vùng điều hướng hệ thống
                Column(
                    Modifier
                        .fillMaxWidth()
                        .background(c.indigo)
                        .navigationBarsPadding()
                        .padding(horizontal = side, vertical = d.blockGap),
                    verticalArrangement = Arrangement.spacedBy(d.blockGap),
                    horizontalAlignment = Alignment.CenterHorizontally,
                ) {
                    // Spec 1.19 (15/11 10:52): bỏ bút chì (chưa có kết quả thì không có gì để báo sai; báo sai món ở Trang 5).
                    // "Quét lại" rộng 0,7W như mockup Trang 7.
                    val button = Modifier.width(BumpScale.dp(0.7f, 240f, 420f))
                    BumpButton(stringResource(R.string.unknown_rescan), onRescan, button)
                    if (onSendPhoto != null) BumpOutlineButton(stringResource(R.string.unknown_send_photo), onSendPhoto, button)
                }
            },
        ) { innerPadding ->
            BoxWithConstraints(
                Modifier
                    .padding(innerPadding)
                    .fillMaxSize()
                    .paperGrain(c.paper, alpha = 0.06f, seed = 191),
            ) {
                // Ưu tiên giữ đủ thanh độ tin cậy và nhãn mẹo trước khi tăng cỡ minh họa.
                val tile = min(w * 0.27f, max(64.dp, maxHeight * 0.23f))
                val textSpace = if (LocalDensity.current.fontScale >= 1.5f) 206.dp else 164.dp
                val suggestSpace = if (state.suggestions.isEmpty()) 0.dp else 190.dp
                val illustrationH = minOf(w * 0.86f, maxHeight * 0.46f, max(80.dp, maxHeight - tile - textSpace - suggestSpace))
                Column(
                    Modifier
                        .verticalScroll(rememberScrollState())
                        .fillMaxWidth()
                        .heightIn(min = maxHeight)
                        .padding(horizontal = side, vertical = d.blockGap),
                    verticalArrangement = Arrangement.SpaceEvenly,
                    horizontalAlignment = Alignment.CenterHorizontally,
                ) {
                    PlaceholderIllustration(illustrationH, stringResource(R.string.cd_unknown_illustration), side)
                    if (state.suggestions.isNotEmpty()) DishSuggestions(state.suggestions.take(3), onDish)
                    ConfidenceBar(
                        value = state.confidence,
                        threshold = state.threshold,
                        contentDescription = stringResource(
                            R.string.cd_confidence_bar, percentVsThreshold(state.confidence, state.threshold), percentOf(state.threshold),
                        ),
                        modifier = Modifier.padding(horizontal = w * 0.01f, vertical = d.blockGap / 2),
                    )
                    PhotoTips(tile, c.paper)
                }
            }
        }
    }
}

/** "Có phải món này?": mỗi món 1 thẻ kem bấm được, chắc nhất bên trái. Là câu hỏi, không phải kết quả, nên không ghi %. */
@Composable
private fun DishSuggestions(dishes: List<Candidate>, onDish: (Long) -> Unit) {
    val c = BumpTheme.colors
    val shape = BumpTheme.shapes.card
    val w = BumpScale.w().dp
    Column(horizontalAlignment = Alignment.CenterHorizontally) {
        Text(
            stringResource(R.string.unknown_suggest),
            style = BumpTheme.typography.title, color = c.paper, textAlign = TextAlign.Center,
            modifier = Modifier.semantics { heading() },
        )
        Row(Modifier.padding(top = 8.dp).height(IntrinsicSize.Min), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            dishes.forEachIndexed { i, dish ->
                Column(
                    Modifier
                        .width(w * 0.28f)
                        .fillMaxHeight()
                        .clip(shape)
                        .background(c.paper)
                        .clickable(role = Role.Button) { onDish(dish.foodId) }
                        .handBorder(c.ink, shape, seed = 211 + i)
                        .padding(horizontal = 6.dp, vertical = 8.dp),
                    horizontalAlignment = Alignment.CenterHorizontally,
                ) {
                    FoodSticker(contentDescription = "", size = w * 0.2f, food = dish.name)
                    Text(
                        translatedText(dish.name, dish.lang), style = BumpTheme.typography.body, color = c.ink,
                        textAlign = TextAlign.Center, maxLines = 3, overflow = TextOverflow.Ellipsis,
                    )
                }
            }
        }
    }
}

/** 3 mẹo chụp cho máy dễ nhận ra món (màn này và màn Góp ảnh). [line]: màu viền + nhãn, kem trên nền chàm, mực trên nền kem. */
@Composable
internal fun PhotoTips(tile: Dp, line: Color) {
    Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceEvenly) {
        TipTile(BumpIcons.HandPhone, stringResource(R.string.unknown_tip_closer), tile, line, seed = 201)
        TipTile(BumpIcons.Bulb, stringResource(R.string.unknown_tip_light), tile, line, seed = 202)
        TipTile(BumpIcons.Viewfinder, stringResource(R.string.unknown_tip_whole_plate), tile, line, seed = 203)
    }
}

/** Thẻ mẹo: ô vuông vàng nghệ viền [line], hình minh họa, nhãn ≤ 2 từ chữ đậm bên dưới. Không bấm. */
@Composable
private fun TipTile(icon: Int, label: String, size: Dp, line: Color, seed: Int) {
    val c = BumpTheme.colors
    val shape = BumpTheme.shapes.card
    Column(horizontalAlignment = Alignment.CenterHorizontally) {
        Box(
            Modifier
                .size(size)
                .background(c.turmeric, shape)
                .paperGrain(c.ink, seed = seed)
                .handBorder(line, shape, seed = seed, width = 3.dp),
            contentAlignment = Alignment.Center,
        ) {
            // icon vẽ tay lòng kem (SUA-LAN-2 5B); ô "Cả đĩa": đĩa trống plate_empty (lượt C) trong khung ngắm
            ColorIcon(icon, size * (0.22f / 0.27f), fill = c.paper)
            if (icon == BumpIcons.Viewfinder) {
                androidx.compose.foundation.Image(androidx.compose.ui.res.painterResource(R.drawable.plate_empty), contentDescription = null, modifier = Modifier.width(size * 0.5f))
            }
        }
        Text(
            label,
            style = BumpTheme.typography.heading,
            color = line,
            textAlign = TextAlign.Center,
            maxLines = 2,
            modifier = Modifier.padding(top = 6.dp).width(BumpScale.w().dp * 0.295f),
        )
    }
}

/**
 * Tranh "người gãi đầu cầm đĩa trống" (illus_confused) + 3 dấu hỏi tách từ question_marks (lượt D), đặt như mockup Trang 7:
 * tâm ngang 0,187W / 0,505W / 0,767W, cao 0,185W / 0,135W / 0,207W, dấu giữa sát đỉnh khối, 2 dấu bên thấp hơn ≈ 0,09W.
 * Tọa độ tính theo bề ngang MÀN; khối nằm trong lề trang [side] nên trừ side khi đặt.
 */
@Composable
private fun PlaceholderIllustration(height: Dp, description: String, side: Dp) {
    val w = height / 0.86f
    val origin = (BumpScale.w().dp - w) / 2 - side
    Box(
        Modifier
            .fillMaxWidth()
            .heightIn(min = height, max = height)
            .semantics { contentDescription = description },
    ) {
        @Composable
        fun Mark(res: Int, centerX: Float, top: Float, h: Float, aspect: Float) = androidx.compose.foundation.Image(
            androidx.compose.ui.res.painterResource(res), contentDescription = null,
            modifier = Modifier.offset(x = origin + w * centerX - w * h * aspect / 2, y = w * top).size(width = w * h * aspect, height = w * h),
        )
        Mark(R.drawable.question_mark_l, 0.187f, 0.087f, 0.185f, 182f / 290f)
        Mark(R.drawable.question_mark_r, 0.505f, 0f, 0.135f, 175f / 247f)
        Mark(R.drawable.question_mark_m, 0.767f, 0.098f, 0.207f, 218f / 374f)
        // người: rộng 0,55W, đỉnh đầu dưới dấu hỏi giữa ≈ 0,04W (0,135W + 0,04W)
        androidx.compose.foundation.Image(
            androidx.compose.ui.res.painterResource(R.drawable.illus_confused), contentDescription = null,
            modifier = Modifier.align(Alignment.TopCenter).padding(top = w * 0.175f).size(w * 0.55f, w * 0.55f * (673f / 547f)),
        )
    }
}

// ---------- dữ liệu giả cho @Preview ----------

internal val PreviewUnknown = UnknownUiState(confidence = 0.42f, threshold = 0.6f)

internal val PreviewUnknownSuggestions = PreviewUnknown.copy(
    suggestions = listOf(Candidate("Bún bò Huế", 0.42f, 5), Candidate("Bún mắm", 0.31f, 21), Candidate("Bánh tráng nướng", 0.09f, 13)),
)

@Composable
private fun UnknownPreview(state: UnknownUiState = PreviewUnknown) {
    BumpTheme {
        UnknownScreen(state, onBack = {}, onNotifications = {}, onRescan = {}, onDish = {}, hasNewNotification = true)
    }
}

// Bộ máy kiểm tra bắt buộc (spec 1.14). Preview không có thanh trạng thái thật nên header chỉ cao 64dp.

@Preview(name = "1 · Nhỏ 360×640", widthDp = 360, heightDp = 640)
@Composable
private fun UnknownPreviewSmall() = UnknownPreview()

@Preview(name = "2 · Phổ biến 393×852", widthDp = 393, heightDp = 852)
@Composable
private fun UnknownPreviewCommon() = UnknownPreview()

@Preview(name = "2b · Có ảnh để gửi 360×640", widthDp = 360, heightDp = 640)
@Composable
private fun UnknownPreviewSendPhoto() = BumpTheme {
    UnknownScreen(PreviewUnknown, onBack = {}, onNotifications = {}, onRescan = {}, onDish = {}, onSendPhoto = {})
}

@Preview(name = "3 · Lớn 412×915", widthDp = 412, heightDp = 915)
@Composable
private fun UnknownPreviewLarge() = UnknownPreview()

@Preview(name = "4 · Rất rộng 480×1000", widthDp = 480, heightDp = 1000)
@Composable
private fun UnknownPreviewWide() = UnknownPreview()

@Preview(name = "5 · Cỡ chữ 1,3 · 393×852", widthDp = 393, heightDp = 852, fontScale = 1.3f)
@Composable
private fun UnknownPreviewFontScale() = UnknownPreview()

@Preview(name = "6a · Tiếng Nhật 393×852", locale = "ja", widthDp = 393, heightDp = 852)
@Composable
private fun UnknownPreviewJa() = UnknownPreview()

@Preview(name = "6b · Tiếng Anh 393×852, 57% sát ngưỡng 60%", locale = "en", widthDp = 393, heightDp = 852)
@Composable
private fun UnknownPreviewEnNear() = UnknownPreview(PreviewUnknown.copy(confidence = 0.57f))

@Preview(name = "7a · Có 3 món gợi ý, nhỏ 360×640", widthDp = 360, heightDp = 640)
@Composable
private fun UnknownPreviewSuggestions() = UnknownPreview(PreviewUnknownSuggestions)

@Preview(name = "7b · 1 món gợi ý 393×852", widthDp = 393, heightDp = 852)
@Composable
private fun UnknownPreviewOneSuggestion() = UnknownPreview(PreviewUnknownSuggestions.copy(suggestions = PreviewUnknownSuggestions.suggestions.take(1)))
