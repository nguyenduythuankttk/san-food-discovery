package com.pbl4.food.v2.ui.seller

import android.Manifest
import android.annotation.SuppressLint
import android.content.ContentValues
import android.content.Context
import android.content.Intent
import android.graphics.Bitmap
import android.net.Uri
import android.os.Build
import android.os.Environment
import android.provider.MediaStore
import androidx.activity.compose.BackHandler
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.PickVisualMediaRequest
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.ime
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.draw.rotate
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.graphics.ColorFilter
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.PathEffect
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.toArgb
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.OffsetMapping
import androidx.compose.ui.text.input.TransformedText
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.max
import androidx.compose.ui.viewinterop.AndroidView
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleEventObserver
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import com.google.zxing.BarcodeFormat
import com.google.zxing.EncodeHintType
import com.google.zxing.qrcode.QRCodeWriter
import com.pbl4.food.v2.BuildConfig
import com.pbl4.food.v2.R
import com.pbl4.food.v2.data.FoodOption
import com.pbl4.food.v2.data.LatLng
import com.pbl4.food.v2.data.LocationReader
import com.pbl4.food.v2.data.OwnMenuItem
import com.pbl4.food.v2.data.Store
import com.pbl4.food.v2.data.StoreClaim
import com.pbl4.food.v2.ui.app.readJpeg
import com.pbl4.food.v2.ui.app.toast
import com.pbl4.food.v2.ui.common.RemoteImage
import com.pbl4.food.v2.ui.common.StatusScreen
import com.pbl4.food.v2.ui.components.BumpButton
import com.pbl4.food.v2.ui.components.BumpDialog
import com.pbl4.food.v2.ui.components.BumpHeader
import com.pbl4.food.v2.ui.components.BumpIcons
import com.pbl4.food.v2.ui.components.BumpOutlineButton
import com.pbl4.food.v2.ui.components.BumpScale
import com.pbl4.food.v2.ui.components.BumpTextField
import com.pbl4.food.v2.ui.components.BumpTextLink
import com.pbl4.food.v2.ui.components.ColorIcon
import com.pbl4.food.v2.ui.components.FoodSticker
import com.pbl4.food.v2.ui.components.HeaderAction
import com.pbl4.food.v2.ui.components.StallPicture
import com.pbl4.food.v2.ui.components.StampFrame
import com.pbl4.food.v2.ui.components.buttonText
import com.pbl4.food.v2.ui.components.dialogTitle
import com.pbl4.food.v2.ui.components.foodStickerRes
import com.pbl4.food.v2.ui.components.handBorder
import com.pbl4.food.v2.ui.components.paperGrain
import com.pbl4.food.v2.ui.components.scaled
import com.pbl4.food.v2.ui.home.STYLE_URL
import com.pbl4.food.v2.ui.home.hasVietmapKey
import com.pbl4.food.v2.ui.i18n.sourceString
import com.pbl4.food.v2.ui.i18n.menuSizeNames
import com.pbl4.food.v2.ui.i18n.stringResource
import com.pbl4.food.v2.ui.i18n.pluralStringResource
import com.pbl4.food.v2.ui.theme.BumpTheme
import com.pbl4.food.v2.ui.components.FittedLabel
import com.pbl4.food.v2.ui.theme.ScaledDialog
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import vn.vietmap.vietmapsdk.Vietmap
import vn.vietmap.vietmapsdk.camera.CameraUpdateFactory
import vn.vietmap.vietmapsdk.maps.MapView
import vn.vietmap.vietmapsdk.maps.Style
import vn.vietmap.vietmapsdk.maps.VietMapGL
import vn.vietmap.vietmapsdk.maps.VietMapGLOptions
import java.util.Locale
import vn.vietmap.vietmapsdk.geometry.LatLng as VmLatLng

// Chủ quán, giai đoạn 1 (24/11): theo mockup bump-chu-quan-1/2/3.png đã duyệt (Quán của tôi, S1 Sửa giá, Sửa quán, Nhận quán,
// S7 Poster QR). Giai đoạn 2 thêm "Tổng quan" (S2), "Đánh giá" (S3) thành lưới 2×2. Server: internal/store/owner.go, claim.go.

// ======================= Quán của tôi =======================

/**
 * Quán của tôi (Menu ☰, Sửa hồ sơ): chưa là chủ quán -> nút "Trở thành chủ quán"; chưa có quán -> tranh xe đẩy, "Thêm quán
 * mới", thẻ gợi ý nhận quán; có yêu cầu nhận quán -> [ClaimStatus] (chờ duyệt / bị từ chối); có quán -> thẻ quán trong khung tem, Sửa quán / Mã QR,
 * menu (sticker, giá bấm được để sửa = S1, còn bán / hết món, xoá), Thêm món, Bỏ quán. "Mã QR" mở màn poster (S7).
 */
