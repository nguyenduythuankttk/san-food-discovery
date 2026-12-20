package main

import "time"

// Dữ liệu seed. Món đúng 30 lớp của model AI (30VNFoods), chia nhóm như danh sách món của nhóm.
// Quán là quán giả định trên đường thật ở Đà Nẵng: toạ độ lấy từ OpenStreetMap theo tên đường, số nhà tự đặt.

// seedFood.Label là mã AI trả về: labels_map.to_dish_code(tên thư mục Kaggle), vd "Bun bo Hue" -> "bun_bo_hue".
type seedFood struct {
	Label, Name string
	Group       int      // 0 bún/phở/mì/hủ tiếu, 1 bánh, 2 cơm/xôi/cháo/món khác: chọn món "dễ nhầm" cho kết quả scan
	Keys        []string // từ khoá tìm kiếm, thêm vào sau tên và mã không dấu
	Desc        string
	Prices      map[string]int // size -> giá gốc (đồng); size có trong map = biến thể của món
	Says        [3]string      // 2 câu khen, 1 câu chê, ghép vào đánh giá
}

// sml: giá theo nghìn đồng cho size S, M, L; 0 = món không có size đó
func sml(s, m, l int) map[string]int {
	out := map[string]int{}
	for code, k := range map[string]int{"S": s, "M": m, "L": l} {
		if k > 0 {
			out[code] = k * 1000
		}
	}
	return out
}

