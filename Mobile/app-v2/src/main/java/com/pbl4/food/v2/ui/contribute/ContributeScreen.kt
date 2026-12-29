package com.pbl4.food.v2.ui.contribute

import android.content.Context
import android.net.Uri
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.LiveRegionMode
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
import androidx.lifecycle.ViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewModelScope
import androidx.lifecycle.viewmodel.compose.viewModel
import com.pbl4.food.v2.R
import com.pbl4.food.v2.data.AppGraph
import com.pbl4.food.v2.data.ErrorMessages
import com.pbl4.food.v2.data.PhotoCall
import com.pbl4.food.v2.ui.app.openPrivacy
import com.pbl4.food.v2.ui.app.toast
import com.pbl4.food.v2.ui.common.RemoteImage
import com.pbl4.food.v2.ui.components.BumpButton
import com.pbl4.food.v2.ui.components.BumpDialog
import com.pbl4.food.v2.ui.components.BumpHeader
import com.pbl4.food.v2.ui.components.BumpIcons
import com.pbl4.food.v2.ui.components.BumpOutlineButton
import com.pbl4.food.v2.ui.components.BumpScale
import com.pbl4.food.v2.ui.components.BumpTextField
import com.pbl4.food.v2.ui.components.BumpTextLink
import com.pbl4.food.v2.ui.components.FoodSticker
import com.pbl4.food.v2.ui.components.HeaderAction
import com.pbl4.food.v2.ui.components.foodStickerRes
import com.pbl4.food.v2.ui.components.handBorder
import com.pbl4.food.v2.ui.components.paperGrain
import com.pbl4.food.v2.ui.components.scaled
import com.pbl4.food.v2.ui.i18n.pluralStringResource
import com.pbl4.food.v2.ui.i18n.stringResource
import com.pbl4.food.v2.ui.reviews.DraftPhoto
import com.pbl4.food.v2.ui.reviews.DraftThumb
import com.pbl4.food.v2.ui.reviews.PhotoRow
import com.pbl4.food.v2.ui.reviews.REVIEW_MAX_PHOTOS
import com.pbl4.food.v2.ui.reviews.addDraftPhotos
import com.pbl4.food.v2.ui.reviews.readPicked
import com.pbl4.food.v2.ui.reviews.rememberPhotoPicker
import com.pbl4.food.v2.ui.theme.BumpTheme
import com.pbl4.food.v2.ui.unknown.PhotoTips
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

// Khách gửi ảnh để dạy máy nhận ra món: màn Góp ảnh (mở từ thẻ trong màn chuông) và hộp gửi ảnh của màn Chưa rõ.

/** Màn Góp ảnh: [photos] = ảnh đã chọn chưa gửi; [decoding] = số lần chọn còn đang đọc ảnh (nút Gửi chờ); [done] = gửi xong hết. */
@Immutable
data class ContributeState(
    val photos: List<DraftPhoto> = emptyList(),
    val decoding: Int = 0,
    val sending: Boolean = false,
    val done: Boolean = false,
    val errorRes: Int? = null,
)

/** Gửi lần lượt từng ảnh. Ảnh nào tới nơi thì bỏ khỏi [state] ngay: gửi lại sau lỗi không gửi trùng. */
internal suspend fun sendPhotos(state: MutableStateFlow<ContributeState>, send: suspend (ByteArray) -> Unit) {
    val s = state.value
    if (s.sending || s.decoding > 0 || s.photos.isEmpty()) return
    state.update { it.copy(sending = true, errorRes = null) }
    try {
        for (photo in s.photos) {
            photo.jpeg?.let { send(it) }
            state.update { it.copy(photos = it.photos - photo) }
        }
        state.update { it.copy(sending = false, done = true) }
    } catch (e: CancellationException) {
        throw e
    } catch (e: Exception) {
        state.update { it.copy(sending = false, errorRes = ErrorMessages.of(e)) }
    }
}

class ContributeViewModel : ViewModel() {
    private val _state = MutableStateFlow(ContributeState())
    val state: StateFlow<ContributeState> = _state.asStateFlow()

    /** Vào màn (ViewModel sống theo Activity): lần trước gửi xong rồi thì bắt đầu lại, chưa gửi thì giữ ảnh đã chọn. */
    fun enter() = _state.update { if (it.done) ContributeState() else it.copy(errorRes = null) }

    /** [context]: application context */
    fun addPhotos(context: Context, uris: List<Uri>) {
        if (uris.isEmpty()) return
        _state.update { it.copy(decoding = it.decoding + 1, errorRes = null) }
        viewModelScope.launch {
            val (jpegs, tooMany) = readPicked(context, uris) { _state.value.photos }
            _state.update {
                it.copy(
                    decoding = it.decoding - 1, photos = addDraftPhotos(it.photos, jpegs),
                    errorRes = if (tooMany) R.string.photos_limit else it.errorRes,
                )
            }
        }
    }

