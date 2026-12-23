package com.pbl4.food.v2.ui.community

import com.pbl4.food.v2.ui.i18n.translatedText
import androidx.compose.ui.res.painterResource
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.width
import androidx.compose.ui.unit.Dp
import com.pbl4.food.v2.ui.components.scaled
import com.pbl4.food.v2.ui.components.ColorIcon
import com.pbl4.food.v2.ui.components.BumpScale
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.foundation.Image
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.filled.Send
import androidx.compose.material.icons.filled.Edit
import androidx.compose.material.icons.filled.Favorite
import androidx.compose.material.icons.filled.Menu
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import com.pbl4.food.v2.ui.i18n.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontStyle
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.coerceIn
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.max
import com.pbl4.food.v2.ui.components.BumpButton
import com.pbl4.food.v2.data.validComment
import com.pbl4.food.v2.data.draftAfterSend
import com.pbl4.food.v2.R
import com.pbl4.food.v2.ui.common.RemoteImage
import com.pbl4.food.v2.ui.common.agoText
import com.pbl4.food.v2.ui.components.Avatar
import com.pbl4.food.v2.ui.components.BumpBottomNav
import com.pbl4.food.v2.ui.components.BumpHeader
import com.pbl4.food.v2.ui.components.BumpIcons
import com.pbl4.food.v2.ui.components.BumpTab
import com.pbl4.food.v2.ui.components.BumpTextField
import com.pbl4.food.v2.ui.components.FoodSticker
import com.pbl4.food.v2.ui.components.HeaderAction
import com.pbl4.food.v2.ui.components.StampFrame
import com.pbl4.food.v2.ui.components.handBorder
import com.pbl4.food.v2.ui.components.paperGrain
import com.pbl4.food.v2.ui.theme.BumpTheme

/** 3 nút cảm xúc của app (người dùng chốt 13/11): tim = love, ớt = wow, ngón cái = like (API PUT /posts/:id/reaction). */
enum class Reaction(val api: String, val label: Int) {
    Love("love", R.string.reaction_love),
    Chili("wow", R.string.reaction_chili),
    Like("like", R.string.reaction_like),
    ;

    companion object {
        fun ofApi(type: String?): Reaction? = entries.firstOrNull { it.api == type }
    }
}

/** API chưa trả mã ngôn ngữ nội dung; chú thích và bình luận hiện được coi là nguồn tiếng Việt. */
@Immutable
data class FeedPost(
    val id: String,
    val author: String,
    val avatarUrl: String?,
    val createdAtMillis: Long?,
    val imageUrl: String?,
    val caption: String?,
    /** số lượt theo loại API ("love" -> 3) */
    val reactions: Map<String, Int>,
    val myReaction: String?,
    val commentCount: Int,
    /** bài của người đang đăng nhập -> nút ⋯ Sửa / Xoá (A4) */
    val mine: Boolean = false,
)

/** [mine] = bình luận của người đang đăng nhập -> nút ⋯ Sửa / Xoá (A4). */
@Immutable
data class CommentItem(val id: String, val author: String, val avatarUrl: String?, val text: String, val mine: Boolean = false)

/**
 * Trang 12 — Cộng đồng (mockup bump-dot-C.png, khung phải). Bảng tin: mỗi bài là thẻ kem viền mực: tác giả + thời gian,
 * ảnh trong tem vàng nghệ nghiêng nhẹ, chú thích chữ nghiêng, 3 nút cảm xúc (nút đã chọn tô màu) + số bình luận.
 * Bấm bài -> [PostDetailScreen] (giống phần dưới mockup: bình luận trên nền chàm + ô nhập). Header: ☰ / "Cộng đồng" /
 * bút chì (đăng bài). Thanh dưới: tab chat sáng. Bài của mình có nút ⋯ Sửa / Xoá (A4, mockup bump-man-g-2).
 */
