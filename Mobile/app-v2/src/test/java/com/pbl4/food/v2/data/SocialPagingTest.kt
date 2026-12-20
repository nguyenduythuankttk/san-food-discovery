package com.pbl4.food.v2.data

import org.junit.Assert.*
import org.junit.Test

class SocialPagingTest {
    @Test fun pageBoundaryUsesServerTotal() {
        assertFalse(SocialPage(emptyList<Comment>(), 1, 30).hasMore)
        assertTrue(SocialPage(emptyList<Comment>(), 1, 31).hasMore)
        assertFalse(SocialPage(emptyList<Comment>(), 2, 31).hasMore)
    }
    @Test fun pageOverlapDoesNotDuplicateComments() {
        val a = Comment("a", "A", null, "First")
        val b = Comment("b", "B", null, "Second")
        assertEquals(listOf(a, b), mergeComments(listOf(a), listOf(a, b)))
    }
    @Test fun acknowledgedSendDoesNotEraseNewDraft() {
        assertEquals("", draftAfterSend("sent", "sent"))
        assertEquals("new draft", draftAfterSend("new draft", "sent"))
    }
    @Test fun commentLimitMatchesServerUnicodeCodePoints() {
        assertFalse(validComment("  \n"))
        assertTrue(validComment("🍲".repeat(1000)))
        assertFalse(validComment("🍲".repeat(1001)))
        assertTrue(validComment("ă".repeat(1000)))
    }
}
