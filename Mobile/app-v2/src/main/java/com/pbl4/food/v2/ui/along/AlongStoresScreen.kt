package com.pbl4.food.v2.ui.along

import android.Manifest
import android.content.Context
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.annotation.StringRes
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.IntrinsicSize
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.foundation.selection.toggleable
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.PathEffect
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardCapitalization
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
import com.pbl4.food.v2.data.AddressHit
import com.pbl4.food.v2.data.AddressSearch
import com.pbl4.food.v2.data.AlongQuery
import com.pbl4.food.v2.data.AlongRoute
import com.pbl4.food.v2.data.AlongStore
import com.pbl4.food.v2.data.AppGraph
import com.pbl4.food.v2.data.ErrorMessages
import com.pbl4.food.v2.data.FoodBrief
import com.pbl4.food.v2.data.FoodTopic
import com.pbl4.food.v2.data.LatLng
import com.pbl4.food.v2.data.LocationReader
import com.pbl4.food.v2.data.rideMinutes
import com.pbl4.food.v2.ui.components.BumpButton
import com.pbl4.food.v2.ui.components.BumpHeader
import com.pbl4.food.v2.ui.components.BumpIcons
import com.pbl4.food.v2.ui.components.BumpScale
import com.pbl4.food.v2.ui.components.BumpTextField
import com.pbl4.food.v2.ui.components.FoodSticker
import com.pbl4.food.v2.ui.components.HeaderAction
import com.pbl4.food.v2.ui.components.StallPicture
import com.pbl4.food.v2.ui.components.foodLabelOf
import com.pbl4.food.v2.ui.components.handBorder
import com.pbl4.food.v2.ui.components.paperGrain
import com.pbl4.food.v2.ui.components.scaled
import com.pbl4.food.v2.ui.i18n.stringResource
import com.pbl4.food.v2.ui.i18n.translatedText
import com.pbl4.food.v2.ui.stores.roundMeters
import com.pbl4.food.v2.ui.theme.BumpTheme
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.flow.updateAndGet
import kotlinx.coroutines.launch

/** Các mức "cách đường tối đa", mét. */
private val Radii = listOf(300, 500, 1000)

/** Ô gõ rồi tra. [picked] = kết quả đã nhận (null = chưa tra, hoặc vừa gõ lại); [options] = tra ra nhiều, chờ người dùng chọn. */
@Immutable
data class Lookup<T>(
    val text: String = "",
    val picked: T? = null,
    val options: List<T> = emptyList(),
    @param:StringRes val errorRes: Int? = null,
) {
    val settled: Boolean get() = text.isBlank() || picked != null

    fun typed(value: String): Lookup<T> = Lookup(value.take(255))
}

@Immutable
data class AlongUiState(
    /** trống = đi từ vị trí của tôi */
    val from: Lookup<AddressHit> = Lookup(),
    val to: Lookup<AddressHit> = Lookup(),
    /** món muốn ăn; chọn [topic] thì bỏ món, gõ món thì bỏ chủ đề */
    val food: Lookup<FoodBrief> = Lookup(),
    val topic: FoodTopic? = null,
    val radiusM: Int = Radii.first(),
    val openNow: Boolean = false,
    val loading: Boolean = false,
    val errorRes: Int? = null,
    val result: AlongRoute? = null,
)

/** Tra chữ đang gõ. Đúng 1 kết quả, hoặc có kết quả [exact] với chữ gõ, thì nhận và ghi tên đầy đủ vào ô để người dùng thấy đã nhận gì. */
private suspend fun <T> Lookup<T>.resolve(
    @StringRes notFound: Int,
    name: (T) -> String,
    exact: (T, String) -> Boolean = { _, _ -> false },
    find: suspend (String) -> List<T>,
): Lookup<T> {
    if (settled) return this
    val typed = text.trim()
    val found = find(typed)
    val hit = found.singleOrNull() ?: found.firstOrNull { exact(it, typed) }
    return if (hit != null) Lookup(name(hit), hit) else Lookup(text, options = found, errorRes = notFound.takeIf { found.isEmpty() })
}

