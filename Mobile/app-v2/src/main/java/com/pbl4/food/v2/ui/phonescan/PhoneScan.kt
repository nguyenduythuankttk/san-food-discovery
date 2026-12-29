package com.pbl4.food.v2.ui.phonescan

import androidx.camera.lifecycle.awaitInstance
import android.Manifest
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.graphics.Bitmap
import androidx.core.graphics.scale
import android.graphics.Matrix
import android.net.Uri
import android.hardware.display.DisplayManager
import androidx.compose.ui.platform.LocalView
import android.provider.Settings
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.camera.compose.CameraXViewfinder
import androidx.camera.core.CameraSelector
import androidx.camera.core.ImageCapture
import androidx.camera.core.ImageCaptureException
import androidx.camera.core.ImageProxy
import androidx.camera.core.Preview
import androidx.camera.core.SurfaceRequest
import androidx.camera.lifecycle.ProcessCameraProvider
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import com.pbl4.food.v2.ui.i18n.pluralStringResource
import com.pbl4.food.v2.ui.i18n.stringResource
import androidx.core.content.ContextCompat
import androidx.lifecycle.ViewModel
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewModelScope
import androidx.lifecycle.viewmodel.compose.viewModel
import com.pbl4.food.v2.R
import com.pbl4.food.v2.data.AppGraph
import com.pbl4.food.v2.ui.components.Candidate
import com.pbl4.food.v2.data.CheckinMethod
import com.pbl4.food.v2.data.CheckinRequest
import com.pbl4.food.v2.data.ErrorMessages
import com.pbl4.food.v2.data.LocationReader
import com.pbl4.food.v2.data.NearbyStoreHit
import com.pbl4.food.v2.data.Scan
import com.pbl4.food.v2.data.SessionStatus
import com.pbl4.food.v2.ui.checkin.CheckinMoment
import com.pbl4.food.v2.ui.checkin.StoreAskDialog
import com.pbl4.food.v2.ui.common.StatusScreen
import com.pbl4.food.v2.ui.components.BumpTab
import com.pbl4.food.v2.ui.components.EmptyState
import com.pbl4.food.v2.ui.components.ColorIcon
import com.pbl4.food.v2.ui.components.BumpIcons
import com.pbl4.food.v2.ui.components.BumpScale
import com.pbl4.food.v2.ui.checkin.LocationAskScreen
import com.pbl4.food.v2.ui.components.BumpButton
import com.pbl4.food.v2.ui.components.BumpHeader
import com.pbl4.food.v2.ui.components.BumpOutlineButton
import com.pbl4.food.v2.ui.components.FoodSticker
import com.pbl4.food.v2.ui.components.HeaderAction
import com.pbl4.food.v2.ui.components.ScanOverlay
import com.pbl4.food.v2.ui.components.handBorder
import com.pbl4.food.v2.ui.components.paperGrain
import com.pbl4.food.v2.ui.components.scaled
import com.pbl4.food.v2.ui.theme.BumpTheme
import androidx.compose.foundation.Image
import androidx.compose.ui.res.painterResource
import com.pbl4.food.v2.ui.scan.CameraChip
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.ui.Alignment
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Job
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitCancellation
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.suspendCancellableCoroutine
import java.io.ByteArrayOutputStream
import kotlin.coroutines.resume

/** Trạng thái màn quét bằng điện thoại. Số khung chốt, đồng hồ lấy từ server (`confirm_frames`, `timeout_s`), không ghi cứng. */
@Immutable
data class PhoneScanUiState(
    val status: SessionStatus = SessionStatus.Idle,
    val streak: Int = 0,
    val confirmFrames: Int = 5,
    val topName: String? = null,
    val topConfidence: Float = 0f,
    val threshold: Float = 0.6f,
    val secondsLeft: Int? = null,
    /** `timeout_s` của phiên (đồng hồ đếm ngược vẽ cung theo secondsLeft / timeoutS) */
    val timeoutS: Int = 8,
    val errorRes: Int? = null,
    /** Đã chốt: lượt quét lưu ở server (`source: "Phone"`) */
    val scan: Scan? = null,
    /** Hết giờ mà chưa chốt được: món AI nghi nhất, để Trang 7 hỏi khách */
    val suggestions: List<Candidate> = emptyList(),
    /** Quán gần có bán món vừa chốt -> hỏi "Có phải quán X?" */
    val ask: List<NearbyStoreHit> = emptyList(),
    /** Check-in lần đầu thành công -> khoảnh khắc đóng dấu với tên quán này */
    val momentStore: String? = null,
    /** Đã xong mọi bước sau khi chốt -> sang Trang 5 */
    val finished: Boolean = false,
    val messageRes: Int? = null,
)

