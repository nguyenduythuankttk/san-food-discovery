package com.pbl4.food.v2.ui.profile

import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Immutable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.res.painterResource
import com.pbl4.food.v2.ui.i18n.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import com.pbl4.food.v2.R
import com.pbl4.food.v2.ui.components.Avatar
import com.pbl4.food.v2.ui.components.BumpButton
import com.pbl4.food.v2.ui.components.BumpDangerButton
import com.pbl4.food.v2.ui.components.BumpDialog
import com.pbl4.food.v2.ui.components.BumpHeader
import com.pbl4.food.v2.ui.components.BumpIcons
import com.pbl4.food.v2.ui.components.BumpOutlineButton
import com.pbl4.food.v2.ui.components.BumpScale
import com.pbl4.food.v2.ui.components.BumpTextField
import com.pbl4.food.v2.ui.components.ColorIcon
import com.pbl4.food.v2.ui.components.HeaderAction
import com.pbl4.food.v2.ui.components.handBorder
import com.pbl4.food.v2.ui.components.paperGrain
import com.pbl4.food.v2.ui.components.scaled
import com.pbl4.food.v2.ui.theme.BumpTheme

/** Dữ liệu màn Sửa hồ sơ (ViewModel: ui/app/EditViewModels.kt ProfileEditViewModel). [phone] = dạng gõ "0901234567". */
@Immutable
data class ProfileEditUiState(
    val name: String,
    val phone: String,
    val avatarUrl: String?,
    val saving: Boolean = false,
    val uploading: Boolean = false,
    val nameError: Int? = null,
    val phoneError: Int? = null,
    /** Ô SĐT khoá cho tới khi nhập đúng mã gửi tới email hiện tại; chạm ô khoá = [ProfileEditScreen] onUnlockPhone */
    val phoneLocked: Boolean = false,
)

/**
 * Sửa hồ sơ (mockup bump-man-g-1.png màn phải; spec 1.19 Q6 — vào bằng chạm ảnh đại diện có bút chì ở Trang 11).
 * Bố cục theo W (đo mockup 15/11, W = 275 px): header ← "Sửa hồ sơ"; cách header 0,11W là ảnh đại diện tròn 0,50W có
 * huy hiệu máy ảnh vàng nghệ 0,156W ở góc dưới phải (bấm = chọn ảnh mới, tải lên ngay); cách 0,12W là ô tên và ô số
 * điện thoại (cao 0,16W, rộng 0,87W, cách 0,055W, chữ hoa 0,066W -> cỡ 0,09W); cách 0,095W nút "Lưu" (chữ 0,09W);
 * dưới đáy nút viền đỏ gạch "Xoá tài khoản" (chữ 0,086W).
 * Khác mockup có lý do: nút cao 0,165W như mọi nút của app (mockup 0,135W); ô số điện thoại dùng icon tay cầm điện thoại
 * `ic_hand_phone` — TODO(asset): ic_phone (ống nghe) chưa có, cần Gemini vẽ (cũng dùng cho dòng số điện thoại quán sau demo).
 */
