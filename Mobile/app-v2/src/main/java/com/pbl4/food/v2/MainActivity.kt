package com.pbl4.food.v2

import android.content.res.Configuration
import android.graphics.Color
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.SystemBarStyle
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import com.pbl4.food.v2.data.AppGraph
import com.pbl4.food.v2.data.AppLanguage
import com.pbl4.food.v2.ui.app.BumpAppRoot
import com.pbl4.food.v2.ui.theme.BumpAppFrame
import com.pbl4.food.v2.ui.i18n.TranslationProvider

class MainActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        // Vẽ tràn dưới thanh hệ thống. Màu icon thanh hệ thống do từng màn đặt (SystemBarIcons):
        // màn có header 3 khối / nền chàm dùng icon sáng, màn đăng nhập nền kem dùng icon tối.
        enableEdgeToEdge(
            statusBarStyle = SystemBarStyle.dark(Color.TRANSPARENT),
            navigationBarStyle = SystemBarStyle.dark(Color.TRANSPARENT),
        )
        super.onCreate(savedInstanceState)
        setContent {
            BumpAppFrame { TranslationProvider { BumpAppRoot() } }
        }
    }

    override fun onResume() {
        super.onResume()
        AppLanguage.refresh(this)
        AppGraph.translations.retry()
    }

    override fun onConfigurationChanged(newConfig: Configuration) {
        super.onConfigurationChanged(newConfig)
        AppLanguage.refresh(this)
    }
}
