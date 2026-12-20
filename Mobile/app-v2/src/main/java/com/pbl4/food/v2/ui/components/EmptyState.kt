package com.pbl4.food.v2.ui.components

import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import com.pbl4.food.v2.ui.theme.BumpTheme

/**
 * Màn trống / lỗi dùng chung (mockup bump-man-thieu-5.png "Cộng đồng trống", bump-man-thieu-3.png "Lỗi kết nối"):
 * minh họa ở giữa, 1 câu chữ hẹp 0,075W, nút chính tùy chọn rộng 0,85W. [textColor] = kem khi nền chàm.
 * Khoảng cách theo mockup: minh họa → câu 0,08W, câu → nút 0,05W; cả khối căn giữa vùng nội dung.
 */
@Composable
fun EmptyState(
    text: String,
    modifier: Modifier = Modifier,
    picture: (@Composable () -> Unit)? = null,
    buttonText: String? = null,
    onButton: () -> Unit = {},
    textColor: Color = BumpTheme.colors.ink,
    fillHeight: Boolean = true,
    /** Cỡ câu / chữ nút (null = thang 0,075W / 0,072W). Màn "Lỗi kết nối" truyền cỡ to theo mockup bump-man-thieu-3. */
    textSize: androidx.compose.ui.unit.TextUnit? = null,
    buttonTextSize: androidx.compose.ui.unit.TextUnit? = null,
) {
    val w = BumpScale.w().dp
    Box(if (fillHeight) modifier.fillMaxSize() else modifier.fillMaxWidth(), contentAlignment = Alignment.Center) {
        Column(
            modifier = if (fillHeight) Modifier.verticalScroll(rememberScrollState()).padding(vertical = 8.dp) else Modifier,
            horizontalAlignment = Alignment.CenterHorizontally,
        ) {
            if (picture != null) {
                picture()
                Spacer(Modifier.height(w * 0.08f))
            }
            Text(
                text,
                style = scaled(textSize ?: BumpScale.row(), if (textColor == BumpTheme.colors.ink) FontWeight.Normal else FontWeight.SemiBold),
                color = textColor,
                textAlign = TextAlign.Center,
                modifier = Modifier.padding(horizontal = w * 0.08f),
            )
            if (buttonText != null) {
                Spacer(Modifier.height(w * 0.05f))
                BumpButton(buttonText, onButton, Modifier.width(w * 0.85f), textSize = buttonTextSize)
            }
        }
    }
}