/** Đổi chỗ và món gõ tay ra kết quả tra được rồi hỏi server. Ô nào chưa rõ thì trả state có câu hỏi ở ô đó, chưa gọi server. */
internal suspend fun findAlong(
    s: AlongUiState,
    address: suspend (String) -> List<AddressHit>,
    dish: suspend (String) -> List<FoodBrief>,
    here: suspend () -> LatLng?,
    route: suspend (AlongQuery) -> AlongRoute,
): AlongUiState {
    if (s.to.text.isBlank()) return s.copy(loading = false, to = Lookup(errorRes = R.string.along_to_required))
    val next = s.copy(
        loading = false,
        from = s.from.resolve(R.string.along_address_not_found, AddressHit::label, find = address),
        to = s.to.resolve(R.string.along_address_not_found, AddressHit::label, find = address),
        food = s.food.resolve(R.string.along_food_not_found, FoodBrief::name, { f, typed -> f.label == foodLabelOf(typed) }, dish),
    )
    if (!next.from.settled || !next.to.settled || !next.food.settled) return next
    val from = next.from.picked?.location ?: here() ?: return next.copy(from = Lookup(errorRes = R.string.along_here_missing))
    val to = checkNotNull(next.to.picked).location
    return next.copy(result = route(AlongQuery(from, to, next.topic, next.food.picked?.id, next.radiusM, next.openNow)))
}

class AlongViewModel : ViewModel() {
    private val _state = MutableStateFlow(AlongUiState())
    val state: StateFlow<AlongUiState> = _state.asStateFlow()
    /** Chỗ đang cuộn, giữ ở đây để mở Thẻ quán rồi quay lại không phải cuộn từ đầu. */
    val list = LazyListState()
    private var job: Job? = null

    /** Đổi lựa chọn: danh sách đang hiện (và lượt đang tìm) không còn đúng nên bỏ. */
    fun edit(change: (AlongUiState) -> AlongUiState) {
        job?.cancel()
        _state.update { change(it).copy(loading = false, errorRes = null, result = null) }
    }

    /** [app]: application context */
    fun search(app: Context) {
        job?.cancel()
        val s = _state.updateAndGet { it.copy(loading = true, errorRes = null, result = null) }
        job = viewModelScope.launch {
            _state.value = try {
                findAlong(s, { AddressSearch.find(app, it) }, AppGraph.catalog::search, { LocationReader.current(app) }, AppGraph.alongRoutes::find)
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                s.copy(loading = false, errorRes = ErrorMessages.of(e))
            }
        }
    }
}

@Composable
fun AlongStoresRoute(onBack: () -> Unit, onStore: (Long) -> Unit) {
    val vm: AlongViewModel = viewModel()
    val s by vm.state.collectAsStateWithLifecycle()
    val context = LocalContext.current
    val focus = LocalFocusManager.current
    // từ chối quyền thì vẫn tìm: state báo cần gõ nơi đi
    val askLocation = rememberLauncherForActivityResult(ActivityResultContracts.RequestMultiplePermissions()) { vm.search(context.applicationContext) }
    AlongStoresScreen(
        s,
        onEdit = vm::edit,
        onSearch = {
            focus.clearFocus() // cất bàn phím để thấy danh sách
            val fromHere = s.to.text.isNotBlank() && s.from.text.isBlank()
            if (fromHere && !LocationReader.hasPermission(context)) {
                askLocation.launch(arrayOf(Manifest.permission.ACCESS_FINE_LOCATION, Manifest.permission.ACCESS_COARSE_LOCATION))
            } else {
                vm.search(context.applicationContext)
            }
        },
        onBack = onBack,
        onStore = onStore,
        list = vm.list,
    )
}

/**
 * Quán dọc đường (chưa có mockup, dựng bằng thành phần SAN sẵn có): form nơi đi, nơi đến, món hoặc chủ đề, khoảng cách tới
 * đường; dưới là các quán theo thứ tự gặp, xâu trên một nét đứt như con đường. Chưa vẽ lên bản đồ: server đã trả sẵn `route.polyline` để làm sau.
 */
@Composable
fun AlongStoresScreen(
    state: AlongUiState,
    onEdit: ((AlongUiState) -> AlongUiState) -> Unit,
    onSearch: () -> Unit,
    onBack: () -> Unit,
    onStore: (Long) -> Unit,
    modifier: Modifier = Modifier,
    list: LazyListState = rememberLazyListState(),
) {
    val c = BumpTheme.colors
    // vừa tìm xong thì cuộn xuống danh sách nằm dưới form; đang ở giữa danh sách (quay lại từ Thẻ quán) thì đứng yên
    LaunchedEffect(state.result) { if (state.result != null && list.firstVisibleItemIndex == 0) list.animateScrollToItem(1) }
    BoxWithConstraints(modifier.fillMaxSize()) {
        val w = maxWidth
        val side = max(w * 0.05f, 16.dp)
        Scaffold(
            containerColor = c.paper,
            contentWindowInsets = WindowInsets(0, 0, 0, 0),
            topBar = {
                BumpHeader(
                    title = stringResource(R.string.along_title),
                    start = HeaderAction(BumpIcons.Back, stringResource(R.string.cd_back), onBack),
                )
            },
        ) { inner ->
            LazyColumn(
                Modifier.padding(inner).fillMaxSize().paperGrain(c.ink, seed = 701).navigationBarsPadding().imePadding(),
                state = list,
                contentPadding = PaddingValues(start = side, end = side, top = w * 0.05f, bottom = w * 0.08f),
            ) {
                item(key = "form") { AlongForm(state, onEdit, onSearch, w) }
                state.result?.let { r ->
                    item(key = "route") { RouteSummary(r, state.radiusM, w) }
                    itemsIndexed(r.stores, key = { _, st -> st.id }) { i, st ->
                        StopRow(st, first = i == 0, last = i == r.stores.lastIndex, w) { onStore(st.id) }
                    }
                }
            }
        }
    }
}

