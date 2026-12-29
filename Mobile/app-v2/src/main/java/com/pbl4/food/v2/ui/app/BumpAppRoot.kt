package com.pbl4.food.v2.ui.app

import com.pbl4.food.v2.ui.along.AlongStoresRoute
import com.pbl4.food.v2.ui.along.AlongViewModel
import com.pbl4.food.v2.ui.phonescan.PhoneScanRoute
import com.pbl4.food.v2.ui.notifications.NotificationsRoute
import com.pbl4.food.v2.ui.contribute.ContributeRoute
import com.pbl4.food.v2.ui.contribute.SendPhotoDialog
import com.pbl4.food.v2.ui.reviews.DraftPhoto
import com.pbl4.food.v2.ui.menu.MenuItem
import com.pbl4.food.v2.ui.menu.MenuDrawer
import androidx.compose.foundation.layout.Box
import android.Manifest
import android.content.ActivityNotFoundException
import android.content.Context
import android.content.Intent
import android.net.Uri
import androidx.core.net.toUri
import android.content.pm.PackageManager
import android.os.Build
import androidx.activity.compose.BackHandler
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import kotlinx.coroutines.launch
import androidx.compose.ui.platform.LocalContext
import com.pbl4.food.v2.ui.i18n.menuSizeNames
import com.pbl4.food.v2.ui.i18n.stringResource
import androidx.core.content.ContextCompat
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.LocalViewModelStoreOwner
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.compose.material3.Text
import androidx.compose.ui.text.style.TextAlign
import com.pbl4.food.v2.BuildConfig
import com.pbl4.food.v2.R
import com.pbl4.food.v2.ui.components.BumpDialog
import com.pbl4.food.v2.ui.components.BumpScale
import com.pbl4.food.v2.ui.theme.BumpTheme
import com.pbl4.food.v2.data.AppGraph
import com.pbl4.food.v2.data.jwtSubject
import com.pbl4.food.v2.data.AppLanguage
import com.pbl4.food.v2.ui.i18n.currentAppLanguage
import com.pbl4.food.v2.data.LocationReader
import com.pbl4.food.v2.data.PhotoCall
import com.pbl4.food.v2.data.Store
import com.pbl4.food.v2.data.Scan
import com.pbl4.food.v2.ui.common.StatusScreen
import com.pbl4.food.v2.ui.components.BumpTab
import com.pbl4.food.v2.ui.components.ContentLang
import com.pbl4.food.v2.ui.detail.FoodDetailScreen
import com.pbl4.food.v2.ui.detail.FoodDetailUiState
import com.pbl4.food.v2.ui.detail.allergenNames
import com.pbl4.food.v2.ui.detail.vegetarianName
import com.pbl4.food.v2.ui.result.ResultScreen
import com.pbl4.food.v2.ui.result.ResultUiState
import com.pbl4.food.v2.ui.stores.NearbyStoresScreen
import com.pbl4.food.v2.ui.stores.StoreCardScreen
import com.pbl4.food.v2.ui.stores.buildNearbyStores
import com.pbl4.food.v2.ui.stores.buildStoreCard
import com.pbl4.food.v2.ui.stores.recommendedRows
import com.pbl4.food.v2.ui.unknown.UnknownScreen
import com.pbl4.food.v2.ui.unknown.UnknownUiState