/** Lượt chưa rõ món cho Trang 7. Server không lưu lượt này nên không có mã; món đứng đầu chỉ để vẽ thanh độ tin cậy. */
internal fun PhoneScanUiState.unknownScan() = Scan(
    id = 0, deviceId = null, imageUrl = null,
    results = listOfNotNull(topName?.let { Candidate(name = it, confidence = topConfidence, foodId = 0) }),
    recognized = false, threshold = threshold, framesConfirmed = null, createdAtMillis = null, suggestions = suggestions,
)

/** Dừng quét có thể trùng lúc HTTP trả kết quả hoặc ném IOException. Phiên cũ không được cập nhật màn hình. */
internal suspend fun <T> scanRequest(request: suspend () -> T): Result<T> {
    val result = try {
        Result.success(request())
    } catch (e: CancellationException) {
        throw e
    } catch (e: Exception) {
        Result.failure(e)
    }
    currentCoroutineContext().ensureActive()
    return result
}

/**
 * Luồng phụ (HOP-DONG-API mục 2, spec 1.18): mở phiên -> chụp 1 khung mỗi 1/fps giây, gửi lên -> server chốt
 * (`confirmed`) hoặc hết giờ (`not_recognized`). Dừng gửi ngay khi có kết quả. Chốt xong: tìm quán gần có bán món
 * (100 m) -> hỏi "Có phải quán X?" -> check-in `method: "scan"` -> khoảnh khắc đóng dấu (lần đầu) -> Trang 5.
 */
class PhoneScanViewModel : ViewModel() {
    private val _state = MutableStateFlow(PhoneScanUiState())
    val state: StateFlow<PhoneScanUiState> = _state.asStateFlow()
    private var job: Job? = null
    private var location: Pair<Double, Double>? = null
    /** Đang đọc vị trí (có thể mất tới 8 giây khi GPS chưa có vị trí mới) -> lúc chốt món thì CHỜ, không bỏ qua hộp hỏi quán. */
    private var locating: kotlinx.coroutines.Deferred<Pair<Double, Double>?>? = null

    /** Khung chụp sau cùng, chỉ ở trong bộ nhớ: chưa rõ món thì khách có thể tự bấm gửi cho SAN học (Trang 7). Rời màn quét thì bỏ. */
    private var lastFrame: ByteArray? = null

    fun takeFrame(): ByteArray? = lastFrame.also { lastFrame = null }

    /**
     * Mỗi lần vào màn: phiên mới. ViewModel sống theo Activity nên trạng thái lần trước (finished / not_recognized) còn
     * nguyên -> trước đây vào lần 2 là nhảy thẳng sang kết quả cũ (kiểm trên emulator 17/11).
     */
    fun reset() {
        job?.cancel()
        location = null
        locating = null
        lastFrame = null
        _state.value = PhoneScanUiState()
    }

    /** Đọc vị trí nền, [onConfirmed] chờ kết quả này. */
    fun locate(context: android.content.Context) {
        val app = context.applicationContext
        locating = viewModelScope.async { runCatching { LocationReader.current(app) }.getOrNull()?.let { it.latitude to it.longitude } }
    }

