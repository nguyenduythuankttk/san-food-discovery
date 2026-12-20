package com.pbl4.food.v2.ui.qr

import com.pbl4.food.v2.ui.components.BumpIcons
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import com.pbl4.food.v2.ui.components.FittedLabel
import androidx.compose.foundation.background
import androidx.compose.ui.unit.Dp
import com.pbl4.food.v2.ui.components.scaled
import com.pbl4.food.v2.ui.components.ColorIcon
import com.pbl4.food.v2.ui.components.BumpScale
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.filled.LocationOn
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Immutable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.rotate
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.res.painterResource
import com.pbl4.food.v2.ui.i18n.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.coerceIn
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.max
import com.pbl4.food.v2.R
import com.pbl4.food.v2.ui.components.BumpButton
import com.pbl4.food.v2.ui.components.BumpHeader
import com.pbl4.food.v2.ui.components.HeaderAction
import com.pbl4.food.v2.ui.components.StampFrame
import com.pbl4.food.v2.ui.components.handBorder
import com.pbl4.food.v2.ui.theme.BumpTheme

/** Nội dung mã QR app hiểu được. Thẻ quán: "pbl4://stores/<id>" (app tự đặt); máy quét kiosk: "san://scan/<mã>" (server). */
sealed interface QrTarget {
    data class Store(val id: Long) : QrTarget
    /** Mã QR dán tại quán (HOP-DONG-API mục 4.1): check-in bằng [token] rồi mở Trang 9 */
    data class StoreCheckin(val id: Long, val token: String) : QrTarget
    /** QR trên màn kiosk sau khi chốt món (19/11): POST /scans/claim -> lượt quét vào lịch sử tài khoản -> Trang 5 */
    data class ScanClaim(val code: String) : QrTarget
}

/** Đọc nội dung mã; mã lạ trả null (hàm thuần, có test). */
fun parseQr(raw: String): QrTarget? {
    val text = raw.trim()
    Regex("""^pbl4://stores/(\d+)/?$""").matchEntire(text)?.let { return QrTarget.Store(it.groupValues[1].toLong()) }
    Regex("""^san://store/(\d+)\?t=([A-Za-z0-9_-]+)$""").matchEntire(text)?.let {
        return QrTarget.StoreCheckin(it.groupValues[1].toLong(), it.groupValues[2])
    }
    Regex("""^san://scan/([A-Za-z0-9_-]{1,64})$""").matchEntire(text)?.let { return QrTarget.ScanClaim(it.groupValues[1]) }
    return null
}

/** Kết quả hiện ở thẻ dưới cùng Trang 17. */
@Immutable
data class QrUiState(
    val busy: Boolean = false,
    /** Tên quán vừa quét được; bấm thẻ để mở */
    val resultName: String? = null,
    /** Mã kiosk đã nhận về tài khoản -> mở Trang 5 / Trang 7 */
    val claimed: com.pbl4.food.v2.data.Scan? = null,
    val errorRes: Int? = null,
    /** Câu phụ dưới thẻ kết quả (đã check-in trước đó, ở xa quán…) */
    val noteRes: Int? = null,
    /** Check-in lần đầu thành công -> khoảnh khắc đóng dấu rồi mở Trang 9 */
    val momentStore: String? = null,
    /** Quán đã check-in từ trước (`first_time: false`) -> mở thẳng Trang 9 có dấu "ĐÃ ĐẾN" + thông báo */
    val alreadyStore: Long? = null,
    /** Server từ chối `too far from store` -> màn "Bạn đang ở xa quán" */
    val tooFar: TooFarInfo? = null,
)

/** Dữ liệu màn "Bạn đang ở xa quán": khoảng cách (null = không biết vị trí) + tọa độ quán cho nút "Chỉ đường". */
@Immutable
data class TooFarInfo(val storeId: Long, val name: String, val distanceM: Int?, val latitude: Double?, val longitude: Double?)

/**
 * Trang 17 — Quét mã (mockup bump-dot-E.png, khung giữa). Quét bằng Google code scanner (người dùng chốt 13/11): màn quét
 * thật là giao diện của Google, KHÁC mockup. Trang này: nền chàm, khung 4 góc vàng tươi 0,72W chứa tranh thẻ quán + vệt
 * quét (giống mockup), nút "Quét" mở máy quét; quét xong hiện thẻ kem ghim + tên quán, bấm mở Trang 9.
 * Đèn pin ở header mockup: bỏ (máy quét của Google tự có).
 */
