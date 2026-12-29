package com.pbl4.food.v2.data

import com.pbl4.food.v2.ui.components.Candidate
import org.json.JSONObject

/**
 * Báo sai món (BUMP-spec 1.19, Q5 — người dùng chốt 15/11): ở Trang 5, link nhỏ "Không phải món này?" mở hộp
 * "Có phải là món nào dưới đây?" gồm 3 món AI đoán TIẾP THEO (bỏ món đang hiện, là món hạng 1) + "Không có trong này".
 * Không cho chọn trong cả 30 món (du khách không biết tên món -> nhãn xấu), không ghi %, không đóng dấu sticker,
 * không hỏi quán. [Scan.results] đã xếp theo độ tin cậy giảm dần.
 */
fun nextGuesses(scan: Scan, n: Int = 3): List<Candidate> =
    scan.results.drop(1).filter { it.foodId > 0 }.distinctBy { it.foodId }.take(n)

/**
 * Gửi món đúng: POST /scans/:id/confirm {food_id} (server: food_id BẮT BUỘC, món phải có trong danh mục, lượt quét phải
 * thuộc người đang đăng nhập; 404 "scan not found" / "food not found").
 * "Không có trong này" không có món để gửi: gửi ảnh của lượt quét cho quản trị viên xem ([TrainingPhotoRepository.sendScan]);
 * lượt quét không có ảnh thì app chỉ cảm ơn.
 * Lượt quét giả của luồng quét điện thoại ([Scan.source] = "Phone" khi [fakePhone]) không có trên server -> trả bản sao
 * đã đánh dấu, không gọi mạng.
 */
class ScanFeedbackRepository(private val auth: AuthRepository, private val fakePhone: Boolean) {
    suspend fun confirm(scan: Scan, foodId: Long): Scan =
        if (fakePhone && scan.source == "Phone") scan.copy(confirmedFoodId = foodId)
        else parseScan(auth.authed("POST", "/scans/${scan.id}/confirm", JSONObject().put("food_id", foodId)) as JSONObject)
}