    fun start(capture: suspend () -> ByteArray?) {
        job?.cancel()
        _state.value = PhoneScanUiState(status = SessionStatus.Scanning)
        job = viewModelScope.launch {
            val session = scanRequest { AppGraph.scanSessions.open() }.getOrElse { e ->
                _state.value = PhoneScanUiState(errorRes = ErrorMessages.of(e)); return@launch
            }
            _state.update { it.copy(confirmFrames = session.confirmFrames, threshold = session.threshold, secondsLeft = session.timeoutS, timeoutS = session.timeoutS) }
            val started = System.currentTimeMillis()
            val period = 1000L / session.fps.coerceIn(1, 10)
            while (isActive) {
                val t0 = System.currentTimeMillis()
                val jpeg = capture()
                ensureActive()
                // bản thật: khung lỗi thì bỏ qua; bản giả: gửi ảnh rỗng vẫn được.
                // camera không cho khung nào quá timeout_s + 3 giây: dừng (trước đây quay vòng mãi, không gửi gì)
                if (jpeg == null && !AppGraph.fakeApi) {
                    if (System.currentTimeMillis() - started > (session.timeoutS + 3) * 1000L) {
                        _state.update { it.copy(status = SessionStatus.Idle, errorRes = R.string.error_server) }; return@launch
                    }
                    delay(period); continue
                }
                lastFrame = jpeg
                val r = scanRequest {
                    AppGraph.scanSessions.sendFrame(session.sessionId, jpeg ?: ByteArray(0))
                }.getOrElse { e ->
                    _state.update { it.copy(status = SessionStatus.Idle, errorRes = ErrorMessages.of(e)) }; return@launch
                }
                val left = (session.timeoutS - ((System.currentTimeMillis() - started) / 1000).toInt()).coerceAtLeast(0)
                _state.update {
                    it.copy(
                        status = r.status, streak = r.streak, secondsLeft = left,
                        topName = r.top?.foodName ?: it.topName, topConfidence = r.top?.confidence ?: it.topConfidence,
                        suggestions = r.suggestions,
                    )
                }
                when (r.status) {
                    SessionStatus.Confirmed -> { r.scan?.let { onConfirmed(it) }; return@launch } // dừng gửi ngay
                    SessionStatus.NotRecognized -> return@launch
                    else -> delay((period - (System.currentTimeMillis() - t0)).coerceAtLeast(0))
                }
            }
        }
    }

    fun setLocation(lat: Double?, lng: Double?) {
        location = if (lat != null && lng != null) lat to lng else null
    }

    private suspend fun onConfirmed(scan: Scan) {
        _state.update { it.copy(scan = scan) }
        if (location == null) location = locating?.await()
        val food = scan.results.firstOrNull()?.foodId?.takeIf { scan.recognized } // chốt nhãn chưa có món (Trang 7): không hỏi quán
        val hits = if (food == null) emptyList() else scanRequest {
            AppGraph.checkins.nearby(location?.first, location?.second, food)
        }.getOrDefault(emptyList())
        // không có quán gần: chỉ đóng dấu sticker (lượt quét đã lưu ở server) -> Trang 5
        _state.update { if (hits.isEmpty()) it.copy(finished = true) else it.copy(ask = hits) }
    }

    fun answer(store: NearbyStoreHit?) {
        val scan = _state.value.scan ?: return
        _state.update { it.copy(ask = emptyList()) }
        if (store == null) { _state.update { it.copy(finished = true) }; return }
        viewModelScope.launch {
            try {
                val r = AppGraph.checkins.checkin(
                    CheckinRequest(store.storeId, CheckinMethod.Scan, scanId = scan.id, latitude = location?.first, longitude = location?.second),
                )
                _state.update {
                    if (r.firstTime) it.copy(momentStore = store.name)
                    else it.copy(finished = true, messageRes = R.string.checkin_already)
                }
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                _state.update { it.copy(finished = true, messageRes = ErrorMessages.of(e)) }
            }
        }
    }

    fun momentDone() = _state.update { it.copy(momentStore = null, finished = true) }

    fun consumeMessage() = _state.update { it.copy(messageRes = null) }

    fun stop() {
        job?.cancel()
        lastFrame = null
        _state.update { it.copy(status = SessionStatus.Idle, errorRes = null) }
    }
}

/**
 * Màn "Quét món" bằng camera điện thoại (mockup bump-man-moi-1.png). Link "Dùng máy quét" -> [onUseKiosk] (camera ESP32,
 * Trang 4). Từ chối quyền camera -> màn giải thích + nút mở Cài đặt, không crash. Chốt món -> [onResult]; hết giờ ->
 * [onNotRecognized] (Trang 7) kèm khung cuối. Bản API thật cần vị trí cho hộp "Có phải quán X?": chưa có quyền thì hiện màn
 * "Cho SAN biết bạn đang ở đâu?" trước khi xin.
 */