var foods = []seedFood{
	// Bún, phở, mì, hủ tiếu
	{"pho", "Phở", 0, []string{"phở bò", "phở gà", "pho bo"},
		"Bánh phở mềm trong nước dùng xương bò hầm với quế, hồi, gừng nướng; thêm thịt bò tái, chín, nạm, ăn kèm hành và rau thơm. Món ăn biểu tượng của Việt Nam.",
		sml(40, 50, 65), [3]string{"Nước phở trong, thơm quế hồi, thịt bò mềm.", "Bánh phở mềm, tái chín đủ cả, ăn kèm quẩy rất hợp.", "Nước dùng ngon nhưng hơi ít thịt."}},
	{"bun_bo_hue", "Bún bò Huế", 0, []string{"bún bò", "bun bo", "bún huế"},
		"Bún sợi to trong nước dùng xương bò thơm sả và mắm ruốc, có bắp bò, giò heo, chả cua, huyết; cay nồng sa tế. Đặc sản cố đô Huế.",
		sml(35, 45, 55), [3]string{"Nước dùng thơm sả, cay nồng đúng vị Huế, giò heo mềm.", "Bắp bò thái dày, chả cua thơm, tô đầy đặn.", "Vị ngon nhưng nước hơi mặn mắm ruốc."}},
	{"bun_rieu", "Bún riêu", 0, []string{"bún riêu cua", "bun rieu cua"},
		"Bún trong nước dùng chua nhẹ từ cua đồng xay và cà chua, có riêu cua, đậu hũ chiên, huyết, chả; ăn kèm rau sống và mắm tôm.",
		sml(30, 40, 50), [3]string{"Riêu cua nhiều, nước dùng chua thanh từ cà chua.", "Đậu hũ, huyết, chả đầy đủ, thêm chút mắm tôm là chuẩn.", "Riêu ngon nhưng nước hơi nhạt."}},
	{"bun_mam", "Bún mắm", 0, []string{"bún mắm miền tây", "bun mam mien tay"},
		"Bún chan nước dùng nấu từ mắm cá linh, cá sặc, có tôm, mực, thịt heo quay, cà tím; ăn với rất nhiều rau sống. Đặc sản miền Tây Nam Bộ.",
		sml(35, 45, 55), [3]string{"Nước bún mắm đậm đà, thơm mùi mắm cá linh đúng kiểu miền Tây.", "Tôm, mực, heo quay ngập tô, rau ăn kèm tươi.", "Mùi mắm khá nồng, ai chưa quen sẽ hơi khó ăn."}},
	{"bun_thit_nuong", "Bún thịt nướng", 0, []string{"bún heo nướng", "bún chả giò"},
		"Bún tươi với thịt heo nướng than, chả giò, rau sống, đồ chua, đậu phộng, mỡ hành, chan nước mắm chua ngọt.",
		sml(30, 40, 50), [3]string{"Thịt nướng thơm mùi than, mềm, ướp đậm.", "Rau, đồ chua, đậu phộng đầy đủ, nước mắm chua ngọt vừa vặn.", "Thịt hơi cháy cạnh, nhưng tổng thể vẫn ngon."}},
	{"bun_dau_mam_tom", "Bún đậu mắm tôm", 0, []string{"bún đậu", "bun dau", "mắm tôm"},
		"Mẹt bún lá ăn với đậu hũ rán giòn, thịt luộc, chả cốm, dồi, rau thơm và chén mắm tôm đánh chanh ớt. Món ăn quen thuộc của Hà Nội.",
		sml(35, 50, 75), [3]string{"Đậu rán giòn ngoài mềm trong, mắm tôm đánh chuẩn vị Hà Nội.", "Mẹt đầy đủ chả cốm, dồi, thịt luộc, đi nhóm ăn rất vui.", "Đậu ngon nhưng mắm tôm hơi gắt với người không quen."}},
	{"hu_tieu", "Hủ tiếu", 0, []string{"hủ tiếu nam vang", "hu tieu nam vang", "hủ tíu"},
		"Sợi hủ tiếu dai trong nước dùng xương heo ngọt thanh, có tôm, thịt băm, gan, trứng cút; ăn nước hoặc ăn khô. Món quen thuộc của Nam Bộ.",
		sml(35, 45, 55), [3]string{"Nước dùng ngọt thanh từ xương, sợi hủ tiếu dai.", "Tôm, thịt, gan, trứng cút đầy đủ, ăn khô cũng ngon.", "Nước hơi ngọt, cho thêm chanh ớt thì ổn."}},
	{"mi_quang", "Mì Quảng", 0, []string{"mì quảng gà", "mì quảng ếch", "my quang"},
		"Sợi mì gạo bản to với ít nước dùng đậm đà, có tôm, thịt, trứng cút hoặc gà, ếch; rắc đậu phộng, ăn cùng bánh tráng mè và rau sống. Đặc sản Quảng Nam – Đà Nẵng.",
		sml(25, 35, 45), [3]string{"Mì Quảng sợi dai, nước nhưn đậm, bánh tráng mè giòn rụm.", "Tôm thịt đầy đặn, rau sống tươi, đúng chất Quảng.", "Nước hơi ít, mình thích chan nhiều hơn."}},
	{"cao_lau", "Cao lầu", 0, []string{"cao lầu hội an", "cao lau hoi an"},
		"Sợi mì vàng dai đặc trưng của Hội An, ăn với thịt xá xíu, rau sống, tóp mỡ giòn và chút nước sốt đậm đà.",
		sml(30, 40, 50), [3]string{"Sợi cao lầu dai, xá xíu thấm vị, tóp mỡ giòn.", "Ăn đúng vị Hội An, rau sống tươi xanh.", "Ngon nhưng phần ăn hơi nhỏ."}},
	{"banh_canh", "Bánh canh", 0, []string{"bánh canh cua", "bánh canh chả cá"},
		"Sợi bánh canh to, dai từ bột gạo và bột năng, nước dùng sệt với chả cá, cua hoặc giò heo.",
		sml(25, 35, 45), [3]string{"Sợi bánh canh dai, nước dùng sệt sệt ngọt vị cua.", "Chả cá chiên thơm, tô đầy đặn, ăn chiều mưa là chuẩn bài.", "Nước dùng hơi ngọt, sợi thì ổn."}},

	// Các loại bánh
	{"banh_mi", "Bánh mì", 1, []string{"bánh mì thịt", "bánh mì pa tê", "banh mi pate"},
		"Ổ bánh mì giòn kẹp pa tê, chả, thịt, đồ chua, dưa leo, ngò và ớt. Món ăn đường phố nổi tiếng nhất của Việt Nam.",
		sml(15, 25, 35), [3]string{"Bánh mì giòn rụm, pa tê béo, đồ chua cân vị.", "Nhân đầy đặn, nước sốt đậm đà, giá quá hợp lý.", "Vỏ bánh giòn nhưng nhân hơi ít thịt."}},
	{"banh_xeo", "Bánh xèo", 1, []string{"bánh xèo tôm thịt", "bánh xèo miền trung"},
		"Bánh bột gạo pha nghệ đổ chảo giòn, nhân tôm, thịt, giá; cuốn bánh tráng với rau sống, chấm nước mắm hoặc nước lèo đậu phộng.",
		sml(30, 45, 60), [3]string{"Bánh xèo vỏ giòn rụm, nhân tôm thịt đầy đặn, chấm nước lèo tuyệt vời.", "Rau sống tươi, cuốn bánh tráng ăn hoài không chán.", "Bánh ngon nhưng hơi nhiều dầu."}},
	{"banh_khot", "Bánh khọt", 1, []string{"bánh khọt vũng tàu", "banh khot vung tau"},
		"Bánh nhỏ đổ khuôn, giòn rụm màu vàng nghệ, trên mỗi chiếc có con tôm; cuốn rau sống chấm nước mắm chua ngọt. Đặc sản Vũng Tàu.",
		sml(35, 50, 65), [3]string{"Bánh khọt giòn rụm, tôm tươi, cuốn rau chấm nước mắm ngon tuyệt.", "Màu vàng nghệ đẹp mắt, ăn nóng là ngon nhất.", "Bánh hơi nhiều dầu, nên ăn kèm nhiều rau."}},
	{"banh_can", "Bánh căn", 1, []string{"bánh căn phan rang", "bánh căn trứng"},
		"Bánh bột gạo đổ khuôn đất nung, nhân trứng cút, tôm hoặc mực; chấm nước mắm hay mắm nêm với xoài xanh. Đặc sản Phan Rang, Nha Trang.",
		sml(25, 35, 45), [3]string{"Bánh căn nóng giòn viền, trứng cút béo, chấm mắm nêm xoài xanh hết sảy.", "Đổ khuôn đất nên bánh thơm mùi than, ăn rất cuốn.", "Bánh ngon nhưng phải đợi lâu vì đổ từng mẻ."}},
	{"banh_cuon", "Bánh cuốn", 1, []string{"bánh cuốn nóng", "bánh cuốn nhân thịt"},
		"Bánh bột gạo tráng mỏng, cuốn nhân thịt băm và mộc nhĩ, rắc hành phi; ăn kèm chả lụa và nước chấm chua ngọt.",
		sml(25, 35, 45), [3]string{"Bánh cuốn tráng mỏng như lụa, nhân thịt mộc nhĩ đậm đà.", "Nước chấm chua ngọt vừa phải, chả lụa ăn kèm rất thơm.", "Bánh mỏng ngon nhưng phần ăn hơi ít so với giá."}},
	{"banh_beo", "Bánh bèo", 1, []string{"bánh bèo chén", "bánh bèo huế"},
		"Bánh bột gạo hấp trong chén nhỏ, rắc tôm chấy, tóp mỡ và mỡ hành, chan nước mắm ngọt. Món ăn chơi quen thuộc của Huế và miền Trung.",
		sml(20, 28, 35), [3]string{"Bánh bèo mềm mịn, tôm chấy thơm, nước mắm pha vừa miệng.", "Một khay bánh bèo nóng hổi chan mỡ hành, ăn hoài không ngán.", "Bánh ngon nhưng mỗi chén hơi ít tôm chấy."}},
	{"banh_bot_loc", "Bánh bột lọc", 1, []string{"bánh lọc", "bánh bột lọc huế"},
		"Bánh bột năng dẻo trong, nhân tôm thịt rim, gói lá chuối hoặc để trần, ăn kèm nước mắm ớt. Đặc sản Huế.",
		sml(20, 28, 35), [3]string{"Bánh bột lọc dẻo trong, nhân tôm thịt rim đậm đà.", "Gói lá chuối thơm, chấm nước mắm ớt cay cay rất đã.", "Vỏ bánh hơi dày, nhân ít hơn mình mong đợi."}},
	{"banh_duc", "Bánh đúc", 1, []string{"bánh đúc nóng", "bánh đúc lạc"},
		"Bánh từ bột gạo hoặc bột năng nấu đặc: bánh đúc nóng chan nước sốt, rắc thịt băm mộc nhĩ; hay bánh đúc lạc chấm tương.",
		sml(15, 22, 30), [3]string{"Bánh đúc nóng mềm mượt, sốt thịt băm mộc nhĩ rất vừa miệng.", "Món quà vặt tuổi thơ, ăn một bát thấy ấm bụng.", "Bánh hơi nhão, nước sốt thì ngon."}},
	{"banh_gio", "Bánh giò", 1, []string{"bánh giò nóng", "bánh giò hà nội"},
		"Bánh bột gạo hình chóp gói lá chuối, nhân thịt băm, mộc nhĩ, có khi thêm trứng cút; ăn nóng với tương ớt.",
		sml(15, 20, 0), [3]string{"Bánh giò nóng hổi, vỏ mềm, nhân thịt mộc nhĩ thơm lá chuối.", "Ăn kèm chả và tương ớt, bữa sáng nhanh gọn mà no lâu.", "Vỏ bánh hơi dày, nhân ít."}},
	{"banh_chung", "Bánh chưng", 1, []string{"bánh chưng tết", "banh chung tet"},
		"Bánh nếp vuông gói lá dong, nhân đậu xanh và thịt ba chỉ, luộc nhiều giờ. Món không thể thiếu ngày Tết của người miền Bắc.",
		sml(35, 60, 100), [3]string{"Bánh chưng dẻo, nhân đậu xanh bùi, thịt mỡ béo mà không ngấy.", "Gói chặt tay, lá dong xanh, ăn đúng vị Tết ngoài Bắc.", "Bánh ngon nhưng hơi nhạt, phải chấm thêm nước mắm."}},
	{"banh_tet", "Bánh tét", 1, []string{"bánh tét lá chuối", "banh tet tet"},
		"Bánh nếp hình trụ gói lá chuối, nhân đậu xanh và mỡ heo, cắt khoanh khi ăn. Món Tết quen thuộc của miền Trung và miền Nam.",
		sml(40, 70, 110), [3]string{"Bánh tét dẻo, nhân đậu mỡ béo bùi, thơm mùi lá chuối.", "Cắt khoanh ăn với dưa món đúng chuẩn Tết miền Nam.", "Bánh ngon nhưng giá hơi cao."}},
	{"banh_trang_nuong", "Bánh tráng nướng", 1, []string{"pizza việt nam", "bánh tráng nướng đà lạt"},
		"Bánh tráng nướng trên than hồng với trứng, hành lá, tôm khô, xúc xích, phô mai… Món ăn vặt nổi tiếng của Đà Lạt.",
		sml(15, 20, 30), [3]string{"Bánh tráng nướng giòn, trứng, xúc xích, phô mai béo ngậy.", "Món ăn vặt buổi tối không thể chê, giá sinh viên.", "Hơi nhiều sốt mayonnaise, nhưng bánh vẫn giòn."}},
	{"banh_pia", "Bánh pía", 1, []string{"bánh pía sầu riêng", "bánh pía sóc trăng"},
		"Bánh nhiều lớp vỏ mỏng, nhân đậu xanh, sầu riêng và lòng đỏ trứng muối. Đặc sản Sóc Trăng.",
		sml(15, 25, 40), [3]string{"Vỏ bánh pía nhiều lớp mỏng, nhân sầu riêng thơm lừng.", "Trứng muối bùi bùi, ngọt vừa phải, uống với trà là hợp.", "Bánh ngon nhưng hơi ngọt với mình."}},

	// Cơm, xôi, cháo và món khác
	{"com_tam", "Cơm tấm", 2, []string{"cơm tấm sườn", "cơm sườn", "com suon"},
		"Cơm gạo tấm với sườn nướng, bì, chả trứng, trứng ốp la, mỡ hành, đồ chua và nước mắm ngọt. Món ăn đặc trưng của Sài Gòn.",
		sml(35, 45, 60), [3]string{"Sườn nướng thơm, mềm, bì chả đầy đủ.", "Mỡ hành, đồ chua, nước mắm ngọt chuẩn vị Sài Gòn.", "Sườn ngon nhưng cơm hơi khô."}},
	{"xoi_xeo", "Xôi xéo", 2, []string{"xôi", "xoi"},
		"Xôi nếp nhuộm nghệ, phủ đậu xanh thái mỏng, hành phi giòn và mỡ gà. Món sáng quen thuộc của người Hà Nội.",
		sml(15, 20, 30), [3]string{"Xôi dẻo, đậu xanh mịn, hành phi giòn thơm.", "Bữa sáng nhanh gọn, gói lá chuối giữ nóng lâu.", "Xôi ngon nhưng hơi khô, cần thêm mỡ hành."}},
	{"chao_long", "Cháo lòng", 2, []string{"cháo lòng heo", "cháo"},
		"Cháo nấu bằng nước dùng xương, ăn với lòng heo, gan, tim, dồi, huyết; rắc hành, tiêu, ăn kèm quẩy.",
		sml(25, 35, 45), [3]string{"Cháo lòng nóng hổi, lòng giòn sạch, không bị hôi.", "Ăn kèm quẩy giòn, sáng sớm làm một tô là ấm bụng.", "Cháo ngon nhưng hơi ít lòng."}},
	{"canh_chua", "Canh chua", 2, []string{"canh chua cá", "canh chua cá lóc"},
		"Canh chua me nấu cá với thơm, cà chua, bạc hà, giá, đậu bắp, rắc ngò om, ngò gai. Món canh đặc trưng miền Nam.",
		sml(50, 80, 120), [3]string{"Canh chua thanh mát, cá tươi, nhiều rau.", "Vị chua ngọt hài hoà, ăn kèm cá kho là đúng bài cơm nhà.", "Canh hơi ngọt so với khẩu vị miền Trung."}},
	{"ca_kho_to", "Cá kho tộ", 2, []string{"cá kho", "cá kho tiêu"},
		"Cá lóc hoặc cá basa kho trong tộ đất với nước màu, nước mắm, tiêu, ớt đến khi sánh keo; ăn với cơm trắng.",
		sml(60, 90, 130), [3]string{"Cá kho tộ đậm đà, sánh keo, ăn với cơm trắng là hết nồi.", "Vị mặn ngọt cân bằng, tiêu ớt thơm nồng.", "Cá hơi bở, nước kho thì ngon."}},
	{"goi_cuon", "Gỏi cuốn", 2, []string{"cuốn tôm thịt", "spring rolls"},
		"Bánh tráng cuốn tôm, thịt luộc, bún và rau sống, chấm tương đậu phộng hoặc nước mắm chua ngọt.",
		sml(20, 30, 45), [3]string{"Gỏi cuốn tươi, tôm to, chấm tương đậu phộng béo ngậy.", "Món nhẹ bụng, ăn trưa rất hợp.", "Cuốn hơi lỏng tay, dễ bung."}},
	{"nem_chua", "Nem chua", 2, []string{"nem chua thanh hoá", "nem"},
		"Thịt heo lên men chua với thính và bì, gói lá chuối, ăn kèm tỏi, ớt, lá đinh lăng. Đặc sản Thanh Hoá.",
		sml(20, 35, 60), [3]string{"Nem chua vừa tới, giòn bì, chua dịu.", "Ăn với tỏi ớt và lá đinh lăng rất cuốn.", "Nem chưa đủ chua, để thêm một ngày nữa sẽ ngon hơn."}},
}

