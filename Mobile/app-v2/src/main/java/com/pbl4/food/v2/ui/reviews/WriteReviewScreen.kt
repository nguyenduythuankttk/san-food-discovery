package com.pbl4.food.v2.ui.reviews

import android.graphics.BitmapFactory
import androidx.compose.foundation.Image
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
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Icon
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.max
import com.pbl4.food.v2.R
import com.pbl4.food.v2.ui.common.RemoteImage
import com.pbl4.food.v2.ui.components.BumpButton
import com.pbl4.food.v2.ui.components.BumpHeader
import com.pbl4.food.v2.ui.components.BumpIcons
import com.pbl4.food.v2.ui.components.BumpScale
import com.pbl4.food.v2.ui.components.BumpTextField
import com.pbl4.food.v2.ui.components.ColorIcon
import com.pbl4.food.v2.ui.components.FoodSticker
import com.pbl4.food.v2.ui.components.HeaderAction
import com.pbl4.food.v2.ui.components.handBorder
import com.pbl4.food.v2.ui.components.paperGrain
import com.pbl4.food.v2.ui.components.scaled
import com.pbl4.food.v2.ui.i18n.stringResource
import com.pbl4.food.v2.ui.i18n.translatedText
import com.pbl4.food.v2.ui.theme.BumpTheme

/** Server nhận tối đa 5 ảnh, cảm nhận tối đa 1000 ký tự (Server/internal/review/dto.go). */
const val REVIEW_MAX_PHOTOS = 5
const val REVIEW_MAX_LENGTH = 1000

/** Ảnh trong màn viết đánh giá: [url] = ảnh đã có trên server, [jpeg] = ảnh chọn từ máy, tải lên lúc bấm Gửi (tải xong có cả hai). */
@Immutable
class DraftPhoto(val url: String? = null, val jpeg: ByteArray? = null)

/** Bản nháp đánh giá: [score] 0 = chưa chấm sao (chưa gửi được). */
@Immutable
data class ReviewDraft(val score: Int = 0, val comment: String = "", val photos: List<DraftPhoto> = emptyList())

/** Thêm ảnh vừa chọn vào nháp: bỏ ảnh đã có (mở lại bộ chọn không nhớ ảnh cũ nên dễ chọn trùng), tối đa [REVIEW_MAX_PHOTOS]. */
internal fun addDraftPhotos(current: List<DraftPhoto>, jpegs: List<ByteArray>): List<DraftPhoto> =
    jpegs.fold(current) { photos, jpeg ->
        if (photos.size >= REVIEW_MAX_PHOTOS || photos.any { it.jpeg?.contentEquals(jpeg) == true }) photos else photos + DraftPhoto(jpeg = jpeg)
    }

private val ScoreLabels = listOf(R.string.reviews_score_1, R.string.reviews_score_2, R.string.reviews_score_3, R.string.reviews_score_4, R.string.reviews_score_5)

/**
 * Viết / sửa đánh giá (màn phụ, bố cục như Viết bài): tên quán / món; 5 ngôi sao lớn (bắt buộc) + chữ mô tả số sao;
 * ô cảm nhận nhiều dòng; hàng ảnh (tối đa 5, nút thùng rác để bỏ, ô máy ảnh để thêm); nút Gửi / Lưu ở cuối.
 * [errorRes]: lỗi gửi (vd chưa chấm sao, mất mạng), hiện chữ đỏ gạch trên nút.
 */
