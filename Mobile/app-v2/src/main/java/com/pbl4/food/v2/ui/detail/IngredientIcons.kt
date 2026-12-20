package com.pbl4.food.v2.ui.detail

import androidx.annotation.DrawableRes
import com.pbl4.food.v2.R
import com.pbl4.food.v2.ui.components.foodLabelOf
import java.text.Normalizer

// Danh sách thành phần giữa các bản dịch có thể khác thứ tự và số lượng.
// Tra theo tên gốc API trước khi dịch nhãn, không ghép nguyên liệu theo vị trí.
private fun ingredientKey(name: String): String {
    val text = Normalizer.normalize(name.trim(), Normalizer.Form.NFKC)
    // Không bỏ dấu hay tách từ tiếng Nhật như khi chuẩn hóa tên Latin.
    return if (text.any { it.isLetter() && Character.UnicodeScript.of(it.code) != Character.UnicodeScript.LATIN }) {
        text.lowercase()
    } else foodLabelOf(text)
}

private val ingredientIcons = buildMap<String, Int> {
    fun icon(@DrawableRes drawable: Int, vararg names: String) {
        for (name in names) put(ingredientKey(name), drawable)
    }

    icon(R.drawable.ing_xuong_bo, "xương bò", "beef bones", "牛骨", "xương", "beef bone")
    icon(R.drawable.ing_que, "quế", "cinnamon", "シナモン", "cinnamon stick", "quế cây")
    icon(R.drawable.ing_hoi, "hồi", "star anise", "八角", "hoa hồi", "đại hồi")
    icon(R.drawable.ing_gung, "gừng nướng", "charred ginger", "焼きショウガ", "gừng", "ginger", "ショウガ", "生姜",
        "焼き生姜")
    icon(R.drawable.ing_banh_pho, "bánh phở", "flat rice noodles", "平たい米麺", "phở")
    icon(R.drawable.ing_banh_trang, "bánh tráng", "rice paper", "ライスペーパー", "bánh tráng mè",
        "sesame rice crackers", "ごませんべい")
    icon(R.drawable.ing_bun, "bún", "rice noodles", "米麺", "thick rice noodles", "太い米麺", "bún lá",
        "pressed rice noodles", "板状の米麺", "sợi hủ tiếu", "hủ tiếu", "rice vermicelli")
    icon(R.drawable.ing_ca, "cá", "fish", "魚", "cá lóc hoặc cá basa", "snakehead or basa fish", "雷魚またはバサ")
    icon(R.drawable.ing_cha_lua, "chả lụa", "pork sausage", "ベトナムハム", "chả", "pork cake", "つくね", "chả cốm",
        "green rice sausage", "青米のつくね", "chả cá", "fish cake", "魚のすり身", "chả cua", "crab cake", "カニのすり身")
    icon(R.drawable.ing_chanh, "chanh", "lime", "ライム", "lemon", "レモン")
    icon(R.drawable.ing_cua, "cua", "crab", "カニ", "cua đồng", "freshwater crab", "田ガニ")
    icon(R.drawable.ing_dau_phong, "đậu phộng", "peanuts", "ピーナッツ", "lạc", "落花生", "peanut")
    icon(R.drawable.ing_dau_phu, "đậu phụ", "tofu", "豆腐", "đậu hũ", "đậu hũ chiên", "fried tofu", "揚げ豆腐")
    icon(R.drawable.ing_dau_xanh, "đậu xanh", "mung beans", "緑豆")
    icon(R.drawable.ing_gia, "giá", "bean sprouts", "もやし", "giá đỗ")
    icon(R.drawable.ing_hanh_la, "hành", "hành lá", "scallions", "青ネギ", "ネギ", "green onions", "spring onions")
    icon(R.drawable.ing_la_chuoi, "lá chuối", "banana leaf", "banana leaves", "バナナの葉", "lá dong",
        "dong leaves", "ドンの葉")
    icon(R.drawable.ing_mam_ruoc, "mắm ruốc", "mắm tôm", "fermented shrimp paste", "shrimp paste",
        "エビの発酵ペースト", "マムトム", "エビ味噌", "mắm cá linh", "mắm cá sặc", "fermented fish", "魚の発酵調味料", "mắm nêm",
        "fermented anchovy sauce", "アンチョビの発酵だれ")
    icon(R.drawable.ing_mi, "mì", "noodles", "麺", "sợi bánh canh", "thick rice-tapioca noodles",
        "米粉とタピオカ粉の太麺", "sợi cao lầu", "cao lầu noodles", "カオラウ麺", "mì Quảng", "wide rice noodles", "幅広の米麺")
    icon(R.drawable.ing_nuoc_mam, "nước mắm", "fish sauce", "ヌクマム", "nước chấm", "fish sauce dip",
        "ヌクマムのつけだれ")
    icon(R.drawable.ing_ot, "ớt", "chili", "唐辛子", "chilli")
    icon(R.drawable.ing_rau_thom, "rau thơm", "rau sống", "fresh herbs", "fresh greens", "herbs", "生野菜", "香草",
        "ngò", "cilantro", "パクチー", "ngò om", "ngò gai", "rice paddy herb", "sawtooth coriander",
        "lá đinh lăng", "polyscias leaves", "ディンランの葉")
    icon(R.drawable.ing_sa, "sả", "lemongrass", "レモングラス")
    icon(R.drawable.ing_thit_bo, "thịt bò", "beef", "牛肉", "bắp bò", "beef shank", "牛すね肉")
    icon(R.drawable.ing_toi, "tỏi", "garlic", "ニンニク")
    icon(R.drawable.ing_tom, "tôm", "shrimp", "エビ", "tôm chấy", "shrimp floss", "エビのそぼろ", "tôm khô",
        "dried shrimp", "干しエビ")
    icon(R.drawable.ing_trung, "trứng", "egg", "卵", "trứng cút", "quail egg", "quail eggs", "ウズラの卵",
        "trứng muối", "salted egg yolk", "塩漬け卵の黄身", "trứng ốp la", "fried egg", "目玉焼き")
    icon(R.drawable.ing_xoi, "gạo nếp", "glutinous rice", "もち米", "gạo", "rice", "米", "cơm tấm", "broken rice",
        "砕き米", "xôi")
    icon(R.drawable.ing_bot, "bột gạo", "rice flour", "米粉", "bột năng", "tapioca starch", "タピオカ粉", "bột mì",
        "wheat flour", "小麦粉", "thính", "toasted rice powder", "炒り米粉")
    icon(R.drawable.ing_mo, "tóp mỡ", "pork cracklings", "豚の脂かす", "mỡ heo", "pork fat", "豚の脂身", "lard", "ラード",
        "mỡ gà", "chicken fat", "鶏の脂")
    icon(R.drawable.ing_mo_hanh, "mỡ hành", "scallion oil", "ネギ油")
    icon(R.drawable.ing_thit_heo, "thịt heo", "pork", "豚肉", "thịt", "meat", "肉", "giò heo", "pork hock", "豚足",
        "thịt ba chỉ", "pork belly", "豚バラ肉", "thịt luộc", "boiled pork", "ゆで豚", "thịt heo quay", "roast pork",
        "ローストポーク", "thịt heo nướng", "grilled pork", "炭火焼き豚", "thịt xá xíu", "char siu pork", "チャーシュー",
        "sườn nướng", "grilled pork chop", "焼き豚スペアリブ", "bì", "bì heo", "pork skin", "豚皮",
        "shredded pork skin", "豚皮の細切り")
    icon(R.drawable.ing_thit_bam, "thịt heo băm", "minced pork", "豚ひき肉")
    icon(R.drawable.ing_muc, "mực", "squid", "イカ")
    icon(R.drawable.ing_xoai, "xoài xanh", "green mango", "青マンゴー")
    icon(R.drawable.ing_tieu, "tiêu", "black pepper", "こしょう", "hạt tiêu")
    icon(R.drawable.ing_nam, "mộc nhĩ", "wood ear mushrooms", "キクラゲ")
    icon(R.drawable.ing_hanh_kho, "hành khô", "shallots", "エシャロット", "hành phi", "fried shallots", "揚げエシャロット")
    icon(R.drawable.ing_nuoc_sot, "tương", "fermented soybean sauce", "大豆の発酵だれ", "nước màu", "caramel sauce",
        "カラメル", "nước sốt", "savory sauce", "たれ", "tương đậu phộng", "peanut hoisin sauce", "ピーナッツ味噌だれ")
    icon(R.drawable.ing_nghe, "nghệ", "turmeric", "ターメリック")
    icon(R.drawable.ing_dua, "nước cốt dừa", "coconut milk", "ココナッツミルク")
    icon(R.drawable.ing_banh_mi, "bánh mì", "baguette", "フランスパン")
    icon(R.drawable.ing_pa_te, "pa tê", "pâté", "レバーパテ")
    icon(R.drawable.ing_do_chua, "đồ chua", "pickled vegetables", "なます")
    icon(R.drawable.ing_dua_leo, "dưa leo", "cucumber", "キュウリ")
    icon(R.drawable.ing_sau_rieng, "sầu riêng", "durian", "ドリアン")
    icon(R.drawable.ing_xuc_xich, "xúc xích", "sausage", "ソーセージ", "dồi", "blood sausage", "腸詰め")
    icon(R.drawable.ing_pho_mai, "phô mai", "cheese", "チーズ")
    icon(R.drawable.ing_huyet, "huyết", "blood cubes", "血豆腐")
    icon(R.drawable.ing_sa_te, "sa tế", "chili sate", "サテ")
    icon(R.drawable.ing_ca_tim, "cà tím", "eggplant", "ナス")
    icon(R.drawable.ing_ca_chua, "cà chua", "tomato", "トマト")
    icon(R.drawable.ing_cha_gio, "chả giò", "fried spring rolls", "揚げ春巻き")
    icon(R.drawable.ing_me, "me", "tamarind", "タマリンド")
    icon(R.drawable.ing_thom, "thơm", "pineapple", "パイナップル", "dứa")
    icon(R.drawable.ing_doc_mung, "bạc hà (dọc mùng)", "taro stem", "ハスイモの茎")
    icon(R.drawable.ing_dau_bap, "đậu bắp", "okra", "オクラ")
    icon(R.drawable.ing_nuoc_dung, "nước dùng xương", "bone broth", "骨のスープ", "nước dùng xương heo",
        "pork-bone broth", "豚骨スープ")
    icon(R.drawable.ing_long_heo, "lòng heo", "pork intestine", "豚の腸")
    icon(R.drawable.ing_noi_tang, "gan", "liver", "レバー", "tim", "heart", "ハツ")
    icon(R.drawable.ing_quay, "quẩy", "fried dough sticks", "揚げパン")
    icon(R.drawable.ing_cha_trung, "chả trứng", "egg meatloaf", "卵の蒸しミートローフ")
}

@DrawableRes
internal fun ingredientRes(name: String): Int = ingredientIcons[ingredientKey(name)] ?: R.drawable.ing_other