@Composable
fun MyStoreRoute(
    onBack: () -> Unit,
    onCreate: () -> Unit,
    onEdit: () -> Unit,
    onOpenCard: (Long) -> Unit,
    onSuggestFood: () -> Unit,
    onClaim: (storeId: Long, storeName: String) -> Unit,
) {
    val vm: MyStoreViewModel = viewModel()
    LaunchedEffect(Unit) { vm.load() }
    val s by vm.state.collectAsStateWithLifecycle()
    val context = LocalContext.current
    LaunchedEffect(s.messageRes) { s.messageRes?.let { toast(context, it); vm.consumeMessage() } }
    var adding by rememberSaveable { mutableStateOf(false) }
    var leaving by rememberSaveable { mutableStateOf(false) }
    var removing by remember { mutableStateOf<OwnMenuItem?>(null) }
    var editing by remember { mutableStateOf<OwnMenuItem?>(null) }
    val title = stringResource(R.string.mystore_title)
    when {
        s.loading -> return StatusScreen(title, null, loading = true, onBack = onBack)
        s.errorRes != null && s.mine == null -> return StatusScreen(title, stringResource(s.errorRes!!), onBack = onBack, onRetry = vm::load)
    }
    val qr = s.qr
    val store = s.mine?.store
    if (qr != null && store != null) {
        // 2 món đầu menu, món đang bán trước (sticker món "Hết món" không nên nằm trên poster dán quán)
        val stickers = s.menu.sortedByDescending { it.available }.mapNotNull { foodStickerRes(it.foodName) }.distinct().take(2)
        return QrPosterScreen(qr, store.name, stickers, onBack = vm::hideQr)
    }
    val sizeNames = menuSizeNames(s.sizeNames)
    SellerScaffold(title, onBack) { w ->
        val claim = s.mine?.claim
        when {
            !s.isSeller -> {
                Note(stringResource(R.string.mystore_not_seller))
                BumpButton(stringResource(R.string.seller_become), vm::becomeSeller, Modifier.fillMaxWidth(), loading = s.busy)
            }
            store != null -> {
                StoreSummary(store, w)
                Row(horizontalArrangement = Arrangement.spacedBy(w * 0.03f)) {
                    IconOutlineButton(stringResource(R.string.mystore_edit), BumpIcons.Pencil, onEdit, Modifier.weight(1f), seed = 503)
                    // app chưa có icon mã QR (khung-con-thieu.md): nút chữ, không vẽ icon bằng code
                    IconOutlineButton(stringResource(R.string.mystore_qr), null, vm::showQr, Modifier.weight(1f), seed = 504)
                }
                // quán bị ẩn không có thẻ công khai (GET /stores/:id trả 404)
                if (!store.hidden) BumpTextLink(stringResource(R.string.mystore_view_card), { onOpenCard(store.id) }, Modifier.align(Alignment.CenterHorizontally))
                SectionTitle(stringResource(R.string.mystore_menu))
                if (s.menu.isEmpty()) Note(stringResource(R.string.mystore_menu_empty))
                Column {
                    s.menu.forEachIndexed { i, item ->
                        if (i > 0) Divider()
                        MenuRow(item, sizeNames, i, w, s.busy, vm::setAvailable, { removing = it }, onEditPrice = { editing = item })
                    }
                }
                BumpButton(stringResource(R.string.mystore_add_dish), { adding = true; vm.searchFoods("") }, Modifier.fillMaxWidth())
                Spacer(Modifier.height(w * 0.04f))
                BumpOutlineButton(stringResource(R.string.mystore_leave), { leaving = true }, Modifier.fillMaxWidth(), color = BumpTheme.colors.brick)
            }
            claim != null -> ClaimStatus(claim, w, onDrop = vm::dropClaim, onResend = { onClaim(claim.storeId, claim.storeName) }, onCreate = onCreate)
            else -> EmptyStore(w, onCreate)
        }
    }
    if (adding) {
        AddDishDialog(s.foods, sizeNames, s.busy, vm::searchFoods, onAdd = { food, size, price -> vm.addDish(food, size, price) { adding = false } },
            onSuggest = { adding = false; onSuggestFood() }, onDismiss = { adding = false })
    }
    editing?.let { item ->
        PriceDialog(item, sizeNames, s.busy, onSave = { price, available -> vm.editMenu(item, price, available) { editing = null } }, onDismiss = { editing = null })
    }
    removing?.let { item ->
        BumpDialog(
            title = stringResource(R.string.mystore_remove_title),
            onDismiss = { removing = null },
            confirmText = stringResource(R.string.mystore_remove),
            onConfirm = { removing = null; vm.remove(item) },
            dismissText = stringResource(R.string.common_cancel),
            destructive = true,
        ) {
            Text(
                "${item.foodName} · ${sizeNames[item.size] ?: item.size} · ${formatPrice(item.price)}",
                style = scaled(BumpScale.row(), FontWeight.Normal), color = BumpTheme.colors.ink, textAlign = TextAlign.Center,
            )
        }
    }
    if (leaving) {
        BumpDialog(
            title = stringResource(R.string.mystore_leave_title),
            onDismiss = { leaving = false },
            confirmText = stringResource(R.string.mystore_leave),
            onConfirm = { vm.leave { leaving = false } },
            dismissText = stringResource(R.string.common_cancel),
            destructive = true,
        ) {
            Text(
                stringResource(if (s.mine?.ownerCreated == true) R.string.mystore_leave_delete else R.string.mystore_leave_release),
                style = scaled(BumpScale.row(), FontWeight.Normal), color = BumpTheme.colors.ink, textAlign = TextAlign.Center,
            )
        }
    }
}

/**
 * Yêu cầu nhận quán: đang chờ -> câu chờ + "Huỷ yêu cầu" (hỏi lại trước); bị từ chối -> dải đỏ gạch như dải "đang bị ẩn",
 * lý do admin ghi (nếu có), "Gửi lại" (mở lại form nhận quán này), "Đã hiểu" (xoá yêu cầu -> màn chưa có quán), link "Thêm quán mới".
 * [askCancel]: mở sẵn hộp hỏi huỷ (màn debug).
 */
@Composable
private fun ColumnScope.ClaimStatus(claim: StoreClaim, w: Dp, onDrop: () -> Unit, onResend: () -> Unit, onCreate: () -> Unit, askCancel: Boolean = false) {
    val c = BumpTheme.colors
    ClaimedStoreCard(claim.storeName, null, w)
    if (claim.rejected) {
        Text(
            stringResource(R.string.mystore_claim_rejected),
            style = scaled(BumpScale.small(), FontWeight.Bold), color = c.paper,
            modifier = Modifier.fillMaxWidth().clip(BumpTheme.shapes.small).background(c.brick).padding(w * 0.03f),
        )
        if (claim.rejectReason.isNotBlank()) Note(stringResource(R.string.mystore_claim_reason, claim.rejectReason))
        BumpButton(stringResource(R.string.mystore_claim_resend), onResend, Modifier.fillMaxWidth())
        BumpOutlineButton(stringResource(R.string.mystore_claim_ok), onDrop, Modifier.fillMaxWidth())
        BumpTextLink(stringResource(R.string.mystore_create), onCreate, Modifier.align(Alignment.CenterHorizontally))
        return
    }
    var cancelling by rememberSaveable { mutableStateOf(askCancel) }
    Note(stringResource(R.string.mystore_claim_pending, claim.storeName))
    BumpOutlineButton(stringResource(R.string.mystore_claim_cancel), { cancelling = true }, Modifier.fillMaxWidth(), color = c.brick)
    if (cancelling) {
        BumpDialog(
            title = stringResource(R.string.mystore_claim_cancel_title),
            onDismiss = { cancelling = false },
            confirmText = stringResource(R.string.mystore_claim_cancel),
            onConfirm = { cancelling = false; onDrop() },
            dismissText = stringResource(R.string.mystore_claim_keep),
            destructive = true,
        ) {
            Text(
                stringResource(R.string.mystore_claim_cancel_body, claim.storeName),
                style = scaled(BumpScale.row(), FontWeight.Normal), color = c.ink, textAlign = TextAlign.Center,
            )
        }
    }
}

/** Màn debug: Quán của tôi với 1 yêu cầu nhận quán giả. */
@Composable
internal fun MyStoreClaimPreview(claim: StoreClaim, askCancel: Boolean = false) =
    SellerScaffold(stringResource(R.string.mystore_title), {}) { w -> ClaimStatus(claim, w, {}, {}, {}, askCancel) }

/** Chưa có quán (mockup CQ1 màn 2): tranh xe đẩy illus_cart (không cắt tranh từ mockup), câu dẫn, nút chính, thẻ gợi ý có ghim. */
@Composable
private fun ColumnScope.EmptyStore(w: Dp, onCreate: () -> Unit) {
    val c = BumpTheme.colors
    Image(painterResource(R.drawable.illus_cart), null, Modifier.size(w * 0.62f).align(Alignment.CenterHorizontally))
    Text(
        stringResource(R.string.mystore_empty), style = scaled(BumpScale.row() * 0.87f, FontWeight.Normal), color = c.ink,
        textAlign = TextAlign.Center, modifier = Modifier.fillMaxWidth(),
    )
    BumpButton(stringResource(R.string.mystore_create), onCreate, Modifier.fillMaxWidth())
    Box(Modifier.fillMaxWidth().padding(top = w * 0.03f)) {
        val shape = BumpTheme.shapes.small
        Text(
            boldLead(stringResource(R.string.mystore_claim_hint)),
            style = scaled(BumpScale.small(), FontWeight.Normal), color = c.ink,
            modifier = Modifier.fillMaxWidth().clip(shape).background(c.sun.copy(alpha = 0.45f))
                .handBorder(c.ink, shape, seed = 505, width = 2.dp).padding(start = w * 0.08f, end = w * 0.04f, top = w * 0.05f, bottom = w * 0.04f),
        )
        // ghim đỏ gạch ở góc trái thẻ (ic_pin_color có sẵn)
        Image(painterResource(R.drawable.ic_pin_color), null, Modifier.size(w * 0.1f).offset(x = -w * 0.015f, y = -w * 0.045f).rotate(-18f))
    }
}

