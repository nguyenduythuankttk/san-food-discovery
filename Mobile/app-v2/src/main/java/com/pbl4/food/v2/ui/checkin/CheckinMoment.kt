package com.pbl4.food.v2.ui.checkin

import androidx.activity.compose.BackHandler
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.rotate
import androidx.compose.ui.draw.scale
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.res.painterResource
import com.pbl4.food.v2.ui.i18n.stringResource
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.pbl4.food.v2.R
import com.pbl4.food.v2.data.NearbyStoreHit
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.draw.clip
import androidx.compose.ui.semantics.Role
import com.pbl4.food.v2.ui.components.BumpButton
import com.pbl4.food.v2.ui.components.BumpDialog
import com.pbl4.food.v2.ui.components.BumpIcons
import com.pbl4.food.v2.ui.components.BumpOutlineButton
import com.pbl4.food.v2.ui.components.BumpScale
import com.pbl4.food.v2.ui.components.BumpTextLink
import com.pbl4.food.v2.ui.components.ColorIcon
import com.pbl4.food.v2.ui.components.FoodSticker
import com.pbl4.food.v2.ui.components.dialogBody
import com.pbl4.food.v2.ui.components.handBorder
import com.pbl4.food.v2.ui.components.paperGrain
import com.pbl4.food.v2.ui.components.scaled
import com.pbl4.food.v2.ui.theme.BumpFonts
import com.pbl4.food.v2.ui.theme.BumpTheme
import com.pbl4.food.v2.ui.theme.isCompactHeight
import com.pbl4.food.v2.ui.theme.ScaledDialog
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

/**
 * Khoảnh khắc check-in (mockup `bump-checkin.png` khung 2, spec 1.12): nền bản đồ tối (tạm: nền graffiti phủ chàm, chờ
 * Vietmap), vòng sơn vàng nắng + xanh rêu `splatter_soft` bung ra (người dùng duyệt 14/11 23:20, thay `splatter` đỏ), huy hiệu SAN `badge_bump` rơi xuống giữa màn: phóng 1,4 → 1, xoay −8° trong
 * 250 ms; dải giấy `paper_label` ghi tên quán. Tự đóng sau ≈1,8 s hoặc chạm để bỏ qua -> [onDone].
 * Chỉ hiện khi check-in LẦN ĐẦU (`first_time: true`). Bước 3 (huy hiệu bay về ghim, vệt mới) chờ bản đồ Vietmap.
 */
@Composable
fun CheckinMoment(storeName: String, onDone: () -> Unit, modifier: Modifier = Modifier, autoCloseMs: Long = 1_800) {
    val c = BumpTheme.colors
    val scale = remember { Animatable(1.4f) }
    val rotation = remember { Animatable(0f) }
    val splash = remember { Animatable(0f) }
    val label = remember { Animatable(0f) }
    BackHandler(onBack = onDone)
    LaunchedEffect(Unit) {
        launch { scale.animateTo(1f, tween(250, easing = FastOutSlowInEasing)) }
        launch { rotation.animateTo(-8f, tween(250, easing = FastOutSlowInEasing)) }
        launch { delay(150); splash.animateTo(1f, tween(250)) }
        launch { delay(300); label.animateTo(1f, tween(250)) }
        if (autoCloseMs > 0) { delay(autoCloseMs); onDone() }
    }
    val description = stringResource(R.string.checkin_done, storeName)
    BoxWithConstraints(
        modifier
            .fillMaxSize()
            .background(c.indigo)
            .clickable(interactionSource = remember { MutableInteractionSource() }, indication = null, onClick = onDone)
            .semantics { contentDescription = description; liveRegion = LiveRegionMode.Polite },
        contentAlignment = Alignment.Center,
    ) {
        val w = maxWidth
        // TODO(map): bản đồ Vietmap tối. Tạm: ảnh nền graffiti phủ chàm 70% (quy tắc 0A: không vẽ đường phố bằng code)
        Image(painterResource(R.drawable.bg_graffiti), null, Modifier.fillMaxSize().alpha(0.3f), contentScale = ContentScale.Crop)
        Column(horizontalAlignment = Alignment.CenterHorizontally) {
            Box(contentAlignment = Alignment.Center) {
                Image(
                    painterResource(R.drawable.splatter_soft), null,
                    Modifier.size(w * 0.95f).scale(0.7f + 0.3f * splash.value).alpha(splash.value),
                )
                Image(
                    painterResource(R.drawable.badge_bump), null,
                    Modifier.size(w * 0.62f).scale(scale.value).rotate(rotation.value),
                )
            }
            Box(
                // ảnh paper_label đã nghiêng sẵn ≈ −10°; xoay +5° -> tổng ≈ −5° như mockup khung 2 (đo 14/11: −4,8°)
                Modifier.offset(y = -(w * 0.22f)).width(w * 0.7f).alpha(label.value).rotate(5f),
                contentAlignment = Alignment.Center,
            ) {
                Image(painterResource(R.drawable.paper_label), null, Modifier.fillMaxWidth(), contentScale = ContentScale.FillWidth)
                Text(
                    storeName,
                    style = BumpTheme.typography.body.copy(fontFamily = BumpFonts.Hand, fontSize = BumpScale.sp(0.075f, 22f, 30f)),
                    color = c.ink,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    textAlign = TextAlign.Center,
                    modifier = Modifier.padding(horizontal = w * 0.08f),
                )
            }
        }
    }
}