type seedStore struct {
	Name, Address, Phone string // Phone rỗng = NULL
	Lat, Lng             float64
	Open, Close          string   // HH:MM, đóng < mở là bán qua nửa đêm
	Foods                []string // label món bán, món đầu là món chính (ảnh bìa quán)
	Quality              float64  // điểm đánh giá trung bình nhắm tới
}

var stores = []seedStore{
	{"Mì Quảng O Lài", "82 Trần Bình Trọng, Hải Châu, Đà Nẵng", "0905318642", 16.065101, 108.217819, "06:00", "21:00", []string{"mi_quang", "cao_lau", "banh_beo"}, 4.6},
	{"Bún Bò Huế O Lựu", "77 Lê Hồng Phong, Hải Châu, Đà Nẵng", "0935271904", 16.063627, 108.219017, "06:00", "11:00", []string{"bun_bo_hue", "banh_bot_loc", "banh_beo"}, 4.5},
	{"Phở Bác Khiêm", "13 Lê Duẩn, Hải Châu, Đà Nẵng", "02363821975", 16.071499, 108.221948, "06:00", "22:00", []string{"pho", "banh_cuon", "xoi_xeo"}, 4.4},
	{"Bánh Xèo Dì Tư", "43 Hoàng Kế Viêm, Ngũ Hành Sơn, Đà Nẵng", "0914552380", 16.048787, 108.243476, "14:00", "22:00", []string{"banh_xeo", "banh_khot", "banh_can", "nem_chua", "goi_cuon"}, 4.7},
	{"Cơm Tấm Dì Thoa", "375 Nguyễn Văn Linh, Thanh Khê, Đà Nẵng", "0983604117", 16.059159, 108.207955, "06:30", "21:30", []string{"com_tam", "canh_chua", "ca_kho_to"}, 4.3},
	{"Bún Đậu Mắm Tôm Cô Mận", "26 Lý Thái Tổ, Thanh Khê, Đà Nẵng", "0868245019", 16.066307, 108.209018, "10:00", "21:00", []string{"bun_dau_mam_tom", "nem_chua", "bun_rieu"}, 4.4},
	{"Hủ Tiếu Nam Vang Chú Hớn", "74 Hùng Vương, Hải Châu, Đà Nẵng", "0905447213", 16.068605, 108.222133, "06:00", "13:30", []string{"hu_tieu", "banh_canh", "chao_long"}, 4.2},
	{"Lò Bánh Mì Ông Toại", "51 Ông Ích Khiêm, Hải Châu, Đà Nẵng", "0977130582", 16.079969, 108.206802, "05:30", "22:30", []string{"banh_mi", "banh_pia"}, 4.6},
	{"Bánh Căn Dì Thơm", "110 Lê Đình Dương, Hải Châu, Đà Nẵng", "0916883245", 16.061846, 108.218844, "15:00", "22:00", []string{"banh_can", "banh_khot", "banh_xeo"}, 4.4},
	{"Bún Mắm Miền Tây Út Gọn", "144 Phan Châu Trinh, Hải Châu, Đà Nẵng", "", 16.063592, 108.219851, "09:00", "20:00", []string{"bun_mam", "hu_tieu"}, 4.1},
	{"Bánh Canh Chú Bảy", "32 Đống Đa, Hải Châu, Đà Nẵng", "0932516774", 16.082237, 108.220305, "14:30", "21:30", []string{"banh_canh", "banh_bot_loc"}, 4.3},
	{"Cháo Lòng Bà Huệ", "81 Nguyễn Chí Thanh, Hải Châu, Đà Nẵng", "", 16.066255, 108.220934, "05:30", "10:30", []string{"chao_long", "banh_gio"}, 4.0},
	{"Cơm Nhà Dì Thục", "118 Nguyễn Tri Phương, Thanh Khê, Đà Nẵng", "02363654102", 16.061264, 108.204333, "10:00", "21:00", []string{"ca_kho_to", "canh_chua", "com_tam"}, 4.6},
	{"Gỏi Cuốn Sài Gòn Bé Xuyến", "60 Hàm Nghi, Thanh Khê, Đà Nẵng", "0909284631", 16.064676, 108.210303, "10:00", "20:30", []string{"goi_cuon", "bun_thit_nuong", "nem_chua"}, 4.2},
	{"Bún Thịt Nướng Dì Ngoan", "340 Hoàng Diệu, Hải Châu, Đà Nẵng", "0938715026", 16.057176, 108.215639, "09:30", "21:00", []string{"bun_thit_nuong", "goi_cuon"}, 4.4},
	{"Bánh Tráng Nướng Xì Tin", "39 Nguyễn Văn Thoại, Ngũ Hành Sơn, Đà Nẵng", "0796402318", 16.053353, 108.240589, "15:00", "23:30", []string{"banh_trang_nuong", "nem_chua"}, 4.3},
	{"Bánh Chưng Bánh Tét Cô Mến", "68 Ông Ích Đường, Cẩm Lệ, Đà Nẵng", "0905662870", 16.015676, 108.204372, "06:00", "20:00", []string{"banh_chung", "banh_tet", "xoi_xeo"}, 4.5},
	{"Bánh Cuốn Nóng Bà Lụa", "31 Thái Phiên, Hải Châu, Đà Nẵng", "0912207553", 16.064925, 108.222885, "06:00", "13:00", []string{"banh_cuon", "banh_gio", "banh_duc"}, 4.4},
	{"Bánh Bèo Chén O Hoài", "178 Trưng Nữ Vương, Hải Châu, Đà Nẵng", "", 16.057235, 108.220287, "13:00", "20:00", []string{"banh_beo", "banh_bot_loc"}, 4.2},
	{"Phở Bò Bác Lực", "118 Phạm Văn Đồng, An Hải, Đà Nẵng", "0984330266", 16.071120, 108.235274, "06:00", "22:00", []string{"pho", "xoi_xeo"}, 4.1},
	{"Bún Riêu Cua Chị Nết", "36 Châu Thị Vĩnh Tế, Ngũ Hành Sơn, Đà Nẵng", "0935018447", 16.052185, 108.239951, "06:00", "14:00", []string{"bun_rieu", "bun_mam"}, 4.3},
	{"Cao Lầu O Thắm", "141 Phan Chu Trinh, Hội An, Đà Nẵng", "02353861245", 15.878408, 108.324019, "07:00", "21:00", []string{"cao_lau", "mi_quang", "banh_mi"}, 4.7},
	{"Hủ Tiếu Gõ Đêm Sơn Trà", "325 Ngô Quyền, Sơn Trà, Đà Nẵng", "0889516220", 16.086962, 108.241286, "18:00", "02:00", []string{"hu_tieu", "chao_long", "banh_mi"}, 4.0},
	{"Tiệm Bánh Pía Sóc Trăng Hữu Tâm", "78 Trần Phú, Hải Châu, Đà Nẵng", "0939274158", 16.070129, 108.223922, "07:00", "21:30", []string{"banh_pia", "banh_tet"}, 4.5},
	{"Bún Bò Huế Mệ Thìn", "154 Điện Biên Phủ, Thanh Khê, Đà Nẵng", "0905980314", 16.065762, 108.198250, "06:00", "21:00", []string{"bun_bo_hue", "bun_rieu", "banh_canh"}, 4.6},
	{"Xôi Xéo Bà Khuê", "41 Nguyễn Thị Minh Khai, Hải Châu, Đà Nẵng", "", 16.069739, 108.218914, "05:30", "10:00", []string{"xoi_xeo", "banh_gio", "banh_chung", "banh_duc"}, 4.4},
	{"Cơm Tấm Lò Than Tám Rưỡi", "858 Tôn Đức Thắng, Liên Chiểu, Đà Nẵng", "0369852147", 16.071098, 108.152462, "16:00", "23:00", []string{"com_tam", "canh_chua"}, 4.2},
	{"Bánh Mì Que 18", "153 Âu Cơ, Liên Chiểu, Đà Nẵng", "0702118965", 16.068182, 108.142882, "06:00", "22:00", []string{"banh_mi", "banh_trang_nuong"}, 4.0},
	{"Mì Quảng Ếch Cô Gấm", "79 Nguyễn Hữu Thọ, Hòa Cường, Đà Nẵng", "0905774512", 16.053928, 108.209201, "06:00", "21:00", []string{"mi_quang", "banh_xeo"}, 4.5},
	{"Cá Kho Tộ Bà Khuyên", "120 Hà Huy Tập, Thanh Khê, Đà Nẵng", "02363719350", 16.061839, 108.191847, "10:00", "22:00", []string{"ca_kho_to", "canh_chua"}, 4.3},
	{"Bún Đậu Mẹt Bà Nụ", "215 Lê Thanh Nghị, Hòa Cường, Đà Nẵng", "0917430682", 16.037196, 108.218093, "10:00", "21:30", []string{"bun_dau_mam_tom", "nem_chua"}, 3.9},
}