@Composable
fun CommunityScreen(
    posts: List<FeedPost>,
    loading: Boolean,
    errorRes: Int?,
    onMenu: () -> Unit,
    onCreate: () -> Unit,
    onOpen: (FeedPost) -> Unit,
    onReact: (FeedPost, Reaction) -> Unit,
    onSelectTab: (BumpTab) -> Unit,
    modifier: Modifier = Modifier,
    onEditPost: (FeedPost, String) -> Unit = { _, _ -> },
    onDeletePost: (FeedPost) -> Unit = {},
    hasMore: Boolean = false,
    loadingMore: Boolean = false,
    onLoadMore: () -> Unit = {},
    onRetry: () -> Unit = {},
) {
    val c = BumpTheme.colors
    // mã bài đang sửa / đang hỏi xoá (giữ qua xoay màn)
    var editingId by rememberSaveable { mutableStateOf<String?>(null) }
    var deletingId by rememberSaveable { mutableStateOf<String?>(null) }
    posts.firstOrNull { it.id == editingId }?.let { post ->
        EditTextDialog(
            stringResource(R.string.post_edit), post.caption.orEmpty(),
            onSave = { onEditPost(post, it); editingId = null }, onDismiss = { editingId = null }, allowEmpty = true,
            placeholder = stringResource(R.string.community_caption),
        )
    }
    posts.firstOrNull { it.id == deletingId }?.let { post ->
        ConfirmDeleteDialog(
            stringResource(R.string.post_delete_title), stringResource(R.string.post_delete_body),
            onConfirm = { onDeletePost(post); deletingId = null }, onDismiss = { deletingId = null },
        )
    }
    BoxWithConstraints(modifier.fillMaxSize()) {
        val w = maxWidth
        val side = max(w * 0.05f, 16.dp)
        Scaffold(
            containerColor = c.paper,
            contentWindowInsets = WindowInsets(0, 0, 0, 0),
            topBar = {
                BumpHeader(
                    title = stringResource(R.string.community_title),
                    start = HeaderAction(BumpIcons.Menu, stringResource(R.string.cd_menu), onMenu),
                    end = listOf(HeaderAction(BumpIcons.Pencil, stringResource(R.string.cd_create_post), onCreate)),
                )
            },
            bottomBar = { BumpBottomNav(selected = BumpTab.Chat, onSelect = onSelectTab) },
        ) { inner ->
            Box(Modifier.padding(inner).fillMaxSize().paperGrain(c.ink, seed = 121)) {
                when {
                    loading && posts.isEmpty() -> CircularProgressIndicator(color = c.turmeric, modifier = Modifier.align(Alignment.Center))
                    errorRes != null && posts.isEmpty() -> Column(Modifier.align(Alignment.Center).padding(side), horizontalAlignment = Alignment.CenterHorizontally) {
                        Text(stringResource(errorRes), color = c.ink)
                        BumpButton(stringResource(R.string.common_retry), onRetry)
                    }
                    // mockup bump-man-thieu-5 "Cộng đồng trống": 2 bong bóng chat lòng kem, câu, nút "Viết bài đầu tiên"
                    posts.isEmpty() -> com.pbl4.food.v2.ui.components.EmptyState(
                        text = stringResource(R.string.community_empty),
                        picture = { com.pbl4.food.v2.ui.components.ColorIcon(BumpIcons.ChatDouble, w * 0.7f, fill = c.paper) },
                        buttonText = stringResource(R.string.community_write_first),
                        onButton = onCreate,
                    )
                    else -> {
                        val listState = androidx.compose.foundation.lazy.rememberLazyListState()
                        // bài đầu đổi (vừa đăng bài mới) và đang ở gần đầu danh sách: cuộn lên để thấy bài mới
                        androidx.compose.runtime.LaunchedEffect(posts.first().id) {
                            if (listState.firstVisibleItemIndex <= 1) listState.scrollToItem(0)
                        }
                        LazyColumn(
                            state = listState,
                            contentPadding = PaddingValues(horizontal = side, vertical = 14.dp),
                            verticalArrangement = Arrangement.spacedBy(16.dp),
                        ) {
                            errorRes?.let { item { Text(stringResource(it), color = c.ink) } }
                            items(posts, key = { it.id }) { post ->
                                PostCard(
                                    post, onReact = { onReact(post, it) }, modifier = Modifier.clickable(role = Role.Button) { onOpen(post) },
                                    onEdit = if (post.mine) { { editingId = post.id } } else null,
                                    onDelete = if (post.mine) { { deletingId = post.id } } else null,
                                )
                            }
                            if (hasMore) item {
                                BumpButton(stringResource(R.string.common_load_more), onLoadMore, Modifier.fillMaxWidth(), loading = loadingMore)
                            }
                        }
                    }
                }
            }
        }
    }
}