@Composable
fun PhoneScanRoute(
    onBack: () -> Unit,
    onTab: (BumpTab) -> Unit,
    onUseKiosk: () -> Unit,
    onResult: (Scan) -> Unit,
    onNotRecognized: (Scan, ByteArray?) -> Unit,
    onMessage: (Int) -> Unit,
) {
    val context = LocalContext.current
    val vm: PhoneScanViewModel = viewModel()
    remember { vm.reset(); true } // phải chạy TRƯỚC khi đọc state (đọc state cũ là LaunchedEffect bên dưới chuyển màn ngay)
    val s by vm.state.collectAsStateWithLifecycle()
    // rời màn (back, sang Trang 4, sang kết quả): dừng vòng gửi khung, không chạy nền
    androidx.compose.runtime.DisposableEffect(Unit) { onDispose { vm.stop() } }
    var granted by remember { mutableStateOf(hasCamera(context)) }
    var asked by rememberSaveable { mutableStateOf(false) }
    val ask = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { granted = it; asked = true }
    // vị trí cho hộp "Có phải quán X?": chỉ bản API thật (bản giả coi như đứng tại quán 12). Chưa có quyền -> màn giải thích
    // "Cho SAN biết bạn đang ở đâu?" (mockup bump-man-moi-2) trước, rồi mới xin quyền hệ thống; xong mới xin quyền camera.
    var locationAsked by rememberSaveable { mutableStateOf(false) }
    val askLocation = rememberLauncherForActivityResult(ActivityResultContracts.RequestMultiplePermissions()) { locationAsked = true }
    val needLocationAsk = !AppGraph.fakeApi && !locationAsked && !LocationReader.hasPermission(context)
    LaunchedEffect(needLocationAsk) {
        if (needLocationAsk) return@LaunchedEffect
        if (!granted && !asked) ask.launch(Manifest.permission.CAMERA)
        if (!AppGraph.fakeApi) vm.locate(context)
    }
    if (needLocationAsk) {
        LocationAskScreen(
            onAllow = { askLocation.launch(arrayOf(Manifest.permission.ACCESS_FINE_LOCATION, Manifest.permission.ACCESS_COARSE_LOCATION)) },
            onLater = { locationAsked = true },
        )
        return
    }
    LaunchedEffect(s.finished) { if (s.finished) s.scan?.let(onResult) }
    LaunchedEffect(s.status) {
        if (s.status == SessionStatus.NotRecognized) {
            onNotRecognized(s.unknownScan(), vm.takeFrame())
        }
    }
    LaunchedEffect(s.messageRes) { s.messageRes?.let { onMessage(it); vm.consumeMessage() } }

    if (!granted) {
        CameraDenied(onBack, onTab, onRetry = { if (asked) openAppSettings(context) else ask.launch(Manifest.permission.CAMERA) }, onUseKiosk = onUseKiosk)
        return
    }
    PhoneScanScreen(
        s,
        onBack = onBack,
        onUseKiosk = onUseKiosk,
        onToggle = { capture -> if (s.status == SessionStatus.Scanning) vm.stop() else vm.start(capture) },
        onStartAuto = { capture -> vm.start(capture) },
        onNotifications = { onTab(BumpTab.Notifications) },
    )
    if (s.ask.isNotEmpty()) {
        val top = s.scan?.results?.firstOrNull()
        StoreAskDialog(s.ask, top?.name, onPick = { vm.answer(it) }, onDismiss = { vm.answer(null) }, foodLang = top?.lang ?: "vi")
    }
    s.momentStore?.let { CheckinMoment(it, onDone = vm::momentDone) }
}

/**
 * Mockup `bump-man-moi-1.png` màn 1 (đo 15/11, W = bề ngang màn): không thanh tab; khung ngắm 0,87W (4 góc vàng, ảnh
 * camera thật); 5 chấm tròn 0,072W + đồng hồ đếm ngược 0,16W; câu "Giữ máy yên trên món ăn"; nút ngang kem "Dừng" 0,85W.
 * Thêm link chữ "Dùng máy quét" (camera ESP32, Trang 4) vì mockup bỏ thẻ camera mà vẫn cần lối vào Trang 4.
 */
