package com.pbl4.food.v2.ui.components

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Check
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.rotate
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import com.pbl4.food.v2.ui.theme.BumpTheme
import kotlin.math.cos
import kotlin.math.roundToInt
import kotlin.math.sin

/** Phần trăm hiển thị: 0,87 -> 87. Dưới 1% vẫn hiện 0. */
fun percentOf(confidence: Float): Int = (confidence * 100).roundToInt().coerceIn(0, 100)

/**
 * % độ tin cậy hiện cạnh % ngưỡng (= [percentOf] của [threshold]): làm tròn riêng từng số thì 0,596 với ngưỡng 0,6 thành
 * "60%, cần ít nhất 60%" dù chưa đạt. Dưới ngưỡng thì luôn hiện nhỏ hơn số ngưỡng; đạt ngưỡng thì làm tròn vốn không nhỏ hơn.
 */
fun percentVsThreshold(value: Float, threshold: Float): Int =
    percentOf(value).let { if (value < threshold) minOf(it, percentOf(threshold) - 1).coerceAtLeast(0) else it }

/**
 * Con dấu phần trăm (spec 1.5): tròn vàng nghệ, chữ đen mực, nghiêng nhẹ như đóng dấu tay.
 * [text] đã định dạng sẵn từ strings.xml (vd "87%"), [contentDescription] đọc cho trình đọc màn hình.
 * Con dấu to (điểm trung bình ở màn Đánh giá) truyền [textStyle] lớn hơn.
 */
@Composable
fun PercentStamp(
    text: String,
    contentDescription: String,
    modifier: Modifier = Modifier,
    size: Dp = 64.dp,
    seed: Int = 41,
    textStyle: androidx.compose.ui.text.TextStyle = BumpTheme.typography.heading,
) {
    val c = BumpTheme.colors
    Box(
        modifier
            .size(size)
            .rotate(-6f)
            .background(c.turmeric, CircleShape)
            .paperGrain(c.ink, seed = seed)
            .handBorder(c.ink, CircleShape, seed = seed)
            .semantics { this.contentDescription = contentDescription },
        contentAlignment = Alignment.Center,
    ) {
        Text(text, style = textStyle, color = c.contentOn(c.turmeric))
    }
}

/** Con dấu "đã nhận diện" (góc trái vùng ảnh Trang 5): ảnh seal_check (lượt D), nghiêng −10° như đóng dấu tay. */
@Composable
fun VerifiedSeal(contentDescription: String, modifier: Modifier = Modifier, size: Dp = 64.dp) {
    androidx.compose.foundation.Image(
        androidx.compose.ui.res.painterResource(com.pbl4.food.v2.R.drawable.seal_check), contentDescription = contentDescription,
        modifier = modifier.size(size).rotate(-10f),
    )
}

@Preview(showBackground = true, backgroundColor = 0xFFF3EEE0)
@Composable
private fun StampsPreview() {
    BumpTheme {
        Row(Modifier.padding(16.dp), horizontalArrangement = Arrangement.spacedBy(16.dp)) {
            PercentStamp("87%", "")
            VerifiedSeal("")
        }
    }
}