/**
 * Chi tiết bài (phần dưới mockup Trang 12): thẻ bài + bình luận dạng bong bóng kem trên nền chàm + ô nhập dính đáy
 * (không chữ gợi ý, spec 1.11) với nút gửi vàng nghệ. A4: bỏ bút chì "Sửa bài" trên header (PR #19); bài và bình luận
 * của mình có nút ⋯ Sửa / Xoá như bảng tin.
 */
@Composable
fun PostDetailScreen(
    post: FeedPost,
    comments: List<CommentItem>,
    sending: Boolean,
    errorRes: Int?,
    onBack: () -> Unit,
    onReact: (Reaction) -> Unit,
    onSend: (String, () -> Unit) -> Unit,
    modifier: Modifier = Modifier,
    /** Bài của mình: ⋯ -> Sửa mở hộp sửa caption (PUT /posts/:id). null = bài người khác (không có ⋯). */
    onEditCaption: ((String) -> Unit)? = null,
    /** Bài của mình: ⋯ -> Xoá -> hộp "Xoá bài?" -> gọi hàm này. */
    onDeletePost: (() -> Unit)? = null,
    /** Bình luận của mình ([CommentItem.mine]): (mã, chữ mới) / (mã). */
    onEditComment: (String, String) -> Unit = { _, _ -> },
    onDeleteComment: (String) -> Unit = {},
    hasMoreComments: Boolean = false,
    loadingMore: Boolean = false,
    onLoadMoreComments: () -> Unit = {},
    onRetry: () -> Unit = {},
) {
    val c = BumpTheme.colors
    var draft by rememberSaveable(post.id) { mutableStateOf("") }
    var editingPost by rememberSaveable(post.id) { mutableStateOf(false) }
    var deletingPost by rememberSaveable(post.id) { mutableStateOf(false) }
    var editingComment by rememberSaveable(post.id) { mutableStateOf<String?>(null) }
    var deletingComment by rememberSaveable(post.id) { mutableStateOf<String?>(null) }
    if (editingPost) EditTextDialog(
        stringResource(R.string.post_edit), post.caption.orEmpty(),
        onSave = { onEditCaption?.invoke(it); editingPost = false }, onDismiss = { editingPost = false }, allowEmpty = true,
        placeholder = stringResource(R.string.community_caption),
    )
    if (deletingPost) ConfirmDeleteDialog(
        stringResource(R.string.post_delete_title), stringResource(R.string.post_delete_body),
        onConfirm = { onDeletePost?.invoke(); deletingPost = false }, onDismiss = { deletingPost = false },
    )
    comments.firstOrNull { it.id == editingComment }?.let { cm ->
        EditTextDialog(
            stringResource(R.string.comment_edit), cm.text,
            onSave = { onEditComment(cm.id, it); editingComment = null }, onDismiss = { editingComment = null },
        )
    }
    comments.firstOrNull { it.id == deletingComment }?.let { cm ->
        ConfirmDeleteDialog(
            stringResource(R.string.comment_delete_title), stringResource(R.string.comment_delete_body),
            onConfirm = { onDeleteComment(cm.id); deletingComment = null }, onDismiss = { deletingComment = null },
        )
    }
    BoxWithConstraints(modifier.fillMaxSize()) {
        val side = max(maxWidth * 0.05f, 16.dp)
        val bw = maxWidth
        Scaffold(
            containerColor = c.indigo,
            contentWindowInsets = WindowInsets(0, 0, 0, 0),
            topBar = {
                BumpHeader(
                    title = stringResource(R.string.community_title),
                    start = HeaderAction(BumpIcons.Back, stringResource(R.string.cd_back), onBack),
                )
            },
            bottomBar = {
                Row(
                    Modifier
                        .fillMaxWidth()
                        .background(c.indigo)
                        .navigationBarsPadding()
                        .imePadding()
                        .padding(horizontal = side, vertical = 10.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(10.dp),
                ) {
                    val send = { if (validComment(draft) && !sending) {
                        val submitted = draft
                        onSend(submitted.trim()) { draft = draftAfterSend(draft, submitted) }
                    } }
                    Column(Modifier.weight(1f)) {
                    BumpTextField(
                        draft, { draft = it }, Modifier.fillMaxWidth(),
                        placeholder = stringResource(R.string.community_comment_hint),
                        keyboardOptions = KeyboardOptions(imeAction = ImeAction.Send),
                        keyboardActions = KeyboardActions(onSend = { send() }),
                        seed = 122,
                        height = bw * 0.13f,
                        textStyle = scaled(BumpScale.sp(0.055f, 18f, 22f), FontWeight.SemiBold),
                        shape = RoundedCornerShape(50),
                    )
                    Text("${draft.codePointCount(0, draft.length)}/1000", color = c.paper, style = BumpTheme.typography.label)
                    }
                    Box(
                        Modifier.size(max(bw * 0.12f, 48.dp)).clip(CircleShape).clickable(enabled = !sending && validComment(draft), role = Role.Button) { send() },
                        contentAlignment = Alignment.Center,
                    ) {
                        if (sending) CircularProgressIndicator(color = c.turmeric, modifier = Modifier.size(24.dp))
                        else ColorIcon(BumpIcons.Send, bw * 0.1f, fill = c.turmeric, contentDescription = stringResource(R.string.cd_send_comment))
                    }
                }
            },
        ) { inner ->
            val w = bw
            LazyColumn(
                Modifier.padding(inner).fillMaxSize(),
                contentPadding = PaddingValues(bottom = 14.dp),
                verticalArrangement = Arrangement.spacedBy(10.dp),
            ) {
                item {
                    Box(Modifier.fillMaxWidth().background(c.paper).paperGrain(c.ink, seed = 123).padding(horizontal = side, vertical = 14.dp)) {
                        PostCard(
                            post, onReact = onReact,
                            onEdit = onEditCaption?.let { { editingPost = true } },
                            onDelete = onDeletePost?.let { { deletingPost = true } },
                        )
                    }
                }
                errorRes?.let { item {
                    Column(Modifier.padding(horizontal = side)) {
                        Text(stringResource(it), style = BumpTheme.typography.label, color = c.paper)
                        BumpButton(stringResource(R.string.common_retry), onRetry)
                    }
                } }
                items(comments, key = { it.id }) { comment ->
                    CommentBubble(
                        comment, w, Modifier.padding(horizontal = side),
                        onEdit = { editingComment = comment.id }, onDelete = { deletingComment = comment.id },
                    )
                }
                if (hasMoreComments) item {
                    BumpButton(stringResource(R.string.common_load_more), onLoadMoreComments, Modifier.fillMaxWidth().padding(horizontal = side), loading = loadingMore)
                }
            }
        }
    }
}

@Composable
private fun PostCard(
    post: FeedPost,
    onReact: (Reaction) -> Unit,
    modifier: Modifier = Modifier,
    /** cả 2 khác null (bài của mình) -> nút ⋯ góc phải dòng tác giả, menu Sửa / Xoá (mockup bump-man-g-2) */
    onEdit: (() -> Unit)? = null,
    onDelete: (() -> Unit)? = null,
) {
    val c = BumpTheme.colors
    val shape = BumpTheme.shapes.card
    Box(modifier.fillMaxWidth()) {
        val w = BumpScale.w().dp // số 0,13W / 0,6W / 0,7W của SUA-LAN-2 tính theo bề ngang MÀN HÌNH (trước dùng bề ngang thẻ ≈ 0,9W nên nhỏ đi 10%)
        Column(
            Modifier
                .fillMaxWidth()
                .clip(shape)
                .background(c.paper)
                .handBorder(c.ink, shape, seed = post.id.hashCode())
                .padding(12.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp),
            horizontalAlignment = Alignment.CenterHorizontally,
        ) {
            Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                Avatar(post.author, BumpScale.dp(0.11f, 40f, 52f), url = post.avatarUrl)
                Column(Modifier.weight(1f)) {
                    Text(post.author, style = scaled(BumpScale.sp(0.06f, 20f, 24f), FontWeight.Bold), color = c.ink)
                    Text(agoText(post.createdAtMillis), style = scaled(BumpScale.small(), FontWeight.Normal), color = c.ink.copy(alpha = 0.7f))
                }
                if (onEdit != null && onDelete != null) {
                    var open by rememberSaveable(post.id) { mutableStateOf(false) }
                    Box {
                        MoreDots(stringResource(R.string.cd_post_more), onClick = { open = true })
                        EditDeleteMenu(open, onDismiss = { open = false }, onEdit = onEdit, onDelete = onDelete)
                    }
                }
            }
            // khung tem vàng nghệ dọc (asset-frame.png hình 1), ảnh lấp hết lòng khung
            StampFrame(c.turmeric, Modifier.width(w * 0.7f), tilt = -1.5f) {
                Box(Modifier.fillMaxSize().background(c.paper), contentAlignment = Alignment.Center) {
                    if (post.imageUrl != null) RemoteImage(post.imageUrl, stringResource(R.string.cd_post_photo, post.author), Modifier.fillMaxSize())
                    // chưa có ảnh thật: sticker món to trên nền giấy (SUA-LAN-2), không còn ô xanh rêu có icon bát
                    else FoodSticker("", size = w * 0.6f, food = "banh_xeo")
                }
            }
            post.caption?.let {
                Text(translatedText(it), style = BumpTheme.typography.body.copy(fontStyle = FontStyle.Italic), color = c.ink, textAlign = TextAlign.Center, modifier = Modifier.fillMaxWidth())
            }
            // 3 hình cảm xúc 0,13W, căn giữa, cách nhau 0,08W, không nền tròn; KHÔNG có số bình luận (mockup không có)
            // hộp bấm rộng 1,25 × hình -> trừ phần thừa 0,25 × 0,13W để khe giữa 2 HÌNH đúng 0,08W
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(w * 0.08f - w * 0.13f * 0.25f)) {
                Reaction.entries.forEach { ReactionButton(it, post, onReact, w) }
            }
        }
    }
}