/** Các màn trong luồng demo. Điều hướng tự viết (chưa dùng thư viện): 1 ngăn xếp màn, nút back bỏ màn trên cùng. */
sealed interface Route {
    /** "Máy quét": quét QR trên màn kiosk để lấy kết quả về tài khoản (thay Trang 4 cũ, 19/11) */
    data object KioskQr : Route
    /** Quét món bằng camera điện thoại (luồng phụ, HOP-DONG-API mục 2) */
    data object PhoneScan : Route
    data class Result(val scan: com.pbl4.food.v2.data.Scan) : Route
    /**
     * [fromPhone]: tới từ quét bằng điện thoại -> "Quét lại" mở lại màn quét (không về Trang chủ). [frame] = khung cuối của lượt
     * quét hết giờ mà chưa rõ món: server không lưu, chỉ gửi khi khách bấm "Gửi ảnh cho SAN học".
     */
    data class Unknown(val scan: com.pbl4.food.v2.data.Scan, val fromPhone: Boolean = false, val frame: ByteArray? = null) : Route
    data class Detail(val foodId: Long) : Route
    data object Home : Route
    /** Trang 8. [foodId] khác null: chỉ quán có món này (từ "Tìm quán" / "Quán gần"); [foodLang] = tiếng của [foodName]. */
    data class Stores(val foodId: Long?, val foodName: String?, val foodLang: String = "vi") : Route
    /** Trang 9 */
    data class StoreCard(val storeId: Long, val alreadyCheckedIn: Boolean = false) : Route
    /** Trang 10 (tab la bàn) */
    data object Regions : Route
    /** Trang 11 (tab người) */
    data object Profile : Route
    /** Sửa hồ sơ (4b, mockup bump-man-g-1 màn phải) */
    data object ProfileEdit : Route
    /** Trang 12 (tab chat) */
    data object Community : Route
    data class PostDetail(val postId: String) : Route
    /** Trang 15 */
    data object Settings : Route
    /** Trang 16 */
    data object Search : Route
    /** Trang 17 */
    data object Qr : Route
    /** Tab chuông (mockup bump-man-thieu-1) */
    data object Notifications : Route
    /** Góp ảnh 1 món cho SAN học (thẻ ở tab chuông) */
    data class Contribute(val call: PhotoCall) : Route
    /** Gợi ý món (Menu ☰, hoặc Tìm kiếm không ra món: [prefill] = từ khoá) */
    data class FoodSuggest(val prefill: String? = null) : Route
    /** Quán dọc đường (Menu ☰) */
    data object Along : Route
    /** Quán của tôi (chủ quán: Menu ☰, Sửa hồ sơ) */
    data object MyStore : Route
    /** Thêm quán mới ([edit] = false) / sửa quán của tôi */
    data class StoreForm(val edit: Boolean) : Route
    /** Nhận quán có sẵn (Thẻ quán, nút "Đây là quán của tôi") */
    data class ClaimStore(val storeId: Long, val storeName: String) : Route
    /** Đánh giá quán (nút sao ở Trang 9) / món (hàng sao ở Trang 6). [sticker] = mã sticker món, null với quán; [lang] = tiếng của [name]. */
    data class Reviews(
        val target: com.pbl4.food.v2.data.ReviewTarget,
        val id: Long,
        val name: String,
        val sticker: String? = null,
        val lang: String = "vi",
    ) : Route
}

/**
 * Gốc của app (luồng demo khi bảo vệ): đăng nhập -> quét món (điện thoại, hoặc QR trên màn kiosk sau khi kiosk chốt) ->
 * Trang 5 Kết quả (recognized) hoặc Trang 7 Chưa rõ -> "Chi tiết" -> Trang 6 (GET /foods/:id).
 * Trang 5 / Trang 6 "Tìm quán" -> Trang 8 Quán gần đây (quán có món đó) -> bấm quán -> Trang 9 Thẻ quán -> sticker món -> Trang 6.
 * Chưa đăng nhập: Trang 13 Màn chào (lần đầu) -> Trang 14 Đăng nhập <-> Trang 18 Đăng ký -> Trang 19 OTP ([SignedOutRoot]).
 * Đã đăng nhập, mở vào Home. 5 tab (người dùng chốt 13/11): nhà = Home, la bàn = Trang 10 Ba miền, chat = Trang 12
 * Cộng đồng, chuông = Thông báo (mới có lời nhờ góp ảnh, bấm -> màn Góp ảnh), người = Trang 11 Hồ sơ.
 * Home: nút vuông máy ảnh -> quét bằng camera điện thoại (bấm thẻ camera ở đó -> màn "Máy quét": quét QR kiosk);
 * nút "Thẻ quán" -> Trang 8 (mọi quán); ô tìm kiếm -> Trang 16 (nút QR -> Trang 17; QR dán tại quán -> check-in ->
 * Trang 9; QR kiosk -> kết quả).
 * Nút ☰ ở Home / Ba miền / Hồ sơ / Cộng đồng / Thông báo -> ngăn kéo Menu (mockup bump-man-thieu-1): Bản đồ, Ba miền,
 * Hồ sơ, Cộng đồng, Cài đặt, Giới thiệu (chưa có màn: báo "chưa có").
 */
