package com.pbl4.food.v2.ui.suggest

import android.content.Context
import android.net.Uri
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.IntrinsicSize
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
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
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.stateDescription
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardCapitalization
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
import com.pbl4.food.v2.data.FoodSuggestion
import com.pbl4.food.v2.ui.components.BumpButton
import com.pbl4.food.v2.ui.components.BumpHeader
import com.pbl4.food.v2.ui.components.BumpIcons
import com.pbl4.food.v2.ui.components.BumpOutlineButton
import com.pbl4.food.v2.ui.components.BumpScale
import com.pbl4.food.v2.ui.components.BumpTextField
import com.pbl4.food.v2.ui.components.BumpTextLink
import com.pbl4.food.v2.ui.components.ColorIcon
import com.pbl4.food.v2.ui.components.HeaderAction
import com.pbl4.food.v2.ui.components.handBorder
import com.pbl4.food.v2.ui.components.paperGrain
import com.pbl4.food.v2.ui.components.scaled
import com.pbl4.food.v2.ui.i18n.stringResource
import com.pbl4.food.v2.ui.i18n.pluralStringResource
import com.pbl4.food.v2.ui.reviews.DraftPhoto
import com.pbl4.food.v2.ui.reviews.PhotoRow
import com.pbl4.food.v2.ui.reviews.REVIEW_MAX_PHOTOS
import com.pbl4.food.v2.ui.reviews.addDraftPhotos
import com.pbl4.food.v2.ui.reviews.readPicked
import com.pbl4.food.v2.ui.reviews.rememberPhotoPicker
import com.pbl4.food.v2.ui.theme.BumpTheme
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

/** Câu báo dưới nút Gửi: [res] có thể nhận 1 tham số [arg] (tên món). */
@Immutable
data class SuggestNotice(val res: Int, val arg: String? = null, val error: Boolean = false)

@Immutable
data class FoodSuggestUiState(
    val items: List<FoodSuggestion> = emptyList(),
    val loading: Boolean = true,
    val errorRes: Int? = null,
    /** đang gửi: "" = form, còn lại = key của hàng đang bấm "Cũng muốn" */
    val sending: String? = null,
    val notice: SuggestNotice? = null,
    /** ảnh kèm gợi ý; [decoding] = số lần chọn còn đang đọc ảnh (nút Gửi chờ) */
    val photos: List<DraftPhoto> = emptyList(),
    val decoding: Int = 0,
)

class FoodSuggestViewModel : ViewModel() {
    private val _state = MutableStateFlow(FoodSuggestUiState())
    val state: StateFlow<FoodSuggestUiState> = _state.asStateFlow()

    /** Gọi mỗi lần vào màn: ViewModel sống theo Activity nên bỏ câu báo của lần trước (kể cả của tài khoản trước). */
    fun load() {
        _state.update { it.copy(loading = it.items.isEmpty(), errorRes = null, notice = null) }
        viewModelScope.launch {
            try {
                val items = AppGraph.foodSuggestions.list()
                _state.update { it.copy(loading = false, items = items) }
            } catch (e: Exception) {
                _state.update { it.copy(loading = false, errorRes = ErrorMessages.of(e)) }
            }
        }
    }

    /** Mỗi lần vào màn: ô nhập trống thì ảnh của lần trước cũng bỏ. */
    fun enter() {
        _state.update { it.copy(photos = emptyList()) }
        load()
    }

    /** [context]: application context */
    fun addPhotos(context: Context, uris: List<Uri>) {
        if (uris.isEmpty()) return
        _state.update { it.copy(decoding = it.decoding + 1, notice = null) }
        viewModelScope.launch {
            val (jpegs, tooMany) = readPicked(context, uris) { _state.value.photos }
            _state.update {
                it.copy(
                    decoding = it.decoding - 1, photos = addDraftPhotos(it.photos, jpegs),
                    notice = if (tooMany) SuggestNotice(R.string.photos_limit, error = true) else it.notice,
                )
            }
        }
    }

    fun removePhoto(index: Int) = _state.update { it.copy(photos = it.photos.filterIndexed { i, _ -> i != index }) }

    /** Tải lên lần lượt; ảnh nào tải xong thì giữ link, gửi lại sau lỗi không tải lại. */
    private suspend fun uploadPhotos(): List<String> = _state.value.photos.map { photo ->
        photo.url ?: AppGraph.posts.upload(photo.jpeg!!).also { url ->
            _state.update { s -> s.copy(photos = s.photos.map { if (it === photo) DraftPhoto(url, photo.jpeg) else it }) }
        }
    }

