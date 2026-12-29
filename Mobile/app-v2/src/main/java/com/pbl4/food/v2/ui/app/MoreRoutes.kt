package com.pbl4.food.v2.ui.app

import com.pbl4.food.v2.ui.settings.RotateKeyDialog
import com.pbl4.food.v2.ui.settings.LogoutDialog
import com.pbl4.food.v2.ui.settings.ChangePasswordDialog
import com.pbl4.food.v2.ui.community.CreatePostScreen
import android.content.ClipData
import android.content.Context
import androidx.compose.ui.platform.ClipEntry
import androidx.compose.ui.platform.LocalClipboard
import android.graphics.Bitmap
import androidx.core.graphics.scale
import android.graphics.BitmapFactory
import android.graphics.Matrix
import android.media.ExifInterface
import android.net.Uri
import androidx.activity.compose.BackHandler
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.PickVisualMediaRequest
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.Image
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalFocusManager
import com.pbl4.food.v2.ui.i18n.stringResource
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import com.google.mlkit.vision.barcode.common.Barcode
import com.google.mlkit.vision.codescanner.GmsBarcodeScannerOptions
import com.google.mlkit.vision.codescanner.GmsBarcodeScanning
import com.pbl4.food.v2.R
import com.pbl4.food.v2.data.AppGraph
import com.pbl4.food.v2.data.AppLanguage
import com.pbl4.food.v2.ui.i18n.languageSelection
import com.pbl4.food.v2.ui.i18n.localizedToast
import com.pbl4.food.v2.data.FoodRegions
import com.pbl4.food.v2.data.Scan
import com.pbl4.food.v2.ui.auth.GoogleSignIn
import com.pbl4.food.v2.ui.auth.OtpScreen
import com.pbl4.food.v2.ui.auth.RegisterScreen
import com.pbl4.food.v2.ui.auth.RoleChoiceScreen
import com.pbl4.food.v2.ui.auth.RegisterViewModel
import com.pbl4.food.v2.ui.auth.AccountDeleteViewModel
import com.pbl4.food.v2.ui.auth.AccountOtpViewModel
import com.pbl4.food.v2.ui.auth.EmailChangeViewModel
import com.pbl4.food.v2.ui.auth.ForgotPasswordScreen
import com.pbl4.food.v2.ui.auth.ForgotPasswordViewModel
import com.pbl4.food.v2.ui.auth.PasswordChangeViewModel
import com.pbl4.food.v2.ui.auth.PhoneChangeViewModel
import com.pbl4.food.v2.ui.auth.ResetPasswordScreen
import com.pbl4.food.v2.ui.auth.WelcomeScreen
import com.pbl4.food.v2.ui.common.StatusScreen
import com.pbl4.food.v2.ui.community.CommentItem
import com.pbl4.food.v2.ui.community.CommunityScreen
import com.pbl4.food.v2.ui.community.PostDetailScreen
import com.pbl4.food.v2.ui.components.BumpDialog
import com.pbl4.food.v2.ui.components.BumpTab
import com.pbl4.food.v2.ui.components.BumpTextField
import com.pbl4.food.v2.ui.login.LoginScreen
import com.pbl4.food.v2.ui.login.LoginViewModel
import com.pbl4.food.v2.ui.profile.ProfilePost
import com.pbl4.food.v2.ui.profile.ProfileScreen
import com.pbl4.food.v2.ui.profile.ProfileUiState
import com.pbl4.food.v2.ui.profile.SavedItem
import com.pbl4.food.v2.ui.qr.QrScreen
import com.pbl4.food.v2.ui.qr.QrTarget
import com.pbl4.food.v2.ui.qr.parseQr
import android.Manifest
import com.pbl4.food.v2.ui.regions.RegionsScreen
import com.pbl4.food.v2.ui.search.SearchFood
import com.pbl4.food.v2.ui.search.SearchScreen
import com.pbl4.food.v2.ui.search.SearchStore
import com.pbl4.food.v2.ui.search.SearchUiState
import com.pbl4.food.v2.ui.settings.LanguageDialog
import com.pbl4.food.v2.ui.settings.NewEmailDialog
import com.pbl4.food.v2.ui.settings.NewKeyDialog
import com.pbl4.food.v2.ui.settings.SettingsCamera
import com.pbl4.food.v2.ui.settings.SettingsScreen
import com.pbl4.food.v2.ui.settings.SettingsUiState
import com.pbl4.food.v2.ui.stores.roundMeters
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.io.ByteArrayOutputStream

/** Báo ngắn bằng Toast (chưa có mockup thanh thông báo): tính năng chưa có, lỗi phụ. */
internal fun toast(context: Context, res: Int) = localizedToast(context, res)

// ======================= chưa đăng nhập: Trang 13 -> 14 <-> 18 -> 19 =======================

