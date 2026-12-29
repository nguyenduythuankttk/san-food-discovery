package com.pbl4.food.v2.ui.notifications

import com.pbl4.food.v2.ui.i18n.translatedText
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Immutable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import com.pbl4.food.v2.ui.i18n.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.Dp
import com.pbl4.food.v2.R
import com.pbl4.food.v2.data.PhotoCall
import com.pbl4.food.v2.ui.components.BumpBottomNav
import com.pbl4.food.v2.ui.components.BumpHeader
import com.pbl4.food.v2.ui.components.BumpIcons
import com.pbl4.food.v2.ui.components.BumpScale
import com.pbl4.food.v2.ui.components.BumpTab
import com.pbl4.food.v2.ui.components.ColorIcon
import com.pbl4.food.v2.ui.components.EmptyState
import com.pbl4.food.v2.ui.components.FoodSticker
import com.pbl4.food.v2.ui.components.HeaderAction
import com.pbl4.food.v2.ui.components.handBorder
import com.pbl4.food.v2.ui.components.paperGrain
import com.pbl4.food.v2.ui.components.scaled
import com.pbl4.food.v2.ui.contribute.CallPicture
import com.pbl4.food.v2.ui.theme.BumpTheme

/** Loại thông báo: quyết định hình bên trái thẻ. */
enum class NotificationKind { Reaction, NearbyStore, Unlocked, Comment, PhotoCall }

/**
 * 1 thông báo. [timeText] là nhãn nguồn tiếng Việt ("5 phút", "Hôm qua"), dịch lúc hiển thị; [foodLabel] = mã món cho sticker
 * (loại Unlocked). [lang] = tiếng của [text], [timeText]. [photoCall]: loại PhotoCall, [timeText] là số ảnh đã nhận.
 */
@Immutable
data class NotificationItem(
    val id: String,
    val kind: NotificationKind,
    val text: String,
    val timeText: String,
    val unread: Boolean,
    val foodLabel: String? = null,
    val lang: String = "vi",
    val photoCall: PhotoCall? = null,
)

@Immutable
data class NotificationsUiState(
    val items: List<NotificationItem> = emptyList(),
    val loading: Boolean = false,
    val errorRes: Int? = null,
)

/**
 * Thông báo (tab chuông, mockup bump-man-thieu-1.png màn trái): header ☰ / "Thông báo" / trống; danh sách thẻ giấy kem
 * viền mực, mỗi thẻ: hình bên trái (tim đỏ gạch, ghim đỏ gạch, sticker món, 2 bong bóng chat), chữ 2 dòng, giờ nhỏ
 * góc phải dưới, chấm vàng nắng góc phải trên = chưa đọc. Thanh dưới: chuông sáng.
 * Server CHƯA có API thông báo chung (Cần backend): app thật chỉ có thẻ lời nhờ góp ảnh ([NotificationsRoute]).
 */
@Composable
fun NotificationsScreen(
    state: NotificationsUiState,
    onMenu: () -> Unit,
    onOpen: (NotificationItem) -> Unit,
    onSelectTab: (BumpTab) -> Unit,
    modifier: Modifier = Modifier,
    onRetry: () -> Unit = {},
) {
    val c = BumpTheme.colors
    BoxWithConstraints(modifier.fillMaxSize()) {
        val w = maxWidth
        Scaffold(
            containerColor = c.paper,
            contentWindowInsets = WindowInsets(0, 0, 0, 0),
            topBar = {
                BumpHeader(
                    title = stringResource(R.string.notifications_title),
                    start = HeaderAction(BumpIcons.Menu, stringResource(R.string.cd_menu), onMenu),
                )
            },
            bottomBar = { BumpBottomNav(selected = BumpTab.Notifications, onSelect = onSelectTab) },
        ) { inner ->
            Box(Modifier.padding(inner).fillMaxSize().paperGrain(c.ink, seed = 301)) {
                when {
                    state.loading -> CircularProgressIndicator(color = c.turmeric, modifier = Modifier.align(Alignment.Center))
                    state.items.isEmpty() -> EmptyState(
                        text = stringResource(state.errorRes ?: R.string.notifications_empty),
                        picture = { ColorIcon(BumpIcons.Bell, w * 0.3f, fill = c.paper, stroke = c.ink.copy(alpha = 0.35f)) },
                        buttonText = state.errorRes?.let { stringResource(R.string.common_retry) },
                        onButton = onRetry,
                    )
                    // số đo mockup: thẻ rộng 0,87W, cao ≈ 0,30W, cách nhau 0,045W, lề trên 0,05W
                    else -> LazyColumn(
                        contentPadding = PaddingValues(horizontal = w * 0.065f, vertical = w * 0.05f),
                        verticalArrangement = Arrangement.spacedBy(w * 0.05f),
                    ) {
                        items(state.items, key = { it.id }) { item -> NotificationCard(item, w) { onOpen(item) } }
                    }
                }
            }
        }
    }
}