@Composable
fun BumpAppRoot() {
    val session by AppGraph.auth.session.collectAsStateWithLifecycle()
    // ViewModel sống theo Activity: đổi người (đăng xuất / đăng nhập) thì bỏ hết, kẻo người sau thấy dữ liệu người trước
    // (tên ở Sửa hồ sơ, chip "Gần đây"…). Gia hạn token cùng người thì giữ. Phải bỏ trước khi các màn dưới lấy ViewModel.
    val vmStore = checkNotNull(LocalViewModelStoreOwner.current).viewModelStore
    val userId = session?.let { jwtSubject(it.access) }
    var vmUser by remember { mutableStateOf(userId) }
    if (vmUser != userId) { vmStore.clear(); vmUser = userId }
    if (session == null) {
        SignedOutRoot() // tự xin quyền mạng nội bộ sau màn chào
        return
    }
    LocalNetworkPermission()

    val context = LocalContext.current
    val stack = remember { mutableStateListOf<Route>(Route.Home) }
    fun push(route: Route) = stack.add(route)
    fun pop() { if (stack.size > 1) stack.removeAt(stack.lastIndex) }
    // bảng tin (cùng ViewModel với CommunityRoute) chỉ đọc lại khi vào từ tab / menu; quay lại từ chi tiết bài thì giữ
    // danh sách, vì chi tiết đã sửa / bỏ bài ngay trên đó (feed.replace / feed.remove)
    val feedVm: CommunityViewModel = viewModel()
    fun resetTo(route: Route) {
        if (route == Route.Community && stack.lastOrNull() != Route.Community) feedVm.load()
        stack.clear(); stack.add(route)
    }
    // claim "role" của access token: đổi khi gia hạn token (vd vừa thành chủ quán)
    val isSeller = remember(session) { AppGraph.auth.currentRole() == "seller" }

    // Đăng nhập Google vừa tạo tài khoản mới: hỏi khách hàng hay chủ quán (giống đăng ký email)
    val needsRole by AppGraph.auth.needsRole.collectAsStateWithLifecycle()
    if (needsRole) {
        RoleAfterGoogle(onSeller = { push(Route.MyStore) })
        return
    }
    val onTab: (BumpTab) -> Unit = { tab ->
        when (tab) {
            BumpTab.Home -> resetTo(Route.Home)
            BumpTab.Explore -> resetTo(Route.Regions)
            BumpTab.Chat -> resetTo(Route.Community)
            BumpTab.Profile -> resetTo(Route.Profile)
            BumpTab.Notifications -> resetTo(Route.Notifications)
        }
    }
    val openSettings: () -> Unit = { push(Route.Settings) }
    var showAbout by rememberSaveable { mutableStateOf(false) }
    var menuOpen by rememberSaveable { mutableStateOf(false) }
    val openMenu: () -> Unit = { menuOpen = true }
    BackHandler(enabled = stack.size > 1 && !menuOpen) { pop() }
    // cùng ViewModel với SearchRoute (theo Activity): mở Tìm kiếm từ Trang chủ thì ô trống, quay lại từ kết quả thì giữ từ khoá
    val searchVm: SearchViewModel = viewModel()
    // tương tự với màn Quán dọc đường: mở từ menu thì bỏ danh sách cũ, quay lại từ Thẻ quán thì giữ
    val alongVm: AlongViewModel = viewModel()
    // lượt quét kiosk vừa nhận qua QR: thay màn quét mã bằng Trang 5 / Trang 7 (back về màn trước đó, không mở lại máy quét)
    val openClaimed: (Scan) -> Unit = { scan ->
        stack.removeAt(stack.lastIndex)
        push(scanRoute(scan))
    }

    Box(Modifier.fillMaxSize()) {
    when (val route = stack.last()) {
        Route.PhoneScan -> PhoneScanRoute(
            onBack = ::pop,
            onTab = onTab,
            onUseKiosk = { push(Route.KioskQr) },
            onResult = { scan -> stack.removeAt(stack.lastIndex); push(scanRoute(scan, fromPhone = true)) },
            onNotRecognized = { scan, frame -> stack.removeAt(stack.lastIndex); push(Route.Unknown(scan, fromPhone = true, frame = frame)) },
            onMessage = { toast(context, it) },
        )

        Route.KioskQr -> QrRoute(onBack = ::pop, onStore = { id, already -> push(Route.StoreCard(id, already)) }, onScanResult = openClaimed, kiosk = true)

        is Route.Result -> {
            val scan = route.scan
            // 4a báo sai món: không đóng dấu, không hỏi quán (spec 1.19)
            val fixVm: WrongDishViewModel = viewModel(key = "wrong-dish-${scan.id}")
            val fix by fixVm.state.collectAsStateWithLifecycle()
            var asking by rememberSaveable(scan.id) { mutableStateOf(false) }
            val context = LocalContext.current
            LaunchedEffect(fix.done) {
                if (fix.done && asking) {
                    toast(context, R.string.wrong_dish_thanks)
                    asking = false
                }
            }
            // món chưa có tranh sticker trong app (món admin mới thêm, vd tàu hũ): lấy ảnh đại diện từ GET /foods/:id
            val best = scan.results.firstOrNull()
            val coverUrl by produceState<String?>(null, best?.foodId) {
                value = if (best != null && best.foodId > 0 && com.pbl4.food.v2.ui.components.foodStickerRes(best.name) == null) {
                    runCatching { AppGraph.foods.get(best.foodId).imageUrls.firstOrNull() }.getOrNull()
                } else null
            }
            ResultScreen(
                ResultUiState(scan.id, scan.results),
                onBack = ::pop,
                onDetails = { scan.results.firstOrNull()?.let { push(Route.Detail(it.foodId)) } },
                onShowStores = { scan.results.firstOrNull()?.let { push(Route.Stores(it.foodId, it.name, it.lang)) } },
                onNotifications = { onTab(BumpTab.Notifications) },
                onSelectTab = onTab,
                onWrongDish = { fixVm.open(scan); asking = true },
                coverUrl = coverUrl,
            )
            if (asking) {
                com.pbl4.food.v2.ui.result.WrongDishDialog(
                    fix.guesses, fix.selected, fix.sending, fix.errorRes,
                    onSelect = fixVm::select, onSubmit = fixVm::submit, onDismiss = { asking = false },
                    askName = fix.sendsPhoto, name = fix.name, onName = fixVm::setName,
                )
            }
        }

        is Route.Unknown -> {
            val scan = route.scan
            // ảnh gửi được cho SAN học: khung cuối còn trong máy, hoặc ảnh lượt quét đã lưu ở server (chốt nhãn chưa có món)
            val photo = remember(route) {
                route.frame?.let { DraftPhoto(jpeg = it) } ?: scan.imageUrl?.takeIf { it.isNotBlank() }?.let { DraftPhoto(url = it) }
            }
            var asking by remember(route) { mutableStateOf(false) }
            var sent by remember(route) { mutableStateOf(false) }
            UnknownScreen(
                UnknownUiState(confidence = scan.results.firstOrNull()?.confidence ?: 0f, threshold = scan.threshold, suggestions = scan.suggestions),
                onBack = ::pop,
                onNotifications = { onTab(BumpTab.Notifications) },
                onDish = { push(Route.Detail(it)) },
                // lượt quét kiosk: về màn trước (quét lại trên kiosk); quét bằng điện thoại thì mở lại màn quét (phiên mới)
                onRescan = { if (route.fromPhone) { stack.removeAt(stack.lastIndex); push(Route.PhoneScan) } else pop() },
                onSendPhoto = if (photo == null || sent) null else ({ asking = true }),
            )
            if (asking && photo != null) {
                SendPhotoDialog(
                    photo,
                    send = { name ->
                        if (photo.jpeg != null) AppGraph.trainingPhotos.send(photo.jpeg, name = name)
                        else AppGraph.trainingPhotos.sendScan(scan.id, name)
                    },
                    onSent = { asking = false; sent = true; toast(context, R.string.photo_thanks) },
                    onDismiss = { asking = false },
                )
            }
        }

        is Route.Detail -> FoodDetailRoute(
            route.foodId,
            onBack = ::pop,
            onTab = onTab,
            onFindStores = { id, name, lang -> push(Route.Stores(id, name, lang)) },
            onReviews = { push(it) },
            onStore = { push(Route.StoreCard(it)) },
        )

        is Route.Reviews -> com.pbl4.food.v2.ui.reviews.ReviewsRoute(
            route.target, route.id, route.name, onBack = ::pop, sticker = route.sticker, nameLang = route.lang,
        )

        is Route.Stores -> StoresRoute(
            route,
            onBack = ::pop,
            onTab = onTab,
            onStore = { push(Route.StoreCard(it)) },
        )

        is Route.StoreCard -> StoreCardRoute(
            route.storeId, onBack = ::pop, onDish = { push(Route.Detail(it)) }, alreadyCheckedIn = route.alreadyCheckedIn,
            onClaim = if (isSeller) { store -> push(Route.ClaimStore(store.id, store.name)) } else null,
            onReviews = { store -> push(Route.Reviews(com.pbl4.food.v2.data.ReviewTarget.Store, store.id, store.name)) },
        )

        Route.Home -> HomeRoute(
            onMenu = openMenu,
            onNotifications = { resetTo(Route.Notifications) },
            onSearch = { searchVm.clear(); push(Route.Search) },
            onTab = onTab,
            onStore = { push(Route.StoreCard(it)) },
            onNearby = { push(Route.Stores(null, null)) },
            onCamera = { push(Route.PhoneScan) },
        )

        Route.Regions -> RegionsRoute(onMenu = openMenu, onTab = onTab, onDish = { push(Route.Detail(it)) })

        Route.Profile -> ProfileRoute(
            onMenu = openMenu,
            onSettings = openSettings,
            onTab = onTab,
            onPost = { push(Route.PostDetail(it)) },
            onFood = { push(Route.Detail(it)) },
            onStore = { push(Route.StoreCard(it)) },
            onEditProfile = { push(Route.ProfileEdit) },
        )

        Route.ProfileEdit -> ProfileEditRoute(onBack = ::pop, onMyStore = { push(Route.MyStore) })

        Route.MyStore -> com.pbl4.food.v2.ui.seller.MyStoreRoute(
            onBack = ::pop,
            onCreate = { push(Route.StoreForm(edit = false)) },
            onEdit = { push(Route.StoreForm(edit = true)) },
            onOpenCard = { push(Route.StoreCard(it)) },
            onSuggestFood = { push(Route.FoodSuggest()) },
            onClaim = { id, name -> push(Route.ClaimStore(id, name)) },
        )

        is Route.StoreForm -> com.pbl4.food.v2.ui.seller.StoreFormRoute(route.edit, onBack = ::pop, onSaved = ::pop)

        is Route.ClaimStore -> com.pbl4.food.v2.ui.seller.ClaimStoreRoute(route.storeId, route.storeName, onBack = ::pop, onSent = ::pop)

        Route.Community -> CommunityRoute(onMenu = openMenu, onTab = onTab, onOpen = { push(Route.PostDetail(it)) })

        is Route.PostDetail -> PostDetailRoute(route.postId, onBack = ::pop)

        Route.Settings -> SettingsRoute(onBack = ::pop, onTab = onTab)

        Route.Search -> SearchRoute(
            onBack = ::pop,
            onTab = onTab,
            onFood = { push(Route.Detail(it)) },
            onStore = { push(Route.StoreCard(it)) },
            onScanQr = { push(Route.Qr) },
            onSuggest = { push(Route.FoodSuggest(it)) },
        )

        is Route.FoodSuggest -> com.pbl4.food.v2.ui.suggest.FoodSuggestRoute(route.prefill, onBack = ::pop)

        Route.Along -> AlongStoresRoute(onBack = ::pop, onStore = { push(Route.StoreCard(it)) })

        Route.Qr -> QrRoute(onBack = ::pop, onStore = { id, already -> push(Route.StoreCard(id, already)) }, onScanResult = openClaimed)

        Route.Notifications -> NotificationsRoute(onMenu = openMenu, onTab = onTab, onPhotoCall = { push(Route.Contribute(it)) })

        is Route.Contribute -> ContributeRoute(route.call, onBack = ::pop)
    }
    val current = stack.last()
    MenuDrawer(
        open = menuOpen,
        items = if (isSeller) MenuItem.entries else MenuItem.entries - MenuItem.MyStore,
        selected = when (current) {
            Route.Home -> MenuItem.Map
            Route.Along -> MenuItem.Along
            Route.Regions -> MenuItem.Regions
            Route.Profile -> MenuItem.Profile
            Route.Community -> MenuItem.Community
            Route.Settings -> MenuItem.Settings
            Route.MyStore -> MenuItem.MyStore
            else -> null
        },
        onPick = { item ->
            menuOpen = false
            when (item) {
                MenuItem.Map -> resetTo(Route.Home)
                MenuItem.Along -> { alongVm.edit { it }; push(Route.Along) }
                MenuItem.Regions -> resetTo(Route.Regions)
                MenuItem.Profile -> resetTo(Route.Profile)
                MenuItem.Community -> resetTo(Route.Community)
                MenuItem.Settings -> if (current != Route.Settings) push(Route.Settings)
                MenuItem.Suggest -> if (current !is Route.FoodSuggest) push(Route.FoodSuggest())
                MenuItem.MyStore -> if (current != Route.MyStore) push(Route.MyStore)
                MenuItem.About -> showAbout = true
            }
        },
        onDismiss = { menuOpen = false },
    )
    if (showAbout) {
        BumpDialog(
            title = stringResource(R.string.menu_about),
            onDismiss = { showAbout = false },
            confirmText = stringResource(R.string.common_close),
            onConfirm = { showAbout = false },
        ) {
            Text(
                stringResource(R.string.about_san, BuildConfig.VERSION_NAME),
                textAlign = TextAlign.Center, color = BumpTheme.colors.ink, style = BumpTheme.typography.label,
                fontSize = BumpScale.small(),
            )
        }
    }
    }
}

