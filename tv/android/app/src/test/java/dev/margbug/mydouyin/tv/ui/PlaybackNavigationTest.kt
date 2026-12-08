package dev.margbug.mydouyin.tv.ui

import dev.margbug.mydouyin.tv.core.MediaCard
import dev.margbug.mydouyin.tv.core.Mode
import dev.margbug.mydouyin.tv.core.ModeInfo
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class PlaybackNavigationTest {
    @Test
    fun startupRestoresTheLastAvailablePlatformOrUsesTheDefault() {
        val available = listOf(ModeInfo(Mode.TVBOX), ModeInfo(Mode.BILI), ModeInfo(Mode.YOUTUBE, ready = false))

        assertEquals(Mode.YOUTUBE, startupMode("youtube", Mode.BILI, available))
        assertEquals(Mode.BILI, startupMode(null, Mode.BILI, available))
        assertEquals(Mode.BILI, startupMode("unknown", Mode.BILI, available))
        assertEquals(Mode.BILI, startupMode("tiktok", Mode.BILI, available))
        assertEquals(Mode.TVBOX, startupMode("unknown", Mode.TIKTOK, available))
    }

    @Test
    fun longVideoQueueStepsInFeedOrderAndSkipsLiveCardsOnTheNextPage() {
        val first = MediaCard(Mode.YOUTUBE, "first")
        val second = MediaCard(Mode.YOUTUBE, "second")
        val live = MediaCard(Mode.YOUTUBE, "live", isLive = true)
        val third = MediaCard(Mode.YOUTUBE, "third")
        val queue = PlaybackQueue(listOf(first, second), 1, "youtube/home").append(listOf(live, third))

        assertEquals(first, queue.step(-1)?.current)
        val next = queue.step(1)
        assertEquals(third, next?.current)
        assertNull(next?.step(1))
    }

    @Test
    fun liveChannelsStepAcrossGroupsAndRoundPastEitherEnd() {
        fun ch(id: String) = MediaCard(Mode.TVBOX, id, isLive = true)
        val list = LiveList(listOf("央视" to listOf(ch("1"), ch("2")), "卫视" to listOf(ch("3"))), 1)

        assertEquals(2, list.step(1))
        assertEquals(0, list.step(-1))
        assertEquals(0, list.copy(index = 2).step(1))
        assertEquals(2, list.copy(index = 0).step(-1))
        assertNull(LiveList(listOf("" to listOf(ch("only"))), 0).step(1))
    }
}
