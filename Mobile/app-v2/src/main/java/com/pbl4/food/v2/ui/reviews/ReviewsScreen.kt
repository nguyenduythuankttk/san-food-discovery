package com.pbl4.food.v2.ui.reviews

import androidx.compose.foundation.background
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.max
import com.pbl4.food.v2.R
import com.pbl4.food.v2.data.Review
import com.pbl4.food.v2.ui.common.RemoteImage
import com.pbl4.food.v2.ui.common.agoText
import com.pbl4.food.v2.ui.community.ConfirmDeleteDialog
import com.pbl4.food.v2.ui.community.EditDeleteMenu
import com.pbl4.food.v2.ui.community.MoreDots
import com.pbl4.food.v2.ui.components.Avatar
import com.pbl4.food.v2.ui.components.BumpButton
import com.pbl4.food.v2.ui.components.BumpHeader
import com.pbl4.food.v2.ui.components.BumpIcons
import com.pbl4.food.v2.ui.components.BumpScale
import com.pbl4.food.v2.ui.components.BumpTextLink
import com.pbl4.food.v2.ui.components.ColorIcon
import com.pbl4.food.v2.ui.components.EmptyState
import com.pbl4.food.v2.ui.components.FoodSticker
import com.pbl4.food.v2.ui.components.HeaderAction
import com.pbl4.food.v2.ui.components.PercentStamp
import com.pbl4.food.v2.ui.components.handBorder
import com.pbl4.food.v2.ui.components.paperGrain
import com.pbl4.food.v2.ui.components.scaled
import com.pbl4.food.v2.ui.i18n.stringResource
import com.pbl4.food.v2.ui.i18n.pluralStringResource
import com.pbl4.food.v2.ui.i18n.translatedText
import com.pbl4.food.v2.ui.theme.BumpTheme
import kotlin.math.roundToInt

/**
 * Dữ liệu màn Đánh giá (quán hoặc món). [mine] = đánh giá của người đang đăng nhập (đầu danh sách, nút ⋯ Sửa / Xoá);
 * [others] = các đánh giá khác đã tải. [sticker] khác null = màn của món (sticker + tên dịch theo [nameLang]); null = quán
 * (icon quầy hàng, tên quán giữ nguyên). [canWrite] = false: chủ quán xem quán của mình (server không cho tự đánh giá).
 * [scoreCounts] đủ 5 số, [0] = số đánh giá 1 sao.
 */
@Immutable
data class ReviewsUiState(
    val name: String,
    val nameLang: String = "vi",
    val sticker: String? = null,
    val rating: Float = 0f,
    val ratingCount: Int = 0,
    val scoreCounts: List<Int> = List(5) { 0 },
    val mine: Review? = null,
    val others: List<Review> = emptyList(),
    val canWrite: Boolean = true,
    val hasMore: Boolean = false,
    val moreFailed: Boolean = false,
    /** hộp "Xoá đánh giá?" đang mở; [deleting] = đang xoá (hộp giữ vòng xoay, chưa đóng được) */
    val confirmDelete: Boolean = false,
    val deleting: Boolean = false,
)

/**
 * Màn Đánh giá quán / món (chưa có mockup, làm theo bộ thành phần sẵn có như Cộng đồng): header ← "Đánh giá"; thẻ tóm tắt
 * kem viền mực (tên + con dấu điểm trung bình vàng nghệ + 5 thanh số sao); đánh giá của mình có nhãn "Của bạn" và nút ⋯;
 * đánh giá khác mới nhất trước, cuộn tới cuối thì tải thêm. Chưa viết đánh giá: nút "Viết đánh giá" dính đáy.
 * Chưa có đánh giá nào: màn trống kiểu Cộng đồng trống (ngôi sao lớn + câu + nút).
 */