@Composable
private fun FoodDetailRoute(
    foodId: Long,
    onBack: () -> Unit,
    onTab: (BumpTab) -> Unit,
    onFindStores: (Long, String, String) -> Unit,
    onReviews: (Route.Reviews) -> Unit,
    onStore: (Long) -> Unit,
) {
    val vm: FoodDetailViewModel = viewModel(key = "food-$foodId")
    val context = LocalContext.current
    // A11: 3 quán gợi ý. Có quyền vị trí thì gửi toạ độ; chưa có quyền thì current() trả null, server bỏ phần khoảng cách
    val recVm: RecommendViewModel = viewModel(key = "recommend-$foodId")
    LaunchedEffect(foodId) {
        val me = runCatching { LocationReader.current(context) }.getOrNull()
        // Trạng thái còn bán có thể đã đổi khi rời thẻ món (ví dụ chủ quán vừa bật lại một cỡ).
        recVm.load(foodId, me?.latitude, me?.longitude, force = true)
    }
    val rec by recVm.state.collectAsStateWithLifecycle()
    // A7: nội dung theo ngôn ngữ app (?lang=); hàng VI / EN / JA đổi ngôn ngữ cả app nên món tải lại theo.
    // App dùng tiếng ngoài VI / EN / JA: tải tiếng Việt, màn hình dịch máy khi hiển thị.
    val requested = ContentLang.entries.firstOrNull { it.code == java.util.Locale.forLanguageTag(currentAppLanguage()).language }
    val lang = requested ?: ContentLang.VI
    LaunchedEffect(foodId, lang) { vm.load(foodId, lang.code) }
    val state by vm.state.collectAsStateWithLifecycle()
    val title = stringResource(R.string.detail_title)
    val food = state.food
    when {
        food != null -> FoodDetailScreen(
            FoodDetailUiState(
                foodId = food.id,
                name = food.name,
                lang = ContentLang.of(food.lang), // ngôn ngữ server thật đã dùng; server cũ (null) = tiếng Việt
                description = food.description,
                ingredients = food.ingredients,
                // dị ứng là mã, app dịch theo ngôn ngữ đang xem; rỗng -> dải "Chưa có thông tin dị ứng"
                allergens = remember(food.allergens, lang) { allergenNames(context, food.allergens, lang.code) },
                isSaved = state.isSaved,
                vegetarian = remember(food.vegetarian, lang) { vegetarianName(context, food.vegetarian, lang.code) },
                requestedLang = requested,
                stickerKey = food.label ?: food.nameVi ?: food.name,
                rating = state.reviews?.rating ?: 0f,
                ratingCount = state.reviews?.ratingCount,
                stores = remember(rec.stores) { recommendedRows(rec.stores) },
            ),
            onBack = onBack,
            onToggleSave = vm::toggleSave,
            onSelectLang = { AppLanguage.set(context, it.code) },
            onFindStores = { onFindStores(food.id, food.name, ContentLang.of(food.lang).code) },
            onSelectTab = onTab,
            onNotifications = { onTab(BumpTab.Notifications) },
            onReviews = {
                onReviews(
                    Route.Reviews(
                        com.pbl4.food.v2.data.ReviewTarget.Food, food.id, food.name,
                        sticker = food.label ?: food.nameVi ?: food.name, lang = ContentLang.of(food.lang).code,
                    ),
                )
            },
            onStore = onStore,
        )
        state.loading -> StatusScreen(title, null, loading = true, onBack = onBack)
        else -> StatusScreen(title, state.errorRes?.let { stringResource(it) }, onBack = onBack, onRetry = { vm.load(foodId, lang.code, force = true) })
    }
}