// Đề nghị quán đang chờ admin duyệt; Food là món lấy ảnh
var suggestions = []struct {
	Name, Address, Phone string
	Lat, Lng             float64
	Open, Close, Food    string
}{
	{"Bánh Canh Cá Lóc O Nhạn", "107 Nguyễn Hoàng, Hải Châu, Đà Nẵng", "0905213468", 16.062450, 108.214123, "15:00", "21:00", "banh_canh"},
	{"Bánh Mì Chảo Sáng Sớm", "820 Trần Cao Vân, Thanh Khê, Đà Nẵng", "", 16.069941, 108.184725, "05:30", "10:00", "banh_mi"},
	{"Bánh Xèo Cô Xoan", "541 Lê Văn Hiến, Ngũ Hành Sơn, Đà Nẵng", "0931447025", 16.000857, 108.259881, "16:00", "23:00", "banh_xeo"},
	{"Cơm Tấm Sinh Viên Bách Khoa", "15 Ngô Thì Nhậm, Liên Chiểu, Đà Nẵng", "", 16.070446, 108.153853, "10:00", "21:00", "com_tam"},
}

// ESP32-CAM: Admin = admin sở hữu (đăng ký trên web admin), còn lại thuộc user đầu tiên.
// Foods: món camera hay chụp; SeenAgo: lần cuối thiết bị gửi ảnh (scan của thiết bị đều trước lúc này).
var devices = []struct {
	Name     string
	Lat, Lng float64
	Admin    bool
	SeenAgo  time.Duration
	Foods    []string
}{
	{"ESP32-CAM Căng tin Bách Khoa", 16.075016, 108.152724, true, 5 * time.Minute, []string{"com_tam", "banh_mi", "pho", "bun_thit_nuong", "xoi_xeo", "mi_quang"}},
	{"ESP32-CAM Quầy Mì Quảng O Lài", 16.065101, 108.217819, true, 2 * time.Hour, []string{"mi_quang", "cao_lau", "banh_beo"}},
	{"ESP32-CAM Sạp ăn Chợ Cồn", 16.068128, 108.214521, false, 9 * 24 * time.Hour, []string{"banh_bot_loc", "banh_beo", "bun_mam", "banh_xeo", "nem_chua", "bun_rieu"}},
}

