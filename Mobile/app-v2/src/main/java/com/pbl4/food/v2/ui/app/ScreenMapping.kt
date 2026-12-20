package com.pbl4.food.v2.ui.app

import com.pbl4.food.v2.data.CheckinItem
import com.pbl4.food.v2.data.CheckinMethod
import com.pbl4.food.v2.data.FoodBrief
import com.pbl4.food.v2.data.FoodRegion
import com.pbl4.food.v2.data.FoodRegions
import com.pbl4.food.v2.data.Post
import com.pbl4.food.v2.data.Scan
import com.pbl4.food.v2.data.parseServerTime
import com.pbl4.food.v2.ui.community.FeedPost
import com.pbl4.food.v2.ui.profile.BookDish
import com.pbl4.food.v2.ui.profile.Footprint
import com.pbl4.food.v2.ui.profile.Postcard
import com.pbl4.food.v2.ui.profile.ScanItem
import com.pbl4.food.v2.ui.regions.RegionDish
import com.pbl4.food.v2.ui.regions.RegionsUiState
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale
import java.util.TimeZone

/**
 * Mã món "đã thử", mới nhất trước: món hạng 1 của các scan recognized (người dùng chốt 13/11).
 * Thêm 18/11 (Q10): lượt quét người dùng đã XÁC NHẬN món (POST /scans/:id/confirm, "Báo sai món" / chọn món ở Trang 7)
 * cũng tính, và món xác nhận thắng món AI đoán: người dùng đã khẳng định mình ăn món đó.
 * Lượt quét máy quét kiosk chỉ vào lịch sử người quét QR nhận về (19/11), nên chủ kiosk không còn bị tính món của khách.
 * Scan chỉ có food_id nên cần [foods] để đổi sang mã món. [scans] phải xếp mới nhất trước (như GET /scans).
 */
fun triedLabelsNewestFirst(scans: List<Scan>, foods: List<FoodBrief>): List<String> {
    val labelOf = foods.associate { it.id to it.label }
    return scans.asSequence()
        .mapNotNull { s -> s.confirmedFoodId ?: s.results.firstOrNull()?.foodId?.takeIf { s.recognized } }
        .mapNotNull { labelOf[it] }
        .distinct()
        .toList()
}

/** Tên hiển thị khi DB chưa có món (chưa chạy seed): "bun_bo_hue" -> "Bun bo hue". */
fun fallbackName(label: String): String = label.replace('_', ' ').replaceFirstChar { it.uppercase() }

/** Trang 10: món của [region] theo bảng phân miền, món đã thử lên trước; tiến độ trên cả 30 món. */
fun buildRegions(region: FoodRegion, foods: List<FoodBrief>, triedNewestFirst: List<String>): RegionsUiState {
    val byLabel = foods.associateBy { it.label }
    val tried = triedNewestFirst.toSet()
    val labels = FoodRegions.byRegion.getValue(region)
    val dishes = labels
        .sortedByDescending { it in tried } // sắp xếp ổn định: giữ thứ tự bảng trong từng nhóm
        .map { l -> RegionDish(l, byLabel[l]?.name ?: fallbackName(l), byLabel[l]?.id, l in tried, byLabel[l]?.lang ?: "vi") }
    return RegionsUiState(
        region = region,
        dishes = dishes,
        triedCount = tried.count { FoodRegions.regionOf(it) != null },
        total = FoodRegions.total,
        highlightLabel = triedNewestFirst.firstOrNull { it in labels },
    )
}

/** Trang 11 tab Sách khám phá: đủ 30 món (Bắc -> Trung -> Nam), món đã thử lên trước. */
fun buildBook(foods: List<FoodBrief>, triedNewestFirst: List<String>): List<BookDish> {
    val byLabel = foods.associateBy { it.label }
    val tried = triedNewestFirst.toSet()
    return FoodRegion.entries.flatMap { FoodRegions.byRegion.getValue(it) }
        .sortedByDescending { it in tried }
        .map { l -> BookDish(l, byLabel[l]?.name ?: fallbackName(l), byLabel[l]?.id, l in tried, byLabel[l]?.lang ?: "vi") }
}

/** Check-in bằng quét cách lượt quét tối đa bao lâu thì ghép được với lượt quét đó (ghép tạm A5, khi server chưa trả món). */
const val CHECKIN_SCAN_WINDOW_MS = 10 * 60_000L

/**
 * Mã món dán trong tem bưu thiếp của 1 lần check-in (Q1 17/11). Check-in bằng QR -> null (tem hiện tranh quán).
 * Check-in bằng quét, theo thứ tự:
 * 1. server trả `food_label` -> dùng luôn;
 * 2. server trả `scan_id` -> món của lượt quét đó trong [scans];
 * 3. server chưa trả 2 trường trên (17/11) -> ghép tạm: lượt quét có món, gần nhất TRƯỚC giờ check-in, cách không quá
 *    [CHECKIN_SCAN_WINDOW_MS]. App chỉ check-in bằng quét ngay sau khi quét xong (PhoneScanViewModel.answer) nên ghép được;
 *    lượt quét cũ hơn 300 lượt gần nhất (giới hạn GET /scans của app) thì mất sticker.
 * Món của lượt quét: món người dùng đã xác nhận, không có thì món hạng 1 (cùng món app dùng để tìm quán gần).
 */
