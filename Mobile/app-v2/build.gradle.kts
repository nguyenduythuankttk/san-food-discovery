import java.net.URI
import java.util.Properties

// App BUMP viết lại (branch mobile-v2). Cài song song app cũ: applicationId khác (com.pbl4.food.v2).
plugins {
    alias(libs.plugins.android.application)
    alias(libs.plugins.kotlin.compose)
}

// Địa chỉ backend Go: -PapiUrl=http://<IP>:8080 khi build, hoặc API_URL=... trong Mobile/local.properties (không commit).
// Mặc định 10.0.2.2 = máy chạy emulator; điện thoại thật phải dùng IP LAN của laptop chạy Go.
val local = Properties().apply {
    rootProject.file("local.properties").takeIf { it.exists() }?.inputStream()?.use { load(it) }
}
val apiUrl = (project.findProperty("apiUrl") as String?) ?: local.getProperty("API_URL") ?: "http://10.0.2.2:8080"
// Công tắc dữ liệu giả cho API chưa có ở server (HOP-DONG-API mục 6: phiên quét điện thoại, check-in):
// server đã làm xong (PR #18) nên mặc định gọi API thật; -PfakeApi=true khi build để dùng lại dữ liệu giả.
val fakeApi = ((project.findProperty("fakeApi") as String?) ?: "false").toBoolean()
// Chỉ chặn bản phát hành. Debug vẫn có thể dùng HTTP trên máy ảo hoặc LAN.
val checkReleaseApi by tasks.registering {
    val endpoint = apiUrl
    val useFake = fakeApi
    doLast {
        val url = runCatching { URI(endpoint) }.getOrNull()
        require(url != null && url.scheme == "https" && !url.host.isNullOrBlank() &&
            url.userInfo == null && url.query == null && url.fragment == null &&
            url.host.lowercase() !in setOf("localhost", "10.0.2.2", "127.0.0.1", "0.0.0.0", "[::1]") &&
            !useFake) { "Release yêu cầu API_URL HTTPS và fakeApi=false" }
    }
}
tasks.matching { it.name == "preReleaseBuild" }.configureEach { dependsOn(checkReleaseApi) }
// Bản đồ Trang chủ (A6): VIETMAP_API_KEY=... trong Mobile/local.properties (không commit, không in ra log).
// Không có key (CI, máy mới clone) thì Trang chủ giữ nền minh hoạ vẽ bằng code.
val vietmapKey = local.getProperty("VIETMAP_API_KEY", "").trim()

android {
    namespace = "com.pbl4.food.v2"
    compileSdk {
        version = release(37)
    }

    defaultConfig {
        applicationId = "com.pbl4.food.v2"
        minSdk = 24
        targetSdk = 37
        versionCode = 1
        versionName = "2.0-dev"
        buildConfigField("String", "API_URL", "\"${apiUrl.trimEnd('/')}\"")
        buildConfigField("boolean", "FAKE_API", fakeApi.toString())
        buildConfigField("String", "VIETMAP_API_KEY", "\"$vietmapKey\"")
    }

    buildTypes {
        release {
            optimization {
                enable = false
            }
        }
    }
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_11
        targetCompatibility = JavaVersion.VERSION_11
    }
    buildFeatures {
        compose = true
        buildConfig = true
    }
    // Tạo danh sách ngôn ngữ từ res, không lấy thêm ngôn ngữ của SDK bên thứ ba.
    androidResources {
        generateLocaleConfig = true
        localeFilters += listOf("vi", "en", "ja")
    }
    // Đổi ngôn ngữ trong app + Trang 6 đọc chữ dị ứng theo ngôn ngữ nội dung (A7): giữ đủ values-en / values-ja trong
    // mọi bản cài, không để App Bundle tách theo ngôn ngữ máy (lint AppBundleLocaleChanges)
    bundle {
        language {
            enableSplit = false
        }
    }
}

dependencies {
    implementation(platform(libs.androidx.compose.bom))
    implementation(libs.androidx.activity.compose)
    implementation(libs.androidx.credentials)
    implementation(libs.androidx.credentials.play)
    implementation(libs.google.id)
    implementation(libs.androidx.compose.material3)
    implementation(libs.androidx.compose.material.icons.core) // icon tạm, thay bằng icon vẽ tay ở giai đoạn 4
    implementation(libs.androidx.compose.ui)
    implementation(libs.androidx.compose.ui.tooling.preview) // @Preview
    implementation(libs.androidx.lifecycle.viewmodel.compose) // ViewModel + StateFlow (đã duyệt 13/11)
    implementation(libs.code.scanner) // Trang 17 quét QR: Google code scanner, bản trong libs.versions.toml (đã duyệt 13/11)
    implementation(libs.zxing.core) // vẽ mã QR check-in cho chủ quán (ui/seller)
    // Quét món bằng camera điện thoại (HOP-DONG-API mục 2): CameraX 1.6.2, đã duyệt 14/11
    implementation(libs.camera.core)
    implementation(libs.camera.camera2)
    implementation(libs.camera.lifecycle)
    implementation(libs.camera.compose)
    // Bản đồ Trang chủ (A6): SDK Vietmap 4.1.1 như app cũ (bản sửa từ MapLibre, đọc được tile vector đã mã hoá của Vietmap).
    // POM của SDK không khai báo dependency: tự thêm các thư viện nó dùng, thiếu là crash lúc chạy
    implementation(libs.vietmap)
    implementation(libs.vietmap.geojson)
    implementation(libs.vietmap.turf)
    implementation(libs.okhttp)
    implementation(libs.gson)
    debugImplementation(libs.androidx.compose.ui.tooling) // Android Studio vẽ bản xem trước
    testImplementation(libs.junit)
}
