package com.pbl4.food.v2.ui.menu

import androidx.activity.compose.BackHandler
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.slideInHorizontally
import androidx.compose.animation.slideOutHorizontally
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import com.pbl4.food.v2.ui.i18n.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import com.pbl4.food.v2.R
import com.pbl4.food.v2.ui.components.BumpIcons
import com.pbl4.food.v2.ui.components.BumpLogo
import com.pbl4.food.v2.ui.components.FittedLabel
import com.pbl4.food.v2.ui.components.BumpScale
import com.pbl4.food.v2.ui.components.ColorIcon
import com.pbl4.food.v2.ui.components.FoodSticker
import com.pbl4.food.v2.ui.components.handBorder
import com.pbl4.food.v2.ui.components.paperGrain
import com.pbl4.food.v2.ui.components.scaled
import com.pbl4.food.v2.ui.theme.BumpTheme
import com.pbl4.food.v2.ui.theme.isCompactHeight

/** 6 mục của Menu ☰ theo mockup + "Gợi ý món" (thêm 22/11), "Quán dọc đường" (thêm 29/12): không có trong mockup. */
enum class MenuItem(val label: Int) {
    Map(R.string.menu_map),
    Along(R.string.along_title),
    Regions(R.string.menu_regions),
    Profile(R.string.menu_profile),
    /** chỉ hiện với chủ quán */
    MyStore(R.string.menu_my_store),
    Community(R.string.menu_community),
    Settings(R.string.menu_settings),
    Suggest(R.string.menu_suggest),
    About(R.string.menu_about),
}

/**
 * Menu ☰ (mockup bump-man-thieu-1.png màn giữa): ngăn kéo trượt từ trái rộng 0,8W, nền giấy kem viền mực; phần màn
 * còn lại phủ lớp chàm mờ, bấm vào để đóng. Đầu ngăn kéo: logo S + chữ "SAN" đậm. 6 dòng icon + chữ; dòng đang mở
 * nền vàng nắng viền mực. Vẽ đè lên màn hiện tại ([open] = false thì không chiếm chỗ).
 * Icon "Giới thiệu" = `ic_info` (lượt E, chữ i trong tròn vàng nghệ).
 */
@Composable
fun MenuDrawer(open: Boolean, selected: MenuItem?, onPick: (MenuItem) -> Unit, onDismiss: () -> Unit, items: List<MenuItem> = MenuItem.entries) {
    val c = BumpTheme.colors
    if (open) BackHandler(onBack = onDismiss)
    BoxWithConstraints(Modifier.fillMaxSize()) {
        val w = maxWidth
        AnimatedVisibility(open, enter = fadeIn(), exit = fadeOut()) {
            Box(
                Modifier
                    .fillMaxSize()
                    .background(c.indigo.copy(alpha = 0.72f))
                    .clickable(interactionSource = remember { MutableInteractionSource() }, indication = null, onClick = onDismiss),
            )
        }
        AnimatedVisibility(open, enter = slideInHorizontally { -it }, exit = slideOutHorizontally { -it }) {
            Column(
                Modifier
                    .width(w * 0.8f)
                    .fillMaxHeight()
                    .background(c.paper)
                    .paperGrain(c.ink, seed = 311)
                    .statusBarsPadding()
                    .navigationBarsPadding() // dòng cuối không nằm dưới nút Back/Home của máy
                    .padding(top = w * 0.06f),
            ) {
                val compact = isCompactHeight
                // đầu ngăn kéo: logo 0,28W + "SAN" chữ hẹp đậm 0,22W (đo mockup bump-man-thieu-1)
                Row(Modifier.padding(start = w * 0.06f, bottom = if (compact) w * 0.055f else w * 0.2f, end = 12.dp), verticalAlignment = Alignment.CenterVertically) {
                    BumpLogo(w * if (compact) 0.2f else 0.28f)
                    FittedLabel(
                        stringResource(R.string.app_name),
                        style = scaled(BumpScale.sp(if (compact) 0.16f else 0.22f, 56f, 90f), FontWeight.Bold).copy(color = c.ink),
                        modifier = Modifier.padding(start = w * 0.035f),
                    )
                }
                // 7 dòng cao hơn máy 16:9 (360x640dp): cho cuộn
                Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(w * 0.03f)) {
                    items.forEach { item ->
                        MenuRow(item, item == selected, w) { onPick(item) }
                    }
                }
            }
        }
        // viền mực phải của ngăn kéo (vẽ riêng để không bị cắt bởi nền)
        if (open) Box(Modifier.offset(x = w * 0.8f - 1.5.dp).width(3.dp).fillMaxHeight().background(c.ink))
    }
}