/**
 * Luồng chưa đăng nhập. Màn chào chỉ hiện lần đầu (AppSettings.welcomeDone); bấm ← ở Đăng nhập thì xem lại màn chào.
 * Đăng ký: Trang 18 gửi mã -> Trang 19 nhập mã -> server trả token -> session đổi, app vào thẳng.
 */
@Composable
fun SignedOutRoot() {
    val context = LocalContext.current
    var googleRequested by remember { mutableStateOf(false) }
    var showWelcome by rememberSaveable { mutableStateOf(!AppGraph.settings.welcomeDone) }
    var screen by rememberSaveable { mutableStateOf("login") }
    var loginEmail by rememberSaveable { mutableStateOf("") } // đặt lại mật khẩu xong: điền sẵn email ở Đăng nhập
    var role by rememberSaveable { mutableStateOf<String?>(null) } // Đăng ký: chọn khách hàng / chủ quán trước form
    if (showWelcome) {
        WelcomeScreen(languageSelection(), onChoose = { code ->
            AppGraph.settings.welcomeDone = true
            showWelcome = false
            AppLanguage.set(context, code)
        })
        return
    }
    LocalNetworkPermission() // Android 17+: xin sau màn chào (đăng nhập cũng cần mạng nội bộ khi server ở IP LAN)
    if (googleRequested) {
        GoogleSignIn(role = role.takeIf { screen == "register" }, onDismiss = { googleRequested = false })
    }
    when (screen) {
        "register" -> {
            val vm: RegisterViewModel = viewModel()
            // ViewModel sống theo Activity: đăng ký xong -> đăng xuất -> "Đăng ký" lại từng hiện màn OTP của email cũ
            remember { if (vm.state.value.done) vm.backToForm(); true }
            val state by vm.state.collectAsStateWithLifecycle()
            val otpEmail = state.otpEmail
            val chosen = role
            val toLogin = { role = null; screen = "login" }
            when {
                otpEmail != null -> {
                    BackHandler { vm.backToForm() }
                    OtpScreen(otpEmail, state.busy, state.errorRes, state.secondsLeft, onBack = vm::backToForm, onSubmit = vm::submit, onResend = vm::resend)
                }
                chosen == null -> {
                    BackHandler(onBack = toLogin)
                    RoleChoiceScreen(onBack = toLogin, onPick = { seller -> role = if (seller) "seller" else "user" })
                }
                else -> {
                    BackHandler { role = null }
                    RegisterScreen(
                        state.busy, state.errorRes,
                        onBack = { role = null },
                        onRegister = { name, email, password -> vm.start(name, email, password, chosen) },
                        onGoogle = { if (!state.busy) googleRequested = true },
                        onLogin = toLogin,
                        onPrivacy = { openPrivacy(context) },
                    )
                }
            }
        }
        "forgot" -> {
            val vm: ForgotPasswordViewModel = viewModel()
            val state by vm.state.collectAsStateWithLifecycle()
            val otpEmail = state.otpEmail
            when {
                otpEmail != null && state.done -> {
                    BackHandler { vm.backToForm() }
                    ResetPasswordScreen(otpEmail, state.busy, state.errorRes, onBack = vm::backToForm, onSave = { pw, repeat ->
                        vm.reset(pw, repeat) { email ->
                            toast(context, R.string.reset_done)
                            loginEmail = email
                            screen = "login"
                        }
                    })
                }
                otpEmail != null -> {
                    BackHandler { vm.backToForm() }
                    OtpScreen(otpEmail, state.busy, state.errorRes, state.secondsLeft, onBack = vm::backToForm, onSubmit = vm::submit, onResend = vm::resend, noteRes = R.string.otp_reset_note)
                }
                else -> {
                    val leave = { vm.backToForm(); screen = "login" }
                    BackHandler(onBack = leave)
                    ForgotPasswordScreen(state.busy, state.errorRes, onBack = leave, onSend = vm::start)
                }
            }
        }
        else -> {
            val vm: LoginViewModel = viewModel()
            val state by vm.state.collectAsStateWithLifecycle()
            LoginScreen(
                state, AppGraph.apiUrl, vm::login,
                onBack = { showWelcome = true },
                onRegister = { screen = "register" },
                onGoogle = { if (!state.busy) googleRequested = true },
                onForgot = { screen = "forgot" },
                onPrivacy = { openPrivacy(context) },
                initialEmail = loginEmail,
            )
        }
    }
}

// ======================= Trang 10 Ba miền =======================

