package com.pbl4.food.v2.debug

import com.pbl4.food.v2.ui.settings.LogoutDialog
import com.pbl4.food.v2.ui.settings.NewKeyDialog
import com.pbl4.food.v2.ui.settings.RotateKeyDialog
import com.pbl4.food.v2.ui.settings.ChangePasswordDialog
import com.pbl4.food.v2.ui.settings.NewEmailDialog
import com.pbl4.food.v2.ui.settings.LanguageDialog
import com.pbl4.food.v2.ui.common.StatusScreen
import com.pbl4.food.v2.ui.auth.ForgotPasswordScreen
import com.pbl4.food.v2.ui.search.SearchUiState
import com.pbl4.food.v2.ui.community.CreatePostScreen
import com.pbl4.food.v2.ui.menu.MenuItem
import com.pbl4.food.v2.ui.menu.MenuDrawer
import com.pbl4.food.v2.ui.notifications.PreviewNotifications
import com.pbl4.food.v2.ui.notifications.NotificationsScreen
import com.pbl4.food.v2.data.AppLanguage
import com.pbl4.food.v2.ui.i18n.TranslationProvider
import com.pbl4.food.v2.ui.i18n.currentAppLanguage
import com.pbl4.food.v2.ui.i18n.languageSelection
import android.graphics.Color
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.SystemBarStyle
import androidx.activity.compose.BackHandler
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import com.pbl4.food.v2.data.FoodRegion
import com.pbl4.food.v2.ui.components.BumpTab
import com.pbl4.food.v2.ui.components.ContentLang
import com.pbl4.food.v2.ui.detail.FoodDetailScreen
import com.pbl4.food.v2.ui.detail.PreviewDetailMissing
import com.pbl4.food.v2.ui.detail.PreviewDetailVi
import com.pbl4.food.v2.ui.home.HomeScreen
import com.pbl4.food.v2.ui.home.PreviewHome
import com.pbl4.food.v2.ui.auth.OtpScreen
import com.pbl4.food.v2.ui.auth.RegisterScreen
import com.pbl4.food.v2.ui.auth.WelcomeScreen
import com.pbl4.food.v2.ui.community.CommunityScreen
import com.pbl4.food.v2.ui.community.PostDetailScreen
import com.pbl4.food.v2.ui.community.PreviewComments
import com.pbl4.food.v2.ui.community.PreviewFeed
import com.pbl4.food.v2.ui.login.LoginScreen
import com.pbl4.food.v2.ui.login.LoginUiState
import com.pbl4.food.v2.ui.profile.PreviewProfile
import com.pbl4.food.v2.ui.profile.ProfileScreen
import com.pbl4.food.v2.ui.profile.ProfileTab
import com.pbl4.food.v2.ui.qr.QrScreen
import com.pbl4.food.v2.ui.qr.QrUiState
import com.pbl4.food.v2.ui.regions.RegionsScreen
import com.pbl4.food.v2.ui.search.PreviewSearch
import com.pbl4.food.v2.ui.search.SearchScreen
import com.pbl4.food.v2.ui.settings.PreviewSettings
import com.pbl4.food.v2.ui.settings.SettingsScreen
import com.pbl4.food.v2.ui.regions.previewRegionsFor
import com.pbl4.food.v2.ui.result.PreviewResult
import com.pbl4.food.v2.ui.result.ResultScreen
import com.pbl4.food.v2.ui.scan.PreviewScan
import com.pbl4.food.v2.ui.scan.ScanScreen
import com.pbl4.food.v2.ui.stores.NearbyStoresScreen
import com.pbl4.food.v2.ui.stores.PreviewStores
import com.pbl4.food.v2.ui.stores.PreviewStoreCard
import com.pbl4.food.v2.ui.stores.PreviewStoreCardLong
import com.pbl4.food.v2.ui.stores.PreviewStoresNoLocation
import com.pbl4.food.v2.ui.stores.StoreCardScreen
import com.pbl4.food.v2.ui.stores.StoreFilter
import com.pbl4.food.v2.ui.theme.BumpAppFrame
import com.pbl4.food.v2.ui.unknown.PreviewUnknown
import com.pbl4.food.v2.ui.unknown.PreviewUnknownSuggestions
import com.pbl4.food.v2.ui.unknown.UnknownScreen