@Composable
fun ReviewsScreen(
    state: ReviewsUiState,
    onBack: () -> Unit,
    onWrite: () -> Unit,
    onDelete: () -> Unit,
    onLoadMore: () -> Unit,
    modifier: Modifier = Modifier,
    /** ⋯ -> Xoá: mở hộp "Xoá đánh giá?" ([ReviewsUiState.confirmDelete]); Huỷ / bấm ra ngoài: đóng hộp */
    onAskDelete: () -> Unit = {},
    onCancelDelete: () -> Unit = {},
) {
    val c = BumpTheme.colors
    if (state.confirmDelete) {
        // bấm Xoá ([onDelete]): hộp giữ vòng xoay tới khi xoá xong, rồi đóng cùng lúc danh sách đổi (ViewModel đóng hộp)
        ConfirmDeleteDialog(
            stringResource(R.string.reviews_delete_title), stringResource(R.string.reviews_delete_body),
            onConfirm = onDelete, onDismiss = onCancelDelete, busy = state.deleting,
        )
    }
    val empty = state.ratingCount == 0 && state.mine == null
    BoxWithConstraints(modifier.fillMaxSize()) {
        val w = maxWidth
        val side = max(w * 0.05f, 16.dp)
        Scaffold(
            containerColor = c.paper,
            contentWindowInsets = WindowInsets(0, 0, 0, 0),
            topBar = {
                BumpHeader(
                    title = stringResource(R.string.reviews_title),
                    start = HeaderAction(BumpIcons.Back, stringResource(R.string.cd_back), onBack),
                )
            },
            bottomBar = {
                if (state.canWrite && state.mine == null && !empty) {
                    Box(
                        Modifier
                            .fillMaxWidth()
                            .background(c.paper)
                            .navigationBarsPadding()
                            .padding(horizontal = side, vertical = BumpTheme.dimens.blockGap),
                    ) {
                        BumpButton(stringResource(R.string.reviews_write), onWrite, Modifier.fillMaxWidth(), icon = BumpIcons.Pencil)
                    }
                } else {
                    // không có nút dính đáy: chừa chỗ thanh điều hướng của máy để thẻ cuối không nằm dưới nó
                    Spacer(Modifier.fillMaxWidth().navigationBarsPadding())
                }
            },
        ) { inner ->
            Box(Modifier.padding(inner).fillMaxSize().paperGrain(c.ink, seed = 611)) {
                if (empty) {
                    EmptyState(
                        text = stringResource(R.string.store_no_rating),
                        picture = { ColorIcon(BumpIcons.Star, w * 0.45f, fill = c.turmeric) },
                        buttonText = if (state.canWrite) stringResource(R.string.reviews_write_first) else null,
                        onButton = onWrite,
                    )
                    return@Box
                }
                LazyColumn(
                    contentPadding = PaddingValues(horizontal = side, vertical = 14.dp),
                    verticalArrangement = Arrangement.spacedBy(14.dp),
                ) {
                    item(key = "summary") { Summary(state, w) }
                    if (!state.canWrite) {
                        item(key = "owner") {
                            Text(
                                stringResource(R.string.error_review_own_store),
                                style = scaled(BumpScale.small(), FontWeight.Normal),
                                color = c.ink.copy(alpha = 0.7f),
                                textAlign = TextAlign.Center,
                                modifier = Modifier.fillMaxWidth(),
                            )
                        }
                    }
                    state.mine?.let { mine ->
                        // chủ quán có đánh giá cũ trên quán mình (viết trước khi nhận quán): server chặn sửa, vẫn cho xoá
                        item(key = "mine") { ReviewCard(mine, w, mine = true, onEdit = onWrite.takeIf { state.canWrite }, onDelete = onAskDelete) }
                    }
                    items(state.others, key = { it.id }) { ReviewCard(it, w) }
                    if (state.hasMore) {
                        item(key = "more") {
                            if (state.moreFailed) {
                                BumpTextLink(stringResource(R.string.common_retry), onLoadMore, Modifier.fillMaxWidth())
                            } else {
                                // cuộn tới cuối: tải trang sau (ViewModel bỏ qua khi đang tải)
                                LaunchedEffect(state.others.size) { onLoadMore() }
                                Box(Modifier.fillMaxWidth().padding(8.dp), contentAlignment = Alignment.Center) {
                                    CircularProgressIndicator(color = c.turmeric, modifier = Modifier.size(32.dp))
                                }
                            }
                        }
                    }
                }
            }
        }
    }
}

/**
 * 5 ngôi sao: [value] làm tròn tới sao gần nhất, sao đủ tô vàng nghệ như hàng sao Thẻ quán, sao còn lại lòng kem.
 * [contentDescription] null = trình đọc màn hình bỏ qua (nơi gọi đã đọc số sao).
 */
@Composable
private fun StarRow(value: Float, size: Dp, modifier: Modifier = Modifier, contentDescription: String? = null) {
    val c = BumpTheme.colors
    val filled = value.roundToInt().coerceIn(0, 5)
    Row(
        modifier.clearAndSetSemantics { if (contentDescription != null) this.contentDescription = contentDescription },
        horizontalArrangement = Arrangement.spacedBy(size * 0.12f),
    ) {
        repeat(5) { i -> ColorIcon(BumpIcons.Star, size, fill = if (i < filled) c.turmeric else c.paper) }
    }
}