@Composable
fun PhoneScanScreen(
    state: PhoneScanUiState,
    onBack: () -> Unit,
    onUseKiosk: () -> Unit,
    onToggle: (suspend () -> ByteArray?) -> Unit,
    onStartAuto: (suspend () -> ByteArray?) -> Unit = {},
    showCamera: Boolean = true,
    onNotifications: () -> Unit = {},
) {
    val c = BumpTheme.colors
    var capture by remember { mutableStateOf<(suspend () -> ByteArray?)?>(null) }
    var started by rememberSaveable { mutableStateOf(false) }
    LaunchedEffect(capture) {
        // vào màn là quét luôn (như Trang 4), 1 lần
        val cap = capture
        if (cap != null && !started) { started = true; onStartAuto(cap) }
    }
    val scanning = state.status == SessionStatus.Scanning
    Scaffold(
        containerColor = c.indigo,
        contentWindowInsets = WindowInsets(0, 0, 0, 0),
        topBar = {
            BumpHeader(
                title = stringResource(R.string.phone_scan_title),
                start = HeaderAction(BumpIcons.Back, stringResource(R.string.cd_back), onBack),
                end = listOf(HeaderAction(BumpIcons.Bell, stringResource(R.string.cd_nav_notifications), onNotifications)),
            )
        },
        bottomBar = {
            Box(Modifier.fillMaxWidth().navigationBarsPadding().padding(vertical = 12.dp), contentAlignment = Alignment.Center) {
                val toggle = { capture?.let(onToggle); Unit }
                if (scanning) BumpOutlineButton(stringResource(R.string.phone_scan_stop), toggle, Modifier.fillMaxWidth(0.85f))
                else BumpButton(stringResource(R.string.phone_scan_again), toggle, Modifier.fillMaxWidth(0.85f))
            }
        },
    ) { inner ->
        BoxWithConstraints(Modifier.padding(inner).fillMaxSize().paperGrain(c.paper, alpha = 0.06f, seed = 131)) {
            val w = maxWidth
            val controls = w * 0.87f
            // Chừa thêm một dòng hướng dẫn nếu người dùng phóng lớn chữ.
            val controlsHeight = if (LocalDensity.current.fontScale >= 1.45f) 236.dp else 188.dp
            val frame = minOf(controls, (maxHeight - controlsHeight).coerceAtLeast(128.dp))
            Column(
                Modifier
                    .verticalScroll(rememberScrollState())
                    .fillMaxWidth()
                    .heightIn(min = maxHeight)
                    .padding(vertical = 8.dp),
                verticalArrangement = Arrangement.SpaceEvenly,
                horizontalAlignment = Alignment.CenterHorizontally,
            ) {
                // Spec 1.19 (15/11 10:52): lối vào Trang 4 (ESP32) = thẻ camera kiểu "Camera 4 ●" của Trang 4, ngay dưới header
                Row(Modifier.width(controls).padding(bottom = 4.dp)) {
                    CameraChip(stringResource(R.string.phone_scan_camera), online = true, onClick = onUseKiosk)
                }
                val cameraDescription = stringResource(R.string.cd_camera_view)
                ScanOverlay(Modifier.size(frame).semantics { contentDescription = cameraDescription }) {
                    if (showCamera) {
                        PhoneCamera(Modifier.fillMaxSize()) { capture = it }
                    } else {
                        // màn debug tĩnh: nền xanh rêu + sticker món đang nhận diện (không bật camera)
                        Box(Modifier.fillMaxSize().background(c.moss), contentAlignment = Alignment.Center) {
                            state.topName?.let { FoodSticker(it, size = frame * 0.7f) }
                        }
                    }
                }
                Row(Modifier.width(controls), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.SpaceBetween) {
                    // đo 15/11: chấm mockup 0,065–0,072W (phần vàng), bước 0,12W
                    RoundDots(state.streak.coerceIn(0, state.confirmFrames), state.confirmFrames, w * 0.078f, w * 0.042f)
                    // đo 15/11: mặt đồng hồ mockup 0,155W = 0,869 bề ngang ảnh -> ảnh 0,18W
                    Countdown(state.secondsLeft.takeIf { scanning }, state.timeoutS, w * 0.18f)
                }
                Text(
                    state.errorRes?.let { stringResource(it) } ?: stringResource(R.string.phone_scan_hold),
                    style = scaled(BumpScale.field(), FontWeight.Normal),
                    color = c.paper,
                    textAlign = TextAlign.Center,
                    modifier = Modifier.padding(horizontal = w * 0.08f),
                )
            }
        }
    }
}

