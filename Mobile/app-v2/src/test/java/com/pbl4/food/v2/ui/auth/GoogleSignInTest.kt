package com.pbl4.food.v2.ui.auth

import com.pbl4.food.v2.R
import com.pbl4.food.v2.data.ApiException
import com.pbl4.food.v2.data.HttpClient
import org.junit.Assert.assertEquals
import org.junit.Test

class GoogleSignInTest {
    @Test
    fun googleFailuresHaveActionableMessages() {
        assertEquals(R.string.google_retry, googleSignInError(ApiException(401, "invalid google credential")))
        assertEquals(R.string.google_email, googleSignInError(ApiException(403, "email not verified")))
        assertEquals(R.string.google_email, googleSignInError(ApiException(409, "email already in use")))
        assertEquals(R.string.google_admin, googleSignInError(ApiException(403, "admin must sign in with email and password")))
        assertEquals(R.string.google_config, googleSignInError(ApiException(503, "google sign-in unavailable")))
        assertEquals(R.string.google_config, googleSignInError(ApiException(404, "404 page not found")))
        assertEquals(R.string.error_network, googleSignInError(ApiException(0, HttpClient.NETWORK)))
    }
}