// Bài đăng: Store + Food phải khớp quán có bán món đó (ảnh bài là ảnh món)
var posts = []struct{ Store, Food, Caption string }{
	{"Mì Quảng O Lài", "mi_quang", "Sáng nay ghé Mì Quảng O Lài làm tô mì Quảng tôm thịt trứng cút. Nước nhưn đậm đà, bánh tráng mè giòn rụm, ăn xong no tới trưa 😋"},
	{"Bún Bò Huế O Lựu", "bun_bo_hue", "Bún bò O Lựu chuẩn vị Huế luôn: thơm sả, cay sa tế, giò heo mềm. Quán chỉ bán tới 11h trưa nên ai thích thì đi sớm nha."},
	{"Bánh Xèo Dì Tư", "banh_xeo", "Chiều mưa Đà Nẵng mà có đĩa bánh xèo nóng giòn cuốn rau sống chấm nước lèo thì hết sảy 🌧️"},
	{"Hủ Tiếu Nam Vang Chú Hớn", "hu_tieu", "Lần đầu ăn hủ tiếu Nam Vang ở Đà Nẵng mà thấy ổn áp ghê, tôm, gan, trứng cút đầy đủ. Ai biết quán nào ngon hơn chỉ mình với!"},
	{"Bún Đậu Mắm Tôm Cô Mận", "bun_dau_mam_tom", "Team văn phòng chốt trưa nay ăn bún đậu, gọi mẹt đầy đủ cho 4 người. Đậu rán giòn, mắm tôm đánh chuẩn bài 🔥"},
	{"Bánh Tráng Nướng Xì Tin", "banh_trang_nuong", "Ăn vặt tối thứ 7: bánh tráng nướng trứng xúc xích, thêm ly trà tắc. Hạnh phúc đơn giản vậy thôi."},
	{"Cao Lầu O Thắm", "cao_lau", "Ra Hội An mà không ăn cao lầu là chưa tới Hội An. Sợi dai, xá xíu thấm, tóp mỡ giòn tan."},
	{"Cơm Tấm Dì Thoa", "com_tam", "Dùng app scan thử đĩa này, AI đoán đúng là cơm tấm luôn 🤖 Sườn nướng thơm, bì chả đầy đủ."},
	{"Cơm Nhà Dì Thục", "ca_kho_to", "Cuối tuần dẫn ba mẹ đi ăn cơm nhà: cá kho tộ, canh chua cá lóc. Cả nhà ai cũng khen giống cơm mẹ nấu."},
	{"Phở Bác Khiêm", "pho", "Check-in Phở Bác Khiêm: nước phở trong, thơm quế hồi, tái chín đủ cả. Quán sạch sẽ, nhân viên dễ thương."},
	{"Xôi Xéo Bà Khuê", "xoi_xeo", "Bữa sáng 20 nghìn mà no tới trưa: xôi xéo hành phi gói lá chuối, thêm cái bánh giò nóng."},
	{"Hủ Tiếu Gõ Đêm Sơn Trà", "hu_tieu", "Săn được quán hủ tiếu gõ mở tới 2h sáng, cứu đói cho dân chạy deadline 🌙"},
	{"Bánh Căn Dì Thơm", "banh_can", "Bánh căn đổ khuôn đất nung, chấm mắm nêm với xoài xanh. Món này phải ăn nóng mới đã!"},
}