/** Thẻ tóm tắt (mockup CQ1 màn 3): ảnh quán trong khung tem vàng nghệ, tên, địa chỉ, "★ điểm · số đánh giá · giờ"; dải "đang bị ẩn". */
@Composable
private fun StoreSummary(store: Store, w: Dp) {
    val c = BumpTheme.colors
    val shape = BumpTheme.shapes.card
    Column(
        Modifier.fillMaxWidth().clip(shape).background(c.paper).handBorder(c.ink, shape, seed = 501, width = 2.dp).padding(w * 0.035f),
        verticalArrangement = Arrangement.spacedBy(w * 0.02f),
    ) {
        Row(horizontalArrangement = Arrangement.spacedBy(w * 0.035f), verticalAlignment = Alignment.CenterVertically) {
            StampFrame(c.turmeric, Modifier.width(w * 0.25f), tilt = 0f) {
                store.imageUrls.firstOrNull()?.let { RemoteImage(it, null, Modifier.fillMaxSize()) } ?: StallPicture(Modifier.fillMaxSize().background(c.paper))
            }
            Column(Modifier.weight(1f)) {
                Text(store.name, style = scaled(BumpScale.section(), FontWeight.Bold), color = c.ink, maxLines = 2)
                Text(store.address, style = scaled(BumpScale.small(), FontWeight.Normal), color = c.ink, maxLines = 2)
                Text(
                    (if (store.ratingCount == 0) stringResource(R.string.store_no_rating) else pluralStringResource(R.plurals.mystore_rating, store.ratingCount, store.rating, store.ratingCount)) +
                        " · " + store.openTime + "–" + store.closeTime,
                    style = scaled(BumpScale.small(), FontWeight.SemiBold), color = c.ink,
                )
            }
        }
        if (store.hidden) {
            Text(
                stringResource(R.string.mystore_hidden),
                style = scaled(BumpScale.small(), FontWeight.Bold), color = c.paper,
                modifier = Modifier.fillMaxWidth().clip(BumpTheme.shapes.small).background(c.brick).padding(w * 0.03f),
            )
        }
    }
}

/**
 * Hàng menu (mockup CQ1 màn 3, dòng kẻ ngăn): sticker food_<mã>, tên, "Cỡ · giá ✎" (bấm = S1 Sửa giá), bên phải nút viên
 * thuốc "Còn bán / Hết món" và "Xoá" đỏ gạch. Hết món thì sticker + chữ mờ.
 */
@Composable
private fun MenuRow(
    item: OwnMenuItem,
    sizeNames: Map<String, String>,
    index: Int,
    w: Dp,
    busy: Boolean,
    onAvailable: (OwnMenuItem, Boolean) -> Unit,
    onRemove: (OwnMenuItem) -> Unit,
    onEditPrice: () -> Unit,
) {
    val c = BumpTheme.colors
    val dim = if (item.available) 1f else 0.45f
    Row(
        Modifier.fillMaxWidth().padding(vertical = w * 0.012f),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(w * 0.03f),
    ) {
        FoodSticker(item.foodName, Modifier.alpha(dim), size = w * 0.18f, food = item.foodName)
        Column(Modifier.weight(1f).alpha(dim)) {
            Text(item.foodName, style = scaled(BumpScale.row(), FontWeight.Bold), color = c.ink, maxLines = 2)
            val edit = stringResource(R.string.mystore_price_edit)
            Row(
                Modifier.clickable(role = Role.Button, onClickLabel = edit) { if (!busy) onEditPrice() }.padding(vertical = 4.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(6.dp),
            ) {
                Text("${sizeNames[item.size] ?: item.size} · ${formatPrice(item.price)}", style = scaled(BumpScale.small(), FontWeight.Normal), color = c.ink)
                ColorIcon(BumpIcons.Pencil, w * 0.055f, fill = c.turmeric, contentDescription = edit)
            }
        }
        // mockup: hàng cao 0,2W, nút viên thuốc và "Xoá" xếp sát nhau (không dùng BumpTextLink cao 48dp)
        Column(horizontalAlignment = Alignment.End, verticalArrangement = Arrangement.spacedBy(2.dp)) {
            Pill(
                stringResource(if (item.available) R.string.mystore_available else R.string.mystore_sold_out),
                if (item.available) c.moss else c.brick, seed = 520 + index % 7,
            ) { if (!busy) onAvailable(item, !item.available) }
            Text(
                stringResource(R.string.mystore_remove),
                style = scaled(BumpScale.small(), FontWeight.Bold).copy(textDecoration = androidx.compose.ui.text.style.TextDecoration.Underline),
                color = c.brick,
                modifier = Modifier.clickable(role = Role.Button) { if (!busy) onRemove(item) }.padding(horizontal = 8.dp, vertical = 4.dp),
            )
        }
    }
}

/**
 * S1 Sửa giá món (mockup CQ2 màn 2): hộp thoại trên màn "Quán của tôi" (không có header riêng). Sticker, tên, "Cỡ: Vừa",
 * ô giá bàn phím số (35.000 đ), nút viên thuốc Còn bán / Hết món (app chưa có công tắc gạt), Hủy / Lưu.
 * API: PATCH /users/me/store/menu/:food_id/:size {"price", "is_available"}.
 */
@Composable
internal fun PriceDialog(item: OwnMenuItem, sizeNames: Map<String, String>, busy: Boolean, onSave: (String, Boolean) -> Unit, onDismiss: () -> Unit) {
    val c = BumpTheme.colors
    val shape = BumpTheme.shapes.card
    val w = BumpScale.w().dp
    var price by rememberSaveable(item) { mutableStateOf(serverPrice(item.price)?.toString().orEmpty()) }
    var available by rememberSaveable(item) { mutableStateOf(item.available) }
    ScaledDialog(onDismiss, scrollInsideCard = true) {
        // Ưu tiên ô giá và hàng Hủy / Lưu khi bàn phím số chiếm gần nửa màn hình.
        val keyboardOpen = WindowInsets.ime.getBottom(LocalDensity.current) > 0
        Column(
            Modifier.width(w * 0.78f).clip(shape).background(c.paper).paperGrain(c.ink, seed = 82)
                .handBorder(c.ink, shape, seed = 81, width = 3.dp)
                .padding(vertical = 5.dp)
                .verticalScroll(rememberScrollState())
                .padding(horizontal = w * 0.06f, vertical = if (keyboardOpen) 8.dp else w * 0.06f - 5.dp),
            verticalArrangement = Arrangement.spacedBy(if (keyboardOpen) 8.dp else w * 0.04f),
            horizontalAlignment = Alignment.CenterHorizontally,
        ) {
            if (!keyboardOpen) FoodSticker(item.foodName, size = w * 0.3f, food = item.foodName)
            Column(horizontalAlignment = Alignment.CenterHorizontally) {
                val nameStyle = if (keyboardOpen) scaled(BumpScale.row(), FontWeight.Bold) else dialogTitle()
                val sizeStyle = scaled(if (keyboardOpen) BumpScale.small() else BumpScale.row(), FontWeight.Normal)
                Text(item.foodName, style = nameStyle, color = c.ink, textAlign = TextAlign.Center)
                Text(stringResource(R.string.mystore_price_size, sizeNames[item.size] ?: item.size), style = sizeStyle, color = c.ink)
            }
            BumpTextField(
                price, { price = priceInput(it) }, Modifier.fillMaxWidth(),
                placeholder = stringResource(R.string.mystore_price),
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number, imeAction = ImeAction.Done),
                visualTransformation = DongPrice, seed = 533,
            )
            Pill(stringResource(if (available) R.string.mystore_available else R.string.mystore_sold_out), if (available) c.moss else c.brick, seed = 534, large = true) {
                available = !available
            }
            Row(horizontalArrangement = Arrangement.spacedBy(w * 0.03f)) {
                BumpOutlineButton(stringResource(R.string.common_cancel), onDismiss, Modifier.weight(1f))
                BumpButton(stringResource(R.string.settings_save), { onSave(price, available) }, Modifier.weight(1f), loading = busy)
            }
        }
    }
}