/** 5 chấm tròn (mockup): đã đạt = vàng nghệ đặc viền mực, chưa = vòng kem rỗng. */
@Composable
private fun RoundDots(done: Int, total: Int, size: Dp, gap: Dp) {
    val c = BumpTheme.colors
    val description = pluralStringResource(R.plurals.cd_confirmed_frames, total, done, total)
    Row(Modifier.semantics(mergeDescendants = true) { contentDescription = description }, horizontalArrangement = Arrangement.spacedBy(gap)) {
        repeat(total) { i ->
            Box(
                Modifier
                    .size(size)
                    .then(if (i < done) Modifier.background(c.turmeric, CircleShape) else Modifier)
                    .handBorder(if (i < done) c.ink else c.paper, CircleShape, seed = 171 + i, width = 2.dp, cornerJitter = 0.dp),
            )
        }
    }
}

/**
 * Đồng hồ đếm ngược (mockup "5 s", spec 1.19): ảnh `ic_stopwatch_blank` (ic_stopwatch lượt C đã xoá kim, lòng kem,
 * núm vàng nghệ) + số giây ở giữa mặt. [size] = bề ngang ảnh (168×192). Lòng mặt (trong vòng trong) chiếm
 * x 0,143–0,845, y 0,250–0,875 của ảnh (đo bằng tools/cat_15-11/stopwatch_blank.py) -> chữ căn giữa vùng đó.
 */
@Composable
private fun Countdown(secondsLeft: Int?, total: Int, size: Dp) {
    val c = BumpTheme.colors
    val left = secondsLeft ?: total
    val description = pluralStringResource(R.plurals.phone_scan_left, left, left)
    val height = size * (192f / 168f)
    Box(Modifier.size(size, height).semantics { contentDescription = description }) {
        Image(painterResource(BumpIcons.StopwatchBlank), contentDescription = null, modifier = Modifier.fillMaxSize())
        Box(
            Modifier.fillMaxSize().padding(start = size * 0.143f, top = height * 0.25f, end = size * 0.155f, bottom = height * 0.125f),
            contentAlignment = Alignment.Center,
        ) {
            // đo 15/11: chữ "5 s" mockup cao 0,047W -> cỡ 0,066W (chữ số hẹp cao ≈ 0,72 cỡ chữ)
            Text(pluralStringResource(R.plurals.phone_scan_seconds, left, left), style = scaled(BumpScale.sp(0.066f, 20f, 28f), FontWeight.Bold), color = c.ink, maxLines = 1)
        }
    }
}

/** Hình camera sau của điện thoại (CameraX: Preview + ImageCapture), báo hàm chụp 1 khung JPEG qua [onReady]. */
@Composable
private fun PhoneCamera(modifier: Modifier, onReady: (suspend () -> ByteArray?) -> Unit) {
    val context = LocalContext.current
    val owner = LocalLifecycleOwner.current
    var request by remember { mutableStateOf<SurfaceRequest?>(null) }
    val imageCapture = remember { ImageCapture.Builder().setCaptureMode(ImageCapture.CAPTURE_MODE_MINIMIZE_LATENCY).build() }
    val view = LocalView.current
    LaunchedEffect(owner, view) {
        val provider = ProcessCameraProvider.awaitInstance(context)
        val preview = Preview.Builder().build().apply { setSurfaceProvider { request = it } }
        // Activity không khởi tạo lại khi xoay. Cập nhật cả ảnh JPEG và khung xem trước.
        val displays = context.getSystemService(DisplayManager::class.java)
        fun updateRotation() {
            val rotation = view.display?.rotation ?: return
            preview.targetRotation = rotation
            imageCapture.targetRotation = rotation
        }
        val listener = object : DisplayManager.DisplayListener {
            override fun onDisplayChanged(id: Int) {
                if (view.display?.displayId == id) updateRotation()
            }
            override fun onDisplayAdded(id: Int) = Unit
            override fun onDisplayRemoved(id: Int) = Unit
        }
        try {
            provider.unbindAll()
            displays?.registerDisplayListener(listener, null)
            updateRotation()
            provider.bindToLifecycle(owner, CameraSelector.DEFAULT_BACK_CAMERA, preview, imageCapture)
            onReady { captureJpeg(context, imageCapture) }
            awaitCancellation()
        } catch (e: IllegalArgumentException) {
            // máy không có camera sau: vẫn chạy được bản giả (khung rỗng)
            onReady { null }
        } finally {
            displays?.unregisterDisplayListener(listener)
            provider.unbindAll()
        }
    }
    request?.let { CameraXViewfinder(surfaceRequest = it, modifier = modifier) }
}