    /** Gửi từ form ([fromRow] = null, kèm ảnh) hoặc bấm "Cũng muốn" ở 1 hàng; gửi được thì gọi [onSent] (form xoá ô nhập). */
    fun send(name: String, description: String?, fromRow: FoodSuggestion? = null, onSent: () -> Unit = {}) {
        if (_state.value.sending != null) return
        if (name.isBlank()) return _state.update { it.copy(notice = SuggestNotice(R.string.suggest_name_required, error = true)) }
        _state.update { it.copy(sending = fromRow?.key ?: "", notice = null) }
        viewModelScope.launch {
            try {
                val g = AppGraph.foodSuggestions.suggest(name, description, if (fromRow == null) uploadPhotos() else emptyList())
                val already = _state.value.items.any { it.key == g.key && it.mine }
                // hàng mới / số người mới lên đầu theo thứ tự server: tải lại cả bảng
                val items = runCatching { AppGraph.foodSuggestions.list() }.getOrElse { _state.value.items }
                _state.update {
                    it.copy(
                        sending = null, items = items, notice = SuggestNotice(if (already) R.string.suggest_already else R.string.suggest_sent, g.name),
                        photos = if (fromRow == null) emptyList() else it.photos,
                    )
                }
                onSent()
            } catch (e: Exception) {
                _state.update { it.copy(sending = null, notice = SuggestNotice(ErrorMessages.of(e), error = true)) }
            }
        }
    }
}

/** [prefill]: tên món điền sẵn (từ ô tìm kiếm không ra kết quả). */
@Composable
fun FoodSuggestRoute(prefill: String?, onBack: () -> Unit) {
    val vm: FoodSuggestViewModel = viewModel()
    LaunchedEffect(Unit) { vm.enter() }
    val state by vm.state.collectAsStateWithLifecycle()
    val context = LocalContext.current
    val pick = rememberPhotoPicker(REVIEW_MAX_PHOTOS - state.photos.size) { vm.addPhotos(context.applicationContext, it) }
    var name by rememberSaveable { mutableStateOf(prefill.orEmpty()) }
    var description by rememberSaveable { mutableStateOf("") }
    FoodSuggestScreen(
        state = state,
        name = name,
        onName = { name = it.take(255) },
        description = description,
        onDescription = { description = it.take(2000) },
        onSend = { vm.send(name, description) { name = ""; description = "" } },
        onMeToo = { vm.send(it.name, null, fromRow = it) },
        onRetry = vm::load,
        onBack = onBack,
        onAddPhotos = pick,
        onRemovePhoto = vm::removePhoto,
    )
}

/**
 * Gợi ý món (chưa có mockup, dựng bằng thành phần SAN sẵn có): header ← "Gợi ý món"; khối gửi (câu dẫn, ô tên, ô mô tả,
 * hàng ảnh, nút "Gửi"); dưới là bảng mọi người đang gợi ý, mỗi hàng = 1 món đã gom các gợi ý trùng tên, số người và nút "Cũng muốn"
 * (đã gợi ý thì chỉ hiện "Đã gợi ý"). Admin duyệt trên web (Món ăn → Món người dùng gợi ý).
 */