/** Chỉ định dạng phần hiển thị. Giữ nguyên chuỗi gốc để bàn phím không phải đặt lại con trỏ. */
internal val DongPrice = VisualTransformation { text ->
    if (text.isEmpty() || text.any { it !in '0'..'9' }) TransformedText(text, OffsetMapping.Identity)
    else {
        val digits = text.text
        val grouped = digits.reversed().chunked(3).joinToString(".").reversed()
        TransformedText(AnnotatedString("$grouped đ"), object : OffsetMapping {
            // Tại dấu phân nhóm, cả hai phía đều chỉ tới cùng một vị trí trong chuỗi gốc.
            override fun originalToTransformed(offset: Int): Int =
                if (offset == 0) 0 else offset + (digits.length - 1) / 3 - (digits.length - offset) / 3

            override fun transformedToOriginal(offset: Int): Int =
                grouped.take(offset).count { it != '.' }
        })
    }
}

/** "25000" / "25000.00" -> "25.000 đ" */
internal fun formatPrice(price: String): String {
    val n = serverPrice(price) ?: return price
    return formatThousands(n) + " đ"
}

/** 35000 -> "35.000" (dấu chấm ngăn nghìn, không phụ thuộc ngôn ngữ máy). */
internal fun formatThousands(n: Long): String = String.format(Locale.US, "%,d", n).replace(',', '.')

/** Giá server trả ("35000", "35000.00") -> 35000; sai dạng -> null. */
internal fun serverPrice(price: String): Long? = price.trim().toBigDecimalOrNull()?.toLong()

// Chỉ bỏ định dạng của giá hợp lệ khi dán. Giữ chuỗi sai để báo lỗi thay vì đổi số tiền.
private val dongPattern = Regex("""(?:[0-9]+|[0-9]{1,3}(?:[. ][0-9]{3})+)(?: ?[đ₫])?""")
internal fun priceInput(text: String): String = if (dongPattern.matches(text.trim())) text.filter(Char::isDigit) else text

internal fun parsePrice(text: String): Long? =
    priceInput(text).takeIf { s -> s.all { it in '0'..'9' } }?.toLongOrNull()?.takeIf { it in 1..99_999_999L }

/**
 * Thêm món: ô tìm + tối đa 6 món của danh mục; chọn món -> chọn cỡ (cỡ món đó có) + giá -> "Thêm".
 * Không thấy món -> sang Gợi ý món (admin thêm vào danh mục rồi chủ quán chọn).
 */
@Composable
private fun AddDishDialog(
    foods: List<FoodOption>,
    sizeNames: Map<String, String>,
    busy: Boolean,
    onSearch: (String) -> Unit,
    onAdd: (FoodOption, String, String) -> Unit,
    onSuggest: () -> Unit,
    onDismiss: () -> Unit,
) {
    val c = BumpTheme.colors
    var q by rememberSaveable { mutableStateOf("") }
    var picked by remember { mutableStateOf<FoodOption?>(null) }
    var size by rememberSaveable { mutableStateOf("") }
    var price by rememberSaveable { mutableStateOf("") }
    val food = picked
    BumpDialog(
        title = stringResource(R.string.mystore_add_dish),
        onDismiss = onDismiss,
        buttons = {
            if (food != null) {
                BumpButton(stringResource(R.string.mystore_add), { onAdd(food, size, price) }, Modifier.fillMaxWidth(), loading = busy)
                BumpOutlineButton(stringResource(R.string.mystore_pick_other), { picked = null }, Modifier.fillMaxWidth())
            } else {
                BumpOutlineButton(stringResource(R.string.common_cancel), onDismiss, Modifier.fillMaxWidth())
            }
        },
    ) {
        if (food == null) {
            BumpTextField(
                q, { q = it; onSearch(it) }, Modifier.fillMaxWidth(),
                placeholder = stringResource(R.string.mystore_search_food), icon = BumpIcons.Search,
                keyboardOptions = KeyboardOptions(imeAction = ImeAction.Search), seed = 531,
            )
            Column(Modifier.fillMaxWidth()) {
                foods.take(6).forEach { f ->
                    Text(
                        f.name, style = scaled(BumpScale.row(), FontWeight.SemiBold), color = c.ink, maxLines = 1,
                        modifier = Modifier.fillMaxWidth().clickable(role = Role.Button) {
                            picked = f
                            size = f.sizes.firstOrNull().orEmpty()
                            price = ""
                        }.padding(vertical = 8.dp),
                    )
                }
            }
            BumpTextLink(stringResource(R.string.mystore_food_missing), onSuggest, textSize = BumpScale.small())
        } else {
            Text(food.name, style = scaled(BumpScale.section(), FontWeight.Bold), color = c.ink, textAlign = TextAlign.Center)
            FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                food.sizes.forEach { code ->
                    val label = sizeNames[code] ?: code
                    if (code == size) BumpButton(label, {}, textSize = BumpScale.small(), horizontalPadding = 12.dp)
                    else BumpOutlineButton(label, { size = code }, textSize = BumpScale.small(), horizontalPadding = 12.dp)
                }
            }
            BumpTextField(
                price, { price = priceInput(it) }, Modifier.fillMaxWidth(),
                placeholder = stringResource(R.string.mystore_price),
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number, imeAction = ImeAction.Done),
                visualTransformation = DongPrice, seed = 532,
            )
        }
    }
}

// ======================= S7 Poster QR =======================