// Câu thêm vào đánh giá theo số sao
var storeSays = map[int][]string{
	5: {"Chủ quán thân thiện, phục vụ nhanh.", "Quán sạch sẽ, sẽ quay lại!", "Giá hợp lý, rất đáng tiền.", "Đã giới thiệu cho cả nhóm bạn.", "Ăn ở đây mấy năm rồi mà chất lượng vẫn giữ như xưa."},
	4: {"Giờ cao điểm hơi đông, phải đợi một chút.", "Chỗ ngồi hơi chật nhưng ổn.", "Giá nhỉnh hơn mặt bằng chung một chút.", "Có chỗ để xe máy trước quán."},
	3: {"Phục vụ hơi chậm.", "Quán hơi nóng, thiếu quạt.", "Giá hơi cao so với phần ăn."},
	2: {"Đợi gần 30 phút mới có món.", "Bàn ghế chưa được lau sạch."},
	1: {"Trải nghiệm không tốt, chắc không quay lại."},
}

var foodSays = map[int][]string{
	5: {"Nhất định phải thử một lần!", "Món ruột của mình.", "Ăn hoài không ngán."},
	4: {"Ngon, giá hợp lý.", "Sẽ ăn lại."},
	3: {"Ăn được, chưa quá ấn tượng."},
	2: {"Không hợp khẩu vị mình lắm."},
	1: {"Không hợp khẩu vị mình lắm."},
}