@Composable
fun RegionsRoute(onMenu: () -> Unit, onTab: (BumpTab) -> Unit, onDish: (Long) -> Unit) {
    val vm: RegionsViewModel = viewModel()
    LaunchedEffect(Unit) { vm.load() }
    val state by vm.state.collectAsStateWithLifecycle()
    val title = stringResource(R.string.regions_title)
    when {
        state.loading -> StatusScreen(title, null, loading = true, selectedTab = BumpTab.Explore, onSelectTab = onTab)
        state.errorRes != null && state.foods.isEmpty() ->
            StatusScreen(title, stringResource(state.errorRes!!), onRetry = vm::load, selectedTab = BumpTab.Explore, onSelectTab = onTab)
        else -> {
            val ui = remember(state) { buildRegions(state.region, state.foods, state.tried) }
            RegionsScreen(ui, onMenu = onMenu, onNotifications = { onTab(BumpTab.Notifications) }, onRegion = vm::setRegion, onDish = { d -> d.foodId?.let(onDish) }, onSelectTab = onTab)
        }
    }
}

// ======================= Trang 11 Hồ sơ =======================

@Composable
fun ProfileRoute(
    onMenu: () -> Unit,
    onSettings: () -> Unit,
    onTab: (BumpTab) -> Unit,
    onPost: (String) -> Unit,
    onFood: (Long) -> Unit,
    onStore: (Long) -> Unit,
    onEditProfile: () -> Unit = {},
) {
    val vm: ProfileViewModel = viewModel()
    LaunchedEffect(Unit) { vm.load() }
    val s by vm.state.collectAsStateWithLifecycle()
    val title = stringResource(R.string.profile_title)
    val me = s.me
    when {
        me == null && s.loading -> StatusScreen(title, null, loading = true, selectedTab = BumpTab.Profile, onSelectTab = onTab)
        me == null -> StatusScreen(title, s.errorRes?.let { stringResource(it) }, onRetry = vm::load, selectedTab = BumpTab.Profile, onSelectTab = onTab)
        else -> {
            val ui = remember(s) {
                ProfileUiState(
                    name = me.username,
                    avatarUrl = me.avatarUrl,
                    triedCount = s.tried.count { FoodRegions.regionOf(it) != null },
                    favoriteStores = s.favoriteStores.size,
                    postCount = s.posts.size,
                    tab = s.tab,
                    posts = s.posts.map { ProfilePost(it.id, it.images.firstOrNull(), it.reactions) },
                    book = buildBook(s.foods, s.tried),
                    postcards = buildPostcards(s.checkins, s.scans, s.foods),
                    scans = s.scans.take(50).map { it.toItem(s.foods) },
                    saved = s.favoriteFoods.map { SavedItem(it.id, it.name, false, lang = it.lang) } + s.favoriteStores.map { SavedItem(it.id, it.name, true) },
                    footprints = buildFootprints(s.checkins),
                )
            }
            ProfileScreen(
                ui, onMenu = onMenu, onSettings = onSettings, onTab = vm::setTab,
                onPost = { onPost(it.id) }, onFood = onFood, onStore = onStore,
                onScan = { it.foodId?.let(onFood) }, onSelectTab = onTab, onEditProfile = onEditProfile,
            )
        }
    }
}

// ======================= Trang 12 Cộng đồng =======================

@Composable
fun CommunityRoute(onMenu: () -> Unit, onTab: (BumpTab) -> Unit, onOpen: (String) -> Unit) {
    val vm: CommunityViewModel = viewModel() // đọc bảng tin khi vào từ tab / menu: resetTo trong BumpAppRoot
    val s by vm.state.collectAsStateWithLifecycle()
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    var picked by remember { mutableStateOf<ByteArray?>(null) }
    val pick = rememberLauncherForActivityResult(ActivityResultContracts.PickVisualMedia()) { uri ->
        if (uri != null) scope.launch { picked = readJpeg(context, uri) }
    }
    // Viết bài: ảnh vừa chọn -> màn "Viết bài" (mockup bump-man-thieu-1), thay hộp thoại tự suy cũ
    picked?.let { jpeg ->
        val bitmap = remember(jpeg) { BitmapFactory.decodeByteArray(jpeg, 0, jpeg.size)?.asImageBitmap() }
        BackHandler { picked = null }
        CreatePostScreen(
            photo = bitmap,
            posting = s.posting,
            onBack = { picked = null },
            onPost = { caption -> vm.create(jpeg, caption) { err -> if (err == null) picked = null else toast(context, err) } },
        )
        return
    }
    CommunityScreen(
        s.posts.map { it.toFeed(s.myId) }, s.loading, s.errorRes,
        onMenu = onMenu,
        onCreate = { pick.launch(PickVisualMediaRequest(ActivityResultContracts.PickVisualMedia.ImageOnly)) },
        onOpen = { onOpen(it.id) },
        onReact = { post, r -> vm.react(post.id, r) { toast(context, it) } },
        onSelectTab = onTab,
        hasMore = s.hasMore, loadingMore = s.loadingMore, onLoadMore = vm::loadMore, onRetry = vm::load,
        onEditPost = { post, text -> vm.editCaption(post.id, text) { toast(context, it) } },
        onDeletePost = { post -> vm.deletePost(post.id) { err -> toast(context, err ?: R.string.post_deleted) } },
    )
}

