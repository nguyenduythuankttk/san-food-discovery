package com.pbl4.food.v2.ui.auth

import android.app.Activity
import android.content.MutableContextWrapper
import androidx.activity.compose.LocalActivity
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import androidx.credentials.CredentialManager
import androidx.credentials.CustomCredential
import androidx.credentials.GetCredentialRequest
import androidx.credentials.exceptions.GetCredentialCancellationException
import androidx.credentials.exceptions.GetCredentialProviderConfigurationException
import androidx.credentials.exceptions.GetCredentialUnsupportedException
import androidx.credentials.exceptions.NoCredentialException
import com.google.android.libraries.identity.googleid.GetSignInWithGoogleOption
import com.google.android.libraries.identity.googleid.GoogleIdTokenCredential
import com.pbl4.food.v2.R
import com.pbl4.food.v2.data.ApiException
import com.pbl4.food.v2.data.AppGraph
import com.pbl4.food.v2.data.ErrorMessages
import com.pbl4.food.v2.ui.i18n.localizedToast
import com.pbl4.food.v2.ui.i18n.stringResource
import com.pbl4.food.v2.ui.theme.BumpTheme
import kotlinx.coroutines.CancellationException

/** Chỉ gọi từ nút Google. Đóng hộp chọn tài khoản thì giữ nguyên biểu mẫu. */
@Composable
internal fun GoogleSignIn(role: String?, onDismiss: () -> Unit) {
    val activity = checkNotNull(LocalActivity.current)
    Dialog(onDismissRequest = onDismiss, properties = DialogProperties(dismissOnClickOutside = false)) {
        val colors = BumpTheme.colors
        Surface(shape = BumpTheme.shapes.button, color = colors.paper, border = BorderStroke(2.dp, colors.ink)) {
            Row(
                Modifier.padding(horizontal = 22.dp, vertical = 16.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(14.dp),
            ) {
                CircularProgressIndicator(Modifier.size(24.dp), color = colors.moss, strokeWidth = 3.dp)
                Text(stringResource(R.string.common_loading), style = BumpTheme.typography.heading, color = colors.ink)
            }
        }
    }
    LaunchedEffect(activity) {
        try {
            AppGraph.auth.loginGoogle(role) { clientId, nonce -> pickGoogleAccount(activity, clientId, nonce) }
        } catch (_: GetCredentialCancellationException) {
            // Người dùng đóng trình chọn tài khoản.
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            localizedToast(activity, googleSignInError(e), long = true)
        } finally {
            onDismiss()
        }
    }
}

private suspend fun pickGoogleAccount(activity: Activity, clientId: String, nonce: String): String {
    val option = GetSignInWithGoogleOption.Builder(clientId).setNonce(nonce).build()
    val request = GetCredentialRequest.Builder().addCredentialOption(option).build()
    val credential = CredentialManager.create(activity).getCredential(MutableContextWrapper(activity), request).credential
    check(credential is CustomCredential && credential.type == GoogleIdTokenCredential.TYPE_GOOGLE_ID_TOKEN_CREDENTIAL)
    return GoogleIdTokenCredential.createFrom(credential.data).idToken
}

internal fun googleSignInError(e: Exception): Int = when (e) {
    is GetCredentialProviderConfigurationException, is GetCredentialUnsupportedException,
    is NoCredentialException -> R.string.google_unavailable
    is ApiException -> when (e.raw) {
        "admin must sign in with email and password" -> R.string.google_admin
        "email not verified", "email already in use" -> R.string.google_email
        "invalid google credential" -> R.string.google_retry
        "google sign-in unavailable" -> R.string.google_config
        else -> if (e.status == 404) R.string.google_config else ErrorMessages.of(e)
    }
    else -> R.string.google_retry
}