// Trả lời dưới đánh giá quán
var storeReplies = []string{
	"Đồng ý, mình cũng thấy vậy!",
	"Cảm ơn review, cuối tuần mình ghé thử.",
	"Đi giờ trái cao điểm đỡ đông lắm bạn.",
	"Hôm trước mình đi cũng phải đợi lâu 😅",
	"Giá giờ có tăng không bạn?",
	"Review có tâm quá 👍",
}

// Trả lời dưới đánh giá món: trang món không gắn với quán nào, nên không nói tới chỗ ngồi, giờ mở cửa
var foodReplies = []string{
	"Đồng ý, mình cũng thấy vậy!",
	"Review có tâm quá 👍",
	"Món này mình cũng mê lắm!",
	"Đọc xong thèm quá, mai phải đi ăn mới được.",
}

// Bình luận hỏi về quán, chủ bài trả lời bằng thông tin thật của quán: {address} {open} {close} {price}
var questions = []struct{ Ask, Reply string }{
	{"Quán ở đâu vậy bạn?", "Ở {address} nha bạn."},
	{"Giá bao nhiêu một phần vậy?", "Phần vừa {price} thôi bạn, phần lớn thì nhỉnh hơn chút."},
	{"Quán mở tới mấy giờ vậy?", "Quán mở từ {open} tới {close} nha."},
	{"Có chỗ để xe không bạn?", "Có chỗ để xe máy trước quán nha, ô tô thì hơi khó đậu."},
}

