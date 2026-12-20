package com.pbl4.food.v2.ui.common

import androidx.compose.runtime.Composable
import com.pbl4.food.v2.ui.i18n.pluralStringResource
import com.pbl4.food.v2.ui.i18n.stringResource
import com.pbl4.food.v2.R

/** Khoảng thời gian đã qua, chia theo cách người Việt hay nói: vừa xong / x phút / x giờ / hôm qua / x ngày. */
sealed interface Ago {
    data object JustNow : Ago
    data class Minutes(val n: Int) : Ago
    data class Hours(val n: Int) : Ago
    data object Yesterday : Ago
    data class Days(val n: Int) : Ago
}

/** Hàm thuần (có test). [thenMillis] null hoặc ở tương lai (giờ máy lệch) coi như vừa xong. */
fun agoOf(thenMillis: Long?, nowMillis: Long): Ago {
    if (thenMillis == null) return Ago.JustNow
    val minutes = ((nowMillis - thenMillis) / 60_000).coerceAtLeast(0)
    return when {
        minutes < 1 -> Ago.JustNow
        minutes < 60 -> Ago.Minutes(minutes.toInt())
        minutes < 24 * 60 -> Ago.Hours((minutes / 60).toInt())
        minutes < 48 * 60 -> Ago.Yesterday
        else -> Ago.Days((minutes / (24 * 60)).toInt())
    }
}

@Composable
fun agoText(thenMillis: Long?, nowMillis: Long = System.currentTimeMillis()): String = when (val a = agoOf(thenMillis, nowMillis)) {
    Ago.JustNow -> stringResource(R.string.time_just_now)
    is Ago.Minutes -> pluralStringResource(R.plurals.time_minutes, a.n, a.n)
    is Ago.Hours -> pluralStringResource(R.plurals.time_hours, a.n, a.n)
    Ago.Yesterday -> stringResource(R.string.time_yesterday)
    is Ago.Days -> pluralStringResource(R.plurals.time_days, a.n, a.n)
}