@Composable
private fun MenuRow(item: MenuItem, selected: Boolean, w: Dp, onClick: () -> Unit) {
    val c = BumpTheme.colors
    val shape = BumpTheme.shapes.small
    Row(
        Modifier
            .padding(horizontal = w * 0.05f)
            .fillMaxWidth()
            .height(w * if (isCompactHeight) 0.16f else 0.2f)
            .clip(shape)
            .then(if (selected) Modifier.background(c.sun).handBorder(c.ink, shape, seed = 312, width = 2.dp) else Modifier)
            .clickable(role = Role.Button, onClick = onClick)
            .semantics { this.selected = selected }
            .padding(horizontal = w * 0.04f),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(w * 0.05f),
    ) {
        Box(Modifier.size(w * 0.13f), contentAlignment = Alignment.Center) { MenuIcon(item, w * 0.13f) }
        // đo 15/11: chữ hoa mockup 0,074W, thang hàng 0,075W ra 0,054W (−27%). Cỡ 0,103W làm "Cộng đồng" xuống dòng
        // (cần ≈ 0,425W, lòng hàng còn 0,43W) -> 0,098W (chữ hoa 0,070W, −5%), 1 dòng
        FittedLabel(stringResource(item.label), scaled(BumpScale.sp(0.098f, 30f, 40f), FontWeight.SemiBold).copy(color = c.ink))
    }
}

@Composable
private fun MenuIcon(item: MenuItem, size: Dp) {
    val c = BumpTheme.colors
    when (item) {
        MenuItem.Map -> ColorIcon(BumpIcons.Pin, size)
        MenuItem.Along -> ColorIcon(BumpIcons.Footprints, size)
        // Ba miền: 3 sticker món xếp tháp như mockup (ảnh có sẵn, không vẽ code)
        MenuItem.Regions -> Box(Modifier.size(size)) {
            FoodSticker("", size = size * 0.55f, food = "pho", modifier = Modifier.align(Alignment.TopCenter))
            FoodSticker("", size = size * 0.55f, food = "bun_bo_hue", modifier = Modifier.align(Alignment.BottomStart))
            FoodSticker("", size = size * 0.55f, food = "mi_quang", modifier = Modifier.align(Alignment.BottomEnd))
        }
        MenuItem.Profile -> ColorIcon(BumpIcons.Person, size, fill = c.turmeric)
        MenuItem.MyStore -> ColorIcon(BumpIcons.Storefront, size, fill = c.turmeric)
        MenuItem.Community -> ColorIcon(BumpIcons.ChatDouble, size, fill = c.turmeric)
        MenuItem.Settings -> ColorIcon(BumpIcons.Settings, size, fill = c.turmeric)
        MenuItem.Suggest -> ColorIcon(BumpIcons.Bulb, size, fill = c.sun)
        // icon i vẽ tay (lượt E, ảnh màu sẵn, không tô lại); ảnh cắt sát nên thu 0,9 cho cùng cỡ nhìn với icon khác
        MenuItem.About -> androidx.compose.foundation.Image(
            androidx.compose.ui.res.painterResource(R.drawable.ic_info), contentDescription = null, modifier = Modifier.size(size * 0.9f),
        )
    }
}

@Preview(name = "Menu 360×800", widthDp = 360, heightDp = 800)
@Composable
private fun MenuPreview() = BumpTheme { MenuDrawer(open = true, selected = MenuItem.Map, onPick = {}, onDismiss = {}) }
