package com.pbl4.food.v2.data

import android.content.Context
import androidx.core.content.edit
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import android.util.Base64
import java.security.KeyStore
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec

/** Cặp token đăng nhập: access (15 phút) + refresh (dùng 1 lần, xoay vòng). */
data class Tokens(val access: String, val refresh: String)

/**
 * Lưu token MÃ HÓA (khác app cũ lưu thẳng): khóa AES-256 nằm trong Android Keystore (không lấy ra được),
 * mã hóa AES-GCM rồi lưu chuỗi base64 vào SharedPreferences. Mất khóa / giải mã lỗi = coi như chưa đăng nhập.
 * Manifest đã tắt allowBackup nên token không bị sao lưu ra ngoài.
 */
class TokenStore(context: Context) {
    private val prefs = context.getSharedPreferences("bump_session", Context.MODE_PRIVATE)

    fun load(): Tokens? {
        val access = decrypt(prefs.getString(KEY_ACCESS, null) ?: return null) ?: return null
        val refresh = decrypt(prefs.getString(KEY_REFRESH, null) ?: return null) ?: return null
        return Tokens(access, refresh)
    }

    fun save(tokens: Tokens) {
        prefs.edit {
            putString(KEY_ACCESS, encrypt(tokens.access))
            putString(KEY_REFRESH, encrypt(tokens.refresh))
        }
    }

    fun clear() {
        prefs.edit { clear() }
    }

    private fun key(): SecretKey {
        val keyStore = KeyStore.getInstance(KEYSTORE).apply { load(null) }
        (keyStore.getEntry(ALIAS, null) as? KeyStore.SecretKeyEntry)?.let { return it.secretKey }
        val generator = KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, KEYSTORE)
        generator.init(
            KeyGenParameterSpec.Builder(ALIAS, KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT)
                .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
                .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
                .setKeySize(256)
                .build(),
        )
        return generator.generateKey()
    }

    private fun encrypt(plain: String): String {
        val cipher = Cipher.getInstance(TRANSFORMATION).apply { init(Cipher.ENCRYPT_MODE, key()) }
        val sealed = cipher.iv + cipher.doFinal(plain.toByteArray(Charsets.UTF_8))
        return Base64.encodeToString(sealed, Base64.NO_WRAP)
    }

    private fun decrypt(stored: String): String? = runCatching {
        val all = Base64.decode(stored, Base64.NO_WRAP)
        val cipher = Cipher.getInstance(TRANSFORMATION)
        cipher.init(Cipher.DECRYPT_MODE, key(), GCMParameterSpec(128, all, 0, IV_SIZE))
        String(cipher.doFinal(all, IV_SIZE, all.size - IV_SIZE), Charsets.UTF_8)
    }.getOrNull()

    private companion object {
        const val KEYSTORE = "AndroidKeyStore"
        const val ALIAS = "bump_session_key"
        const val TRANSFORMATION = "AES/GCM/NoPadding"
        const val IV_SIZE = 12
        const val KEY_ACCESS = "access"
        const val KEY_REFRESH = "refresh"
    }
}