    fun removePhoto(index: Int) = _state.update { it.copy(photos = it.photos.filterIndexed { i, _ -> i != index }, errorRes = null) }

    fun send(foodId: Long) {
        viewModelScope.launch { sendPhotos(_state) { AppGraph.trainingPhotos.send(it, foodId) } }
    }
}

@Composable
fun ContributeRoute(call: PhotoCall, onBack: () -> Unit) {
    val vm: ContributeViewModel = viewModel(key = "contribute-${call.foodId}")
    remember { vm.enter(); true } // trước khi đọc state: lần trước gửi xong thì không đóng màn ngay
    val s by vm.state.collectAsStateWithLifecycle()
    val context = LocalContext.current
    LaunchedEffect(s.done) { if (s.done) { toast(context, R.string.photo_thanks); onBack() } }
    val pick = rememberPhotoPicker(REVIEW_MAX_PHOTOS - s.photos.size) { vm.addPhotos(context.applicationContext, it) }
    ContributeScreen(
        call, s,
        onBack = onBack,
        onPick = pick,
        onRemove = vm::removePhoto,
        onSend = { vm.send(call.foodId) },
        onPrivacy = { openPrivacy(context) },
    )
}

/**
 * Màn Góp ảnh 1 món (chưa có mockup, dựng bằng thành phần SAN sẵn có): header ← "Góp ảnh"; tranh + tên món + số ảnh đã
 * nhận; 3 mẹo chụp của màn Chưa rõ; hàng ảnh như màn Viết đánh giá; câu cho biết ai xem ảnh; nút chính "Chọn ảnh", đã
 * chọn thì thành "Gửi 3 ảnh".
 */
@Composable
fun ContributeScreen(
    call: PhotoCall,
    state: ContributeState,
    onBack: () -> Unit,
    onPick: () -> Unit,
    onRemove: (Int) -> Unit,
    onSend: () -> Unit,
    onPrivacy: () -> Unit,
    modifier: Modifier = Modifier,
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
                    title = stringResource(R.string.contribute_title),
                    start = HeaderAction(BumpIcons.Back, stringResource(R.string.cd_back), onBack),
                )
            },
        ) { inner ->
            BoxWithConstraints(Modifier.padding(inner).fillMaxSize().paperGrain(c.ink, seed = 661).navigationBarsPadding()) {
                Column(
                    Modifier
                        .verticalScroll(rememberScrollState())
                        .fillMaxWidth()
                        .heightIn(min = maxHeight)
                        .padding(horizontal = side, vertical = w * 0.04f),
                    verticalArrangement = Arrangement.spacedBy(w * 0.04f),
                ) {
                    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(w * 0.03f)) {
                        CallPicture(call, w * 0.2f)
                        Column {
                            Text(
                                call.foodName, style = scaled(BumpScale.sp(0.075f, 24f, 30f), FontWeight.Bold), color = c.ink,
                                maxLines = 2, overflow = TextOverflow.Ellipsis,
                            )
                            Text(
                                stringResource(R.string.photo_call_received, call.received, call.target),
                                style = scaled(BumpScale.small(), FontWeight.Normal), color = c.ink,
                            )
                        }
                    }
                    PhotoTips(w * 0.22f, c.ink)
                    Text(stringResource(R.string.reviews_photos), style = scaled(BumpScale.sp(0.06f, 20f, 24f), FontWeight.SemiBold), color = c.ink)
                    PhotoRow(state.photos, w, onPick, onRemove, enabled = !state.sending)
                    Text(stringResource(R.string.contribute_note), style = scaled(BumpScale.small(), FontWeight.Normal), color = c.ink)
                    BumpTextLink(stringResource(R.string.settings_privacy), onPrivacy, Modifier.align(Alignment.CenterHorizontally), textSize = BumpScale.small())
                    Spacer(Modifier.weight(1f))
                    state.errorRes?.let { SendError(it) }
                    val busy = state.sending || state.decoding > 0
                    if (state.photos.isEmpty()) BumpButton(stringResource(R.string.contribute_pick), onPick, Modifier.fillMaxWidth(), loading = busy)
                    else BumpButton(
                        pluralStringResource(R.plurals.contribute_send, state.photos.size, state.photos.size),
                        onSend, Modifier.fillMaxWidth(), loading = busy,
                    )
                }
            }
        }
    }
}