@Composable
fun QrScreen(
    state: QrUiState,
    onBack: () -> Unit,
    onScan: () -> Unit,
    onOpenResult: () -> Unit,
    modifier: Modifier = Modifier,
    /** Màn "Máy quét" (lấy kết quả kiosk về điện thoại) dùng lại bố cục này: tiêu đề, chữ trên dải đỏ thẻ, câu hướng dẫn */
    title: String = stringResource(R.string.qr_title),
    cardLabel: String = stringResource(R.string.home_store_card),
    hint: String? = null,
) {
    val c = BumpTheme.colors
    BoxWithConstraints(modifier.fillMaxSize()) {
        val w = maxWidth
        Scaffold(
            containerColor = c.indigo,
            contentWindowInsets = WindowInsets(0, 0, 0, 0),
            topBar = {
                // đèn pin ở header mockup: để trống, máy quét Google có đèn riêng (khác có lý do)
                BumpHeader(
                    title = title,
                    start = HeaderAction(BumpIcons.Back, stringResource(R.string.cd_back), onBack),
                )
            },
        ) { inner ->
            BoxWithConstraints(Modifier.padding(inner).fillMaxSize().navigationBarsPadding()) {
                // Đo hai khối theo thứ tự để thông báo dài không đè lên thẻ QR.
                val frame = minOf(w * 0.84f, maxHeight * 0.67f)
                Column(
                    Modifier.verticalScroll(rememberScrollState()).fillMaxWidth()
                        .heightIn(min = maxHeight).padding(vertical = 16.dp),
                    horizontalAlignment = Alignment.CenterHorizontally,
                    verticalArrangement = Arrangement.spacedBy(22.dp, Alignment.CenterVertically),
                ) {
                    val scanDescription = stringResource(R.string.qr_scan)
                    Box(
                        Modifier
                            .size(frame)
                            .background(c.moss)
                            .clickable(role = Role.Button, onClick = onScan)
                            .semantics { contentDescription = scanDescription },
                        contentAlignment = Alignment.Center,
                    ) {
                        // thẻ quán có QR: asset-frame.png hình 4 (đã nghiêng sẵn), thu về 0,8 khung, nằm trọn trong khung
                        Box(Modifier.size(frame * 0.8f), contentAlignment = Alignment.Center) {
                            androidx.compose.foundation.Image(
                                painterResource(R.drawable.illus_qr_card), contentDescription = null,
                                contentScale = androidx.compose.ui.layout.ContentScale.Fit, modifier = Modifier.fillMaxSize(),
                            )
                            // chữ "Thẻ quán" là chữ code đè lên dải đỏ của ảnh (SUA-LAN-2 mục 5B), nghiêng theo thẻ.
                            // Ảnh K1 mới 800×876 (tỉ lệ 0,913) Fit trong ô 0,8 khung: rộng 0,730, lệch trái 0,035 (theo khung).
                            // Dải đỏ đo lúc cắt: tâm (0,556 ; 0,253) ảnh, 545×212 px, nghiêng +9,9°.
                            val box = frame * 0.8f
                            val imgW = box * (800f / 876f)
                            val bandW = imgW * (545f / 800f)
                            val bandH = box * (212f / 876f)
                            Box(
                                Modifier
                                    .align(Alignment.TopStart)
                                    .offset(x = (box - imgW) / 2 + imgW * 0.556f - bandW / 2, y = box * 0.253f - bandH / 2)
                                    .size(bandW, bandH)
                                    .rotate(9.9f),
                                contentAlignment = Alignment.Center,
                            ) {
                                FittedLabel(cardLabel, scaled(BumpScale.sp(0.075f, 22f, 30f), FontWeight.Bold).copy(color = c.paper))
                            }
                        }
                        Corners(Modifier.fillMaxSize(), w)
                        if (state.busy) CircularProgressIndicator(color = c.turmeric)
                    }
                    when {
                        state.resultName != null -> androidx.compose.foundation.layout.Column(
                            horizontalAlignment = Alignment.CenterHorizontally,
                            verticalArrangement = Arrangement.spacedBy(10.dp),
                        ) {
                            ResultChip(state.resultName, onOpenResult, w)
                            state.noteRes?.let {
                                Text(stringResource(it), style = BumpTheme.typography.body, color = c.paper, textAlign = TextAlign.Center, modifier = Modifier.padding(horizontal = 24.dp))
                            }
                        }
                        state.errorRes != null -> Text(stringResource(state.errorRes), style = BumpTheme.typography.body, color = c.paper, textAlign = TextAlign.Center, modifier = Modifier.padding(horizontal = 24.dp))
                        hint != null && !state.busy -> Text(hint, style = BumpTheme.typography.body, color = c.paper, textAlign = TextAlign.Center, modifier = Modifier.padding(horizontal = 24.dp))
                    }
                }
            }
        }
    }
}