/**
 * Trang 8. Mở màn: tải quán; có quyền vị trí thì đọc vị trí, chưa có thì xin 1 lần (từ chối: xếp theo đánh giá,
 * thẻ hiện địa chỉ). Bản đồ vẫn là khung giữ chỗ: ghim đặt theo tọa độ tương đối giữa các quán.
 */
@Composable
private fun StoresRoute(route: Route.Stores, onBack: () -> Unit, onTab: (BumpTab) -> Unit, onStore: (Long) -> Unit) {
    val vm: NearbyStoresViewModel = viewModel(key = "stores-${route.foodId}")
    val context = LocalContext.current
    val state by vm.state.collectAsStateWithLifecycle()
    val askLocation = rememberLauncherForActivityResult(ActivityResultContracts.RequestMultiplePermissions()) { result ->
        if (result.values.any { it }) vm.locate(context)
    }
    LaunchedEffect(route) {
        vm.load(route.foodId)
        when {
            LocationReader.hasPermission(context) -> vm.locate(context)
            !vm.permissionAsked -> {
                vm.permissionAsked = true
                askLocation.launch(arrayOf(Manifest.permission.ACCESS_FINE_LOCATION, Manifest.permission.ACCESS_COARSE_LOCATION))
            }
        }
    }
    val title = stringResource(R.string.stores_title)
    when {
        state.loading -> StatusScreen(title, null, loading = true, onBack = onBack, selectedTab = BumpTab.Explore, onSelectTab = onTab)
        state.errorRes != null -> StatusScreen(
            title, stringResource(state.errorRes!!), onBack = onBack, onRetry = { vm.load(route.foodId, force = true) },
            selectedTab = BumpTab.Explore, onSelectTab = onTab,
        )
        else -> {
            val ui = remember(state) {
                buildNearbyStores(state.stores, state.me, state.effectiveFilter, route.foodName).copy(foodLang = route.foodLang)
            }
            NearbyStoresScreen(
                ui,
                onBack = onBack,
                onNotifications = { onTab(BumpTab.Notifications) },
                onFilter = vm::setFilter,
                onStore = { onStore(it.id) },
                onSelectTab = onTab,
            )
        }
    }
}