/** Hình của từng cảm xúc (thẻ bài và lưới Bài đã đăng ở Hồ sơ). */
@Composable
internal fun ReactionIcon(reaction: Reaction, size: Dp) = when (reaction) {
    Reaction.Love -> ColorIcon(BumpIcons.Heart, size, fill = BumpTheme.colors.brick)
    Reaction.Chili -> Image(painterResource(R.drawable.ic_chili), contentDescription = null, modifier = Modifier.size(size)) // lượt C
    Reaction.Like -> Image(painterResource(R.drawable.ic_thumb_up), contentDescription = null, modifier = Modifier.size(size)) // lượt C
}

/**
 * Nút cảm xúc: hình màu 0,13W, chưa chọn độ đậm 100%; đã chọn to lên 1,1 lần kèm vòng vàng nhạt mờ phía sau.
 * Dưới hình là số lượt của loại đó, ai cũng thấy (APP-205; mockup không có số).
 */
@Composable
private fun ReactionButton(reaction: Reaction, post: FeedPost, onReact: (Reaction) -> Unit, w: Dp) {
    val c = BumpTheme.colors
    val mine = post.myReaction == reaction.api
    val count = post.reactions[reaction.api] ?: 0
    val description = stringResource(reaction.label)
    val size = w * 0.13f
    Column(
        Modifier
            .clip(BumpTheme.shapes.small)
            .clickable(role = Role.Button) { onReact(reaction) }
            .clearAndSetSemantics { contentDescription = "$description $count"; selected = mine },
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Box(Modifier.size(max(size * 1.25f, 48.dp)), contentAlignment = Alignment.Center) {
            if (mine) Box(Modifier.size(size * 1.25f).background(c.sun.copy(alpha = 0.35f), CircleShape))
            ReactionIcon(reaction, if (mine) size * 1.1f else size)
        }
        Text("$count", style = scaled(BumpScale.small(), if (mine) FontWeight.Bold else FontWeight.SemiBold), color = c.ink)
    }
}