/**
 * Mã QR check-in (mockup CQ3 màn 3): bản xem trước poster A6 (SellerPoster.kt) có bóng đổ phẳng màu mực theo dáng tem,
 * câu hướng dẫn, "Lưu ảnh" (cả poster vào Ảnh / SAN) và "Chia sẻ" (lưu rồi mở bảng chia sẻ Android với ảnh đó).
 * 3 dòng chữ trên poster cố định VI / EN / JA, đọc bằng sourceString (không qua lớp dịch).
 */
@Composable
private fun QrPosterScreen(content: String, storeName: String, stickers: List<Int>, onBack: () -> Unit) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val c = BumpTheme.colors
    val text = PosterText(
        sourceString(R.string.app_name),
        listOf(sourceString(R.string.poster_scan_vi), sourceString(R.string.poster_scan_en), sourceString(R.string.poster_scan_ja)),
    )
    val preview by produceState<Bitmap?>(null, content, storeName, stickers) {
        value = withContext(Dispatchers.Default) { buildPoster(context, content, storeName, stickers, text, paperBackground = false) }
    }
    val shareTitle = stringResource(R.string.mystore_qr_share)
    var working by remember { mutableStateOf(false) }
    fun withSaved(then: (Uri) -> Unit) {
        if (working) return
        working = true
        scope.launch {
            val uri = withContext(Dispatchers.IO) {
                val bitmap = buildPoster(context, content, storeName, stickers, text, paperBackground = true)
                saveToGallery(context, bitmap, "SAN-QR-$storeName").also { bitmap.recycle() }
            }
            working = false
            if (uri == null) toast(context, R.string.common_not_supported) else then(uri)
        }
    }
    SellerScaffold(stringResource(R.string.mystore_qr_title), onBack) { w ->
        Box(Modifier.width(w * 0.8f).aspectRatio(posterAspect()).align(Alignment.CenterHorizontally), contentAlignment = Alignment.Center) {
            val bitmap = preview
            if (bitmap == null) CircularProgressIndicator(color = c.turmeric)
            else {
                val image = remember(bitmap) { bitmap.asImageBitmap() }
                // bóng đổ phẳng: chính poster tô màu mực, lệch xuống dưới phải
                Image(image, null, Modifier.fillMaxSize().offset(x = w * 0.02f, y = w * 0.02f), colorFilter = ColorFilter.tint(c.ink))
                Image(image, storeName, Modifier.fillMaxSize())
            }
        }
        Text(
            stringResource(R.string.mystore_qr_hint), style = scaled(BumpScale.small(), FontWeight.Normal), color = c.ink,
            textAlign = TextAlign.Center, modifier = Modifier.fillMaxWidth().padding(top = w * 0.02f),
        )
        Row(horizontalArrangement = Arrangement.spacedBy(w * 0.03f)) {
            BumpButton(stringResource(R.string.mystore_qr_save), { withSaved { toast(context, R.string.mystore_qr_saved) } }, Modifier.weight(1f), loading = working)
            BumpOutlineButton(shareTitle, {
                withSaved { uri ->
                    val send = Intent(Intent.ACTION_SEND).setType("image/png").putExtra(Intent.EXTRA_STREAM, uri)
                        .addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
                    context.startActivity(Intent.createChooser(send, shareTitle))
                }
            }, Modifier.weight(1f))
        }
    }
}

/** Mã QR trần (Thẻ quán Trang 9 dùng ô QR riêng). */
internal fun qrBitmap(content: String, size: Int = 720): Bitmap {
    val m = QRCodeWriter().encode(content, BarcodeFormat.QR_CODE, size, size, mapOf(EncodeHintType.MARGIN to 2))
    val px = IntArray(size * size) { if (m[it % size, it / size]) android.graphics.Color.BLACK else android.graphics.Color.WHITE }
    return Bitmap.createBitmap(px, size, size, Bitmap.Config.ARGB_8888)
}

/**
 * Lưu PNG vào Ảnh/SAN, trả link MediaStore (dùng luôn để chia sẻ, không cần FileProvider). Chỉ Android 10+ (MediaStore không
 * cần quyền); máy cũ hơn trả null.
 */
private fun saveToGallery(context: Context, bitmap: Bitmap, name: String): Uri? {
    if (Build.VERSION.SDK_INT < 29) return null
    val values = ContentValues().apply {
        put(MediaStore.Images.Media.DISPLAY_NAME, "${name.replace(Regex("[^\\p{L}\\p{N}-]+"), "-")}.png")
        put(MediaStore.Images.Media.MIME_TYPE, "image/png")
        put(MediaStore.Images.Media.RELATIVE_PATH, Environment.DIRECTORY_PICTURES + "/SAN")
    }
    val resolver = context.contentResolver
    val uri = resolver.insert(MediaStore.Images.Media.EXTERNAL_CONTENT_URI, values) ?: return null
    val ok = runCatching { resolver.openOutputStream(uri)?.use { bitmap.compress(Bitmap.CompressFormat.PNG, 100, it) } == true }.getOrDefault(false)
    return if (ok) uri else null.also { resolver.delete(uri, null, null) }
}

// ======================= Thêm / sửa quán =======================

/**
 * Thêm quán ([edit] = false: hiện ngay trên bản đồ) / Sửa quán của tôi (mockup CQ2 màn 1). Vị trí: kéo bản đồ cho ghim giữa
 * nằm đúng quán, nút "Vị trí của tôi" ở góc bản đồ, hoặc "Tìm địa chỉ này trên bản đồ"; lưu thì hỏi lại ghim (CT-03). Ảnh: thêm quán thì gửi kèm lúc tạo; sửa quán thì thêm / xoá có hiệu
 * lực ngay. Ô nhập theo kiểu Field có sẵn (icon trái, chữ gợi ý), không dùng kiểu nhãn nằm trên viền của mockup.
 */