@Composable
fun ProfileEditScreen(
    state: ProfileEditUiState,
    onBack: () -> Unit,
    onName: (String) -> Unit,
    onPhone: (String) -> Unit,
    onPickAvatar: () -> Unit,
    onSave: () -> Unit,
    onDelete: () -> Unit,
    modifier: Modifier = Modifier,
    onUnlockPhone: () -> Unit = {},
    /** nút vai trò dưới "Lưu": "Trở thành chủ quán" (khách hàng) / "Quán của tôi" (chủ quán); null = không hiện */
    sellerLabel: String? = null,
    onSeller: () -> Unit = {},
) {
    val c = BumpTheme.colors
    BoxWithConstraints(modifier.fillMaxSize()) {
        val w = maxWidth
        val viewH = maxHeight
        val blockW = w * 0.87f
        val textSize = BumpScale.sp(0.09f, 28f, 36f)
        Scaffold(
            containerColor = c.paper,
            contentWindowInsets = WindowInsets(0, 0, 0, 0),
            topBar = {
                BumpHeader(
                    title = stringResource(R.string.profile_edit_title),
                    start = HeaderAction(BumpIcons.Back, stringResource(R.string.cd_back), onBack),
                )
            },
        ) { inner ->
            Column(
                Modifier
                    .padding(inner)
                    .fillMaxSize()
                    .paperGrain(c.ink, seed = 421)
                    .imePadding()
                    .verticalScroll(rememberScrollState())
                    .heightIn(min = viewH - inner.calculateTopPadding())
                    .navigationBarsPadding()
                    .padding(bottom = w * 0.06f),
                horizontalAlignment = Alignment.CenterHorizontally,
            ) {
                Spacer(Modifier.height(w * 0.11f))
                AvatarPicker(state, w * 0.5f, onPickAvatar)
                Spacer(Modifier.height(w * 0.12f))
                BumpTextField(
                    state.name, onName, Modifier.width(blockW),
                    icon = BumpIcons.Person, iconFill = c.turmeric,
                    keyboardOptions = KeyboardOptions(imeAction = ImeAction.Next),
                    height = BumpScale.fieldHeight(), seed = 422,
                    textStyle = scaled(textSize, FontWeight.Normal),
                )
                state.nameError?.let { FieldError(stringResource(it), blockW) }
                Spacer(Modifier.height(w * 0.055f))
                Box(Modifier.width(blockW)) {
                    BumpTextField(
                        state.phone, onPhone, Modifier.fillMaxWidth(),
                        placeholder = stringResource(R.string.profile_phone_hint),
                        icon = BumpIcons.HandPhone, iconFill = c.sun,
                        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Phone, imeAction = ImeAction.Done),
                        height = BumpScale.fieldHeight(), seed = 423,
                        textStyle = scaled(textSize, FontWeight.Normal),
                        enabled = !state.phoneLocked,
                        trailingIcon = if (state.phoneLocked) BumpIcons.Pencil else null,
                    )
                    // ô khoá: chạm cả ô (không chỉ bút chì) để xin mã
                    if (state.phoneLocked) {
                        val label = stringResource(R.string.profile_phone_change)
                        Box(Modifier.matchParentSize().clickable(onClickLabel = label, role = Role.Button, onClick = onUnlockPhone).semantics { contentDescription = label })
                    }
                }
                state.phoneError?.let { FieldError(stringResource(it), blockW) }
                Spacer(Modifier.height(w * 0.095f))
                BumpButton(stringResource(R.string.settings_save), onSave, Modifier.width(blockW), textSize = textSize, loading = state.saving)
                sellerLabel?.let {
                    Spacer(Modifier.height(w * 0.055f))
                    BumpOutlineButton(it, onSeller, Modifier.width(blockW), textSize = textSize)
                }
                Spacer(Modifier.weight(1f).heightIn(min = w * 0.12f))
                BumpOutlineButton(
                    stringResource(R.string.profile_delete), onDelete, Modifier.width(blockW),
                    color = c.brick, textSize = BumpScale.sp(0.086f, 27f, 34f),
                )
            }
        }
    }
}

/** Ảnh đại diện 0,50W + huy hiệu máy ảnh (tròn vàng nghệ viền mực, máy ảnh lòng kem) — bấm cả khối để chọn ảnh. */
@Composable
private fun AvatarPicker(state: ProfileEditUiState, size: androidx.compose.ui.unit.Dp, onPick: () -> Unit) {
    val c = BumpTheme.colors
    val description = stringResource(R.string.cd_change_avatar)
    Box(
        Modifier
            .clickable(role = Role.Button, onClick = onPick)
            .semantics { contentDescription = description },
    ) {
        Avatar(state.name, size, url = state.avatarUrl)
        if (state.uploading) {
            Box(Modifier.size(size).clip(CircleShape).background(c.ink.copy(alpha = 0.35f)), contentAlignment = Alignment.Center) {
                CircularProgressIndicator(color = c.turmeric)
            }
        }
        // đo mockup: huy hiệu 0,156W, tâm nằm trên vòng ảnh ở góc 4 giờ
        val badge = size * 0.312f
        Box(
            Modifier
                .align(Alignment.BottomEnd)
                .offset(x = badge * 0.12f, y = -(badge * 0.05f))
                .size(badge)
                .clip(CircleShape)
                .background(c.turmeric)
                .handBorder(c.ink, CircleShape, seed = 424, width = 2.dp, cornerJitter = 0.dp),
            contentAlignment = Alignment.Center,
        ) { ColorIcon(BumpIcons.Camera, badge * 0.62f, fill = c.paper) }
    }
}

