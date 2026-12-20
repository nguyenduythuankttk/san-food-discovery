package com.pbl4.food.v2.ui.scan

import androidx.compose.ui.res.painterResource
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.filled.Notifications
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material3.Icon
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Immutable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import com.pbl4.food.v2.ui.i18n.pluralStringResource
import com.pbl4.food.v2.ui.i18n.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.coerceIn
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.max
import androidx.compose.ui.unit.min
import com.pbl4.food.v2.R
import com.pbl4.food.v2.ui.i18n.translatedText
import com.pbl4.food.v2.ui.components.BumpBottomNav
import com.pbl4.food.v2.ui.components.BumpHeader
import com.pbl4.food.v2.ui.components.BumpIcons
import com.pbl4.food.v2.ui.components.BumpTab
import com.pbl4.food.v2.ui.components.ConfirmDots
import com.pbl4.food.v2.ui.components.FoodSticker
import com.pbl4.food.v2.ui.components.HeaderAction
import com.pbl4.food.v2.ui.components.ScanOverlay
import com.pbl4.food.v2.ui.components.handBorder
import com.pbl4.food.v2.ui.components.paperGrain
import com.pbl4.food.v2.ui.components.percentOf
import com.pbl4.food.v2.ui.theme.BumpTheme

/**
 * Dữ liệu Trang 4 — Nhận diện. CHƯA NỐI: ESP32 chỉ phát luồng hình cho 1 bên (demo_web.py đang giữ), nên app
 * chưa xem trực tiếp được (PROMPT mục 8, vấn đề 1). Tạm thời: ảnh scan mới nhất + kết quả AI đọc lại định kỳ.
 */
@Immutable
data class ScanUiState(
    val cameraName: String,
    val cameraOnline: Boolean,
    /** Món đang dẫn đầu và độ tin cậy; null = chưa có món vượt ngưỡng */
    val topLabel: String?,
    val topConfidence: Float,
    /** Số khung liên tiếp đã chốt (frames_confirmed), 0..[totalFrames] */
    val confirmedFrames: Int,
    val totalFrames: Int = 5,
    val scanning: Boolean,
)

/**
 * Trang 4 — Nhận diện (mockup bump-trang-4.png, theo spec bảng ảnh đã chốt). Bố cục theo bề ngang W (spec 1.14,
 * số đo ở khung-con-thieu.md): nền chàm toàn màn; khung ngắm 0,86W (không quá 42% chiều cao, tối thiểu 0,6W);
 * 5 ô xác nhận 0,12W (tối đa 48dp); hàng dưới: thẻ camera bên trái, nút dừng tròn 0,2W (64–80dp) bên phải;
 * thanh dưới tô la bàn (Khám phá) như mockup. Khoảng dư chia đều, máy ngắn thì cuộn.
 */