@Composable
fun StoreFormRoute(edit: Boolean, onBack: () -> Unit, onSaved: () -> Unit) {
    val vm: StoreFormViewModel = viewModel(key = "store-form-$edit")
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val s by vm.state.collectAsStateWithLifecycle()
    val c = BumpTheme.colors
    val focus = LocalFocusManager.current // cất bàn phím để thấy bản đồ sau khi bấm tìm địa chỉ
    val locate = { scope.launch { LocationReader.current(context)?.let(vm::jumpTo) } }
    val askLocation = rememberLauncherForActivityResult(ActivityResultContracts.RequestMultiplePermissions()) { result ->
        if (result.values.any { it }) locate()
    }
    val myLocation = {
        if (LocationReader.hasPermission(context)) locate()
        else askLocation.launch(arrayOf(Manifest.permission.ACCESS_FINE_LOCATION, Manifest.permission.ACCESS_COARSE_LOCATION))
    }
    LaunchedEffect(Unit) {
        vm.start(edit)
        if (!edit && LocationReader.hasPermission(context)) locate() // quán mới: mở ở chỗ đang đứng
    }
    LaunchedEffect(s.done) { if (s.done) { toast(context, if (edit) R.string.storeform_saved else R.string.storeform_created); onSaved() } }
    val pick = rememberLauncherForActivityResult(ActivityResultContracts.PickVisualMedia()) { uri ->
        if (uri != null) scope.launch { readJpeg(context, uri)?.let(vm::addPhoto) }
    }
    val title = stringResource(if (edit) R.string.storeform_edit_title else R.string.storeform_create_title)
    if (s.loading) return StatusScreen(title, null, loading = true, onBack = onBack)
    SellerScaffold(title, onBack) { w ->
        Field(s.name, { v -> vm.update { it.copy(name = v.take(255)) } }, R.string.storeform_name, BumpIcons.Storefront, 541)
        Field(s.address, vm::setAddress, R.string.storeform_address, BumpIcons.Pin, 542)
        Field(s.phone, { v -> vm.update { it.copy(phone = v.take(20)) } }, R.string.storeform_phone, BumpIcons.HandPhone, 543, keyboard = KeyboardType.Phone)
        Row(horizontalArrangement = Arrangement.spacedBy(w * 0.03f)) {
            Field(s.openTime, { v -> vm.update { it.copy(openTime = v.take(5)) } }, R.string.storeform_open, BumpIcons.Clock, 544, Modifier.weight(1f), KeyboardType.Number, iconFill = c.turmeric)
            Field(s.closeTime, { v -> vm.update { it.copy(closeTime = v.take(5)) } }, R.string.storeform_close, BumpIcons.Clock, 545, Modifier.weight(1f), KeyboardType.Number, iconFill = c.moss)
        }
        Note(stringResource(R.string.storeform_hours_hint))
        SectionTitle(stringResource(R.string.storeform_location))
        if (s.findingAddress) CircularProgressIndicator(color = c.turmeric)
        else BumpTextLink(stringResource(R.string.storeform_find_address), { focus.clearFocus(); vm.findAddress(context.applicationContext) }, textSize = BumpScale.small())
        s.addressErrorRes?.let { Text(stringResource(it), style = scaled(BumpScale.small(), FontWeight.SemiBold), color = c.brick) }
        if (s.addressHits.isNotEmpty()) {
            Note(stringResource(R.string.storeform_pick_address))
            s.addressHits.forEach { hit ->
                Text(
                    hit.label, style = scaled(BumpScale.small(), FontWeight.SemiBold), color = c.ink,
                    modifier = Modifier.fillMaxWidth().heightIn(min = 48.dp).clickable(role = Role.Button) { vm.pickAddress(hit) }.padding(vertical = 8.dp),
                )
                Divider()
            }
        }
        StoreLocationPicker(s.location, s.jump, vm::moveTo, { myLocation() }, Modifier.fillMaxWidth().height(w * 0.75f))
        Note(stringResource(if (hasVietmapKey) R.string.storeform_location_hint else R.string.storeform_location_no_map))
        SectionTitle(stringResource(R.string.storeform_photos))
        val urls = if (edit) s.images.map { it.url } else s.newImageUrls
        PhotoStrip(
            urls, s.uploading, MAX_STORE_PHOTOS, w, stamp = true, addLabel = stringResource(R.string.storeform_add_photo),
            onAdd = { pick.launch(PickVisualMediaRequest(ActivityResultContracts.PickVisualMedia.ImageOnly)) }, onRemove = vm::removePhoto,
        )
        s.errorRes?.let { Text(stringResource(it), style = scaled(BumpScale.small(), FontWeight.SemiBold), color = c.brick) }
        BumpButton(stringResource(if (edit) R.string.settings_save else R.string.storeform_create), { vm.save() }, Modifier.fillMaxWidth(), loading = s.saving)
    }
    if (s.confirmPin) {
        BumpDialog(
            title = stringResource(R.string.storeform_confirm_title),
            onDismiss = vm::closeConfirm,
            confirmText = stringResource(R.string.storeform_confirm_ok),
            onConfirm = { vm.save(pinChecked = true) },
            dismissText = stringResource(R.string.storeform_confirm_back),
        ) {
            Text(
                stringResource(R.string.storeform_confirm_body),
                style = scaled(BumpScale.row(), FontWeight.Normal), color = c.ink, textAlign = TextAlign.Center,
            )
        }
    }
}

/**
 * Bản đồ Vietmap (style gốc: có tên đường, địa điểm để dễ nhận chỗ) với ghim cố định ở giữa; kéo bản đồ xong thì tâm là
 * vị trí quán ([onMove]). [jump] đổi = dời camera tới [location]. Góc dưới phải: nút "Vị trí của tôi" (mockup CQ2).
 * Bản build không có key Vietmap: nền chàm + toạ độ.
 */