/**
 * Bình luận: ảnh đại diện 0,11W + bong bóng kem chữ hẹp 0,055W (bỏ dòng tên như mockup).
 * Bình luận của mình: nút ⋯ màu kem ngay sau bong bóng, menu Sửa / Xoá (A4).
 */
@Composable
private fun CommentBubble(comment: CommentItem, w: Dp, modifier: Modifier = Modifier, onEdit: () -> Unit = {}, onDelete: () -> Unit = {}) {
    val c = BumpTheme.colors
    val text = translatedText(comment.text)
    Row(modifier, verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
        Avatar(comment.author, w * 0.11f, url = comment.avatarUrl)
        Box(
            Modifier
                .weight(1f, fill = false)
                .clip(RoundedCornerShape(50))
                .background(c.paper)
                .semantics(mergeDescendants = true) { contentDescription = comment.author + ": " + text }
                .padding(horizontal = 16.dp, vertical = 8.dp),
        ) {
            Text(text, style = scaled(BumpScale.sp(0.055f, 18f, 22f), FontWeight.SemiBold), color = c.ink)
        }
        if (comment.mine) {
            var open by rememberSaveable(comment.id) { mutableStateOf(false) }
            Box {
                MoreDots(stringResource(R.string.cd_comment_more), onClick = { open = true }, color = c.paper)
                EditDeleteMenu(open, onDismiss = { open = false }, onEdit = onEdit, onDelete = onDelete)
            }
        }
    }
}