@Composable
fun FoodSuggestScreen(
    state: FoodSuggestUiState,
    name: String,
    onName: (String) -> Unit,
    description: String,
    onDescription: (String) -> Unit,
    onSend: () -> Unit,
    onMeToo: (FoodSuggestion) -> Unit,
    onRetry: () -> Unit,
    onBack: () -> Unit,
    modifier: Modifier = Modifier,
    onAddPhotos: () -> Unit = {},
    onRemovePhoto: (Int) -> Unit = {},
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
                    title = stringResource(R.string.suggest_title),
                    start = HeaderAction(BumpIcons.Back, stringResource(R.string.cd_back), onBack),
                )
            },
        ) { inner ->
            LazyColumn(
                Modifier.padding(inner).fillMaxSize().paperGrain(c.ink, seed = 401).navigationBarsPadding().imePadding(),
                contentPadding = PaddingValues(start = side, end = side, top = w * 0.05f, bottom = w * 0.08f),
                verticalArrangement = Arrangement.spacedBy(w * 0.035f),
            ) {
                item(key = "form") { SuggestForm(state, name, onName, description, onDescription, onAddPhotos, onRemovePhoto, onSend, w) }
                item(key = "title") {
                    Text(
                        stringResource(R.string.suggest_list_title),
                        style = scaled(BumpScale.section(), FontWeight.Bold),
                        color = c.ink,
                        modifier = Modifier.padding(top = w * 0.05f),
                    )
                }
                when {
                    state.loading -> item(key = "loading") {
                        Box(Modifier.fillMaxWidth().padding(24.dp), contentAlignment = Alignment.Center) { CircularProgressIndicator(color = c.turmeric) }
                    }
                    state.errorRes != null && state.items.isEmpty() -> item(key = "error") {
                        Column(horizontalAlignment = Alignment.CenterHorizontally, modifier = Modifier.fillMaxWidth()) {
                            Text(stringResource(state.errorRes), style = scaled(BumpScale.row(), FontWeight.Normal), color = c.ink)
                            BumpTextLink(stringResource(R.string.common_retry), onRetry)
                        }
                    }
                    state.items.isEmpty() -> item(key = "empty") {
                        Text(stringResource(R.string.suggest_empty), style = scaled(BumpScale.row(), FontWeight.Normal), color = c.ink)
                    }
                    // 1 bảng: hàng tiêu đề + mỗi món 1 hàng, cột Món | Số người | thao tác
                    else -> item(key = "table") { SuggestionTable(state.items, state.sending, onMeToo, w) }
                }
            }
        }
    }
}

@Composable
private fun SuggestForm(
    state: FoodSuggestUiState,
    name: String,
    onName: (String) -> Unit,
    description: String,
    onDescription: (String) -> Unit,
    onAddPhotos: () -> Unit,
    onRemovePhoto: (Int) -> Unit,
    onSend: () -> Unit,
    w: Dp,
) {
    val c = BumpTheme.colors
    Column(verticalArrangement = Arrangement.spacedBy(w * 0.03f)) {
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(w * 0.03f)) {
            ColorIcon(BumpIcons.Bulb, w * 0.12f, fill = c.sun)
            Text(stringResource(R.string.suggest_intro), style = scaled(BumpScale.row(), FontWeight.SemiBold), color = c.ink, modifier = Modifier.weight(1f))
        }
        BumpTextField(
            name, onName, Modifier.fillMaxWidth(),
            placeholder = stringResource(R.string.suggest_name),
            icon = BumpIcons.Bowl,
            keyboardOptions = KeyboardOptions(capitalization = KeyboardCapitalization.Sentences, imeAction = ImeAction.Next),
            seed = 402,
        )
        BumpTextField(
            description, onDescription, Modifier.fillMaxWidth(),
            placeholder = stringResource(R.string.suggest_description),
            keyboardOptions = KeyboardOptions(capitalization = KeyboardCapitalization.Sentences, imeAction = ImeAction.Send),
            keyboardActions = KeyboardActions(onSend = { if (state.decoding == 0) onSend() }),
            seed = 403,
        )
        Text(stringResource(R.string.reviews_photos), style = scaled(BumpScale.row(), FontWeight.SemiBold), color = c.ink)
        PhotoRow(state.photos, w, onAddPhotos, onRemovePhoto, enabled = state.sending == null)
        BumpButton(stringResource(R.string.suggest_send), onSend, Modifier.fillMaxWidth(), loading = state.sending == "" || state.decoding > 0)
        state.notice?.let { n ->
            Text(
                if (n.arg != null) stringResource(n.res, n.arg) else stringResource(n.res),
                style = scaled(BumpScale.small(), FontWeight.SemiBold),
                color = if (n.error) c.brick else c.moss,
            )
        }
    }
}

/**
 * Bảng món đang được gợi ý: viền mực bo góc, hàng tiêu đề nền vàng nghệ, kẻ ngang giữa các hàng và kẻ dọc giữa các cột.
 * ponytail: vẽ cả bảng trong 1 item của LazyColumn; tách hàng thành item riêng khi bảng lên hàng trăm món
 */