/**
 * Chỉ có trong bản debug: chạy các màn đã làm với dữ liệu giả trên điện thoại thật để chụp màn hình,
 * đối chiếu với mockup (spec 1.14). Trang 4 → bấm nút dừng → Trang 5 → bấm "Chi tiết" → Trang 6 → quay lại.
 * Trang 4: bấm thẻ camera -> Trang 7 (giả lập không nhận ra món), "Quét lại" -> Trang 4.
 * Home -> tab la bàn -> Trang 4; Home -> bấm ghim món -> Trang 6.
 * Trang 6 "Tìm quán" -> Trang 8 (stores-noloc: chưa có quyền vị trí, tìm theo món); bấm nút lọc để đổi nút sáng.
 * Trang 8 bấm thẻ / ghim quán -> Trang 9 (store-card-long: tên dài, đóng cửa, chưa đánh giá); bấm sticker món -> Trang 6.
 * Trang 10 Ba miền: bấm Bắc / Trung / Nam đổi dữ liệu giả; bấm sticker -> Trang 6.
 * Trang 11–19 (dữ liệu giả): welcome | login | register | otp | settings | search | qr | profile (bấm tab đổi) | community
 * (bấm bài -> post). Thanh dưới: nhà -> home, la bàn -> regions, chat -> community, người -> profile.
 * 15 màn thêm theo bump-man-thieu-1..5: notifications | menu | compose | profile-footprints | profile-saved | profile-reposts |
 * search-none | suggest | along | along-ask | forgot | login-error | error | loading | dlg-language | dlg-email | dlg-password | dlg-rotate | dlg-key |
 * dlg-logout | community-empty | otp-reset | store-form (form Thêm quán thật: tìm địa chỉ, bản đồ, hộp hỏi ghim). A4: community (bài Minh Anh có ⋯) | post-mine.
 * Phần 2 (HOP-DONG-API mục 6, dữ liệu giả): phone-scan (camera thật + phiên giả chốt món) | phone-scan-fail (phiên giả
 * hết giờ -> Trang 7) | phone-mid (trạng thái giữa phiên, không bật camera) | phone-ask | phone-ask-many | checkin-moment |
 * camera-denied | qr-checkin (đã check-in trước) | qr-far (ở xa quán) | qr-moment (QR lần đầu -> khoảnh khắc -> Trang 9).
 * Mở thẳng 1 màn (home | home-expanded | scan | unknown | unknown-suggest | result | detail | detail-missing | stores | stores-noloc | store-card | store-card-long | regions):
 * adb shell am start -n com.pbl4.food.v2/.debug.DebugScreensActivity --es screen detail
 * Giai đoạn 2 đổi thành màn Gallery liệt kê mọi màn / thành phần.
 */
class DebugScreensActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        enableEdgeToEdge(
            statusBarStyle = SystemBarStyle.dark(Color.TRANSPARENT),
            navigationBarStyle = SystemBarStyle.dark(Color.TRANSPARENT),
        )
        super.onCreate(savedInstanceState)
        val start = intent.getStringExtra("screen") ?: "home"
        setContent {
            var screen by rememberSaveable { mutableStateOf(start) }
            var saved by rememberSaveable { mutableStateOf(false) }
            var scanning by rememberSaveable { mutableStateOf(true) }
            var storeFilter by rememberSaveable { mutableStateOf<StoreFilter?>(null) }
            var favorite by rememberSaveable { mutableStateOf(false) }
            var collected by rememberSaveable { mutableStateOf(false) }
            var region by rememberSaveable { mutableStateOf(FoodRegion.Central) }
            var profileTab by rememberSaveable { mutableStateOf(ProfileTab.Book) }
            val debugTab: (BumpTab) -> Unit = {
                screen = when (it) {
                    BumpTab.Home -> "home"
                    BumpTab.Explore -> "regions"
                    BumpTab.Chat -> "community"
                    BumpTab.Profile -> "profile"
                    BumpTab.Notifications -> "notifications"
                }
            }
            BumpAppFrame { TranslationProvider {
                when (screen) {
                    // Home: kéo / bấm tay nắm để mở tấm; bấm ghim món -> Trang 6; tab la bàn -> Trang 4
                    "home", "home-expanded" -> HomeScreen(
                        PreviewHome,
                        onMenu = {},
                        onNotifications = {},
                        onSearch = {},
                        onPin = { screen = "detail" },
                        onCart = {},
                        onStore = {},
                        onSelectTab = { if (it == BumpTab.Explore) screen = "scan" },
                        hasNewNotification = true,
                        initiallyExpanded = screen == "home-expanded",
                    )
                    // Trang 4: nút dừng = giả lập "đã chốt món" -> sang Trang 5
                    "scan" -> {
                        BackHandler { screen = "home" }
                        ScanScreen(
                            PreviewScan.copy(scanning = scanning),
                            onBack = { screen = "home" },
                            onNotifications = {},
                            onToggleScan = { if (scanning) screen = "result" else scanning = true },
                            // bấm thẻ camera = giả lập "không nhận ra món" -> Trang 7
                            onPickCamera = { screen = "unknown" },
                            onSelectTab = { if (it == BumpTab.Home) screen = "home" },
                            hasNewNotification = true,
                        )
                    }
                    // Trang 7: "Quét lại" -> Trang 4. unknown-edge: 0,596 với ngưỡng 0,6 phải hiện 59%, không phải 60%.
                    // unknown-photo: có nút "Gửi ảnh cho SAN học"; dlg-send-photo: hộp gửi ảnh
                    "unknown", "unknown-edge", "unknown-suggest", "unknown-photo", "dlg-send-photo" -> {
                        BackHandler { screen = "scan" }
                        UnknownScreen(
                            when (screen) {
                                "unknown-edge" -> PreviewUnknown.copy(confidence = 0.596f)
                                "unknown-suggest" -> PreviewUnknownSuggestions
                                else -> PreviewUnknown
                            },
                            onBack = { screen = "scan" },
                            onNotifications = {},
                            onRescan = { screen = "scan" },
                            onDish = { screen = "detail" },
                            hasNewNotification = true,
                            onSendPhoto = if (screen.endsWith("photo")) ({ screen = "dlg-send-photo" }) else null,
                        )
                        if (screen == "dlg-send-photo") com.pbl4.food.v2.ui.contribute.SendPhotoDialog(
                            com.pbl4.food.v2.ui.reviews.DraftPhoto(jpeg = ByteArray(0)), send = {}, onSent = { screen = "unknown" }, onDismiss = { screen = "unknown-photo" },
                        )
                    }
                    "detail", "detail-missing" -> {
                        BackHandler { screen = "result" }
                        // Use source content so this screen exercises the same API translation as production.
                        val content = if (screen == "detail-missing") PreviewDetailMissing else PreviewDetailVi
                        val language = currentAppLanguage().substringBefore('-')
                        FoodDetailScreen(
                            content.copy(isSaved = saved, requestedLang = ContentLang.entries.firstOrNull { it.code == language }),
                            onBack = { screen = "result" },
                            onToggleSave = { saved = !saved },
                            onSelectLang = { AppLanguage.set(this@DebugScreensActivity, it.code) },
                            onFindStores = { screen = "stores-noloc" },
                            onSelectTab = {},
                            hasNewNotification = true,
                            onReviews = { screen = "reviews-food" },
                        )
                    }
                    // màn Đánh giá (27/11): quán có đánh giá của mình / món chưa viết / chưa có đánh giá; màn viết (sửa / mới)
                    "reviews", "reviews-food", "reviews-empty" -> {
                        BackHandler { screen = if (screen == "reviews") "store-card" else "detail" }
                        var confirm by androidx.compose.runtime.remember { mutableStateOf(false) }
                        com.pbl4.food.v2.ui.reviews.ReviewsScreen(
                            when (screen) {
                                "reviews-food" -> com.pbl4.food.v2.ui.reviews.PreviewFoodReviews
                                "reviews-empty" -> com.pbl4.food.v2.ui.reviews.ReviewsUiState("Bánh xèo bà Dưỡng")
                                else -> com.pbl4.food.v2.ui.reviews.PreviewReviews
                            }.copy(confirmDelete = confirm),
                            onBack = { screen = if (screen == "reviews") "store-card" else "detail" },
                            onWrite = { screen = if (screen == "reviews") "review-edit" else "review-write" },
                            onDelete = { confirm = false },
                            onLoadMore = {},
                            onAskDelete = { confirm = true },
                            onCancelDelete = { confirm = false },
                        )
                    }
                    "review-write", "review-edit" -> {
                        val edit = screen == "review-edit"
                        var draft by androidx.compose.runtime.remember {
                            mutableStateOf(
                                if (edit) com.pbl4.food.v2.ui.reviews.ReviewDraft(5, "Nước dùng đậm, sả thơm, giá ổn.")
                                else com.pbl4.food.v2.ui.reviews.ReviewDraft(),
                            )
                        }
                        val back = { screen = if (edit) "reviews" else "reviews-food" }
                        BackHandler(onBack = back)
                        com.pbl4.food.v2.ui.reviews.WriteReviewScreen(
                            name = if (edit) "Bún bò mụ Rơi" else "Bún bò Huế",
                            sticker = if (edit) null else "bun_bo_hue",
                            draft = draft, editing = edit, sending = false, errorRes = null,
                            onBack = back,
                            onScore = { draft = draft.copy(score = it) },
                            onComment = { draft = draft.copy(comment = it) },
                            onAddPhotos = {},
                            onRemovePhoto = { i -> draft = draft.copy(photos = draft.photos.filterIndexed { j, _ -> j != i }) },
                            onSubmit = back,
                        )
                    }
                    // Trang 8: dữ liệu giả, nút lọc chỉ đổi nút sáng (không sắp xếp lại)
                    "stores", "stores-noloc" -> {
                        BackHandler { screen = "detail" }
                        val base = if (screen == "stores-noloc") PreviewStoresNoLocation else PreviewStores
                        NearbyStoresScreen(
                            base.copy(filter = storeFilter ?: base.filter),
                            onBack = { screen = "detail" },
                            onNotifications = {},
                            onFilter = { storeFilter = it },
                            onStore = { screen = "store-card" },
                            onSelectTab = { if (it == BumpTab.Home) screen = "home" },
                            hasNewNotification = true,
                        )
                    }
                    // Trang 9: tim / ruy băng chỉ đổi icon tại chỗ; bấm sticker món -> Trang 6
                    // 4b: Sửa hồ sơ + hộp Xoá tài khoản
                    "profile-edit", "dlg-delete-account" -> {
                        com.pbl4.food.v2.ui.profile.ProfileEditScreen(
                            com.pbl4.food.v2.ui.profile.PreviewProfileEdit, onBack = { screen = "profile" }, onName = {}, onPhone = {},
                            onPickAvatar = {}, onSave = {}, onDelete = { screen = "dlg-delete-account" },
                        )
                        if (screen == "dlg-delete-account") com.pbl4.food.v2.ui.profile.DeleteAccountDialog(false, onConfirm = {}, onDismiss = { screen = "profile-edit" })
                    }
                    // 4a: Trang 5 có link "Không phải món này?" + hộp chọn 3 món đoán tiếp theo
                    "wrong-dish", "wrong-dish-link" -> {
                        var pick by androidx.compose.runtime.remember { mutableStateOf<Long?>(2L) }
                        var name by androidx.compose.runtime.remember { mutableStateOf("") }
                        val st = com.pbl4.food.v2.ui.result.ResultUiState(
                            1, listOf(
                                com.pbl4.food.v2.ui.components.Candidate("Bún bò Huế", 0.87f, 1), com.pbl4.food.v2.ui.components.Candidate("Bún mắm", 0.07f, 2),
                                com.pbl4.food.v2.ui.components.Candidate("Bún riêu", 0.03f, 3), com.pbl4.food.v2.ui.components.Candidate("Phở", 0.02f, 4),
                                com.pbl4.food.v2.ui.components.Candidate("Mì Quảng", 0.01f, 5),
                            ),
                        )
                        com.pbl4.food.v2.ui.result.ResultScreen(st, onBack = {}, onDetails = {}, onShowStores = {}, onNotifications = {}, onSelectTab = debugTab, onWrongDish = { screen = "wrong-dish" })
                        if (screen == "wrong-dish") com.pbl4.food.v2.ui.result.WrongDishDialog(
                            st.results.drop(1).take(3), pick, sending = false, errorRes = null,
                            onSelect = { pick = it }, onSubmit = { screen = "wrong-dish-link" }, onDismiss = { screen = "wrong-dish-link" },
                            askName = pick == com.pbl4.food.v2.ui.app.WrongDishViewModel.NONE_OF_THESE, name = name, onName = { name = it },
                        )
                    }
                    "store-card", "store-card-long", "store-card-soldout" -> {
                        BackHandler { screen = "stores" }
                        val base = when (screen) {
                            "store-card-long" -> PreviewStoreCardLong
                            // 4d: món giữa hết mọi size -> sticker mờ + "Tạm hết"
                            "store-card-soldout" -> PreviewStoreCard.copy(dishes = PreviewStoreCard.dishes.mapIndexed { i, d -> d.copy(available = i != 1) })
                            else -> PreviewStoreCard
                        }
                        StoreCardScreen(
                            base.copy(isFavorite = favorite || base.isFavorite, isCollected = collected || base.isCollected),
                            onBack = { screen = "stores" },
                            onToggleFavorite = { favorite = !favorite },
                            onDirections = {},
                            onToggleCollect = { collected = !collected },
                            onDish = { screen = "detail" },
                            onReviews = { screen = "reviews" },
                        )
                    }
                    "regions" -> {
                        BackHandler { screen = "home" }
                        RegionsScreen(
                            previewRegionsFor(region),
                            onMenu = {},
                            onNotifications = {},
                            onRegion = { region = it },
                            onDish = { screen = "detail" },
                            onSelectTab = { if (it == BumpTab.Home) screen = "home" },
                            hasNewNotification = true,
                        )
                    }
                    "welcome" -> WelcomeScreen(languageSelection(), onChoose = { AppLanguage.set(this@DebugScreensActivity, it); screen = "login" })
                    "login" -> LoginScreen(LoginUiState(), "http://192.168.1.19:8080", { _, _ -> }, onBack = { screen = "welcome" }, onRegister = { screen = "register" }, onForgot = { screen = "forgot" })
                    "register" -> {
                        BackHandler { screen = "login" }
                        RegisterScreen(false, null, onBack = { screen = "login" }, onRegister = { _, _, _ -> screen = "otp" }, onGoogle = {}, onLogin = { screen = "login" }, onPrivacy = {})
                    }
                    "otp" -> {
                        BackHandler { screen = "register" }
                        OtpScreen("minhanh@gmail.com", false, null, 45, onBack = { screen = "register" }, onSubmit = {}, onResend = {})
                    }
                    "otp-reset" -> OtpScreen("minhanh@gmail.com", false, null, 45, onBack = { screen = "forgot" }, onSubmit = {}, onResend = {}, noteRes = com.pbl4.food.v2.R.string.otp_reset_note)
                    "store-form" -> com.pbl4.food.v2.ui.seller.StoreFormRoute(edit = false, onBack = { screen = "home" }, onSaved = { screen = "home" })
                    "settings" -> SettingsScreen(PreviewSettings.copy(language = languageSelection()), onBack = { screen = "profile" }, onLanguage = { screen = "dlg-language" }, onRotateKey = {}, onChangeEmail = { screen = "otp" }, onChangePassword = {}, onLogout = {}, onPrivacy = {}, onSelectTab = debugTab)
                    "search" -> SearchScreen(PreviewSearch, onBack = { screen = "home" }, onQuery = {}, onToggleFoods = {}, onToggleStores = {}, onFood = { screen = "detail" }, onStore = { screen = "store-card" }, onScanQr = { screen = "qr" }, onSelectTab = debugTab)
                    "qr" -> QrScreen(QrUiState(resultName = "Bún bò mụ Rơi"), onBack = { screen = "search" }, onScan = {}, onOpenResult = { screen = "store-card" })
                    "profile" -> ProfileScreen(
                        PreviewProfile.copy(tab = profileTab), onMenu = { screen = "settings" }, onSettings = { screen = "settings" }, onTab = { profileTab = it },
                        onPost = { screen = "post" }, onFood = { screen = "detail" }, onStore = { screen = "store-card" }, onScan = {}, onSelectTab = debugTab,
                        onEditProfile = { screen = "profile-edit" },
                    )
                    "community" -> CommunityScreen(PreviewFeed, false, null, onMenu = { screen = "settings" }, onCreate = {}, onOpen = { screen = "post" }, onReact = { _, _ -> }, onSelectTab = debugTab)
                    "post" -> {
                        BackHandler { screen = "community" }
                        PostDetailScreen(PreviewFeed[0], PreviewComments, false, null, onBack = { screen = "community" }, onReact = {}, onSend = { _, _ -> })
                    }
                    // A4: bài + bình luận của mình -> nút ⋯ Sửa / Xoá (bấm thử menu, hộp sửa nhiều dòng, hộp "Xoá bài?")
                    "post-mine" -> {
                        BackHandler { screen = "community" }
                        PostDetailScreen(PreviewFeed[1], PreviewComments, false, null, onBack = { screen = "community" }, onReact = {}, onSend = { _, _ -> }, onEditCaption = {}, onDeletePost = { screen = "community" })
                    }
                    // ---------- 15 màn thêm (bump-man-thieu-1..5) ----------
                    "notifications" -> NotificationsScreen(PreviewNotifications, onMenu = { screen = "menu" }, onOpen = {}, onSelectTab = debugTab)
                    "suggest" -> com.pbl4.food.v2.ui.suggest.FoodSuggestPreviewScreen()
                    "contribute" -> com.pbl4.food.v2.ui.contribute.ContributePreviewScreen(onBack = { screen = "notifications" })
                    "menu" -> {
                        HomeScreen(PreviewHome, onMenu = {}, onNotifications = {}, onSearch = {}, onPin = {}, onCart = {}, onStore = {}, onSelectTab = debugTab, hasNewNotification = true)
                        MenuDrawer(open = true, selected = MenuItem.Map, onPick = { screen = "home" }, onDismiss = { screen = "home" })
                    }
                    "compose" -> CreatePostScreen(null, false, onBack = { screen = "community" }, onPost = {}, foodName = "Bún bò Huế", foodLabel = "bun_bo_hue", storeName = "Bún bò mụ Rơi")
                    "profile-footprints", "profile-saved", "profile-reposts" -> ProfileScreen(
                        PreviewProfile.copy(tab = when (screen) { "profile-footprints" -> ProfileTab.Footprints; "profile-saved" -> ProfileTab.Saved; else -> ProfileTab.Reposts }),
                        onMenu = { screen = "menu" }, onSettings = { screen = "settings" }, onTab = { profileTab = it; screen = "profile" },
                        onPost = {}, onFood = { screen = "detail" }, onStore = { screen = "store-card" }, onScan = {}, onSelectTab = debugTab,
                    )
                    "search-none" -> SearchScreen(SearchUiState("phở cuốn chiên", searched = true), onBack = { screen = "home" }, onQuery = {}, onToggleFoods = {}, onToggleStores = {}, onFood = {}, onStore = {}, onScanQr = {}, onSelectTab = debugTab)
                    // 4d: ô tìm trống + chip "Gần đây"
                    "search-recent" -> SearchScreen(SearchUiState("", recent = listOf("bún bò", "phở", "mì quảng", "bánh xèo", "cao lầu")), onBack = { screen = "home" }, onQuery = {}, onToggleFoods = {}, onToggleStores = {}, onFood = {}, onStore = {}, onScanQr = {}, onSelectTab = debugTab)
                    "forgot" -> ForgotPasswordScreen(false, null, onBack = { screen = "login" }, onSend = { screen = "reset" })
                    "reset" -> com.pbl4.food.v2.ui.auth.ResetPasswordScreen("minhanh@gmail.com", false, null, onBack = { screen = "forgot" }, onSave = { _, _ -> screen = "login" })
                    "login-error" -> LoginScreen(
                        LoginUiState(busy = true, errorRes = com.pbl4.food.v2.R.string.error_invalid_login), "", { _, _ -> },
                        onBack = { screen = "welcome" }, onRegister = { screen = "register" }, initialEmail = "minhanh@gmail.com", initialPassword = "minhanh123",
                    )
                    "along" -> com.pbl4.food.v2.ui.along.AlongPreviewScreen()
                    "along-ask" -> com.pbl4.food.v2.ui.along.AlongPreviewScreen(com.pbl4.food.v2.ui.along.PreviewAlongAsk)
                    "error" -> StatusScreen("Bản đồ", "Không kết nối được", onMenu = { screen = "menu" }, onRetry = {}, selectedTab = BumpTab.Explore, onSelectTab = debugTab)
                    "loading" -> StatusScreen("Bản đồ", null, loading = true, onMenu = {}, selectedTab = BumpTab.Explore, onSelectTab = debugTab)
                    "dlg-language", "dlg-email", "dlg-password", "dlg-rotate", "dlg-key", "dlg-logout" -> {
                        SettingsScreen(PreviewSettings.copy(language = languageSelection()), onBack = {}, onLanguage = {}, onRotateKey = {}, onChangeEmail = {}, onChangePassword = {}, onLogout = {}, onPrivacy = {}, onSelectTab = debugTab)
                        val close = { screen = "settings" }
                        when (screen) {
                            "dlg-language" -> LanguageDialog(languageSelection(), onPick = { AppLanguage.set(this@DebugScreensActivity, it); close() }, onDismiss = close)
                            "dlg-email" -> NewEmailDialog(false, null, onSend = { close() }, onDismiss = close)
                            "dlg-password" -> ChangePasswordDialog(false, null, onSave = { _, _ -> close() }, onDismiss = close)
                            "dlg-rotate" -> RotateKeyDialog(onConfirm = { screen = "dlg-key" }, onDismiss = close)
                            "dlg-key" -> NewKeyDialog("k3J9xP-7QmT2-a8Lw0-Zr4Vb", onCopy = {}, onDismiss = close)
                            else -> LogoutDialog(onLogout = close, onLogoutAll = close, onDismiss = close)
                        }
                    }
                    "community-empty" -> CommunityScreen(emptyList(), false, null, onMenu = { screen = "menu" }, onCreate = { screen = "compose" }, onOpen = {}, onReact = { _, _ -> }, onSelectTab = debugTab)
                    // ---------- phần 2: quét bằng điện thoại, check-in (dữ liệu giả) ----------
                    "phone-scan", "phone-scan-fail" -> {
                        (com.pbl4.food.v2.data.AppGraph.scanSessions as? com.pbl4.food.v2.data.FakeScanSessionRepo)?.forceScenario =
                            if (screen == "phone-scan") com.pbl4.food.v2.data.FakeScanSessionRepo.Scenario.Confirm
                            else com.pbl4.food.v2.data.FakeScanSessionRepo.Scenario.NotRecognized
                        com.pbl4.food.v2.ui.phonescan.PhoneScanRoute(
                            onBack = { screen = "home" }, onTab = debugTab, onUseKiosk = { screen = "scan" },
                            onResult = { screen = "result" }, onNotRecognized = { _, _ -> screen = "unknown" }, onMessage = {},
                        )
                    }
                    "phone-mid", "phone-ask", "phone-ask-many" -> {
                        com.pbl4.food.v2.ui.phonescan.PhoneScanScreen(
                            com.pbl4.food.v2.ui.phonescan.PhoneScanUiState(
                                status = if (screen == "phone-mid") com.pbl4.food.v2.data.SessionStatus.Scanning else com.pbl4.food.v2.data.SessionStatus.Confirmed,
                                streak = if (screen == "phone-mid") 3 else 5, topName = "Mì Quảng", topConfidence = if (screen == "phone-mid") 0.86f else 0.93f, secondsLeft = 6,
                            ),
                            onBack = { screen = "home" }, onUseKiosk = { screen = "scan" }, onToggle = {}, showCamera = false,
                        )
                        // dữ liệu như mockup bump-man-moi-1 (màn 2: bún bò, 1 quán; màn 3: 3 quán)
                        if (screen != "phone-mid") com.pbl4.food.v2.ui.checkin.StoreAskDialog(
                            if (screen == "phone-ask") listOf(com.pbl4.food.v2.data.NearbyStoreHit(12, "Bún bò mụ Rơi", 35))
                            else listOf(
                                com.pbl4.food.v2.data.NearbyStoreHit(12, "Bún bò mụ Rơi", 35),
                                com.pbl4.food.v2.data.NearbyStoreHit(14, "Bún bò O Xuân", 60),
                                com.pbl4.food.v2.data.NearbyStoreHit(13, "Quán Huế Xưa", 90),
                            ),
                            "Bún bò Huế",
                            onPick = { screen = "checkin-moment" }, onDismiss = { screen = "result" },
                        )
                    }
                    "dlg-price" -> com.pbl4.food.v2.ui.seller.PriceDialog(
                        item = com.pbl4.food.v2.data.OwnMenuItem(1, "Phở", "L", "39000", true),
                        sizeNames = com.pbl4.food.v2.ui.i18n.menuSizeNames(mapOf("L" to "Lớn")), busy = false,
                        onSave = { _, _ -> screen = "home" }, onDismiss = { screen = "home" },
                    )
                    // Quán của tôi: yêu cầu nhận quán chờ duyệt (+ hộp hỏi huỷ) / bị admin từ chối (có lý do)
                    "claim-pending", "claim-cancel", "claim-rejected" -> com.pbl4.food.v2.ui.seller.MyStoreClaimPreview(
                        com.pbl4.food.v2.data.StoreClaim(
                            12, "Bún bò mụ Rơi", rejected = screen == "claim-rejected",
                            rejectReason = "Ảnh giấy phép bị mờ, không đọc được tên chủ quán.",
                        ),
                        askCancel = screen == "claim-cancel",
                    )
                    "checkin-moment" -> com.pbl4.food.v2.ui.checkin.CheckinMoment("Bún bò mụ Rơi", onDone = { screen = "store-card" }, autoCloseMs = 0)
                    "camera-denied" -> com.pbl4.food.v2.ui.phonescan.CameraDenied(onBack = { screen = "home" }, onTab = debugTab, onRetry = {}, onUseKiosk = { screen = "kiosk-qr" })
                    // mockup bump-man-moi-2: "Đã check-in rồi" (Trang 9 + dấu ĐÃ ĐẾN + thông báo), "Quá xa quán", "Xin quyền vị trí"
                    "qr-checkin" -> StoreCardScreen(
                        PreviewStoreCard.copy(visited = true, notice = com.pbl4.food.v2.ui.i18n.stringResource(com.pbl4.food.v2.R.string.checkin_already)),
                        onBack = { screen = "stores" }, onToggleFavorite = {}, onDirections = {}, onToggleCollect = {}, onDish = { screen = "detail" },
                    )
                    "qr-far" -> com.pbl4.food.v2.ui.checkin.TooFarScreen(1200, onBack = { screen = "qr" }, onDirections = {}, onLater = { screen = "qr" })
                    "location-ask" -> com.pbl4.food.v2.ui.checkin.LocationAskScreen(onAllow = { screen = "qr" }, onLater = { screen = "qr" })
                    "qr-moment" -> com.pbl4.food.v2.ui.checkin.CheckinMoment("Bún bò mụ Rơi", onDone = { screen = "store-card" })
                    // QR thật (máy quét Google + QrViewModel + FakeCheckinRepo), không cần đăng nhập/server: quét san://store/12?t=k3J9xP
                    "qr-live" -> com.pbl4.food.v2.ui.app.QrRoute(
                        onBack = { screen = "search" }, onStore = { _, already -> screen = if (already) "qr-checkin" else "store-card" }, onScanResult = { screen = "result" },
                    )
                    // màn "Máy quét" (19/11): quét QR trên màn kiosk; bản -error = mã đã có người nhận
                    "kiosk-qr", "kiosk-qr-error" -> QrScreen(
                        QrUiState(errorRes = if (screen == "kiosk-qr-error") com.pbl4.food.v2.R.string.error_claim_taken else null),
                        onBack = { screen = "camera-denied" }, onScan = {}, onOpenResult = {},
                        title = androidx.compose.ui.res.stringResource(com.pbl4.food.v2.R.string.kiosk_claim_title),
                        cardLabel = androidx.compose.ui.res.stringResource(com.pbl4.food.v2.R.string.kiosk_claim_card),
                        hint = androidx.compose.ui.res.stringResource(com.pbl4.food.v2.R.string.kiosk_claim_hint),
                    )
                    else -> ResultScreen(
                        PreviewResult,
                        onBack = {},
                        onDetails = { screen = "detail" },
                        onShowStores = {},
                        onNotifications = {},
                        onSelectTab = {},
                        hasNewNotification = true,
                    )
                } }
            }
        }
    }
}