/** Thẻ tóm tắt: tên quán / món; con dấu điểm trung bình + hàng sao + số đánh giá bên trái; 5 thanh 5 → 1 sao bên phải. */
@Composable
private fun Summary(state: ReviewsUiState, w: Dp) {
    val c = BumpTheme.colors
    val shape = BumpTheme.shapes.card
    val ratingText = stringResource(R.string.rating_value, state.rating)
    Column(
        Modifier
            .fillMaxWidth()
            .clip(shape)
            .background(c.paper)
            .handBorder(c.ink, shape, seed = 612)
            .padding(14.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
            if (state.sticker != null) FoodSticker("", size = w * 0.15f, food = state.sticker)
            else ColorIcon(BumpIcons.Storefront, w * 0.1f, fill = c.turmeric)
            Text(
                if (state.sticker != null) translatedText(state.name, state.nameLang) else state.name,
                style = scaled(BumpScale.sp(0.068f, 22f, 28f), FontWeight.Bold),
                color = c.ink,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.weight(1f),
            )
        }
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(w * 0.04f)) {
            Column(
                Modifier.semantics(mergeDescendants = true) {},
                horizontalAlignment = Alignment.CenterHorizontally,
                verticalArrangement = Arrangement.spacedBy(6.dp),
            ) {
                PercentStamp(
                    ratingText, stringResource(R.string.reviews_average, ratingText), size = w * 0.22f, seed = 613,
                    textStyle = scaled(BumpScale.sp(0.075f, 24f, 30f), FontWeight.Bold),
                )
                StarRow(state.rating, w * 0.04f)
                Text(
                    pluralStringResource(R.plurals.reviews_count, state.ratingCount, state.ratingCount),
                    style = scaled(BumpScale.sp(0.042f, 14f, 17f), FontWeight.Normal),
                    color = c.ink.copy(alpha = 0.7f),
                )
            }
            Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                for (score in 5 downTo 1) ScoreBar(score, state.scoreCounts.getOrElse(score - 1) { 0 }, state.ratingCount)
            }
        }
    }
}

/** 1 thanh "5 ★ ▓▓▓░░ 80": lòng kem viền mực, phần tô vàng nghệ theo tỉ lệ số đánh giá có [score] sao. */
@Composable
private fun ScoreBar(score: Int, count: Int, total: Int) {
    val c = BumpTheme.colors
    val pill = RoundedCornerShape(50)
    val reviews = pluralStringResource(R.plurals.reviews_count, count, count)
    val label = pluralStringResource(R.plurals.reviews_bar, score, score, reviews)
    val style = scaled(BumpScale.sp(0.042f, 14f, 17f), FontWeight.SemiBold)
    Row(
        Modifier.clearAndSetSemantics { contentDescription = label },
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(5.dp),
    ) {
        Text("$score", style = style, color = c.ink, textAlign = TextAlign.End, modifier = Modifier.width(10.dp))
        ColorIcon(BumpIcons.Star, 14.dp, fill = c.turmeric)
        Box(
            Modifier
                .weight(1f)
                .height(12.dp)
                .clip(pill)
                .background(c.paper)
                .handBorder(c.ink, pill, seed = 620 + score, width = 1.5.dp, cornerJitter = 0.dp),
        ) {
            if (count > 0 && total > 0) {
                Box(Modifier.fillMaxHeight().fillMaxWidth((count.toFloat() / total).coerceIn(0.06f, 1f)).clip(pill).background(c.turmeric))
            }
        }
        Text(
            "$count", style = style.copy(fontWeight = FontWeight.Normal), color = c.ink.copy(alpha = 0.7f), textAlign = TextAlign.End,
            maxLines = 1, modifier = Modifier.widthIn(min = 22.dp),
        )
    }
}

/**
 * Thẻ 1 đánh giá (như thẻ bài Cộng đồng): ảnh đại diện + tên + thời gian; hàng sao; cảm nhận (dịch máy khi app không dùng
 * tiếng Việt); ảnh vuốt ngang. [mine]: nhãn "Của bạn" + nút ⋯ menu Sửa / Xoá.
 */