// ======================= 4b Sửa hồ sơ (mockup bump-man-g-1 / g-2) =======================

@Composable
fun ProfileEditRoute(onBack: () -> Unit, onMyStore: () -> Unit = {}) {
    val vm: ProfileEditViewModel = viewModel()
    LaunchedEffect(Unit) { vm.load() }
    val s by vm.state.collectAsStateWithLifecycle()
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    var asking by rememberSaveable { mutableStateOf(false) }
    val pick = rememberLauncherForActivityResult(ActivityResultContracts.PickVisualMedia()) { uri ->
        if (uri != null) scope.launch { readJpeg(context, uri, maxSide = 1024)?.let(vm::uploadAvatar) }
    }
    // SĐT: chạm ô SĐT (đang khoá) -> mã tới email hiện tại -> Trang 19 -> đúng mã thì mở ô, Lưu gửi kèm mã
    val phoneVm: PhoneChangeViewModel = viewModel()
    val phone by phoneVm.state.collectAsStateWithLifecycle()
    var entered by rememberSaveable { mutableStateOf(false) }
    // xoá tài khoản: hộp xác nhận -> mã tới email hiện tại -> Trang 19 -> đúng mã thì xoá
    val deleteVm: AccountDeleteViewModel = viewModel()
    val delete by deleteVm.state.collectAsStateWithLifecycle()
    // vào màn: khoá lại ô SĐT, bỏ lần xoá dở dang (ViewModel sống theo Activity)
    LaunchedEffect(Unit) { if (!entered) { phoneVm.backToForm(); deleteVm.backToForm(); entered = true } }
    phone.otpEmail?.takeIf { !phone.done }?.let { otpEmail ->
        BackHandler { phoneVm.backToForm() }
        OtpScreen(otpEmail, phone.busy, phone.errorRes, phone.secondsLeft, onBack = phoneVm::backToForm, onSubmit = phoneVm::submit, onResend = phoneVm::resend)
        return
    }
    delete.otpEmail?.let { otpEmail ->
        val cancel = { asking = false; deleteVm.backToForm() }
        BackHandler(onBack = cancel)
        OtpScreen(
            otpEmail, delete.busy, delete.errorRes, delete.secondsLeft, onBack = cancel,
            // xoá xong phiên mất -> app tự về màn chào (BumpAppRoot thấy session = null)
            onSubmit = { otp -> deleteVm.submit(otp) { deleteVm.backToForm(); toast(context, R.string.account_deleted) } },
            onResend = deleteVm::resend,
        )
        return
    }
    // gửi mã lỗi (vd chờ 1 phút)
    LaunchedEffect(phone.errorRes) { if (phone.otpEmail == null) phone.errorRes?.let { toast(context, it) } }
    LaunchedEffect(delete.errorRes) { delete.errorRes?.let { asking = false; toast(context, it) } }
    LaunchedEffect(s.messageRes) {
        val res = s.messageRes ?: return@LaunchedEffect
        toast(context, res)
        vm.consumeMessage()
        if (res == R.string.profile_saved) onBack()
    }
    LaunchedEffect(s.errorRes) { s.errorRes?.let { toast(context, it) } }
    val title = stringResource(R.string.profile_edit_title)
    val focus = LocalFocusManager.current
    if (s.loading || s.loadFailed) {
        StatusScreen(title, s.errorRes?.let { stringResource(it) }, loading = s.loading, onBack = onBack, onRetry = vm::load)
        return
    }
    BackHandler(enabled = asking) { asking = false }
    // vai trò: khách hàng -> "Trở thành chủ quán" (hỏi lại 1 lần); chủ quán -> "Quán của tôi"
    val session by AppGraph.auth.session.collectAsStateWithLifecycle()
    val isSeller = remember(session) { AppGraph.auth.currentRole() == "seller" }
    var becoming by rememberSaveable { mutableStateOf(false) }
    var becomeBusy by remember { mutableStateOf(false) }
    if (becoming) {
        com.pbl4.food.v2.ui.components.BumpDialog(
            title = stringResource(R.string.seller_become_title),
            onDismiss = { becoming = false },
            confirmText = stringResource(R.string.seller_become),
            onConfirm = {
                if (!becomeBusy) {
                    becomeBusy = true
                    scope.launch {
                        runCatching { AppGraph.auth.becomeSeller() }
                            .onSuccess { becoming = false; toast(context, R.string.seller_now); onMyStore() }
                            .onFailure { toast(context, com.pbl4.food.v2.data.ErrorMessages.of(it)) }
                        becomeBusy = false
                    }
                }
            },
            dismissText = stringResource(R.string.common_cancel),
        ) {
            Text(stringResource(R.string.seller_become_body), style = com.pbl4.food.v2.ui.components.dialogBody(), color = com.pbl4.food.v2.ui.theme.BumpTheme.colors.ink, textAlign = androidx.compose.ui.text.style.TextAlign.Center)
        }
    }
    com.pbl4.food.v2.ui.profile.ProfileEditScreen(
        com.pbl4.food.v2.ui.profile.ProfileEditUiState(s.name, s.phone, s.avatarUrl, s.saving, s.uploading, s.nameError, s.phoneError, phoneLocked = !phone.done),
        onBack = onBack,
        onName = vm::setName,
        onPhone = vm::setPhone,
        onPickAvatar = { pick.launch(PickVisualMediaRequest(ActivityResultContracts.PickVisualMedia.ImageOnly)) },
        onSave = { focus.clearFocus(); vm.save(phoneVm.otp.takeIf { phone.done }, phoneVm::backToForm) },
        // bỏ focus trước khi mở hộp: không thì đóng hộp xong ô đang nhập lấy lại focus và bàn phím tự bật lên
        onDelete = { focus.clearFocus(); asking = true },
        onUnlockPhone = { if (s.email.isNotEmpty()) phoneVm.start(s.email) },
        sellerLabel = stringResource(if (isSeller) R.string.mystore_title else R.string.seller_become),
        onSeller = { focus.clearFocus(); if (isSeller) onMyStore() else becoming = true },
    )
    if (asking) {
        com.pbl4.food.v2.ui.profile.DeleteAccountDialog(
            busy = delete.busy,
            onConfirm = { if (s.email.isNotEmpty()) deleteVm.start(s.email) },
            onDismiss = { if (!delete.busy) asking = false },
        )
    }
}