@Composable
fun WriteReviewScreen(
    name: String,
    sticker: String?,
    draft: ReviewDraft,
    editing: Boolean,
    sending: Boolean,
    errorRes: Int?,
    onBack: () -> Unit,
    onScore: (Int) -> Unit,
    onComment: (String) -> Unit,
    onAddPhotos: () -> Unit,
    onRemovePhoto: (Int) -> Unit,
    onSubmit: () -> Unit,
    modifier: Modifier = Modifier,
    nameLang: String = "vi",
    /** ảnh vừa chọn còn đang đọc: nút Gửi quay chờ (bấm Gửi lúc này sẽ gửi thiếu ảnh) */
    decoding: Boolean = false,
) {
    val c = BumpTheme.colors
    BoxWithConstraints(modifier.fillMaxSize()) {
        val w = maxWidth
        val side = max(w * 0.06f, 16.dp)
        Scaffold(
            containerColor = c.paper,
            contentWindowInsets = WindowInsets(0, 0, 0, 0),
            topBar = {
                BumpHeader(
                    title = stringResource(if (editing) R.string.reviews_edit_title else R.string.reviews_write),
                    start = HeaderAction(BumpIcons.Back, stringResource(R.string.cd_back), onBack),
                )
            },
        ) { inner ->
            BoxWithConstraints(Modifier.padding(inner).fillMaxSize().paperGrain(c.ink, seed = 631).navigationBarsPadding().imePadding()) {
                Column(
                    Modifier
                        .verticalScroll(rememberScrollState())
                        .fillMaxWidth()
                        .heightIn(min = maxHeight)
                        .padding(horizontal = side, vertical = w * 0.04f),
                    verticalArrangement = Arrangement.spacedBy(w * 0.04f),
                ) {
                    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(w * 0.03f)) {
                        if (sticker != null) FoodSticker("", size = w * 0.2f, food = sticker)
                        else ColorIcon(BumpIcons.Storefront, w * 0.13f, fill = c.turmeric)
                        Text(
                            if (sticker != null) translatedText(name, nameLang) else name,
                            style = scaled(BumpScale.sp(0.075f, 24f, 30f), FontWeight.Bold),
                            color = c.ink,
                            maxLines = 2,
                            overflow = TextOverflow.Ellipsis,
                        )
                    }
                    // đang gửi: khoá sao / chữ / ảnh (gửi đúng bản đã bấm Gửi, sửa lúc đang gửi sẽ không được lưu)
                    StarPicker(draft.score, onScore, w, enabled = !sending)
                    Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                        BumpTextField(
                            draft.comment, { onComment(it.take(REVIEW_MAX_LENGTH)) }, Modifier.fillMaxWidth(),
                            placeholder = stringResource(R.string.community_write_hint),
                            keyboardOptions = KeyboardOptions(capitalization = KeyboardCapitalization.Sentences),
                            textStyle = scaled(BumpScale.field(), FontWeight.Normal),
                            minLines = 4, maxLines = 8, seed = 632, enabled = !sending,
                        )
                        Text(
                            stringResource(R.string.reviews_length, draft.comment.length, REVIEW_MAX_LENGTH),
                            style = scaled(BumpScale.sp(0.042f, 14f, 17f), FontWeight.Normal),
                            color = c.ink.copy(alpha = 0.7f),
                            textAlign = TextAlign.End,
                            modifier = Modifier.fillMaxWidth(),
                        )
                    }
                    Text(stringResource(R.string.reviews_photos), style = scaled(BumpScale.sp(0.06f, 20f, 24f), FontWeight.SemiBold), color = c.ink)
                    PhotoRow(draft.photos, w, onAddPhotos, onRemovePhoto, enabled = !sending)
                    Spacer(Modifier.weight(1f))
                    errorRes?.let {
                        Text(
                            stringResource(it), style = scaled(BumpScale.small(), FontWeight.SemiBold), color = c.brick,
                            textAlign = TextAlign.Center,
                            modifier = Modifier.fillMaxWidth().semantics { liveRegion = LiveRegionMode.Polite },
                        )
                    }
                    BumpButton(
                        stringResource(if (editing) R.string.settings_save else R.string.reviews_send),
                        onSubmit, Modifier.fillMaxWidth(), loading = sending || decoding,
                    )
                }
            }
        }
    }
}

/** 5 ngôi sao lớn chọn số sao (nhóm chọn 1, trình đọc màn hình đọc "4 sao, đã chọn") + chữ mô tả số sao bên dưới. */
@Composable
private fun StarPicker(score: Int, onScore: (Int) -> Unit, w: Dp, enabled: Boolean) {
    val c = BumpTheme.colors
    val star = w * 0.13f
    Column(Modifier.fillMaxWidth(), horizontalAlignment = Alignment.CenterHorizontally) {
        Row(Modifier.selectableGroup(), horizontalArrangement = Arrangement.spacedBy(w * 0.01f)) {
            for (n in 1..5) {
                val description = stringResource(R.string.cd_store_rating, n.toString())
                Box(
                    Modifier
                        .size(max(star * 1.3f, 48.dp))
                        .clip(CircleShape)
                        .selectable(selected = score == n, enabled = enabled, role = Role.RadioButton) { onScore(n) }
                        .semantics { contentDescription = description },
                    contentAlignment = Alignment.Center,
                ) {
                    ColorIcon(BumpIcons.Star, star, fill = if (n <= score) c.turmeric else c.paper)
                }
            }
        }
        Text(
            stringResource(if (score in 1..5) ScoreLabels[score - 1] else R.string.reviews_tap_stars),
            style = scaled(BumpScale.sp(0.06f, 20f, 24f), if (score > 0) FontWeight.Bold else FontWeight.Normal),
            color = if (score > 0) c.ink else c.ink.copy(alpha = 0.7f),
        )
    }
}