fun checkinFoodLabel(item: CheckinItem, scans: List<Scan>, foods: List<FoodBrief>): String? {
    if (item.method != CheckinMethod.Scan.api) return null
    item.foodLabel?.let { return it }
    val labelOf = foods.associate { it.id to it.label }
    fun Scan.label(): String? = (confirmedFoodId ?: results.firstOrNull()?.foodId)?.let { labelOf[it] }
    item.scanId?.let { id -> return scans.firstOrNull { it.id == id }?.label() }
    val at = parseServerTime(item.createdAt) ?: return null
    return scans
        .filter { (it.recognized || it.confirmedFoodId != null) && it.createdAtMillis != null }
        .filter { at - it.createdAtMillis!! in 0..CHECKIN_SCAN_WINDOW_MS }
        .maxByOrNull { it.createdAtMillis!! }
        ?.label()
}

/** Ngày theo giờ máy, chữ số Latin ("17/11/2026"); giờ server sai định dạng -> "". */
private fun dayText(createdAt: String, pattern: String, zone: TimeZone): String =
    parseServerTime(createdAt)?.let { SimpleDateFormat(pattern, Locale.US).apply { timeZone = zone }.format(Date(it)) }.orEmpty()

/** GET /checkins xếp cũ trước; Trang 11 cần mới trước. */
private fun List<CheckinItem>.newestFirst(): List<CheckinItem> =
    reversed().sortedByDescending { parseServerTime(it.createdAt) ?: Long.MIN_VALUE }

/**
 * Bưu thiếp Trang 11 tab Sách khám phá (Q1 17/11): 1 tấm / quán đã check-in, mới nhất trước; chữ viết tay = tên quán +
 * ngày đến "17/11/2026"; tem = sticker món ([checkinFoodLabel]) hoặc tranh quán khi check-in bằng QR.
 */
fun buildPostcards(checkins: List<CheckinItem>, scans: List<Scan>, foods: List<FoodBrief>, zone: TimeZone = TimeZone.getDefault()): List<Postcard> =
    checkins.newestFirst().map { c ->
        Postcard(c.storeName, dayText(c.createdAt, "dd/MM/yyyy", zone), checkinFoodLabel(c, scans, foods), c.storeId.toInt())
    }

/** Trang 11 tab Dấu chân: 1 mốc / quán đã check-in (server chỉ giữ lần đầu), mới nhất trên cùng, ngày "17/11". */
fun buildFootprints(checkins: List<CheckinItem>, zone: TimeZone = TimeZone.getDefault()): List<Footprint> =
    checkins.newestFirst().map { c -> Footprint(c.storeId, c.storeName, dayText(c.createdAt, "dd/MM", zone), c.storeId.toInt()) }

/**
 * 1 dòng tab Lịch sử quét. Món người dùng đã xác nhận ("Báo sai món" / chọn món ở Trang 7) thắng món AI đoán, như
 * [triedLabelsNewestFirst]; vòng % = độ tin cậy AI cho đúng món đó (0 khi ngoài top-k). Lượt chưa rõ món (dưới ngưỡng,
 * chưa xác nhận) không có foodId: bấm không mở Trang 6 của món AI đoán.
 */
fun Scan.toItem(foods: List<FoodBrief>): ScanItem {
    val mine = confirmedFoodId?.let { fid -> foods.firstOrNull { it.id == fid } }
    if (mine != null) {
        return ScanItem(id, mine.name, mine.id, createdAtMillis, results.firstOrNull { it.foodId == mine.id }?.confidence ?: 0f, true, mine.lang)
    }
    val top = results.firstOrNull()
    val ok = recognized && top != null
    return ScanItem(id, top?.name.orEmpty(), top?.foodId?.takeIf { ok && it > 0 }, createdAtMillis, top?.confidence ?: 0f, ok, top?.lang ?: "vi")
}

/** Lượt quét đã chốt -> Trang 5 khi nhận ra món, còn lại Trang 7 (server có thể chốt nhãn chưa có trong bảng foods: results rỗng). */
fun scanRoute(scan: Scan, fromPhone: Boolean = false): Route =
    if (scan.recognized && scan.results.isNotEmpty()) Route.Result(scan) else Route.Unknown(scan, fromPhone)

/** [myId] = người đang đăng nhập: bài của mình có nút ⋯ Sửa / Xoá (A4). */
fun Post.toFeed(myId: String? = null): FeedPost = FeedPost(
    id = id,
    author = author,
    avatarUrl = avatarUrl,
    createdAtMillis = createdAtMillis,
    imageUrl = images.firstOrNull(),
    caption = caption,
    reactions = reactions,
    myReaction = myReaction,
    commentCount = commentCount,
    mine = myId != null && userId == myId,
)