/** Góc phải xoay cho ảnh đứng đúng chiều: điện thoại hay lưu ảnh chụp dọc thành ảnh ngang + thẻ EXIF này, nén lại thì mất thẻ. */
internal fun exifDegrees(orientation: Int): Int = when (orientation) {
    ExifInterface.ORIENTATION_ROTATE_90 -> 90
    ExifInterface.ORIENTATION_ROTATE_180 -> 180
    ExifInterface.ORIENTATION_ROTATE_270 -> 270
    else -> 0
}

/** Đọc ảnh đã chọn, xoay đúng chiều, thu nhỏ cạnh dài ≤ [maxSide] px, nén JPEG 85% (ảnh điện thoại vài MB, server giới hạn 5MB). */
internal suspend fun readJpeg(context: Context, uri: Uri, maxSide: Int = 1600): ByteArray? = withContext(Dispatchers.IO) {
    runCatching {
        val bounds = BitmapFactory.Options().apply { inJustDecodeBounds = true }
        context.contentResolver.openInputStream(uri)?.use { BitmapFactory.decodeStream(it, null, bounds) }
        var sample = 1
        while (maxOf(bounds.outWidth, bounds.outHeight) / (sample * 2) >= maxSide) sample *= 2
        val bmp = context.contentResolver.openInputStream(uri)?.use {
            BitmapFactory.decodeStream(it, null, BitmapFactory.Options().apply { inSampleSize = sample })
        } ?: return@runCatching null
        val scale = maxSide.toFloat() / maxOf(bmp.width, bmp.height)
        val sized = if (scale < 1f) bmp.scale((bmp.width * scale).toInt().coerceAtLeast(1), (bmp.height * scale).toInt().coerceAtLeast(1), filter = true) else bmp
        val turn = runCatching {
            context.contentResolver.openInputStream(uri)?.use { exifDegrees(ExifInterface(it).getAttributeInt(ExifInterface.TAG_ORIENTATION, 0)) }
        }.getOrNull() ?: 0
        val upright = if (turn == 0) sized
        else Bitmap.createBitmap(sized, 0, 0, sized.width, sized.height, Matrix().apply { postRotate(turn.toFloat()) }, true)
        ByteArrayOutputStream().also { upright.compress(Bitmap.CompressFormat.JPEG, 85, it) }.toByteArray()
    }.getOrNull()
}

@Composable
fun PostDetailRoute(postId: String, onBack: () -> Unit) {
    val vm: PostDetailViewModel = viewModel(key = "post-$postId")
    val feed: CommunityViewModel = viewModel()
    LaunchedEffect(postId) { vm.load(postId, feed.state.value.posts.firstOrNull { it.id == postId }) }
    val s by vm.state.collectAsStateWithLifecycle()
    val context = LocalContext.current
    // xoá bài xong (menu ⋯ -> Xoá): bỏ khỏi bảng tin rồi quay lại; câu "Đã xoá bài." / "Đã xoá bình luận." hiện bằng toast
    LaunchedEffect(s.messageRes) { s.messageRes?.let { toast(context, it); vm.consumeMessage() } }
    LaunchedEffect(s.deleted) { if (s.deleted) { feed.remove(postId); onBack() } }
    val post = s.post
    val title = stringResource(R.string.community_title)
    if (post == null) {
        if (s.loading) StatusScreen(title, null, loading = true, onBack = onBack)
        else StatusScreen(title, s.errorRes?.let { stringResource(it) }, onBack = onBack, onRetry = { vm.load(postId, null) })
        return
    }
    PostDetailScreen(
        post.toFeed(s.myId),
        s.comments.map { CommentItem(it.id, it.author, it.avatarUrl, it.content, mine = s.myId != null && it.userId == s.myId) },
        s.sending, s.errorRes,
        onBack = onBack,
        onReact = { r -> vm.react(r) { feed.replace(it) } },
        onSend = vm::send,
        hasMoreComments = s.hasMoreComments, loadingMore = s.loadingMore, onLoadMoreComments = vm::loadMoreComments,
        onRetry = { vm.load(postId, s.post) },
        onEditCaption = if (post.userId == s.myId) { text -> vm.editCaption(text) { feed.replace(it) } } else null,
        onDeletePost = if (post.userId == s.myId) vm::deletePost else null,
        onEditComment = vm::editComment,
        onDeleteComment = vm::deleteComment,
    )
}