@Composable
private fun AlongForm(s: AlongUiState, onEdit: ((AlongUiState) -> AlongUiState) -> Unit, onSearch: () -> Unit, w: Dp) {
    Column(verticalArrangement = Arrangement.spacedBy(w * 0.03f)) {
        LookupField(
            s.from, R.string.cd_my_location, R.string.along_pick_place, AddressHit::label, { v -> onEdit { it.copy(from = v) } }, onSearch,
            seed = 702, w = w, label = R.string.along_from,
        )
        LookupField(
            s.to, R.string.along_to_hint, R.string.along_pick_place, AddressHit::label, { v -> onEdit { it.copy(to = v) } }, onSearch,
            seed = 703, w = w, label = R.string.along_to,
        )
        Label(R.string.along_want)
        Chips(w, Modifier.selectableGroup()) {
            Choice(stringResource(R.string.along_topic_all), s.topic == null && s.food.text.isBlank(), 710, w) { onEdit { it.copy(topic = null, food = Lookup()) } }
            FoodTopic.entries.forEachIndexed { i, topic ->
                Choice(stringResource(topic.label), s.topic == topic, 711 + i, w) { onEdit { it.copy(topic = topic, food = Lookup()) } }
            }
        }
        LookupField(
            s.food, R.string.along_food, R.string.along_pick_food, FoodBrief::name, { v -> onEdit { it.copy(food = v, topic = null) } }, onSearch,
            seed = 704, w = w, shown = { translatedText(it.name, it.lang) },
        )
        Label(R.string.along_radius)
        Chips(w, Modifier.selectableGroup()) {
            Radii.forEachIndexed { i, m -> Choice(distanceText(m), s.radiusM == m, 720 + i, w) { onEdit { it.copy(radiusM = m) } } }
        }
        Chip(
            stringResource(R.string.along_open_now), s.openNow, 730, w,
            Modifier.toggleable(s.openNow, role = Role.Switch, onValueChange = { on -> onEdit { it.copy(openNow = on) } }),
        )
        BumpButton(stringResource(R.string.detail_find_stores), onSearch, Modifier.fillMaxWidth(), loading = s.loading)
        s.errorRes?.let { FieldError(it) }
    }
}

/** Ô gõ rồi tra; dưới ô là câu lỗi hoặc các kết quả để chọn. Chọn xong thì tìm luôn. */
@Composable
private fun <T> LookupField(
    value: Lookup<T>,
    @StringRes hint: Int,
    @StringRes pickTitle: Int,
    name: (T) -> String,
    onValue: (Lookup<T>) -> Unit,
    onSearch: () -> Unit,
    seed: Int,
    w: Dp,
    @StringRes label: Int? = null,
    shown: @Composable (T) -> String = { name(it) },
) {
    Column(verticalArrangement = Arrangement.spacedBy(w * 0.02f)) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            label?.let { Label(it, Modifier.widthIn(min = w * 0.17f)) }
            BumpTextField(
                value.text, { onValue(value.typed(it)) }, Modifier.weight(1f),
                placeholder = stringResource(hint),
                keyboardOptions = KeyboardOptions(capitalization = KeyboardCapitalization.Sentences, imeAction = ImeAction.Search),
                keyboardActions = KeyboardActions(onSearch = { onSearch() }),
                seed = seed,
                trailingIcon = R.drawable.ic_trash.takeIf { value.picked != null },
                trailingDescription = stringResource(R.string.common_delete),
                onTrailing = { onValue(Lookup()) },
            )
        }
        value.errorRes?.let { FieldError(it) }
        if (value.options.isNotEmpty()) {
            Label(pickTitle)
            Chips(w) {
                value.options.forEachIndexed { i, option ->
                    Chip(shown(option), false, seed + 40 + i, w, Modifier.clickable(role = Role.Button) { onValue(Lookup(name(option), option)); onSearch() })
                }
            }
        }
    }
}