/**
 * Trang 9. Tim = yêu thích quán (API). Ruy băng = sưu tầm thẻ trên máy theo tài khoản.
 * "Chỉ đường": mở ứng dụng bản đồ trên máy (geo:), máy không có thì mở Google Maps trên trình duyệt.
 */
/**
 * Sau khi đăng nhập Google tạo tài khoản mới: chọn khách hàng (giữ nguyên) hoặc chủ quán (POST /users/me/seller rồi mở
 * Quán của tôi). Bấm ← = khách hàng.
 */
@Composable
private fun RoleAfterGoogle(onSeller: () -> Unit) {
    val scope = androidx.compose.runtime.rememberCoroutineScope()
    var busy by remember { mutableStateOf(false) }
    var error by remember { mutableStateOf<Int?>(null) }
    val asCustomer = { AppGraph.auth.needsRole.value = false }
    BackHandler(onBack = asCustomer)
    com.pbl4.food.v2.ui.auth.RoleChoiceScreen(
        onBack = asCustomer,
        busy = busy,
        errorRes = error,
        onPick = { seller ->
            if (!seller) asCustomer()
            else {
                busy = true
                error = null
                scope.launch {
                    runCatching { AppGraph.auth.becomeSeller() }
                        .onSuccess { onSeller(); AppGraph.auth.needsRole.value = false }
                        .onFailure { error = com.pbl4.food.v2.data.ErrorMessages.of(it) }
                    busy = false
                }
            }
        },
    )
}