// ======================= Trang 15 Cài đặt (+ Trang 19 đổi email / mật khẩu) =======================

@Composable
fun SettingsRoute(onBack: () -> Unit, onTab: (BumpTab) -> Unit) {
    val vm: SettingsViewModel = viewModel()
    // đổi email / đổi mật khẩu: mã tới email HIỆN TẠI trước (Trang 19), đúng mã mới mở hộp nhập email / mật khẩu mới
    val gate: AccountOtpViewModel = viewModel()          // đổi email bước 1
    val emailVm: EmailChangeViewModel = viewModel()      // đổi email bước 2: mã tới email mới
    val passwordVm: PasswordChangeViewModel = viewModel()
    var entered by rememberSaveable { mutableStateOf(false) }
    LaunchedEffect(Unit) {
        vm.load()
        // vào màn: bỏ luồng đổi email / mật khẩu dở dang của lần trước (ViewModel sống theo Activity)
        if (!entered) { gate.backToForm(); emailVm.backToForm(); passwordVm.backToForm(); entered = true }
    }
    val s by vm.state.collectAsStateWithLifecycle()
    val current by gate.state.collectAsStateWithLifecycle()
    val email by emailVm.state.collectAsStateWithLifecycle()
    val password by passwordVm.state.collectAsStateWithLifecycle()
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    var dialog by rememberSaveable { mutableStateOf<String?>(null) }

    LaunchedEffect(s.messageRes) { s.messageRes?.let { toast(context, it); vm.showMessage(null) } }
    LaunchedEffect(email.done) {
        if (email.done) {
            toast(context, R.string.settings_email_changed)
            emailVm.backToForm()
            gate.backToForm()
            vm.load()
        }
    }
    // gửi mã bước 1 lỗi (vd vừa xin mã, chờ 1 phút): chưa có màn nào để hiện lỗi -> toast
    LaunchedEffect(current.errorRes) { if (current.otpEmail == null) current.errorRes?.let { toast(context, it) } }
    LaunchedEffect(password.errorRes) { if (password.otpEmail == null) password.errorRes?.let { toast(context, it) } }
    // Trang 19: mã tới email mới (← về hộp "Email mới", sửa email gõ nhầm)
    email.otpEmail?.let { to ->
        BackHandler { emailVm.backToForm() }
        OtpScreen(to, email.busy, email.errorRes, email.secondsLeft, onBack = emailVm::backToForm, onSubmit = emailVm::submit, onResend = emailVm::resend)
        return
    }
    // Trang 19: mã tới email hiện tại, chưa nhập đúng
    for ((otpVm, st) in listOf(gate to current, passwordVm to password)) {
        val to = st.otpEmail
        if (to != null && !st.done) {
            BackHandler { otpVm.backToForm() }
            OtpScreen(to, st.busy, st.errorRes, st.secondsLeft, onBack = otpVm::backToForm, onSubmit = otpVm::submit, onResend = otpVm::resend)
            return
        }
    }

    val language = languageSelection()
    SettingsScreen(
        SettingsUiState(
            language = language,
            camera = s.camera?.let { SettingsCamera(it.id, it.name, it.isOnline(System.currentTimeMillis()), it.isOwner) },
            email = s.me?.email.orEmpty(),
            serverUrl = if (com.pbl4.food.v2.BuildConfig.DEBUG) AppGraph.apiUrl else null,
        ),
        onBack = onBack,
        onLanguage = { dialog = "language" },
        onRotateKey = { dialog = "rotate" },
        onChangeEmail = { s.me?.email?.let(gate::start) },
        onChangePassword = { s.me?.email?.let(passwordVm::start) },
        onLogout = { dialog = "logout" },
        onPrivacy = { openPrivacy(context) },
        onSelectTab = onTab,
    )
    when (dialog) {
        "language" -> LanguageDialog(language, onPick = { code ->
            dialog = null
            AppLanguage.set(context, code)
        }, onDismiss = { dialog = null })
        "rotate" -> RotateKeyDialog(onConfirm = { dialog = null; vm.rotateKey() }, onDismiss = { dialog = null })
        "logout" -> LogoutDialog(
            onLogout = { dialog = null; scope.launch { AppGraph.auth.logout() } },
            onLogoutAll = {
                dialog = null
                scope.launch {
                    runCatching { AppGraph.auth.logoutAll() }.onFailure { toast(context, com.pbl4.food.v2.data.ErrorMessages.of(it)) }
                }
            },
            onDismiss = { dialog = null },
        )
    }
    // đã nhập đúng mã email hiện tại
    if (current.done) {
        NewEmailDialog(email.busy, email.errorRes, onSend = { emailVm.start(it, gate.otp) }, onDismiss = { emailVm.backToForm(); gate.backToForm() })
    }
    if (password.done) {
        ChangePasswordDialog(
            password.busy, password.errorRes,
            onSave = { pw, repeat -> passwordVm.save(pw, repeat) { toast(context, R.string.settings_password_changed) } },
            onDismiss = passwordVm::backToForm,
        )
    }
    val clipboard = LocalClipboard.current
    s.newKey?.let { key ->
        NewKeyDialog(
            key,
            onCopy = {
                scope.launch {
                    val clip = ClipData.newPlainText(null, key)
                    clip.description.extras = android.os.PersistableBundle().apply {
                        putBoolean("android.content.extra.IS_SENSITIVE", true)
                    }
                    clipboard.setClipEntry(ClipEntry(clip))
                    toast(context, R.string.settings_key_copied)
                }
            },
            onDismiss = vm::clearKey,
        )
    }
}