/**
 * Hộp "Có phải quán X?" (spec 1.18: quét món tại quán -> quán gần nhất trong 100 m có bán món đó).
 * - 1 quán (mockup bump-man-moi-1 màn 2): sticker món [foodName] đè mép trên thẻ, "Có phải bạn đang ở / <Tên quán>? /
 *   📍 cách N m", 2 nút cạnh nhau "Không phải" | "Đúng rồi".
 * - Nhiều quán (màn 3 "Chọn quán"): "Bạn đang ở quán nào?", tối đa 3 dòng "📍 tên · N m" (gần nhất chọn sẵn, nền vàng
 *   nắng), link "Không phải quán nào", nút "Xác nhận".
 */
@Composable
fun StoreAskDialog(
    stores: List<NearbyStoreHit>, foodName: String?, onPick: (NearbyStoreHit) -> Unit, onDismiss: () -> Unit,
    foodLang: String = "vi", // tiếng của [foodName] (Candidate.lang)
) {
    if (stores.size == 1) StoreAskOne(stores[0], foodName, foodLang, onPick, onDismiss) else StoreAskMany(stores.take(3), onPick, onDismiss)
}

@Composable
private fun StoreAskOne(store: NearbyStoreHit, foodName: String?, foodLang: String, onPick: (NearbyStoreHit) -> Unit, onDismiss: () -> Unit) {
    val c = BumpTheme.colors
    val w = BumpScale.w().dp
    val shape = BumpTheme.shapes.card
    val sticker = w * 0.36f
    ScaledDialog(onDismiss) {
        Box(Modifier.width(w * 0.84f), contentAlignment = Alignment.TopCenter) {
            Column(
                Modifier
                    .padding(top = sticker * 0.55f)
                    .fillMaxWidth()
                    .clip(shape)
                    .background(c.paper)
                    .paperGrain(c.ink, seed = 82)
                    .handBorder(c.ink, shape, seed = 81, width = 3.dp)
                    .padding(start = w * 0.04f, end = w * 0.04f, top = sticker * 0.5f, bottom = w * 0.05f),
                horizontalAlignment = Alignment.CenterHorizontally,
                verticalArrangement = Arrangement.spacedBy(w * 0.015f),
            ) {
                Text(stringResource(R.string.checkin_ask_one), style = dialogBody(), color = c.ink, textAlign = TextAlign.Center)
                Text(
                    stringResource(R.string.checkin_ask_store, store.name), style = scaled(BumpScale.sp(0.095f, 28f, 38f), FontWeight.Bold),
                    color = c.ink, textAlign = TextAlign.Center,
                )
                Row(verticalAlignment = Alignment.CenterVertically) {
                    ColorIcon(BumpIcons.Pin, w * 0.075f, fill = c.brick)
                    Text(stringResource(R.string.checkin_distance, store.distanceM), style = dialogBody(), color = c.ink)
                }
                // 2 nút cạnh nhau (mỗi nút ≈ 0,34W) -> chữ nút nhỏ hơn nút thường cho vừa "Không phải"
                // đo 15/11: chữ hoa mockup 0,054W (cỡ 0,075W). "Không phải" ở 0,075W rộng hơn lòng nút -> 0,07W + lề trong 4dp
                val small = BumpScale.sp(0.07f, 22f, 28f)
                Row(Modifier.padding(top = w * 0.03f).fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(w * 0.04f)) {
                    BumpOutlineButton(stringResource(R.string.checkin_no), onDismiss, Modifier.weight(1f), textSize = small, horizontalPadding = 4.dp)
                    BumpButton(stringResource(R.string.checkin_yes), { onPick(store) }, Modifier.weight(1f), textSize = small, horizontalPadding = 4.dp)
                }
            }
            FoodSticker(foodName.orEmpty(), size = sticker, sourceLanguage = foodLang)
        }
    }
}