@Composable
private fun NotificationCard(item: NotificationItem, w: Dp, onClick: () -> Unit) {
    val c = BumpTheme.colors
    val shape = BumpTheme.shapes.card
    val unread = stringResource(R.string.cd_notification_unread)
    val text = translatedText(item.text, item.lang)
    Box(
        Modifier
            .fillMaxWidth()
            .heightIn(min = w * 0.32f)
            .clip(shape)
            .background(c.paper)
            .clickable(role = Role.Button, onClick = onClick)
            .handBorder(c.ink, shape, seed = 302 + item.id.hashCode() % 7)
            .semantics(mergeDescendants = true) { if (item.unread) contentDescription = "$unread. $text" },
    ) {
        Row(
            Modifier.fillMaxWidth().padding(start = w * 0.04f, end = w * 0.06f, top = w * 0.04f, bottom = w * 0.07f),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(w * 0.045f),
        ) {
            val icon = w * 0.165f
            when (item.kind) {
                NotificationKind.Reaction -> ColorIcon(BumpIcons.Heart, icon, fill = c.brick)
                NotificationKind.NearbyStore -> ColorIcon(BumpIcons.Pin, icon, fill = c.brick)
                NotificationKind.Unlocked -> FoodSticker("", size = icon, food = item.foodLabel)
                NotificationKind.Comment -> ColorIcon(BumpIcons.ChatDouble, icon, fill = c.turmeric)
                NotificationKind.PhotoCall -> item.photoCall?.let { CallPicture(it, icon) }
            }
            Text(text, style = scaled(BumpScale.row(), FontWeight.SemiBold), color = c.ink, modifier = Modifier.weight(1f))
        }
        Text(
            translatedText(item.timeText, item.lang),
            style = scaled(BumpScale.small(), FontWeight.Normal),
            color = c.ink,
            modifier = Modifier.align(Alignment.BottomEnd).padding(end = w * 0.035f, bottom = w * 0.02f),
        )
        if (item.unread) {
            Box(
                Modifier
                    .align(Alignment.TopEnd)
                    .padding(top = w * 0.03f, end = w * 0.03f)
                    .size(w * 0.035f)
                    .background(c.sun, CircleShape),
            )
        }
    }
}

// ---------- dữ liệu giả cho @Preview và màn debug (chữ đúng mockup) ----------

internal val PreviewNotifications = NotificationsUiState(
    listOf(
        NotificationItem("1", NotificationKind.Reaction, "Thảo thích bài của bạn", "5 phút", unread = true),
        NotificationItem("2", NotificationKind.NearbyStore, "Bún bò mụ Rơi cách bạn 120 m", "1 giờ", unread = true),
        NotificationItem("3", NotificationKind.Unlocked, "Bạn vừa mở khóa Mì Quảng", "Hôm qua", unread = false, foodLabel = "mi_quang"),
        NotificationItem("4", NotificationKind.Comment, "2 bình luận mới", "Hôm qua", unread = false),
    ),
)

@Preview(name = "Thông báo 360×800", widthDp = 360, heightDp = 800)
@Composable
private fun NotificationsPreview() = BumpTheme { NotificationsScreen(PreviewNotifications, {}, {}, {}) }

@Preview(name = "Thông báo trống 360×640", widthDp = 360, heightDp = 640)
@Composable
private fun NotificationsEmptyPreview() = BumpTheme { NotificationsScreen(NotificationsUiState(), {}, {}, {}) }