@Composable
private fun CenterText(text: String) {
    Box(Modifier.fillMaxSize().padding(24.dp), contentAlignment = Alignment.Center) {
        Text(text, style = BumpTheme.typography.body, color = BumpTheme.colors.ink, textAlign = TextAlign.Center)
    }
}

// ---------- dữ liệu giả cho @Preview và màn debug ----------

internal val PreviewFeed = listOf(
    FeedPost("a", "Thảo", null, System.currentTimeMillis() - 2 * 3_600_000L, null, "Bánh xèo miền Trung ngon xuất sắc", mapOf("love" to 12, "wow" to 3, "like" to 5), "love", 2),
    FeedPost("b", "Minh Anh", null, System.currentTimeMillis() - 26 * 3_600_000L, null, "Bún bò mụ Rơi, cay đã đời", mapOf("like" to 4), null, 0, mine = true),
)

internal val PreviewComments = listOf(
    CommentItem("1", "Lan", null, "Quán này ở đâu vậy?"),
    CommentItem("2", "Huy", null, "Mình cũng muốn thử"),
    CommentItem("3", "Minh Anh", null, "Quán ở 18 Nguyễn Huệ nha", mine = true),
)

@Preview(name = "12 · Bảng tin · 393×852", widthDp = 393, heightDp = 852)
@Composable
private fun CommunityPreview() = BumpTheme { CommunityScreen(PreviewFeed, false, null, {}, {}, {}, { _, _ -> }, {}) }

@Preview(name = "12 · Bảng tin · nhỏ 360×640", widthDp = 360, heightDp = 640)
@Composable
private fun CommunityPreviewSmall() = BumpTheme { CommunityScreen(PreviewFeed, false, null, {}, {}, {}, { _, _ -> }, {}) }

@Preview(name = "12 · Chi tiết bài · 393×852", widthDp = 393, heightDp = 852)
@Composable
private fun PostDetailPreview() = BumpTheme { PostDetailScreen(PreviewFeed[0], PreviewComments, false, null, {}, {}, { _, _ -> }) }

@Preview(name = "12 · Chi tiết bài · cỡ chữ 1,3", widthDp = 393, heightDp = 852, fontScale = 1.3f)
@Composable
private fun PostDetailPreviewFont() = BumpTheme { PostDetailScreen(PreviewFeed[0], PreviewComments, false, null, {}, {}, { _, _ -> }) }

@Preview(name = "12 · Trống · tiếng Anh", locale = "en", widthDp = 393, heightDp = 852)
@Composable
private fun CommunityPreviewEmpty() = BumpTheme { CommunityScreen(emptyList(), false, null, {}, {}, {}, { _, _ -> }, {}) }
