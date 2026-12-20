package com.pbl4.food.v2.ui.community

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.res.painterResource
import com.pbl4.food.v2.ui.i18n.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.DpOffset
import androidx.compose.ui.unit.dp
import com.pbl4.food.v2.R
import com.pbl4.food.v2.ui.components.BumpDangerButton
import com.pbl4.food.v2.ui.components.BumpDialog
import com.pbl4.food.v2.ui.components.BumpIcons
import com.pbl4.food.v2.ui.components.BumpOutlineButton
import com.pbl4.food.v2.ui.components.BumpScale
import com.pbl4.food.v2.ui.components.BumpTextField
import com.pbl4.food.v2.ui.components.handBorder
import com.pbl4.food.v2.ui.components.scaled
import com.pbl4.food.v2.ui.theme.BumpTheme

/*
 * A4 (Q5 17/11, mockup bump-man-g-2 "Bài của bạn" / "Xoá bài?"): bài và bình luận CỦA MÌNH có nút ⋯ -> menu Sửa / Xoá.
 * Thay bút chì "Sửa bài" trên header chi tiết bài (PR #19 của Thuận). Sửa = hộp ô nhiều dòng; Xoá = hộp hỏi lại có thùng rác.
 */

/** Nút ⋯ (3 chấm) góc phải thẻ bài / cạnh bình luận của mình. Vùng bấm 48dp; [color] mực trên nền kem, kem trên nền chàm. */
@Composable
internal fun MoreDots(contentDescription: String, onClick: () -> Unit, modifier: Modifier = Modifier, color: Color = BumpTheme.colors.ink) {
    Box(
        modifier
            .size(48.dp)
            .clip(CircleShape)
            .clickable(role = Role.Button, onClick = onClick)
            .semantics { this.contentDescription = contentDescription },
        contentAlignment = Alignment.Center,
    ) {
        Canvas(Modifier.size(26.dp, 6.dp)) {
            val r = size.height / 2f
            val step = (size.width - 2 * r) / 2f
            for (i in 0..2) drawCircle(color, r, Offset(r + i * step, r))
        }
    }
}

/**
 * Menu ⋯ (mockup): hộp kem viền mực, "Sửa" có bút chì màu mực, vạch ngăn mảnh, "Xoá" có thùng rác màu đỏ gạch.
 * Đặt cùng [MoreDots] trong 1 Box để menu mở ngay dưới nút.
 * Menu là cửa sổ popup riêng nên Compose trả lại mật độ thật của máy (giống Dialog, xem ScaledDialog của #24):
 * giữ mật độ đã co giãn của màn cha để chữ / icon trong menu to nhỏ đúng như màn trên mọi bề ngang máy.
 * [onEdit] null = chỉ có "Xoá" (đánh giá cũ của chủ quán trên chính quán mình: server không cho sửa, vẫn cho xoá).
 */
@Composable
internal fun EditDeleteMenu(expanded: Boolean, onDismiss: () -> Unit, onEdit: (() -> Unit)?, onDelete: () -> Unit) {
    val c = BumpTheme.colors
    val density = LocalDensity.current
    DropdownMenu(
        expanded = expanded,
        onDismissRequest = onDismiss,
        offset = DpOffset((-8).dp, 0.dp),
        shape = BumpTheme.shapes.small,
        containerColor = c.paper,
        border = BorderStroke(2.dp, c.ink),
    ) {
        CompositionLocalProvider(LocalDensity provides density) {
            if (onEdit != null) {
                MenuRow(BumpIcons.Pencil, stringResource(R.string.common_edit), c.ink) { onDismiss(); onEdit() }
                HorizontalDivider(Modifier.padding(horizontal = 12.dp), thickness = 1.5.dp, color = c.ink.copy(alpha = 0.3f))
            }
            MenuRow(R.drawable.ic_trash, stringResource(R.string.common_delete), c.brick) { onDismiss(); onDelete() }
        }
    }
}