@Composable
fun ScanScreen(
    state: ScanUiState,
    onBack: () -> Unit,
    onNotifications: () -> Unit,
    onToggleScan: () -> Unit,
    onPickCamera: () -> Unit,
    onSelectTab: (BumpTab) -> Unit,
    modifier: Modifier = Modifier,
    hasNewNotification: Boolean = false,
    cameraImage: (@Composable () -> Unit)? = null,
    /** Dòng chữ kem nhỏ dưới 5 ô xác nhận (quét bằng điện thoại: "Còn 6 giây", câu lỗi); null = không hiện */
    statusText: String? = null,
    /** Tiêu đề thanh trên; null = "Nhận diện" (Trang 4). Quét bằng điện thoại truyền "Quét món" */
    title: String? = null,
) {
    val c = BumpTheme.colors
    val d = BumpTheme.dimens
    BoxWithConstraints(modifier.fillMaxSize()) {
        val w = maxWidth
        val frame = max(w * 0.6f, min(w * 0.86f, maxHeight * 0.42f))
        val side = max(w * 0.05f, 16.dp)
        val dot = min(w * 0.12f, 48.dp)
        val stopSize = (w * 0.2f).coerceIn(64.dp, 80.dp)
        Scaffold(
            containerColor = c.indigo,
            contentWindowInsets = WindowInsets(0, 0, 0, 0),
            topBar = {
                BumpHeader(
                    title = title ?: stringResource(R.string.scan_title),
                    start = HeaderAction(BumpIcons.Back, stringResource(R.string.cd_back), onBack),
                    end = listOf(
                        HeaderAction(BumpIcons.Bell, stringResource(R.string.cd_nav_notifications), onNotifications, badge = hasNewNotification),
                    ),
                )
            },
            bottomBar = { BumpBottomNav(selected = BumpTab.Explore, onSelect = onSelectTab) },
        ) { innerPadding ->
            BoxWithConstraints(
                Modifier
                    .padding(innerPadding)
                    .fillMaxSize()
                    .paperGrain(c.paper, alpha = 0.06f, seed = 131),
            ) {
                Column(
                    Modifier
                        .verticalScroll(rememberScrollState())
                        .fillMaxWidth()
                        .heightIn(min = maxHeight)
                        .padding(horizontal = side, vertical = d.blockGap),
                    verticalArrangement = Arrangement.SpaceEvenly,
                    horizontalAlignment = Alignment.CenterHorizontally,
                ) {
                    val cameraDescription = stringResource(R.string.cd_camera_view)
                    ScanOverlay(Modifier.size(frame).semantics { contentDescription = cameraDescription }) {
                        Box(Modifier.fillMaxSize()) {
                            (cameraImage ?: { CameraPlaceholder(frame, state.topLabel) })()
                        }
                        state.topLabel?.let { label ->
                            ResultTag(
                                stringResource(R.string.scan_label, translatedText(label), percentOf(state.topConfidence)),
                                Modifier
                                    .align(Alignment.TopCenter)
                                    .padding(top = frame * 0.1f),
                            )
                        }
                    }
                    ConfirmDots(
                        confirmed = state.confirmedFrames.coerceIn(0, state.totalFrames),
                        total = state.totalFrames,
                        contentDescription = pluralStringResource(R.plurals.cd_confirmed_frames, state.totalFrames, state.confirmedFrames, state.totalFrames),
                        dotSize = dot,
                        gap = dot * 0.38f,
                        modifier = Modifier.padding(vertical = d.blockGap / 2),
                    )
                    statusText?.let {
                        Text(it, style = BumpTheme.typography.body, color = c.paper, textAlign = androidx.compose.ui.text.style.TextAlign.Center)
                    }
                    Row(
                        Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween,
                    ) {
                        CameraChip(state.cameraName, state.cameraOnline, onPickCamera, Modifier.weight(1f, fill = false))
                        StopButton(state.scanning, onToggleScan, stopSize, Modifier.padding(start = d.blockGap))
                    }
                }
            }
        }
    }
}

/** Nhãn kết quả trên ảnh: nền đỏ gạch, viền kem, chữ kem đậm (mockup). */
@Composable
private fun ResultTag(text: String, modifier: Modifier = Modifier) {
    val c = BumpTheme.colors
    val shape = RoundedCornerShape(10.dp)
    Text(
        text,
        style = BumpTheme.typography.heading,
        color = c.contentOn(c.brick),
        maxLines = 1,
        overflow = TextOverflow.Ellipsis,
        modifier = modifier
            .background(c.brick, shape)
            .handBorder(c.paper, shape, seed = 141, width = 2.dp)
            .padding(horizontal = 14.dp, vertical = 6.dp),
    )
}

