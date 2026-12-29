package com.pbl4.food.v2.data

import android.content.Context
import androidx.credentials.CredentialManager
import com.pbl4.food.v2.BuildConfig

/**
 * Nơi tạo 1 lần các đối tượng dùng chung (gọi mạng, token, repository). Khởi tạo trong BumpApp.onCreate.
 * Chưa dùng thư viện tiêm phụ thuộc: app nhỏ, ViewModel lấy thẳng từ đây.
 */
object AppGraph {
    lateinit var translations: TranslationRepository
        private set
    lateinit var auth: AuthRepository
        private set
    lateinit var scans: ScanRepository
        private set
    lateinit var foods: FoodRepository
        private set
    lateinit var devices: DeviceRepository
        private set
    lateinit var stores: StoreRepository
        private set
    lateinit var account: AccountRepository
        private set
    lateinit var catalog: FoodCatalog
        private set
    lateinit var favorites: FavoriteRepository
        private set
    lateinit var posts: PostRepository
    /** Đánh giá quán / món */
    lateinit var reviews: ReviewRepository
        private set
    lateinit var scanFeedback: ScanFeedbackRepository
    /** Ảnh khách góp để dạy máy nhận ra món */
    lateinit var trainingPhotos: TrainingPhotoRepository
        private set
    lateinit var searchHistory: SearchHistoryRepository
        private set
    lateinit var foodSuggestions: FoodSuggestionRepository
        private set
    /** Chủ quán: quán của tôi, menu, QR, nhận quán có sẵn */
    lateinit var seller: SellerRepository
        private set
    lateinit var settings: AppSettings
        private set
    /** Phiên quét bằng camera điện thoại (HOP-DONG-API mục 2): dữ liệu giả khi build với -PfakeApi=true */
    lateinit var scanSessions: ScanSessionRepo
        private set
    /** Check-in quán (HOP-DONG-API mục 4): dữ liệu giả khi build với -PfakeApi=true */
    lateinit var checkins: CheckinRepo
        private set
    /** Gợi ý quán cho món vừa nhận diện (A11, API N8): dữ liệu giả khi build với -PfakeApi=true */
    lateinit var recommendations: RecommendRepo
        private set
    /** Quán dọc đường từ A đến B */
    lateinit var alongRoutes: AlongRouteRepository
        private set

    /** true = API phiên quét / check-in dùng dữ liệu giả. Mặc định false; -PfakeApi=true khi build. */
    val fakeApi: Boolean = BuildConfig.FAKE_API

    /** Địa chỉ backend lúc build (-PapiUrl / local.properties API_URL), hiện trên màn đăng nhập để dễ kiểm tra. */
    val apiUrl: String = BuildConfig.API_URL

    fun init(context: Context) {
        if (::auth.isInitialized) return
        val http = HttpClient(apiUrl)
        AppLanguage.init(context)
        translations = TranslationRepository(context, http)
        auth = AuthRepository(http, TokenStore(context.applicationContext), CredentialManager.create(context.applicationContext))
        scans = ScanRepository(auth)
        foods = FoodRepository(http, fakeI18n = fakeApi)
        devices = DeviceRepository(auth)
        stores = StoreRepository(http, auth)
        account = AccountRepository(auth)
        catalog = FoodCatalog(http)
        favorites = FavoriteRepository(auth)
        posts = PostRepository(http, auth)
        reviews = ReviewRepository(auth)
        scanFeedback = ScanFeedbackRepository(auth, fakePhone = fakeApi)
        trainingPhotos = TrainingPhotoRepository(auth)
        searchHistory = SearchHistoryRepository(auth)
        foodSuggestions = FoodSuggestionRepository(auth)
        seller = SellerRepository(http, auth)
        settings = AppSettings(context)
        scanSessions = if (fakeApi) FakeScanSessionRepo() else ApiScanSessionRepo(auth)
        checkins = if (fakeApi) FakeCheckinRepo() else ApiCheckinRepo(auth)
        recommendations = if (fakeApi) FakeRecommendRepo() else ApiRecommendRepo(http)
        alongRoutes = AlongRouteRepository(auth)
    }
}