@Composable
private fun MenuRow(icon: Int, label: String, color: Color, onClick: () -> Unit) {
    DropdownMenuItem(
        text = { Text(label, style = scaled(BumpScale.sp(0.068f, 22f, 28f), FontWeight.Bold), color = color) },
        leadingIcon = { Icon(painterResource(icon), contentDescription = null, tint = color, modifier = Modifier.size(28.dp)) },
        onClick = onClick,
    )
}

/**
 * Hộp sửa chú thích / bình luận: ô nhiều dòng (3 dòng, giãn tới 6 rồi cuộn), nút Lưu + Huỷ.
 * [allowEmpty] = chú thích được để trống (server bỏ caption); bình luận rỗng thì nút Lưu không làm gì.
 */
@Composable
internal fun EditTextDialog(
    title: String,
    initial: String,
    onSave: (String) -> Unit,
    onDismiss: () -> Unit,
    allowEmpty: Boolean = false,
    maxLength: Int = 1000,
    placeholder: String? = null,
) {
    var text by rememberSaveable(initial) { mutableStateOf(initial) }
    BumpDialog(
        title = title,
        onDismiss = onDismiss,
        confirmText = stringResource(R.string.settings_save),
        onConfirm = { if (allowEmpty || text.isNotBlank()) onSave(text.trim()) },
        dismissText = stringResource(R.string.common_cancel),
    ) {
        BumpTextField(
            text, { text = it.take(maxLength) }, Modifier.fillMaxWidth(),
            placeholder = placeholder,
            keyboardOptions = KeyboardOptions(capitalization = KeyboardCapitalization.Sentences),
            minLines = 3, maxLines = 6,
        )
    }
}

/** Hộp "Xoá bài?" / "Xoá bình luận?" (mockup bump-man-g-2 màn 3): thùng rác + chấm than đỏ, câu, nút Xoá đỏ gạch + Huỷ. */
@Composable
internal fun ConfirmDeleteDialog(title: String, body: String, onConfirm: () -> Unit, onDismiss: () -> Unit, busy: Boolean = false) {
    val c = BumpTheme.colors
    val w = BumpScale.w().dp
    val buttonSize = BumpScale.sp(0.097f, 30f, 38f)
    BumpDialog(
        title = title,
        onDismiss = onDismiss,
        illustration = {
            // cùng bố cục hộp "Xoá tài khoản?": khối 0,38W × 0,29W, chấm than 0,137W góc trên phải
            Box(Modifier.size(w * 0.38f, w * 0.29f)) {
                Image(painterResource(R.drawable.illus_trash), null, Modifier.size(w * 0.27f).align(Alignment.BottomCenter))
                Box(
                    Modifier.align(Alignment.TopEnd).size(w * 0.137f).clip(CircleShape).background(c.brick)
                        .handBorder(c.paper, CircleShape, seed = 431, width = 2.dp),
                    contentAlignment = Alignment.Center,
                ) { Text("!", style = scaled(BumpScale.sp(0.085f, 26f, 34f), FontWeight.Bold), color = c.paper) }
            }
        },
        buttons = {
            BumpDangerButton(stringResource(R.string.common_delete), { if (!busy) onConfirm() }, Modifier.fillMaxWidth(), textSize = buttonSize)
            BumpOutlineButton(stringResource(R.string.common_cancel), onDismiss, Modifier.fillMaxWidth(), textSize = buttonSize)
        },
    ) {
        Text(body, style = scaled(BumpScale.sp(0.091f, 28f, 36f), FontWeight.Normal), color = c.ink, textAlign = TextAlign.Center)
        if (busy) CircularProgressIndicator(color = c.brick, modifier = Modifier.padding(top = 4.dp))
    }
}

@Preview(name = "Xoá bài 360×800", widthDp = 360, heightDp = 800)
@Composable
private fun ConfirmDeletePreview() = BumpTheme {
    ConfirmDeleteDialog(stringResource(R.string.post_delete_title), stringResource(R.string.post_delete_body), {}, {})
}

@Preview(name = "Sửa bài 360×800", widthDp = 360, heightDp = 800)
@Composable
private fun EditTextPreview() = BumpTheme {
    EditTextDialog(stringResource(R.string.post_edit), "Bánh xèo miền Trung ngon xuất sắc", {}, {}, allowEmpty = true)
}