/** Chụp 1 khung, xoay đúng chiều, thu cạnh dài ≤ 640 px (hợp đồng mục 2.2), nén JPEG 80%. Lỗi -> null. */
private suspend fun captureJpeg(context: Context, ic: ImageCapture): ByteArray? = suspendCancellableCoroutine { cont ->
    ic.takePicture(
        ContextCompat.getMainExecutor(context),
        object : ImageCapture.OnImageCapturedCallback() {
            override fun onCaptureSuccess(image: ImageProxy) {
                val bytes = runCatching {
                    var bmp = image.toBitmap()
                    val rot = image.imageInfo.rotationDegrees
                    if (rot != 0) bmp = Bitmap.createBitmap(bmp, 0, 0, bmp.width, bmp.height, Matrix().apply { postRotate(rot.toFloat()) }, true)
                    val scale = 640f / maxOf(bmp.width, bmp.height)
                    if (scale < 1f) bmp = bmp.scale((bmp.width * scale).toInt().coerceAtLeast(1), (bmp.height * scale).toInt().coerceAtLeast(1), filter = true)
                    ByteArrayOutputStream().also { bmp.compress(Bitmap.CompressFormat.JPEG, 80, it) }.toByteArray()
                }.getOrNull()
                image.close()
                if (cont.isActive) cont.resume(bytes)
            }

            override fun onError(exception: ImageCaptureException) {
                if (cont.isActive) cont.resume(null)
            }
        },
    )
}

/** Từ chối quyền camera: giải thích + nút (lần đầu: hỏi lại; đã từ chối: mở Cài đặt của app). */
@Composable
fun CameraDenied(onBack: () -> Unit, onTab: (BumpTab) -> Unit, onRetry: () -> Unit, onUseKiosk: (() -> Unit)? = null) {
    val c = BumpTheme.colors
    StatusScreen(
        title = stringResource(R.string.phone_scan_title),
        message = null,
        onBack = onBack,
        selectedTab = BumpTab.Explore,
        onSelectTab = onTab,
        content = {
            Column(Modifier.fillMaxSize()) {
                // không có quyền camera vẫn phải sang được máy quét (Trang 4): cùng thẻ camera dưới header như màn quét thường (spec 1.19)
                if (onUseKiosk != null) {
                    val w = BumpScale.w().dp
                    Row(Modifier.fillMaxWidth().padding(top = w * 0.06f), horizontalArrangement = Arrangement.Center) {
                        Row(Modifier.width(w * 0.87f)) { CameraChip(stringResource(R.string.phone_scan_camera), online = true, onClick = onUseKiosk) }
                    }
                }
                EmptyState(
                    text = stringResource(R.string.phone_scan_denied),
                    modifier = Modifier.weight(1f),
                    textColor = c.paper,
                    picture = { ColorIcon(BumpIcons.Camera, BumpScale.w().dp * 0.32f, fill = c.turmeric) },
                    buttonText = stringResource(R.string.phone_scan_open_settings),
                    onButton = onRetry,
                )
            }
        },
    )
}

private fun hasCamera(context: Context) =
    ContextCompat.checkSelfPermission(context, Manifest.permission.CAMERA) == PackageManager.PERMISSION_GRANTED

internal fun openAppSettings(context: Context) {
    runCatching {
        context.startActivity(Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS, Uri.fromParts("package", context.packageName, null)))
    }
}