@Composable
private fun SuggestionTable(items: List<FoodSuggestion>, sending: String?, onMeToo: (FoodSuggestion) -> Unit, w: Dp) {
    val c = BumpTheme.colors
    val shape = BumpTheme.shapes.card
    val people = w * 0.2f
    val action = w * 0.32f
    val line = c.ink.copy(alpha = 0.3f)
    val head = scaled(BumpScale.small(), FontWeight.Bold)
    // Với chữ lớn, đặt số người và nút bên dưới tên món để không cắt nhãn.
    val stacked = LocalDensity.current.fontScale >= 1.3f
    Column(Modifier.fillMaxWidth().clip(shape).background(c.paper).handBorder(c.ink, shape, seed = 404)) {
        if (!stacked) {
            Row(Modifier.fillMaxWidth().background(c.turmeric).height(IntrinsicSize.Min), verticalAlignment = Alignment.CenterVertically) {
                Cell(Modifier.weight(1f), w) { Text(stringResource(R.string.suggest_col_food), style = head, color = c.ink) }
                Box(Modifier.width(1.5.dp).fillMaxHeight().background(c.ink))
                Cell(Modifier.width(people), w, Alignment.Center, horizontalPadding = 4.dp) {
                    Text(stringResource(R.string.suggest_col_people), style = head, color = c.ink, textAlign = TextAlign.Center)
                }
                Box(Modifier.width(1.5.dp).fillMaxHeight().background(c.ink))
                Box(Modifier.width(action))
            }
            Box(Modifier.fillMaxWidth().height(2.dp).background(c.ink))
        }
        items.forEachIndexed { i, g ->
            if (i > 0) Box(Modifier.fillMaxWidth().height(1.5.dp).background(line))
            val mine = stringResource(R.string.suggest_mine)
            val row = pluralStringResource(R.plurals.suggest_count, g.count, g.count)
            val actionContent: @Composable () -> Unit = {
                when {
                    g.mine -> Text(mine, style = head, color = c.moss, textAlign = TextAlign.Center)
                    sending == g.key -> CircularProgressIndicator(color = c.turmeric, modifier = Modifier.size(w * 0.07f))
                    else -> BumpOutlineButton(
                        stringResource(R.string.suggest_me_too), { onMeToo(g) },
                        seed = 405 + i % 5, textSize = BumpScale.small(), horizontalPadding = 8.dp,
                    )
                }
            }
            val itemModifier = Modifier.fillMaxWidth().semantics(mergeDescendants = true) {
                if (g.mine) stateDescription = mine
            }
            if (stacked) {
                Column(itemModifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                    Text(g.name, style = scaled(BumpScale.row(), FontWeight.Bold), color = c.ink)
                    Text(row, style = scaled(BumpScale.small(), FontWeight.Normal), color = c.ink)
                    actionContent()
                }
                return@forEachIndexed
            }
            Row(
                itemModifier.height(IntrinsicSize.Min),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Cell(Modifier.weight(1f), w) { Text(g.name, style = scaled(BumpScale.row(), FontWeight.Bold), color = c.ink) }
                Box(Modifier.width(1.5.dp).fillMaxHeight().background(line))
                Cell(Modifier.width(people).semantics { contentDescription = row }, w, Alignment.Center) {
                    Text("${g.count}", style = scaled(BumpScale.row(), FontWeight.Bold), color = c.ink)
                }
                Box(Modifier.width(1.5.dp).fillMaxHeight().background(line))
                Cell(Modifier.width(action), w, Alignment.Center) {
                    actionContent()
                }
            }
        }
    }
}

@Composable
private fun Cell(
    modifier: Modifier,
    w: Dp,
    align: Alignment = Alignment.CenterStart,
    horizontalPadding: Dp = w * 0.03f,
    content: @Composable () -> Unit,
) {
    Box(modifier.fillMaxHeight().padding(horizontal = horizontalPadding, vertical = w * 0.025f), contentAlignment = align) { content() }
}

// ---------- dữ liệu giả cho @Preview và màn debug ----------

internal val PreviewSuggestions = FoodSuggestUiState(
    items = listOf(
        FoodSuggestion("bun_cha", "Bún chả", 4, mine = true),
        FoodSuggestion("banh_can", "Bánh căn", 2, mine = false),
        FoodSuggestion("com_ga_hoi_an", "Cơm gà Hội An", 1, mine = false),
    ),
    loading = false,
    notice = SuggestNotice(R.string.suggest_sent, "Bún chả"),
)

@Composable
internal fun FoodSuggestPreviewScreen(state: FoodSuggestUiState = PreviewSuggestions) =
    FoodSuggestScreen(state, "Bún chả", {}, "", {}, {}, {}, {}, {})

@Preview(name = "Gợi ý món 360×800", widthDp = 360, heightDp = 800)
@Composable
private fun FoodSuggestPreview() = BumpTheme { FoodSuggestPreviewScreen() }