@Composable
private fun StoreAskMany(stores: List<NearbyStoreHit>, onPick: (NearbyStoreHit) -> Unit, onDismiss: () -> Unit) {
    val c = BumpTheme.colors
    val w = BumpScale.w().dp
    val compact = isCompactHeight
    var picked by remember { mutableIntStateOf(0) } // gần nhất chọn sẵn (server sắp gần -> xa)
    BumpDialog(
        title = stringResource(R.string.checkin_ask_many),
        onDismiss = onDismiss,
        buttons = {
            BumpTextLink(stringResource(R.string.checkin_none), onDismiss, weight = FontWeight.Normal, textSize = if (compact) 18.sp else null)
            BumpButton(stringResource(R.string.checkin_confirm), { onPick(stores[picked]) }, Modifier.fillMaxWidth())
        },
    ) {
        Column(Modifier.fillMaxWidth().selectableGroup(), verticalArrangement = Arrangement.spacedBy(if (compact) 8.dp else w * 0.035f)) {
            stores.forEachIndexed { i, s ->
                val shape = BumpTheme.shapes.button
                Row(
                    Modifier
                        .fillMaxWidth()
                        .heightIn(min = if (compact) 50.dp else BumpScale.buttonHeight())
                        .clip(shape)
                        .background(if (i == picked) c.turmeric else c.paper)
                        .selectable(selected = i == picked, role = Role.RadioButton) { picked = i }
                        .handBorder(c.ink, shape, seed = 191 + i)
                        .padding(horizontal = w * 0.02f),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(w * 0.02f),
                ) {
                    ColorIcon(BumpIcons.Pin, w * 0.065f, fill = c.brick)
                    // đo 15/11: chữ hoa mockup 0,054W (cỡ 0,075W). 0,068W còn −10,8% -> lề dòng 0,02W + cỡ 0,07W (−7%)
                    val rowStyle = scaled(if (compact) 18.sp else BumpScale.sp(0.07f, 22f, 28f), FontWeight.Normal)
                    // MOB-SCAN-011: tên và "· N m" tách 2 Text: tên dài chỉ tên xuống dòng / bị cắt, khoảng cách luôn hiện.
                    // "· N m" = checkin_store_row với tên rỗng (cả 3 bản dịch đều "%1$s · %2$d m")
                    Text(s.name, Modifier.weight(1f, fill = false), style = rowStyle, color = c.ink, maxLines = 2, overflow = TextOverflow.Ellipsis)
                    Text(stringResource(R.string.checkin_store_row, "", s.distanceM).trim(), style = rowStyle, color = c.ink, maxLines = 1, softWrap = false)
                }
            }
        }
    }
}

@Preview(name = "Khoảnh khắc check-in 360×800", widthDp = 360, heightDp = 800)
@Composable
private fun CheckinMomentPreview() = BumpTheme { CheckinMoment("Bún bò mụ Rơi", {}, autoCloseMs = 0) }