@Composable
private fun Label(@StringRes text: Int, modifier: Modifier = Modifier) =
    Text(stringResource(text), style = scaled(BumpScale.small(), FontWeight.Bold), color = BumpTheme.colors.ink, modifier = modifier)

@Composable
private fun FieldError(@StringRes text: Int) = Text(
    stringResource(text), style = scaled(BumpScale.small(), FontWeight.SemiBold), color = BumpTheme.colors.brick,
    modifier = Modifier.semantics { liveRegion = LiveRegionMode.Polite },
)

@Composable
private fun Chips(w: Dp, modifier: Modifier = Modifier, content: @Composable () -> Unit) = FlowRow(
    modifier.fillMaxWidth(),
    horizontalArrangement = Arrangement.spacedBy(w * 0.02f),
    verticalArrangement = Arrangement.spacedBy(w * 0.02f),
) { content() }

/** Chip chọn 1 trong nhóm. */
@Composable
private fun Choice(text: String, selected: Boolean, seed: Int, w: Dp, onClick: () -> Unit) =
    Chip(text, selected, seed, w, Modifier.selectable(selected, role = Role.RadioButton, onClick = onClick))

/** Thẻ chữ viền mực cao 48dp, đang chọn thì nền vàng nghệ. [action] = Modifier.clickable / selectable / toggleable. */
@Composable
private fun Chip(text: String, selected: Boolean, seed: Int, w: Dp, action: Modifier) {
    val c = BumpTheme.colors
    val shape = BumpTheme.shapes.small
    val bg = if (selected) c.turmeric else c.paper
    Box(
        Modifier
            .heightIn(min = 48.dp)
            .clip(shape)
            .background(bg)
            .then(action)
            .handBorder(c.ink, shape, seed = seed, width = 2.dp)
            .padding(horizontal = w * 0.03f, vertical = 6.dp),
        contentAlignment = Alignment.Center,
    ) { Text(text, style = scaled(BumpScale.small(), FontWeight.SemiBold), color = c.contentOn(bg)) }
}

/** Quãng đường và thời gian; chưa hỏi được đường đi thì nói rõ đang tính đường thẳng. Không có quán, hoặc nhiều quá nên bị cắt bớt, thì chỉ cách tìm lại. */
@Composable
private fun RouteSummary(r: AlongRoute, radiusM: Int, w: Dp) {
    val c = BumpTheme.colors
    Column(
        Modifier.fillMaxWidth().padding(top = w * 0.07f, bottom = w * 0.02f).semantics(mergeDescendants = true) { liveRegion = LiveRegionMode.Polite },
        verticalArrangement = Arrangement.spacedBy(w * 0.02f),
    ) {
        Text(
            if (r.straight) stringResource(R.string.along_straight)
            else stringResource(R.string.along_ride, distanceText(r.distanceM), rideMinutes(r.durationS)),
            style = scaled(BumpScale.sp(0.06f, 20f, 24f), FontWeight.Bold), color = c.ink, modifier = Modifier.semantics { heading() },
        )
        if (r.stores.isEmpty()) {
            Text(stringResource(R.string.along_empty, distanceText(radiusM)), style = scaled(BumpScale.small(), FontWeight.SemiBold), color = c.ink)
            Text(stringResource(R.string.along_empty_hint), style = scaled(BumpScale.small(), FontWeight.Normal), color = c.ink)
        }
        if (r.hidden > 0) {
            Text(stringResource(R.string.along_cut, r.stores.size, r.hidden), style = scaled(BumpScale.small(), FontWeight.SemiBold), color = c.ink)
        }
    }
}

