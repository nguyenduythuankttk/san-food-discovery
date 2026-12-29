package com.pbl4.food.v2.ui.contribute

import com.pbl4.food.v2.R
import com.pbl4.food.v2.data.ApiException
import com.pbl4.food.v2.data.HttpClient
import com.pbl4.food.v2.ui.reviews.DraftPhoto
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** Gửi nhiều ảnh góp: rớt mạng giữa chừng thì gửi lại chỉ gửi ảnh còn thiếu, không gửi trùng. */
class SendPhotosTest {
    private fun draft(vararg n: Int) = MutableStateFlow(ContributeState(photos = n.map { DraftPhoto(jpeg = byteArrayOf(it.toByte())) }))
    private fun ContributeState.left() = photos.map { it.jpeg!![0].toInt() }

    @Test
    fun retryAfterErrorSendsOnlyWhatIsLeft() = runBlocking {
        val state = draft(1, 2, 3)
        val arrived = mutableListOf<Int>()
        var online = false
        val send: suspend (ByteArray) -> Unit = {
            if (it[0].toInt() == 2 && !online) throw ApiException(0, HttpClient.NETWORK)
            arrived += it[0].toInt()
        }
        sendPhotos(state, send)
        assertEquals(listOf(2, 3), state.value.left())
        assertEquals(R.string.error_network, state.value.errorRes)
        assertFalse(state.value.sending)
        assertFalse(state.value.done)

        online = true
        sendPhotos(state, send)
        assertEquals(listOf(1, 2, 3), arrived)
        assertTrue(state.value.done)
        assertNull(state.value.errorRes)
    }

    @Test
    fun ignoresSecondTapWhileSending() = runBlocking {
        val state = draft(1)
        var calls = 0
        sendPhotos(state) {
            calls++
            sendPhotos(state) { calls++ } // bấm Gửi lần nữa lúc ảnh đang đi
        }
        assertEquals(1, calls)
    }

    @Test
    fun leavingTheScreenIsNotAnError() = runBlocking {
        val state = draft(1)
        val stopped = runCatching { sendPhotos(state) { throw CancellationException() } }
        assertTrue(stopped.exceptionOrNull() is CancellationException)
        assertNull(state.value.errorRes)
    }
}