@Composable
private fun ReviewCard(
    review: Review,
    w: Dp,
    mine: Boolean = false,
    onEdit: (() -> Unit)? = null,
    onDelete: () -> Unit = {},
) {
    val c = BumpTheme.colors
    val shape = BumpTheme.shapes.card
    Column(
        Modifier
            .fillMaxWidth()
            .clip(shape)
            .background(c.paper)
            .handBorder(c.ink, shape, seed = review.id.hashCode())
            .padding(12.dp),
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
            Avatar(review.author, BumpScale.dp(0.11f, 40f, 52f), url = review.avatarUrl)
            Column(Modifier.weight(1f)) {
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text(
                        review.author, style = scaled(BumpScale.sp(0.06f, 20f, 24f), FontWeight.Bold), color = c.ink,
                        maxLines = 1, overflow = TextOverflow.Ellipsis, modifier = Modifier.weight(1f, fill = false),
                    )
                    if (mine) {
                        Text(
                            stringResource(R.string.reviews_mine),
                            style = scaled(BumpScale.sp(0.04f, 13f, 16f), FontWeight.Bold),
                            color = c.ink,
                            maxLines = 1,
                            modifier = Modifier.clip(BumpTheme.shapes.small).background(c.turmeric).padding(horizontal = 8.dp, vertical = 2.dp),
                        )
                    }
                }
                Text(agoText(review.createdAtMillis), style = scaled(BumpScale.small(), FontWeight.Normal), color = c.ink.copy(alpha = 0.7f))
            }
            if (mine) {
                var open by rememberSaveable(review.id) { mutableStateOf(false) }
                Box {
                    MoreDots(stringResource(R.string.cd_review_more), onClick = { open = true })
                    EditDeleteMenu(open, onDismiss = { open = false }, onEdit = onEdit, onDelete = onDelete)
                }
            }
        }
        StarRow(review.score.toFloat(), w * 0.055f, contentDescription = stringResource(R.string.cd_store_rating, review.score.toString()))
        if (mine && review.uncounted) {
            Text(stringResource(R.string.reviews_uncounted), style = scaled(BumpScale.small(), FontWeight.Normal), color = c.ink.copy(alpha = 0.7f))
        }
        review.comment?.let {
            Text(translatedText(it), style = scaled(BumpScale.sp(0.055f, 18f, 22f), FontWeight.Normal), color = c.ink)
        }
        if (review.images.isNotEmpty()) {
            val photo = stringResource(R.string.cd_post_photo, review.author)
            Row(Modifier.horizontalScroll(rememberScrollState()), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                review.images.forEach { url ->
                    val small = BumpTheme.shapes.small
                    RemoteImage(url, photo, Modifier.size(w * 0.28f).clip(small).handBorder(c.ink, small, seed = url.hashCode(), width = 2.dp))
                }
            }
        }
    }
}

// ---------- dữ liệu giả cho @Preview và màn debug ----------

private const val HOUR = 3_600_000L

internal val PreviewReviews = ReviewsUiState(
    name = "Bún bò mụ Rơi",
    rating = 4.2f,
    ratingCount = 5,
    scoreCounts = listOf(0, 1, 0, 1, 3),
    mine = Review("m", "me", "Minh Anh", null, 5, "Nước dùng đậm, sả thơm, giá ổn.", emptyList(), System.currentTimeMillis() - 2 * HOUR, uncounted = true),
    others = listOf(
        Review("a", "u1", "Thảo", null, 4, "Bò mềm, chả cua ngon. Quán hơi đông vào buổi sáng.", emptyList(), System.currentTimeMillis() - 26 * HOUR),
        Review("b", "u2", "Huy", null, 5, null, emptyList(), System.currentTimeMillis() - 4 * 24 * HOUR),
        Review("c", "u3", "Lan", null, 2, "Hơi mặn với mình.", emptyList(), System.currentTimeMillis() - 9 * 24 * HOUR),
    ),
)

/** Món, chưa viết đánh giá (nút "Viết đánh giá" dính đáy). */
internal val PreviewFoodReviews = PreviewReviews.copy(name = "Bún bò Huế", sticker = "bun_bo_hue", mine = null)

@Preview(name = "Đánh giá quán · 360×800", widthDp = 360, heightDp = 800)
@Composable
private fun ReviewsPreview() = BumpTheme { ReviewsScreen(PreviewReviews, {}, {}, {}, {}) }

@Preview(name = "Đánh giá món · chưa viết · 393×852", widthDp = 393, heightDp = 852)
@Composable
private fun FoodReviewsPreview() = BumpTheme { ReviewsScreen(PreviewFoodReviews, {}, {}, {}, {}) }

@Preview(name = "Chưa có đánh giá · 360×640", widthDp = 360, heightDp = 640)
@Composable
private fun EmptyReviewsPreview() = BumpTheme { ReviewsScreen(ReviewsUiState("Bánh xèo bà Dưỡng"), {}, {}, {}, {}) }

@Preview(name = "Cỡ chữ 1,3 · 393×852", widthDp = 393, heightDp = 852, fontScale = 1.3f)
@Composable
private fun ReviewsPreviewFont() = BumpTheme { ReviewsScreen(PreviewReviews, {}, {}, {}, {}) }