const remarkWithPhoto = "Mình cũng vừa ăn hôm qua nè!"

var remarks = []string{
	"Nhìn ngon quá, cuối tuần phải đi thử mới được!",
	"Mình ăn ở đây rồi, công nhận ngon.",
	"Lưu lại để hôm nào ghé 😍",
	"Tag ngay đứa bạn hay rủ đi ăn 😂",
	"Ảnh chụp đẹp quá, nhìn mà đói bụng luôn.",
	remarkWithPhoto,
}

var remarkReplies = []string{"Đi chung không? 😆", "Chuẩn luôn 👍", "Hẹn cuối tuần nha!", "Cảm ơn bạn nha!"}

var keywords = []string{
	"bún bò huế", "phở", "mì quảng", "bánh xèo", "cơm tấm", "bún đậu mắm tôm", "bánh mì", "hủ tiếu nam vang",
	"quán ăn sáng hải châu", "bánh tráng nướng", "cao lầu hội an", "cháo lòng", "bánh căn", "ăn khuya sơn trà",
	"canh chua cá", "gỏi cuốn", "xôi xéo", "bánh cuốn nóng", "nem chua", "bánh bèo", "bún riêu cua", "bánh canh",
	"quán gần bách khoa", "cá kho tộ", "bánh pía sầu riêng",
}
