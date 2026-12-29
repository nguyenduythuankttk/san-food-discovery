package com.pbl4.food.v2.ui.result

import com.pbl4.food.v2.ui.i18n.translatedText
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import com.pbl4.food.v2.ui.i18n.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import com.pbl4.food.v2.R
import com.pbl4.food.v2.ui.app.WrongDishViewModel
import com.pbl4.food.v2.ui.components.BumpButton
import com.pbl4.food.v2.ui.components.BumpDialog
import com.pbl4.food.v2.ui.components.BumpOutlineButton
import com.pbl4.food.v2.ui.components.BumpScale
import com.pbl4.food.v2.ui.components.Candidate
import com.pbl4.food.v2.ui.components.FoodSticker
import com.pbl4.food.v2.ui.components.handBorder
import com.pbl4.food.v2.ui.components.scaled
import com.pbl4.food.v2.ui.contribute.DishNameField
import com.pbl4.food.v2.ui.theme.BumpTheme

/**
 * Hộp "Có phải là món nào dưới đây?" (mockup bump-man-g-1.png màn giữa; spec 1.19 Q5). Thẻ hộp thoại chung
 * ([BumpDialog]); dòng phụ "Không bắt buộc"; tối đa 3 dòng món AI đoán tiếp theo (nút chọn tròn + sticker + tên, dòng đang
 * chọn nền vàng nghệ — cùng kiểu dòng chọn quán của hộp "Bạn đang ở quán nào?"); dòng "Không có trong này" (chữ, không
 * nút tròn như mockup); nút "Gửi" (mờ khi chưa chọn) / "Huỷ". Không ghi %. [askName]: đang chọn "Không có trong này" của
 * lượt quét có ảnh -> thêm ô tên món + câu "Ảnh này sẽ được gửi…" (29/12, sau mockup).
 *
 * Khác mockup có lý do: mockup đặt 2 nút DƯỚI thẻ (đè lên màn), ở đây 2 nút nằm trong thẻ như mọi hộp thoại khác của app
 * (Cài đặt, chọn quán).
 * Cỡ chữ đo mockup 15/11 (chữ hoa ≈ 0,716 cỡ chữ): "Không bắt buộc" 0,047W -> 0,066W; dòng món 0,058W -> 0,08W;
 * nút 0,062–0,066W -> 0,089W.
 */
@Composable
fun WrongDishDialog(
    guesses: List<Candidate>,
    selected: Long?,
    sending: Boolean,
    errorRes: Int?,
    onSelect: (Long) -> Unit,
    onSubmit: () -> Unit,
    onDismiss: () -> Unit,
    askName: Boolean = false,
    name: String = "",
    onName: (String) -> Unit = {},
) {
    val c = BumpTheme.colors
    val w = BumpScale.w().dp
    val buttonSize = BumpScale.sp(0.089f, 28f, 36f)
    BumpDialog(
        title = stringResource(R.string.wrong_dish_title),
        onDismiss = onDismiss,
        buttons = {
            BumpButton(
                stringResource(R.string.wrong_dish_send), onSubmit,
                Modifier.fillMaxWidth().alpha(if (selected == null) 0.5f else 1f),
                textSize = buttonSize, loading = sending,
            )
            BumpOutlineButton(stringResource(R.string.common_cancel), onDismiss, Modifier.fillMaxWidth(), textSize = buttonSize)
        },
    ) {
        Text(
            stringResource(R.string.wrong_dish_optional),
            style = scaled(BumpScale.sp(0.066f, 20f, 26f), FontWeight.Normal), color = c.ink, textAlign = TextAlign.Center,
            modifier = Modifier.padding(bottom = w * 0.01f),
        )
        Column(Modifier.fillMaxWidth().selectableGroup(), verticalArrangement = Arrangement.spacedBy(w * 0.025f)) {
            guesses.forEachIndexed { i, g ->
                ChoiceRow(g.foodId == selected, seed = 401 + i, onClick = { onSelect(g.foodId) }) {
                    Radio(g.foodId == selected, w * 0.07f)
                    FoodSticker(contentDescription = g.name, size = w * 0.15f, sourceLanguage = g.lang)
                    Text(
                        translatedText(g.name, g.lang), style = scaled(BumpScale.sp(0.08f, 24f, 32f), FontWeight.Normal), color = c.ink,
                        maxLines = 2, overflow = TextOverflow.Ellipsis,
                    )
                }
            }
            ChoiceRow(selected == WrongDishViewModel.NONE_OF_THESE, seed = 409, onClick = { onSelect(WrongDishViewModel.NONE_OF_THESE) }) {
                Text(
                    stringResource(R.string.wrong_dish_none), style = scaled(BumpScale.sp(0.08f, 24f, 32f), FontWeight.Normal),
                    color = c.ink, textAlign = TextAlign.Center, modifier = Modifier.fillMaxWidth(),
                )
            }
        }
        if (askName) DishNameField(name, onName, enabled = !sending)
        errorRes?.let { Text(stringResource(it), style = BumpTheme.typography.label, color = c.brick, textAlign = TextAlign.Center) }
    }
}

/** Dòng chọn: bo góc như nút; đang chọn = nền vàng nghệ viền mực; không chọn = nền kem, viền chỉ hiện khi chọn (mockup). */
@Composable
private fun ChoiceRow(chosen: Boolean, seed: Int, onClick: () -> Unit, content: @Composable () -> Unit) {
    val c = BumpTheme.colors
    val w = BumpScale.w().dp
    val shape = BumpTheme.shapes.button
    Row(
        Modifier
            .fillMaxWidth()
            .heightIn(min = BumpScale.buttonHeight())
            .clip(shape)
            .background(if (chosen) c.turmeric else c.paper)
            .selectable(selected = chosen, role = Role.RadioButton, onClick = onClick)
            .then(if (chosen) Modifier.handBorder(c.ink, shape, seed = seed) else Modifier)
            .padding(horizontal = w * 0.025f, vertical = w * 0.01f),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(w * 0.025f),
    ) { content() }
}

/** Nút chọn tròn (mockup): vòng mực; đang chọn có chấm mực ở giữa. Hình tròn đơn giản (quy tắc 0A cho phép). */
@Composable
private fun Radio(on: Boolean, size: Dp) {
    val c = BumpTheme.colors
    Box(
        Modifier.size(size).handBorder(c.ink, CircleShape, seed = 411, width = 2.dp, cornerJitter = 0.dp).background(c.paper, CircleShape),
        contentAlignment = Alignment.Center,
    ) {
        if (on) Box(Modifier.size(size * 0.5f).background(c.ink, CircleShape))
    }
}

@Preview(name = "Báo sai món 360×800", widthDp = 360, heightDp = 800)
@Composable
private fun WrongDishPreview() = BumpTheme {
    WrongDishDialog(
        listOf(Candidate("Bún mắm", 0.07f, 2), Candidate("Bún riêu", 0.03f, 3), Candidate("Phở", 0.02f, 4)),
        selected = 2, sending = false, errorRes = null, onSelect = {}, onSubmit = {}, onDismiss = {},
    )
}
