package com.pbl4.food.v2.ui.phonescan

import java.io.IOException
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.cancel
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class ScanRequestTest {
    @Test
    fun reportsRealErrorsAndPropagatesCancellation() = runBlocking {
        assertEquals(42, scanRequest { 42 }.getOrThrow())
        assertTrue(scanRequest { throw IOException() }.exceptionOrNull() is IOException)
        val job = launch { scanRequest { throw CancellationException() } }
        job.join()
        assertTrue(job.isCancelled)
    }

    @Test
    fun stoppedSessionCannotPublishLateSuccessOrFailure() = runBlocking {
        for (fail in listOf(false, true)) {
            var published = false
            launch {
                scanRequest {
                    cancel()
                    if (fail) throw IOException()
                    42
                }
                published = true
            }.join()
            assertFalse(published)
        }
    }
}