/** Tranh món: sticker vẽ tay; món mới thêm chưa có tranh thì ảnh đại diện cắt tròn viền mực. */
@Composable
internal fun CallPicture(call: PhotoCall, size: Dp) {
    val sticker = @Composable { FoodSticker("", size = size, food = call.label ?: call.foodName) }
    if (call.imageUrl == null || foodStickerRes(call.label ?: call.foodName) != null) return sticker()
    RemoteImage(
        call.imageUrl, null,
        Modifier.size(size).clip(CircleShape).handBorder(BumpTheme.colors.ink, CircleShape, seed = 662, width = 2.dp), placeholder = sticker,
    )
}

/** Câu lỗi gửi ảnh, đọc to cho trình đọc màn hình. */
@Composable
private fun SendError(res: Int) = Text(
    stringResource(res), style = scaled(BumpScale.small(), FontWeight.SemiBold), color = BumpTheme.colors.brick, textAlign = TextAlign.Center,
    modifier = Modifier.fillMaxWidth().semantics { liveRegion = LiveRegionMode.Polite },
)

/**
 * Hộp "Gửi ảnh cho SAN học" của màn Chưa rõ: cho xem đúng ảnh sắp gửi, ô tên món không bắt buộc. Gửi xong gọi [onSent].
 * Đang gửi thì chưa cho đóng: ảnh đã đi rồi, đóng thì khách tưởng chưa gửi.
 */
@Composable
fun SendPhotoDialog(photo: DraftPhoto, send: suspend (name: String) -> Unit, onSent: () -> Unit, onDismiss: () -> Unit) {
    val scope = rememberCoroutineScope()
    var name by rememberSaveable { mutableStateOf("") }
    var sending by remember { mutableStateOf(false) }
    var errorRes by remember { mutableStateOf<Int?>(null) }
    val buttonSize = BumpScale.sp(0.089f, 28f, 36f) // như hộp "Có phải là món nào dưới đây?"
    val close = { if (!sending) onDismiss() }
    BumpDialog(
        title = stringResource(R.string.unknown_send_photo),
        onDismiss = close,
        illustration = { DraftThumb(photo, Modifier.size(BumpScale.w().dp * 0.4f).clip(BumpTheme.shapes.small), shrink = 1) },
        buttons = {
            BumpButton(
                stringResource(R.string.wrong_dish_send),
                {
                    sending = true
                    errorRes = null
                    scope.launch {
                        try {
                            send(name)
                            onSent()
                        } catch (e: CancellationException) {
                            throw e
                        } catch (e: Exception) {
                            errorRes = ErrorMessages.of(e)
                        }
                        sending = false
                    }
                },
                Modifier.fillMaxWidth(), textSize = buttonSize, loading = sending,
            )
            BumpOutlineButton(stringResource(R.string.common_cancel), close, Modifier.fillMaxWidth(), textSize = buttonSize)
        },
    ) {
        DishNameField(name, { name = it }, enabled = !sending)
        errorRes?.let { SendError(it) }
    }
}

/** Ô "Tên món, nếu bạn biết" + câu cho biết ảnh dùng làm gì (hộp này và hộp báo sai món). */
@Composable
fun DishNameField(name: String, onName: (String) -> Unit, enabled: Boolean) {
    BumpTextField(
        name, { onName(it.take(255)) }, Modifier.fillMaxWidth(),
        placeholder = stringResource(R.string.wrong_dish_name),
        keyboardOptions = KeyboardOptions(capitalization = KeyboardCapitalization.Sentences),
        seed = 663, enabled = enabled,
    )
    Text(
        stringResource(R.string.wrong_dish_photo_note), style = scaled(BumpScale.small(), FontWeight.Normal),
        color = BumpTheme.colors.ink, textAlign = TextAlign.Center,
    )
}

// ---------- dữ liệu giả cho @Preview và màn debug ----------

internal val PreviewCall = PhotoCall(31, "Tàu hũ", "tau_hu", null, 100, 12)

@Composable
internal fun ContributePreviewScreen(state: ContributeState = ContributeState(), onBack: () -> Unit = {}) =
    ContributeScreen(PreviewCall, state, onBack = onBack, onPick = {}, onRemove = {}, onSend = {}, onPrivacy = {})

@Preview(name = "Góp ảnh 360×800", widthDp = 360, heightDp = 800)
@Composable
private fun ContributePreview() = BumpTheme { ContributePreviewScreen() }

@Preview(name = "Góp ảnh, gửi lỗi 360×640", widthDp = 360, heightDp = 640)
@Composable
private fun ContributeErrorPreview() = BumpTheme {
    ContributePreviewScreen(ContributeState(List(3) { DraftPhoto(jpeg = byteArrayOf(it.toByte())) }, errorRes = R.string.error_network))
}