/** 4 góc vàng nghệ dài 0,13W, dày 0,035W, đầu tròn (SUA-LAN-2 Trang 17). */
@Composable
private fun Corners(modifier: Modifier, w: Dp) {
    val c = BumpTheme.colors
    Canvas(modifier) {
        val s = (w * 0.035f).toPx()
        val l = (w * 0.13f).toPx() - s // tính cả đầu tròn: cạnh nhìn thấy từ mép khung = l + s = 0,13W
        val half = s / 2
        val x1 = size.width - half
        val y1 = size.height - half
        listOf(
            Offset(half, half) to Offset(1f, 1f), Offset(x1, half) to Offset(-1f, 1f),
            Offset(half, y1) to Offset(1f, -1f), Offset(x1, y1) to Offset(-1f, -1f),
        ).forEach { (p, d) ->
            drawLine(c.turmeric, p, p + Offset(d.x * l, 0f), s, StrokeCap.Round)
            drawLine(c.turmeric, p, p + Offset(0f, d.y * l), s, StrokeCap.Round)
        }
    }
}

/** Thẻ kết quả rộng 0,72W, cao 0,17W, chữ 0,08W, ghim đỏ gạch đặc 0,1W. */
@Composable
private fun ResultChip(name: String, onClick: () -> Unit, w: Dp) {
    val c = BumpTheme.colors
    val shape = BumpTheme.shapes.button
    Row(
        Modifier
            .widthIn(min = w * 0.72f, max = w * 0.90f)
            .heightIn(min = w * 0.17f)
            .clip(shape)
            .background(c.paper)
            .clickable(role = Role.Button, onClick = onClick)
            .handBorder(c.ink, shape, seed = 171)
            .padding(horizontal = 14.dp, vertical = 6.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(8.dp, Alignment.CenterHorizontally),
    ) {
        ColorIcon(BumpIcons.Pin, w * 0.1f, fill = c.brick)
        Text(name, style = scaled(BumpScale.sp(0.08f, 24f, 32f), FontWeight.Bold), color = c.ink, maxLines = 2, overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis)
    }
}

// ---------- @Preview ----------

@Preview(name = "17 · Đã quét · 393×852", widthDp = 393, heightDp = 852)
@Composable
private fun QrPreview() = BumpTheme { QrScreen(QrUiState(resultName = "Bún bò mụ Rơi"), {}, {}, {}) }

@Preview(name = "17 · Chưa quét · nhỏ 360×640", widthDp = 360, heightDp = 640)
@Composable
private fun QrPreviewSmall() = BumpTheme { QrScreen(QrUiState(), {}, {}, {}) }

@Preview(name = "17 · Mã lạ · cỡ chữ 1,3", widthDp = 393, heightDp = 852, fontScale = 1.3f)
@Composable
private fun QrPreviewBad() = BumpTheme { QrScreen(QrUiState(errorRes = R.string.qr_unknown), {}, {}, {}) }

@Preview(name = "Máy quét · 360×800", widthDp = 360, heightDp = 800)
@Composable
private fun KioskQrPreview() = BumpTheme {
    QrScreen(
        QrUiState(), {}, {}, {},
        title = stringResource(R.string.kiosk_claim_title),
        cardLabel = stringResource(R.string.kiosk_claim_card),
        hint = stringResource(R.string.kiosk_claim_hint),
    )
}