@Composable
private fun StoreCardRoute(
    storeId: Long,
    onBack: () -> Unit,
    onDish: (Long) -> Unit,
    alreadyCheckedIn: Boolean = false,
    /** khác null (chủ quán): quán chưa có chủ thì hiện nút "Đây là quán của tôi" */
    onClaim: ((Store) -> Unit)? = null,
    onReviews: (Store) -> Unit = {},
) {
    val vm: StoreCardViewModel = viewModel(key = "store-$storeId")
    LaunchedEffect(storeId) { vm.load(storeId) }
    val state by vm.state.collectAsStateWithLifecycle()
    // chủ quán đã có quán / đang chờ duyệt nhận quán: ẩn nút nhận quán (màn Nhận quán chỉ báo "đã có quán"); bị từ chối thì
    // gửi lại được (server thay yêu cầu cũ); lỗi mạng thì vẫn hiện
    val canClaim by produceState(false, onClaim != null) {
        value = onClaim != null && (runCatching { AppGraph.seller.myStore() }.getOrNull()?.let { it.store == null && it.claim?.rejected != false } ?: true)
    }
    val context = LocalContext.current
    val userId = AppGraph.auth.currentUserId()
    var collected by remember(userId, storeId) {
        mutableStateOf(userId != null && AppGraph.settings.isCollected(userId, storeId))
    }
    // vừa quét QR quán đã check-in trước đó (mockup bump-man-moi-2 màn 2): dấu "ĐÃ ĐẾN" + thông báo đáy ≈ 4 giây
    var showNotice by rememberSaveable(storeId) { mutableStateOf(alreadyCheckedIn) }
    LaunchedEffect(showNotice) { if (showNotice) { kotlinx.coroutines.delay(4_000); showNotice = false } }
    val notice = stringResource(R.string.checkin_already)
    val hoursFormat = stringResource(R.string.store_hours)
    val title = stringResource(R.string.stores_title)
    val store = state.store
    when {
        store != null -> StoreCardScreen(
            buildStoreCard(store, state.menu, state.isFavorite, collected, menuSizeNames(state.sizeNames)) { open, close -> String.format(hoursFormat, open, close) }
                .copy(visited = state.visited || alreadyCheckedIn, notice = notice.takeIf { showNotice }),
            onBack = onBack,
            onToggleFavorite = vm::toggleFavorite,
            onDirections = { openDirections(context, store) },
            onToggleCollect = {
                if (userId != null) {
                    collected = !collected
                    AppGraph.settings.setCollected(userId, storeId, collected)
                }
            },
            onDish = { onDish(it.foodId) },
            onClaim = onClaim?.takeIf { !store.hasOwner && canClaim }?.let { claim -> { claim(store) } },
            onReviews = { onReviews(store) },
        )
        state.loading -> StatusScreen(title, null, loading = true, onBack = onBack)
        else -> StatusScreen(title, state.errorRes?.let { stringResource(it) }, onBack = onBack, onRetry = { vm.load(storeId, force = true) })
    }
}