@Composable
private fun StoreLocationPicker(location: LatLng, jump: Int, onMove: (LatLng) -> Unit, onMyLocation: () -> Unit, modifier: Modifier) {
    val c = BumpTheme.colors
    val shape = BumpTheme.shapes.card
    Box(modifier.clip(shape).background(c.indigo).handBorder(c.ink, shape, seed = 546, width = 2.dp), contentAlignment = Alignment.Center) {
        if (hasVietmapKey) PickerMap(location, jump, onMove, Modifier.fillMaxSize())
        // đầu nhọn của ghim ở đúng tâm khung
        ColorIcon(BumpIcons.Pin, 44.dp, Modifier.offset(y = (-20).dp), fill = c.brick)
        if (!hasVietmapKey) {
            Text(
                "%.5f, %.5f".format(location.latitude, location.longitude),
                style = scaled(BumpScale.small(), FontWeight.SemiBold), color = c.ink,
                modifier = Modifier.align(Alignment.BottomStart).padding(8.dp).clip(BumpTheme.shapes.small).background(c.paper).padding(horizontal = 6.dp),
            )
        }
        val chip = BumpTheme.shapes.small
        Row(
            Modifier.align(Alignment.BottomEnd).padding(8.dp).clip(chip).background(c.paper).clickable(role = Role.Button, onClick = onMyLocation)
                .handBorder(c.ink, chip, seed = 547, width = 1.5.dp).padding(horizontal = 8.dp, vertical = 4.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(4.dp),
        ) {
            ColorIcon(BumpIcons.Compass, 22.dp, fill = c.brick)
            Text(stringResource(R.string.storeform_my_location), style = scaled(BumpScale.small(), FontWeight.SemiBold), color = c.ink, maxLines = 1)
        }
    }
}

@Composable
private fun PickerMap(location: LatLng, jump: Int, onMove: (LatLng) -> Unit, modifier: Modifier) {
    val c = BumpTheme.colors
    val context = LocalContext.current
    val lifecycle = LocalLifecycleOwner.current.lifecycle
    var map by remember { mutableStateOf<VietMapGL?>(null) }
    val view = remember {
        Vietmap.getInstance(context)
        val options = VietMapGLOptions.createFromAttributes(context).textureMode(true).foregroundLoadColor(c.indigo.toArgb())
        MapView(context, options).apply {
            onCreate(null)
            // form cuộn dọc giành mất cử chỉ kéo bản đồ lên / xuống: chạm vào bản đồ thì form không cuộn
            @SuppressLint("ClickableViewAccessibility") // không nuốt sự kiện, MapView vẫn tự xử lý chạm
            setOnTouchListener { v, _ -> v.parent.requestDisallowInterceptTouchEvent(true); false }
            getMapAsync { m ->
                m.uiSettings.isRotateGesturesEnabled = false
                m.uiSettings.isTiltGesturesEnabled = false
                m.uiSettings.isCompassEnabled = false
                m.moveCamera(CameraUpdateFactory.newLatLngZoom(VmLatLng(location.latitude, location.longitude), 16.5))
                m.setStyle(Style.Builder().fromUri(STYLE_URL + BuildConfig.VIETMAP_API_KEY))
                m.addOnCameraIdleListener { m.cameraPosition.target?.let { t -> onMove(LatLng(t.latitude, t.longitude)) } }
                map = m
            }
        }
    }
    DisposableEffect(lifecycle) {
        val observer = LifecycleEventObserver { _, event ->
            when (event) {
                Lifecycle.Event.ON_START -> view.onStart()
                Lifecycle.Event.ON_RESUME -> view.onResume()
                Lifecycle.Event.ON_PAUSE -> view.onPause()
                Lifecycle.Event.ON_STOP -> view.onStop()
                else -> Unit
            }
        }
        lifecycle.addObserver(observer)
        onDispose {
            lifecycle.removeObserver(observer)
            if (lifecycle.currentState.isAtLeast(Lifecycle.State.RESUMED)) view.onPause()
            if (lifecycle.currentState.isAtLeast(Lifecycle.State.STARTED)) view.onStop()
            view.onDestroy()
        }
    }
    LaunchedEffect(map, jump) {
        map?.animateCamera(CameraUpdateFactory.newLatLngZoom(VmLatLng(location.latitude, location.longitude), 16.5))
    }
    val description = stringResource(R.string.storeform_location_hint)
    AndroidView({ view }, modifier.semantics { contentDescription = description })
}

// ======================= Nhận quán có sẵn =======================

/**
 * Nhận quán có sẵn (Thẻ quán, nút "Đây là quán của tôi"; mockup CQ2 màn 3): thẻ quán đang nhận có ghim, câu dẫn, SĐT, ghi chú
 * nhiều dòng, 1–3 ảnh giấy tờ / biển hiệu -> admin duyệt.
 */
@Composable
fun ClaimStoreRoute(storeId: Long, storeName: String, onBack: () -> Unit, onSent: () -> Unit) {
    val vm: ClaimStoreViewModel = viewModel()
    LaunchedEffect(storeId) { vm.reset(storeId) }
    val s by vm.state.collectAsStateWithLifecycle()
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    LaunchedEffect(s.done) { if (s.done) { toast(context, R.string.claim_sent); onSent() } }
    val pick = rememberLauncherForActivityResult(ActivityResultContracts.PickVisualMedia()) { uri ->
        if (uri != null) scope.launch { readJpeg(context, uri)?.let(vm::addPhoto) }
    }
    SellerScaffold(stringResource(R.string.claim_title), onBack) { w ->
        ClaimedStoreCard(storeName, s.store, w)
        s.blockedRes?.let {
            Note(stringResource(it))
            return@SellerScaffold
        }
        Text(boldLead(stringResource(R.string.claim_intro, storeName)), style = scaled(BumpScale.row(), FontWeight.Normal), color = BumpTheme.colors.ink)
        Field(s.phone, { v -> vm.update { it.copy(phone = v.take(20)) } }, R.string.claim_phone, BumpIcons.HandPhone, 551, keyboard = KeyboardType.Phone)
        Field(s.note, { v -> vm.update { it.copy(note = v.take(1000)) } }, R.string.claim_note, BumpIcons.Pencil, 552, minLines = 3)
        Column {
            SectionTitle(stringResource(R.string.claim_photos))
            Note(stringResource(R.string.claim_photos_hint))
        }
        PhotoStrip(
            s.imageUrls, s.uploading, ClaimStoreViewModel.MAX_CLAIM_PHOTOS, w, stamp = false, addLabel = null,
            onAdd = { pick.launch(PickVisualMediaRequest(ActivityResultContracts.PickVisualMedia.ImageOnly)) }, onRemove = vm::removePhoto,
        )
        s.errorRes?.let { Text(stringResource(it), style = scaled(BumpScale.small(), FontWeight.SemiBold), color = BumpTheme.colors.brick) }
        BumpButton(stringResource(R.string.claim_send), { vm.send(storeId) }, Modifier.fillMaxWidth(), loading = s.sending)
    }
}

/** Thẻ quán đang nhận: ảnh quán (chưa có ảnh: tranh quán), tên, địa chỉ; ghim đỏ gạch cắm giữa mép trên. */
@Composable
private fun ClaimedStoreCard(storeName: String, store: Store?, w: Dp) {
    val c = BumpTheme.colors
    val shape = BumpTheme.shapes.card
    Box(Modifier.fillMaxWidth().padding(top = w * 0.04f)) {
        Row(
            Modifier.fillMaxWidth().clip(shape).background(c.paper).handBorder(c.ink, shape, seed = 553, width = 2.dp).padding(w * 0.035f),
            horizontalArrangement = Arrangement.spacedBy(w * 0.035f),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            val thumb = Modifier.size(w * 0.2f).clip(BumpTheme.shapes.small)
            store?.imageUrls?.firstOrNull()?.let { RemoteImage(it, null, thumb) } ?: StallPicture(thumb)
            Column(Modifier.weight(1f)) {
                Text(storeName, style = scaled(BumpScale.section(), FontWeight.Bold), color = c.ink, maxLines = 2)
                store?.address?.let { Text(it, style = scaled(BumpScale.small(), FontWeight.Normal), color = c.ink, maxLines = 2) }
            }
        }
        Image(painterResource(R.drawable.ic_pin_color), null, Modifier.align(Alignment.TopCenter).size(w * 0.1f).offset(y = -w * 0.06f).rotate(15f))
    }
}

// ======================= dùng chung =======================

/** Khung giấy kem + header ←, nội dung cuộn, đẩy lên khi có bàn phím. */
@Composable
private fun SellerScaffold(title: String, onBack: () -> Unit, content: @Composable ColumnScope.(Dp) -> Unit) {
    val c = BumpTheme.colors
    BackHandler(onBack = onBack)
    BoxWithConstraints(Modifier.fillMaxSize()) {
        val w = maxWidth
        val side = max(w * 0.05f, 16.dp)
        Scaffold(
            containerColor = c.paper,
            contentWindowInsets = WindowInsets(0, 0, 0, 0),
            topBar = { BumpHeader(title = title, start = HeaderAction(BumpIcons.Back, stringResource(R.string.cd_back), onBack)) },
        ) { inner ->
            Column(
                Modifier.padding(inner).fillMaxSize().paperGrain(c.ink, seed = 500).imePadding().navigationBarsPadding()
                    .verticalScroll(rememberScrollState()).padding(start = side, end = side, top = w * 0.05f, bottom = w * 0.08f),
                verticalArrangement = Arrangement.spacedBy(w * 0.035f),
            ) { content(w) }
        }
    }
}

@Composable
private fun Field(
    value: String,
    onChange: (String) -> Unit,
    placeholder: Int,
    icon: Int,
    seed: Int,
    modifier: Modifier = Modifier,
    keyboard: KeyboardType = KeyboardType.Text,
    iconFill: Color? = null,
    minLines: Int = 1,
) = BumpTextField(
    value, onChange, Modifier.fillMaxWidth().then(modifier),
    placeholder = stringResource(placeholder), icon = icon, iconFill = iconFill,
    keyboardOptions = KeyboardOptions(
        keyboardType = keyboard, capitalization = KeyboardCapitalization.Sentences, imeAction = if (minLines > 1) ImeAction.Default else ImeAction.Next,
    ),
    seed = seed, minLines = minLines, maxLines = if (minLines > 1) minLines + 3 else 1,
)

@Composable
private fun SectionTitle(text: String) =
    Text(text, style = scaled(BumpScale.section(), FontWeight.Bold), color = BumpTheme.colors.ink, modifier = Modifier.padding(top = 8.dp))

@Composable
private fun Note(text: String) = Text(text, style = scaled(BumpScale.small(), FontWeight.Normal), color = BumpTheme.colors.ink)

@Composable
private fun Divider() = Box(Modifier.fillMaxWidth().height(1.5.dp).background(BumpTheme.colors.ink.copy(alpha = 0.25f)))

/** Câu dạng "Câu hỏi? Phần còn lại": in đậm tới dấu hỏi đầu tiên (mockup CQ1 thẻ gợi ý, CQ2 Nhận quán). Không có dấu hỏi: giữ nguyên. */
private fun boldLead(text: String): AnnotatedString {
    val end = text.indexOfFirst { it == '?' || it == '？' }
    if (end < 0 || end == text.lastIndex) return AnnotatedString(text)
    return buildAnnotatedString {
        withStyle(SpanStyle(fontWeight = FontWeight.Bold)) { append(text.substring(0, end + 1)) }
        append(text.substring(end + 1))
    }
}

/** Nút phụ có icon trái (mockup CQ1: "✎ Sửa quán", "Mã QR", cao 0,145W): dáng BumpOutlineButton; [icon] null = nút chữ. */
@Composable
private fun IconOutlineButton(text: String, icon: Int?, onClick: () -> Unit, modifier: Modifier = Modifier, seed: Int) {
    val c = BumpTheme.colors
    val shape = BumpTheme.shapes.button
    Row(
        modifier.height(BumpScale.w().dp * 0.145f).clip(shape).background(c.paper).clickable(role = Role.Button, onClick = onClick)
            .handBorder(c.ink, shape, seed = seed).padding(horizontal = 10.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(8.dp, Alignment.CenterHorizontally),
    ) {
        if (icon != null) ColorIcon(icon, BumpScale.w().dp * 0.075f, fill = c.turmeric)
        FittedLabel(text, buttonText().copy(color = c.ink), Modifier.weight(1f, fill = false))
    }
}

/** Nút viên thuốc "Còn bán" (viền xanh rêu) / "Hết món" (viền đỏ gạch), chữ cùng màu viền. [large] = cỡ chữ hàng (hộp S1). */
@Composable
private fun Pill(text: String, color: Color, seed: Int, large: Boolean = false, onClick: () -> Unit) {
    val c = BumpTheme.colors
    val shape = RoundedCornerShape(percent = 50)
    Box(
        Modifier.heightIn(min = if (large) 48.dp else 32.dp).clip(shape).background(c.paper).clickable(role = Role.Button, onClick = onClick)
            .handBorder(color, shape, seed = seed, width = 2.dp).padding(horizontal = if (large) 22.dp else 12.dp, vertical = 4.dp),
        contentAlignment = Alignment.Center,
    ) {
        Text(text, style = scaled(if (large) BumpScale.row() else BumpScale.small(), FontWeight.SemiBold), color = color, maxLines = 1)
    }
}

/**
 * Hàng ảnh (mockup CQ2): [stamp] = true (Sửa quán) mỗi ảnh trong khung tem vàng nghệ; false (Nhận quán) ô vuông viền mực.
 * Mỗi ảnh có nút × kem viền mực ở góc; ô cuối viền nét đứt có dấu "+" (và [addLabel]) khi chưa đủ [max].
 * 3 ô vừa 1 hàng; nhiều hơn thì cuộn ngang.
 */
@Composable
private fun PhotoStrip(
    urls: List<String>,
    uploading: Boolean,
    max: Int,
    w: Dp,
    stamp: Boolean,
    addLabel: String?,
    onAdd: () -> Unit,
    onRemove: (Int) -> Unit,
) {
    val c = BumpTheme.colors
    val shape = BumpTheme.shapes.small
    val tile = w * 0.28f
    val tileHeight = if (stamp) tile * 713f / 590f else tile // khung tem dọc 590×713
    val removeLabel = stringResource(R.string.mystore_remove)
    Row(Modifier.horizontalScroll(rememberScrollState()), horizontalArrangement = Arrangement.spacedBy(w * 0.03f), verticalAlignment = Alignment.CenterVertically) {
        urls.forEachIndexed { i, url ->
            Box(Modifier.size(tile, tileHeight)) {
                if (stamp) StampFrame(c.turmeric, Modifier.fillMaxSize(), tilt = 0f) { RemoteImage(url, null, Modifier.fillMaxSize()) }
                else Box(Modifier.fillMaxSize().clip(shape).handBorder(c.ink, shape, seed = 560 + i, width = 1.5.dp)) { RemoteImage(url, null, Modifier.fillMaxSize()) }
                Text(
                    "×", style = scaled(BumpScale.small(), FontWeight.Bold), color = c.ink,
                    modifier = Modifier.align(Alignment.TopEnd).padding(2.dp).clip(shape).background(c.paper)
                        .clickable(role = Role.Button) { onRemove(i) }.semantics { contentDescription = removeLabel }
                        .handBorder(c.ink, shape, seed = 570 + i, width = 1.5.dp).padding(horizontal = 7.dp),
                )
            }
        }
        if (uploading) Box(Modifier.size(tile, tileHeight), contentAlignment = Alignment.Center) { CircularProgressIndicator(color = c.turmeric) }
        else if (urls.size < max) {
            val add = addLabel ?: stringResource(R.string.storeform_add_photo)
            Column(
                Modifier.size(tile, tileHeight).clip(shape).clickable(role = Role.Button, onClickLabel = add, onClick = onAdd).dashedBorder(c.ink)
                    .semantics { contentDescription = add },
                verticalArrangement = Arrangement.Center,
                horizontalAlignment = Alignment.CenterHorizontally,
            ) {
                Text("+", style = scaled(BumpScale.section(), FontWeight.Bold).copy(fontSize = BumpScale.section() * 1.6f), color = c.turmeric)
                if (addLabel != null) Text(addLabel, style = scaled(BumpScale.small(), FontWeight.SemiBold), color = c.ink, maxLines = 1)
            }
        }
    }
}

/** Viền nét đứt màu [color] (ô "Thêm ảnh", mockup CQ2): code chỉ vẽ viền (spec 1.16). */
private fun Modifier.dashedBorder(color: Color) = drawBehind {
    val stroke = 2.dp.toPx()
    drawRoundRect(
        color = color,
        topLeft = androidx.compose.ui.geometry.Offset(stroke / 2, stroke / 2),
        size = androidx.compose.ui.geometry.Size(size.width - stroke, size.height - stroke),
        cornerRadius = CornerRadius(10.dp.toPx()),
        style = Stroke(width = stroke, pathEffect = PathEffect.dashPathEffect(floatArrayOf(10.dp.toPx(), 6.dp.toPx()))),
    )
}