/** Ảnh đã chọn (vuốt ngang) + ô máy ảnh "Thêm ảnh" khi còn chỗ. Mỗi ảnh có nút thùng rác tròn ở góc để bỏ. Dùng cả ở Góp ảnh, Gợi ý món. */
@Composable
internal fun PhotoRow(photos: List<DraftPhoto>, w: Dp, onAdd: () -> Unit, onRemove: (Int) -> Unit, enabled: Boolean) {
    val c = BumpTheme.colors
    val shape = BumpTheme.shapes.small
    val tile = w * 0.24f
    val remove = stringResource(R.string.cd_remove_photo)
    Row(Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()), horizontalArrangement = Arrangement.spacedBy(w * 0.025f)) {
        photos.forEachIndexed { i, photo ->
            Box(Modifier.size(tile)) {
                DraftThumb(photo, Modifier.fillMaxSize().clip(shape).handBorder(c.ink, shape, seed = 640 + i, width = 2.dp))
                Box(
                    Modifier
                        .align(Alignment.TopEnd)
                        .size(48.dp)
                        .clickable(enabled = enabled, role = Role.Button) { onRemove(i) }
                        .semantics { contentDescription = remove },
                    contentAlignment = Alignment.TopEnd,
                ) {
                    Box(
                        Modifier.padding(4.dp).size(30.dp).clip(CircleShape).background(c.paper).handBorder(c.ink, CircleShape, seed = 650 + i, width = 1.5.dp),
                        contentAlignment = Alignment.Center,
                    ) { Icon(painterResource(R.drawable.ic_trash), contentDescription = null, tint = c.brick, modifier = Modifier.size(20.dp)) }
                }
            }
        }
        if (photos.size < REVIEW_MAX_PHOTOS) {
            val add = stringResource(R.string.cd_add_photo)
            Box(
                Modifier
                    .size(tile)
                    .clip(shape)
                    .background(c.paper)
                    .clickable(enabled = enabled, role = Role.Button, onClick = onAdd)
                    .handBorder(c.ink, shape, seed = 639, width = 2.dp)
                    .semantics { contentDescription = add },
                contentAlignment = Alignment.Center,
            ) { ColorIcon(BumpIcons.Camera, tile * 0.45f, fill = c.turmeric) }
        }
    }
}

/** 1 ảnh trong nháp: ảnh đã có trên server, hoặc ảnh còn trong máy. [shrink]: xem [JpegThumb]. */
@Composable
internal fun DraftThumb(photo: DraftPhoto, modifier: Modifier, shrink: Int = 4) = when {
    photo.url != null -> RemoteImage(photo.url, null, modifier)
    photo.jpeg != null -> JpegThumb(photo.jpeg, modifier, shrink)
    else -> Unit
}

/** Ảnh mới chọn (JPEG ≤ 1600 px): giải mã thu nhỏ [shrink] lần (1, 2, 4…) cho ô xem trước, đỡ tốn bộ nhớ. */
@Composable
private fun JpegThumb(jpeg: ByteArray, modifier: Modifier, shrink: Int) {
    val bitmap = remember(jpeg) {
        BitmapFactory.decodeByteArray(jpeg, 0, jpeg.size, BitmapFactory.Options().apply { inSampleSize = shrink })?.asImageBitmap()
    }
    if (bitmap != null) Image(bitmap, null, modifier, contentScale = ContentScale.Crop)
    else Box(modifier.background(BumpTheme.colors.indigo))
}

@Preview(name = "Viết đánh giá · 360×800", widthDp = 360, heightDp = 800)
@Composable
private fun WriteReviewPreview() = BumpTheme {
    WriteReviewScreen("Bún bò mụ Rơi", null, ReviewDraft(4, "Nước dùng đậm, sả thơm."), false, false, null, {}, {}, {}, {}, {}, {})
}

@Preview(name = "Viết đánh giá món · chưa chấm sao · 360×640", widthDp = 360, heightDp = 640)
@Composable
private fun WriteFoodReviewPreview() = BumpTheme {
    WriteReviewScreen("Bún bò Huế", "bun_bo_hue", ReviewDraft(), false, false, R.string.reviews_need_stars, {}, {}, {}, {}, {}, {})
}