private fun openDirections(context: Context, store: Store) = openDirections(context, store.latitude, store.longitude, store.name)

/** Chính sách dữ liệu do server trả (Server/routes/privacy.html), mở bằng trình duyệt của máy. */
internal fun openPrivacy(context: Context) {
    runCatching { context.startActivity(Intent(Intent.ACTION_VIEW, "${AppGraph.apiUrl}/privacy".toUri())) }
}

/** Mở ứng dụng bản đồ trên máy (geo:), không có thì Google Maps trên trình duyệt. Dùng cả ở màn "Bạn đang ở xa quán". */
internal fun openDirections(context: Context, latitude: Double, longitude: Double, name: String) {
    val geo = "geo:$latitude,$longitude?q=$latitude,$longitude(${Uri.encode(name)})".toUri()
    try {
        context.startActivity(Intent(Intent.ACTION_VIEW, geo))
    } catch (_: ActivityNotFoundException) {
        val web = "https://www.google.com/maps/dir/?api=1&destination=$latitude,$longitude".toUri()
        runCatching { context.startActivity(Intent(Intent.ACTION_VIEW, web)) }
    }
}

/** Android 17+ (API 37): gọi IP trong mạng LAN cần quyền ACCESS_LOCAL_NETWORK, xin 1 lần khi mở app. */
@Composable
internal fun LocalNetworkPermission() {
    if (Build.VERSION.SDK_INT < 37) return
    val context = LocalContext.current
    val launcher = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) {}
    LaunchedEffect(Unit) {
        val granted = ContextCompat.checkSelfPermission(context, Manifest.permission.ACCESS_LOCAL_NETWORK) == PackageManager.PERMISSION_GRANTED
        if (!granted) launcher.launch(Manifest.permission.ACCESS_LOCAL_NETWORK)
    }
}