/** Thẻ camera: nền đỏ gạch, icon máy ảnh, tên camera, chấm trạng thái (xanh rêu = đang kết nối, kem rỗng = mất). */
@Composable
internal fun CameraChip(name: String, online: Boolean, onClick: () -> Unit, modifier: Modifier = Modifier) {
    val c = BumpTheme.colors
    val shape = RoundedCornerShape(12.dp)
    val description = stringResource(if (online) R.string.cd_camera_online else R.string.cd_camera_offline, name)
    Row(
        modifier
            .heightIn(min = 48.dp)
            .clip(shape)
            .background(c.brick)
            .clickable(role = Role.Button, onClick = onClick)
            .semantics(mergeDescendants = true) { contentDescription = description }
            .padding(horizontal = 14.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(10.dp),
    ) {
        Icon(painterResource(BumpIcons.Camera), contentDescription = null, tint = c.paper, modifier = Modifier.size(26.dp))
        Text(name, Modifier.weight(1f, fill = false), style = BumpTheme.typography.heading, color = c.paper, maxLines = 1, overflow = TextOverflow.Ellipsis)
        Box(
            Modifier
                .size(14.dp)
                // đang kết nối: chấm xanh rêu đặc như mockup; mất kết nối: vòng kem rỗng
                .then(
                    if (online) Modifier.background(c.moss, CircleShape)
                    else Modifier.handBorder(c.paper, CircleShape, seed = 151, width = 1.5.dp, cornerJitter = 0.dp),
                ),
        )
    }
}

/** Nút dừng / bắt đầu nhận diện: tròn vàng nghệ viền đen mực; đang quét = ô vuông đen mực, đang dừng = tam giác. */
@Composable
private fun StopButton(scanning: Boolean, onClick: () -> Unit, size: Dp, modifier: Modifier = Modifier) {
    val c = BumpTheme.colors
    val description = stringResource(if (scanning) R.string.cd_stop_scan else R.string.cd_start_scan)
    Box(
        modifier
            .size(size)
            .clip(CircleShape)
            .background(c.turmeric)
            .clickable(role = Role.Button, onClick = onClick)
            .handBorder(c.ink, CircleShape, seed = 161)
            .semantics { contentDescription = description },
        contentAlignment = Alignment.Center,
    ) {
        if (scanning) {
            Box(Modifier.size(size * 0.36f).background(c.ink, RoundedCornerShape(size * 0.06f)))
        } else {
            Icon(Icons.Filled.PlayArrow, contentDescription = null, tint = c.ink, modifier = Modifier.size(size * 0.5f))
        }
    }
}

/** TODO(asset): chưa có ảnh camera ESP32 thật. Tạm: nền xanh rêu + vân giấy + sticker món. */
@Composable
private fun CameraPlaceholder(frame: Dp, food: String?) {
    val c = BumpTheme.colors
    Box(
        Modifier
            .fillMaxSize()
            .background(c.moss)
            .paperGrain(c.paper, alpha = 0.08f, seed = 171),
        contentAlignment = Alignment.Center,
    ) {
        // SUA-LAN-2 5B: không xem trực tiếp được camera -> sticker món đang nhận diện 0,6W. TODO(asset): nền gỗ tối
        FoodSticker(contentDescription = "", size = com.pbl4.food.v2.ui.components.BumpScale.w().dp * 0.6f, food = food)
    }
}

// ---------- dữ liệu giả cho @Preview ----------

internal val PreviewScan = ScanUiState(
    cameraName = "Camera 4",
    cameraOnline = true,
    topLabel = "Bún bò Huế",
    topConfidence = 0.87f,
    confirmedFrames = 3,
    scanning = true,
)

@Composable
private fun ScanPreview(state: ScanUiState = PreviewScan) {
    BumpTheme {
        ScanScreen(state, onBack = {}, onNotifications = {}, onToggleScan = {}, onPickCamera = {}, onSelectTab = {}, hasNewNotification = true)
    }
}

// Bộ máy kiểm tra bắt buộc (spec 1.14). Preview không có thanh trạng thái thật nên header chỉ cao 64dp.

@Preview(name = "1 · Nhỏ 360×640", widthDp = 360, heightDp = 640)
@Composable
private fun ScanPreviewSmall() = ScanPreview()

@Preview(name = "2 · Phổ biến 393×852", widthDp = 393, heightDp = 852)
@Composable
private fun ScanPreviewCommon() = ScanPreview()

@Preview(name = "3 · Lớn 412×915", widthDp = 412, heightDp = 915)
@Composable
private fun ScanPreviewLarge() = ScanPreview()

@Preview(name = "4 · Rất rộng 480×1000", widthDp = 480, heightDp = 1000)
@Composable
private fun ScanPreviewWide() = ScanPreview()

@Preview(name = "5 · Cỡ chữ 1,3 · 393×852", widthDp = 393, heightDp = 852, fontScale = 1.3f)
@Composable
private fun ScanPreviewFontScale() = ScanPreview()

@Preview(name = "6a · Tiếng Nhật 393×852", locale = "ja", widthDp = 393, heightDp = 852)
@Composable
private fun ScanPreviewJa() = ScanPreview()

@Preview(name = "6b · Tiếng Anh 393×852, chưa có món, camera mất kết nối, đang dừng", locale = "en", widthDp = 393, heightDp = 852)
@Composable
private fun ScanPreviewEnIdle() = ScanPreview(
    PreviewScan.copy(cameraName = "Kiosk Hội An", cameraOnline = false, topLabel = null, confirmedFrames = 0, scanning = false),
)
