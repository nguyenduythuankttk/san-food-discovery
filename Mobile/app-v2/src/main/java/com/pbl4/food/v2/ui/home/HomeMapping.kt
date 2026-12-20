package com.pbl4.food.v2.ui.home

import androidx.compose.ui.geometry.Offset
import com.pbl4.food.v2.data.CheckinItem
import com.pbl4.food.v2.data.LatLng
import com.pbl4.food.v2.data.Store
import com.pbl4.food.v2.data.distanceMeters
import com.pbl4.food.v2.data.projectToBox
import com.pbl4.food.v2.ui.components.StoreCardInfo

/**
 * Dữ liệu API -> Trang chủ (hàm thuần, có test; Q6 mục 1):
 * - Ghim: mọi quán (GET /stores, mọi trang, xếp theo store_id); lọc "Trong 5 km" ([nearbyOnly], cần vị trí) chỉ giữ
 *   quán cách tôi ≤ [NEARBY_RADIUS_M].
 * - Thẻ quán ở tấm kéo lên: quán gần nhất; chưa có vị trí thì quán đánh giá cao nhất (như Trang 8).
 * - Vệt: 1 vệt / quán đã check-in (spec 1.18: mỗi quán chỉ tô 1 lần). API chưa có miền của quán nên mọi vệt tạm
 *   một màu (miền Trung, vàng nghệ).
 * - x, y cho khung minh hoạ (bản không key): chiếu chung quán + vệt + vị trí của tôi vào khung bằng projectToBox.
 */
internal fun buildHome(
    stores: List<Store>,
    checkins: List<CheckinItem>,
    me: LatLng?,
    locationMissing: Boolean,
    nearbyOnly: Boolean = false,
): HomeUiState {
    val visits = checkins.distinctBy { it.storeId }
    val shown = if (nearbyOnly && me != null) stores.filter { distanceMeters(me, LatLng(it.latitude, it.longitude)) <= NEARBY_RADIUS_M } else stores
    val box = projectToBox(
        shown.map { LatLng(it.latitude, it.longitude) } + visits.map { LatLng(it.latitude, it.longitude) } + listOfNotNull(me),
    )
    // thẻ "quán gần nhất" xét mọi quán: lọc chỉ bớt ghim
    val nearest = if (me != null) stores.minByOrNull { distanceMeters(me, LatLng(it.latitude, it.longitude)) }
    else stores.maxWithOrNull(compareBy<Store> { it.rating }.thenBy { it.ratingCount })
    return HomeUiState(
        pins = shown.mapIndexed { i, s -> MapPin(s.name, box[i].first, box[i].second, s.id, s.latitude, s.longitude) },
        trails = visits.mapIndexed { i, v ->
            val (x, y) = box[shown.size + i]
            TrailMark(x, y, Region.Central, lat = v.latitude, lng = v.longitude)
        },
        me = if (me != null) box.last().let { (x, y) -> Offset(x, y) } else null,
        nearestStore = nearest?.let { StoreCardInfo(it.name, it.address, it.rating) },
        nearestStoreId = nearest?.id,
        meLatLng = me,
        locationMissing = locationMissing,
        nearbyOnly = nearbyOnly && me != null,
    )
}

/** Bán kính lọc "Trong 5 km" của bản đồ Trang chủ. */
internal const val NEARBY_RADIUS_M = 5_000

/**
 * Gom ghim chồng nhau khi thu nhỏ bản đồ (người dùng 19/11: "thu nhỏ thì icon quán chồng lên nhau, rối mắt").
 * Duyệt [points] (toạ độ màn hình, px) theo thứ tự ưu tiên: điểm cách điểm đầu của một nhóm đã có dưới [radius] thì vào
 * nhóm đó, không thì mở nhóm mới. So với điểm đầu nhóm (không nối chuỗi) nên nhóm không loang dài theo phố.
 * Trả chỉ số điểm theo nhóm, giữ thứ tự. ponytail: O(n²), đủ cho vài trăm quán (StoreRepository.list).
 */
internal fun clusterPins(points: List<Offset>, radius: Float): List<List<Int>> {
    val groups = mutableListOf<MutableList<Int>>()
    points.forEachIndexed { i, p ->
        groups.firstOrNull { (points[it[0]] - p).getDistance() < radius }?.add(i) ?: groups.add(mutableListOf(i))
    }
    return groups
}