// ======================= Trang 16 Tìm kiếm =======================

@Composable
fun SearchRoute(onBack: () -> Unit, onTab: (BumpTab) -> Unit, onFood: (Long) -> Unit, onStore: (Long) -> Unit, onScanQr: () -> Unit, onSuggest: (String) -> Unit = {}) {
    val vm: SearchViewModel = viewModel()
    val context = LocalContext.current
    LaunchedEffect(Unit) { vm.locate(context); vm.loadRecent() }
    val s by vm.state.collectAsStateWithLifecycle()
    val mFormat = stringResource(R.string.stores_distance_m)
    val kmFormat = stringResource(R.string.stores_distance_km)
    SearchScreen(
        SearchUiState(
            query = s.query,
            showFoods = s.showFoods,
            showStores = s.showStores,
            foods = s.foods.map { SearchFood(it.id, it.name, it.lang) },
            stores = s.stores.map { (st, d) ->
                SearchStore(st.id, st.name, d?.let { m -> roundMeters(m)?.let { String.format(mFormat, it) } ?: String.format(kmFormat, m / 1000f) }, st.address)
            },
            loading = s.loading,
            errorRes = s.errorRes,
            searched = s.searched,
            recent = s.recent,
        ),
        onBack = onBack,
        onQuery = vm::setQuery,
        onToggleFoods = vm::toggleFoods,
        onToggleStores = vm::toggleStores,
        // bấm kết quả mới ghi từ khoá vào lịch sử (chip "Gần đây")
        onFood = { vm.remember(); onFood(it.id) },
        onStore = { vm.remember(); onStore(it.id) },
        onScanQr = onScanQr,
        onSelectTab = onTab,
        onClearRecent = vm::clearRecent,
        onSuggest = onSuggest,
    )
}

// ======================= Trang 17 Quét mã =======================

/**
 * Trang 17 + các nhánh check-in QR (spec 1.18, mockup bump-man-moi-2): lần đầu -> khoảnh khắc rồi Trang 9; đã check-in
 * -> Trang 9 có dấu "ĐÃ ĐẾN" + thông báo ([onStore] cờ thứ 2 = true); ở xa -> màn "Bạn đang ở xa quán".
 * Bản API thật chưa có quyền vị trí: màn "Cho SAN biết bạn đang ở đâu?" trước khi xin (bản giả không cần vị trí).
 * QR trên màn kiosk ("san://scan/<mã>"): nhận lượt quét về tài khoản rồi [onScanResult] (Trang 5 / Trang 7).
 * [kiosk] = màn "Máy quét" (19/11, chưa có mockup): cùng bố cục, đổi tiêu đề, chữ trên thẻ, thêm câu hướng dẫn;
 * thay Trang 4 cũ (theo dõi camera đã tham gia), vào từ thẻ camera của màn Quét món.
 */
