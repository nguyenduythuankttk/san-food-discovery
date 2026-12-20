package com.pbl4.food.v2.ui.components

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.layout.Layout
import com.pbl4.food.v2.ui.i18n.stringResource
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import com.pbl4.food.v2.R
import com.pbl4.food.v2.ui.theme.BumpTheme

/**
 * Thanh độ tin cậy Trang 7 (spec 1.5): nền kem viền tay, tô đỏ gạch tới [value] rồi dừng, vạch vàng nghệ tại
 * [threshold] lấy từ trường `threshold` của API (KHÔNG ghi cứng 0,6). Trên thanh: số % của món (chữ kem) đặt
 * thẳng chỗ dừng, số % ngưỡng (vàng nghệ) đặt thẳng vạch; 2 số gần nhau thì tự đẩy ra 2 bên để không đè.
 * Mockup vẽ số % của món màu đỏ gạch: đỏ gạch trên nền chàm chỉ ~2,2:1, không đọc được, nên dùng kem.
 */
@Composable
fun ConfidenceBar(
    value: Float,
    threshold: Float,
    contentDescription: String,
    modifier: Modifier = Modifier,
    barHeight: Dp = 18.dp,
) {
    val c = BumpTheme.colors
    val v = value.coerceIn(0f, 1f)
    val t = threshold.coerceIn(0f, 1f)
    val pill = RoundedCornerShape(50)
    Column(modifier.fillMaxWidth().clearAndSetSemantics { this.contentDescription = contentDescription }) {
        MarkerLabels(
            v, t,
            valueText = stringResource(R.string.percent_value, percentVsThreshold(v, t)),
            thresholdText = stringResource(R.string.percent_value, percentOf(t)),
            valueColor = c.paper,
            thresholdColor = c.turmeric,
        )
        Box(Modifier.fillMaxWidth().height(barHeight + 12.dp).padding(vertical = 6.dp)) {
            Box(
                Modifier
                    .fillMaxWidth()
                    .height(barHeight)
                    .background(c.paper, pill)
                    .handBorder(c.ink, pill, seed = 181),
            )
            Canvas(Modifier.fillMaxWidth().height(barHeight)) {
                val inset = 4.dp.toPx()
                val h = size.height - inset * 2
                val x = inset + (size.width - inset * 2) * v
                if (v > 0f) {
                    drawLine(c.brick, Offset(inset + h / 2, size.height / 2), Offset(maxOf(x, inset + h / 2), size.height / 2), strokeWidth = h, cap = StrokeCap.Round)
                }
                // vạch dừng (đỏ gạch) và vạch ngưỡng (vàng nghệ), nhô ra trên/dưới thanh 6dp như mockup
                val tx = inset + (size.width - inset * 2) * t
                val over = 6.dp.toPx()
                drawLine(c.brick, Offset(x, -over), Offset(x, size.height + over), strokeWidth = 3.dp.toPx(), cap = StrokeCap.Round)
                drawLine(c.turmeric, Offset(tx, -over), Offset(tx, size.height + over), strokeWidth = 3.dp.toPx(), cap = StrokeCap.Round)
            }
        }
    }
}

/** 2 nhãn % đặt thẳng vị trí trên thanh; gần nhau thì nhãn trái dịch sang trái, nhãn phải dịch sang phải. */
@Composable
private fun MarkerLabels(
    value: Float,
    threshold: Float,
    valueText: String,
    thresholdText: String,
    valueColor: Color,
    thresholdColor: Color,
) {
    val style = BumpTheme.typography.heading
    Layout(
        content = {
            Text(valueText, style = style, color = valueColor)
            Text(thresholdText, style = style, color = thresholdColor)
        },
        modifier = Modifier.fillMaxWidth(),
    ) { measurables, constraints ->
        val loose = constraints.copy(minWidth = 0)
        val a = measurables[0].measure(loose)
        val b = measurables[1].measure(loose)
        val w = constraints.maxWidth
        val gap = 8.dp.roundToPx()
        var ax = (w * value - a.width / 2f).toInt()
        var bx = (w * threshold - b.width / 2f).toInt()
        val valueLeft = value <= threshold
        // tách nếu đè nhau
        if (valueLeft && ax + a.width + gap > bx) {
            val mid = ((ax + a.width + bx) / 2)
            ax = mid - a.width - gap / 2; bx = mid + gap / 2
        } else if (!valueLeft && bx + b.width + gap > ax) {
            val mid = ((bx + b.width + ax) / 2)
            bx = mid - b.width - gap / 2; ax = mid + gap / 2
        }
        ax = ax.coerceIn(0, (w - a.width).coerceAtLeast(0))
        bx = bx.coerceIn(0, (w - b.width).coerceAtLeast(0))
        val h = maxOf(a.height, b.height)
        layout(w, h) {
            a.place(ax, h - a.height)
            b.place(bx, h - b.height)
        }
    }
}

@Preview(widthDp = 360, showBackground = true, backgroundColor = 0xFF1A2526)
@Composable
private fun ConfidenceBarPreview() {
    BumpTheme {
        Column(Modifier.padding(16.dp)) {
            ConfidenceBar(0.42f, 0.6f, "")
            ConfidenceBar(0.57f, 0.6f, "")
            ConfidenceBar(0.05f, 0.6f, "")
        }
    }
}