/** 1 quán trên đường: tranh món (không có món thì tranh quán) nằm trên nét đường, bên phải là tên, chỗ gặp, món đang bán. */
@Composable
private fun StopRow(stop: AlongStore, first: Boolean, last: Boolean, w: Dp, onClick: () -> Unit) {
    val c = BumpTheme.colors
    val picture = w * 0.2f
    Row(
        Modifier.fillMaxWidth().height(IntrinsicSize.Min).clickable(role = Role.Button, onClick = onClick),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(w * 0.03f),
    ) {
        Box(
            Modifier.width(picture).fillMaxHeight().drawBehind {
                val x = size.width / 2
                drawLine(
                    c.ink, Offset(x, if (first) size.height / 2 else 0f), Offset(x, if (last) size.height / 2 else size.height),
                    strokeWidth = 3.dp.toPx(), pathEffect = PathEffect.dashPathEffect(floatArrayOf(9.dp.toPx(), 7.dp.toPx())),
                )
            },
            contentAlignment = Alignment.Center,
        ) {
            val food = stop.foods.firstOrNull()
            if (food == null) StallPicture(Modifier.size(picture)) else FoodSticker("", size = picture, food = food.label)
        }
        Column(Modifier.weight(1f).padding(vertical = w * 0.035f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
            val small = scaled(BumpScale.small(), FontWeight.Normal)
            Text(
                stop.name, style = scaled(BumpScale.sp(0.068f, 22f, 28f), FontWeight.Bold), color = c.ink,
                maxLines = 2, overflow = TextOverflow.Ellipsis,
            )
            Text(
                stringResource(R.string.along_stop, distanceText(stop.alongM), distanceText(stop.offRouteM)),
                style = small.copy(fontWeight = FontWeight.SemiBold), color = c.ink,
            )
            if (stop.foods.isNotEmpty()) Text(stop.foods.map { translatedText(it.name, it.lang) }.joinToString(", "), style = small, color = c.ink)
            if (!stop.isOpen) Text(stringResource(R.string.stores_closed), style = small.copy(fontWeight = FontWeight.SemiBold), color = c.brick)
        }
    }
}

/** "120 m", "1,2 km". Dưới 5 m vẫn ghi 10 m, không ghi "0 m". */
@Composable
private fun distanceText(meters: Int): String =
    roundMeters(maxOf(meters, 5))?.let { stringResource(R.string.stores_distance_m, it) } ?: stringResource(R.string.stores_distance_km, meters / 1000f)

private val FoodTopic.label: Int
    get() = when (this) {
        FoodTopic.Snacks -> R.string.along_topic_snacks
        FoodTopic.Noodles -> R.string.along_topic_noodles
        FoodTopic.Rice -> R.string.along_topic_rice
        FoodTopic.Cakes -> R.string.along_topic_cakes
    }

// ---------- dữ liệu giả cho @Preview và màn debug ----------

private val PreviewPlace = AddressHit("Cầu Rồng, Sơn Trà, Đà Nẵng", LatLng(16.0612, 108.2270))

internal val PreviewAlong = AlongUiState(
    to = Lookup(PreviewPlace.label, PreviewPlace),
    topic = FoodTopic.Noodles,
    result = AlongRoute(
        straight = false, distanceM = 9_100, durationS = 1_260,
        stores = listOf(
            AlongStore(1, "Mì Quảng Bà Mua", true, 1_840, 122, listOf(FoodBrief(23, "Mì Quảng", "mi_quang"))),
            AlongStore(2, "Bún Bò Huế Mệ Thìn", true, 5_210, 15, listOf(FoodBrief(15, "Bún bò Huế", "bun_bo_hue"), FoodBrief(18, "Bún riêu", "bun_rieu"))),
            AlongStore(3, "Phở Bắc Hải Sản và Bún Cá Đường Bạch Đằng", false, 8_030, 3, listOf(FoodBrief(29, "Phở", "pho"))),
        ),
        total = 20,
    ),
)

/** Form còn hỏi lại: nơi đến ra 2 kết quả, chưa có vị trí, món không có. */
internal val PreviewAlongAsk = AlongUiState(
    from = Lookup(errorRes = R.string.along_here_missing),
    to = Lookup("cầu rồng", options = listOf(PreviewPlace, AddressHit("Đường Cầu Rồng, Hoà Vang, Đà Nẵng", PreviewPlace.location))),
    food = Lookup("pizza", errorRes = R.string.along_food_not_found),
    radiusM = 500, openNow = true,
)

@Composable
internal fun AlongPreviewScreen(state: AlongUiState = PreviewAlong, onBack: () -> Unit = {}) =
    AlongStoresScreen(state, onEdit = {}, onSearch = {}, onBack = onBack, onStore = {})

@Preview(name = "Dọc đường 360×1400", widthDp = 360, heightDp = 1400)
@Composable
private fun AlongPreview() = BumpTheme { AlongPreviewScreen() }

@Preview(name = "Dọc đường, còn hỏi lại 360×1100", widthDp = 360, heightDp = 1100)
@Composable
private fun AlongAskPreview() = BumpTheme { AlongPreviewScreen(PreviewAlongAsk) }

@Preview(name = "Dọc đường, đường thẳng, không có quán 360×1100", widthDp = 360, heightDp = 1100)
@Composable
private fun AlongEmptyPreview() = BumpTheme { AlongPreviewScreen(PreviewAlong.copy(result = AlongRoute(true, 8_300, 0, emptyList()))) }