@Composable
private fun FieldError(text: String, width: androidx.compose.ui.unit.Dp) {
    Text(
        text, style = BumpTheme.typography.label, color = BumpTheme.colors.brick,
        modifier = Modifier.width(width).padding(top = 4.dp),
    )
}

/**
 * Hộp "Xoá tài khoản?" (mockup bump-man-g-2.png màn trái): minh họa người (ảnh mặc định `illus_avatar_default` 0,27W)
 * + chấm than đỏ gạch 0,137W (hình tròn + chữ "!", quy tắc 0A cho phép — cùng cách hộp "Tạo lại khóa?"); câu 0,091W;
 * nút đỏ gạch "Xoá" + nút viền "Hủy" (chữ 0,097W). Đo mockup 15/11: chữ hoa câu 0,065W, nút 0,069W.
 */
@Composable
fun DeleteAccountDialog(busy: Boolean, onConfirm: () -> Unit, onDismiss: () -> Unit) {
    val c = BumpTheme.colors
    val w = BumpScale.w().dp
    val buttonSize = BumpScale.sp(0.097f, 30f, 38f)
    BumpDialog(
        title = stringResource(R.string.profile_delete_title),
        onDismiss = onDismiss,
        illustration = {
            // đo mockup: khối minh họa cao 0,29W, chấm than 0,137W
            Box(Modifier.size(w * 0.38f, w * 0.29f)) {
                Image(
                    painterResource(R.drawable.illus_avatar_default), null,
                    Modifier.size(w * 0.27f).align(Alignment.BottomCenter),
                )
                Box(
                    Modifier.align(Alignment.TopEnd).size(w * 0.137f).clip(CircleShape).background(c.brick)
                        .handBorder(c.paper, CircleShape, seed = 425, width = 2.dp),
                    contentAlignment = Alignment.Center,
                ) { Text("!", style = scaled(BumpScale.sp(0.085f, 26f, 34f), FontWeight.Bold), color = c.paper) }
            }
        },
        buttons = {
            BumpDangerButton(stringResource(R.string.profile_delete_confirm), { if (!busy) onConfirm() }, Modifier.fillMaxWidth(), textSize = buttonSize)
            BumpOutlineButton(stringResource(R.string.common_cancel), onDismiss, Modifier.fillMaxWidth(), textSize = buttonSize)
        },
    ) {
        Text(
            stringResource(R.string.profile_delete_body),
            style = scaled(BumpScale.sp(0.091f, 28f, 36f), FontWeight.Normal), color = c.ink, textAlign = TextAlign.Center,
        )
        if (busy) CircularProgressIndicator(color = c.brick, modifier = Modifier.padding(top = 4.dp))
    }
}

internal val PreviewProfileEdit = ProfileEditUiState(name = "Minh Anh", phone = "0901234567", avatarUrl = null)

@Preview(name = "Sửa hồ sơ 360×800", widthDp = 360, heightDp = 800)
@Composable
private fun ProfileEditPreview() = BumpTheme {
    ProfileEditScreen(PreviewProfileEdit, onBack = {}, onName = {}, onPhone = {}, onPickAvatar = {}, onSave = {}, onDelete = {})
}

@Preview(name = "Xoá tài khoản 360×800", widthDp = 360, heightDp = 800)
@Composable
private fun DeleteAccountPreview() = BumpTheme { DeleteAccountDialog(busy = false, onConfirm = {}, onDismiss = {}) }