@Composable
fun QrRoute(onBack: () -> Unit, onStore: (Long, Boolean) -> Unit, onScanResult: (Scan) -> Unit, kiosk: Boolean = false) {
    val vm: QrViewModel = viewModel()
    remember { vm.reset(); true } // trước collectAsState: không hiện kết quả lần trước
    val s by vm.state.collectAsStateWithLifecycle()
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    var locationAsked by rememberSaveable { mutableStateOf(false) }
    var pendingRaw by rememberSaveable { mutableStateOf<String?>(null) }
    val submit: (String) -> Unit = { raw ->
        // chỉ check-in cần vị trí (server kiểm ≤ 100 m); bản giả và mã khác (kiosk san://scan/…) gửi ngay, không chờ GPS tới 8 s
        scope.launch {
            val needLoc = !AppGraph.fakeApi && parseQr(raw) is QrTarget.StoreCheckin
            val loc = if (needLoc) com.pbl4.food.v2.data.LocationReader.current(context) else null
            vm.onScanned(raw, loc?.latitude, loc?.longitude)
        }
    }
    val askLocation = rememberLauncherForActivityResult(ActivityResultContracts.RequestMultiplePermissions()) {
        locationAsked = true
        pendingRaw?.let { pendingRaw = null; submit(it) }
    }
    val startScan: () -> Unit = {
            // Google code scanner (người dùng chốt 13/11): không cần quyền camera, giao diện quét của Google
            val options = GmsBarcodeScannerOptions.Builder().setBarcodeFormats(Barcode.FORMAT_QR_CODE).build()
            GmsBarcodeScanning.getClient(context, options).startScan()
                .addOnSuccessListener { code ->
                    code.rawValue?.let { raw ->
                        val needAsk = !AppGraph.fakeApi && !locationAsked && parseQr(raw) is QrTarget.StoreCheckin &&
                            !com.pbl4.food.v2.data.LocationReader.hasPermission(context)
                        if (needAsk) pendingRaw = raw else submit(raw)
                    }
                }
                .addOnFailureListener { e ->
                    // Chỉ báo "máy chưa có trình quét" khi đúng là thiếu / Play services quá cũ. Bấm Back trên máy quét
                    // của Google trả MlKitException mã 13 (INTERNAL, thử trên emulator Android 17) -> giữ màn trống, bấm "Quét" lại
                    val code = (e as? com.google.mlkit.common.MlKitException)?.errorCode
                    if (code == null || code == com.google.mlkit.common.MlKitException.CODE_SCANNER_UNAVAILABLE ||
                        code == com.google.mlkit.common.MlKitException.CODE_SCANNER_GOOGLE_PLAY_SERVICES_VERSION_TOO_OLD
                    ) {
                        vm.showError(R.string.qr_scanner_missing)
                    }
                }
        Unit
    }
    // vào màn là mở máy quét ngay (mockup không có nút "Quét"); xoay màn không mở lại
    var opened by rememberSaveable { mutableStateOf(false) }
    LaunchedEffect(Unit) { if (!opened) { opened = true; startScan() } }
    LaunchedEffect(s.alreadyStore) { s.alreadyStore?.let { vm.consumeAlready(); onStore(it, true) } }
    LaunchedEffect(s.claimed) { s.claimed?.let { vm.consumeClaimed(); onScanResult(it) } }

    val far = s.tooFar
    when {
        pendingRaw != null -> com.pbl4.food.v2.ui.checkin.LocationAskScreen(
            onAllow = { askLocation.launch(arrayOf(Manifest.permission.ACCESS_FINE_LOCATION, Manifest.permission.ACCESS_COARSE_LOCATION)) },
            onLater = { locationAsked = true; pendingRaw?.let { pendingRaw = null; submit(it) } },
        )
        far != null -> {
            BackHandler(onBack = vm::tooFarDone)
            com.pbl4.food.v2.ui.checkin.TooFarScreen(
                far.distanceM,
                onBack = vm::tooFarDone,
                onDirections = {
                    if (far.latitude != null && far.longitude != null) openDirections(context, far.latitude, far.longitude, far.name)
                },
                onLater = vm::tooFarDone,
            )
        }
        else -> QrScreen(
            s,
            onBack = onBack,
            onScan = startScan,
            onOpenResult = {
                when (val t = vm.target) {
                    is QrTarget.Store -> onStore(t.id, false)
                    is QrTarget.StoreCheckin -> onStore(t.id, false)
                    is QrTarget.ScanClaim, null -> Unit // lượt quét kiosk mở thẳng kết quả, không có thẻ
                }
            },
            title = stringResource(if (kiosk) R.string.kiosk_claim_title else R.string.qr_title),
            cardLabel = stringResource(if (kiosk) R.string.kiosk_claim_card else R.string.home_store_card),
            hint = if (kiosk) stringResource(R.string.kiosk_claim_hint) else null,
        )
    }
    // check-in lần đầu: khoảnh khắc đóng dấu, xong mở luôn Trang 9 (spec 1.18)
    s.momentStore?.let { name ->
        com.pbl4.food.v2.ui.checkin.CheckinMoment(name, onDone = {
            vm.momentDone()
            (vm.target as? QrTarget.StoreCheckin)?.let { onStore(it.id, false) }
        })
    }
}
