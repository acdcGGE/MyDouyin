package dev.margbug.mydouyin.tv.player

import android.content.ContextWrapper
import androidx.compose.ui.unit.DpSize
import androidx.compose.ui.unit.dp
import dev.margbug.mydouyin.tv.core.InteractAction
import dev.margbug.mydouyin.tv.core.Mode
import dev.margbug.mydouyin.tv.core.PlayActions
import dev.margbug.mydouyin.tv.core.PlaySession
import dev.margbug.mydouyin.tv.core.QualityOption
import dev.margbug.mydouyin.tv.core.TvSettings
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class TouchPlaybackTest {
    private fun session(actions: PlayActions = PlayActions(), qualities: List<QualityOption> = emptyList(), live: Boolean = false) =
        PlaySession(sessionId = "s", source = Mode.DOUYIN, id = "1", streamUrl = "", isLive = live, qualities = qualities, actions = actions)

    @Test
    fun videoFitsBothScreenOrientationsWithoutCropping() {
        val wide = 16f / 9f
        val tall = 9f / 16f
        assertEquals(DpSize(360.dp, 202.5.dp), fittedVideoSize(360.dp, 700.dp, wide))
        assertEquals(DpSize(360.dp, 640.dp), fittedVideoSize(360.dp, 700.dp, tall))
        assertEquals(DpSize(640.dp, 360.dp), fittedVideoSize(700.dp, 360.dp, wide))
        assertEquals(DpSize(202.5.dp, 360.dp), fittedVideoSize(700.dp, 360.dp, tall))
        assertEquals(DpSize(1920.dp, 1080.dp), fittedVideoSize(1920.dp, 1080.dp, wide))
    }

    @Test
    fun swipeUpAdvancesAndSwipeDownGoesBack() {
        assertEquals(1, swipeStep(-92f, 40f))
        assertEquals(-1, swipeStep(92f, 40f))
        assertNull(swipeStep(-21f, 40f))
        assertNull(swipeStep(21f, 40f))
    }

    @Test
    fun seekingPreservesMillisecondsAndClampsToMediaBounds() {
        assertEquals(15_251L, touchSeekPosition(0.25f, 61_004L))
        assertEquals(0L, touchSeekPosition(-0.1f, 61_004L))
        assertEquals(61_004L, touchSeekPosition(1.1f, 61_004L))
    }

    @Test
    fun aPressOnTheSeekBarLandsWhereItIsAlongTheTrack() {
        // The TV bar has no inset: a press a quarter across is a quarter in (#365).
        assertEquals(15_251L, seekBarPosition(250f, 1_000f, 0f, 61_004L))
        assertEquals(0L, seekBarPosition(-12f, 1_000f, 0f, 61_004L))
        assertEquals(61_004L, seekBarPosition(1_030f, 1_000f, 0f, 61_004L))
        // The touch bar's track starts and ends 16 px in, under its thumb.
        assertEquals(0L, seekBarPosition(10f, 1_032f, 16f, 60_000L))
        assertEquals(30_000L, seekBarPosition(516f, 1_032f, 16f, 60_000L))
        assertEquals(60_000L, seekBarPosition(1_020f, 1_032f, 16f, 60_000L))
        // A stream with no length, or a bar not laid out yet, seeks nowhere and never divides by zero.
        assertEquals(0L, seekBarPosition(500f, 1_000f, 0f, 0L))
        assertEquals(0L, seekBarPosition(500f, 1_000f, 0f, -1L))
        assertEquals(0L, seekBarPosition(0f, 0f, 0f, 60_000L))
    }

    @Test
    fun cleanScreenControlIsAlwaysThere() {
        assertEquals(listOf("清屏"), shortFeedButtons(null, clean = false).map { it.label })
        assertEquals(listOf("显示信息"), shortFeedButtons(null, clean = true).map { it.label })
    }

    @Test
    fun shortFeedShowsOnlySupportedInteractionsAndRetainsTheirSelection() {
        val actions = PlayActions(canLike = true, liked = true, likeCount = 27, canFollow = true)
        val buttons = shortFeedButtons(session(actions), clean = false).filter { it.action is DockAction.Interact }
        assertEquals(listOf(InteractAction.LIKE, InteractAction.FOLLOW), buttons.map { (it.action as DockAction.Interact).action })
        assertEquals(listOf("点赞 27", "关注"), buttons.map { it.text })
        assertEquals(listOf(true, false), buttons.map { it.selected })
    }

    @Test
    fun shortFeedOffersQualityAndSpeedWithWhatIsInUse() {
        val qualities = listOf(QualityOption("", "智能"), QualityOption("1080p", active = true), QualityOption("720p"))
        val picker = shortFeedButtons(session(qualities = qualities), clean = false, speed = 1.5f).single { it.action == DockAction.PlaybackOptions }
        assertEquals("画质 1080p · 倍速 1.5×", picker.text)
        assertEquals("倍速 1.0×", playbackOptionsText(session(), 1f))
        assertEquals("live has no speed", "画质 1080p", playbackOptionsText(session(qualities = qualities, live = true), 1f))
        assertEquals(listOf("清屏"), shortFeedButtons(session(live = true), clean = false).map { it.label })
    }

    @Test
    fun lockedScreenOnlyShowsTheLockIconAndTheIconUnlocks() {
        val locked = TouchLock.OPEN.iconTapped()
        assertEquals("locking shows the icon with its hint", TouchLock.LOCKED_ICON, locked)
        val hidden = locked.iconTimedOut()
        assertEquals(TouchLock.LOCKED, hidden)
        assertEquals("a tap brings the icon back, it does not unlock", TouchLock.LOCKED_ICON, hidden.screenTapped())
        assertEquals(TouchLock.OPEN, hidden.screenTapped().iconTapped())
        assertEquals("taps reach the player when open", TouchLock.OPEN, TouchLock.OPEN.screenTapped())
    }

    @Test
    fun releasingAHeldBoostReturnsToThePickedSpeed() {
        val pb = PlaybackController(ContextWrapper(null), CoroutineScope(Dispatchers.Unconfined), { null }, { TvSettings() }, {})
        pb.setPlaybackSpeed(1.5f)
        pb.boost(true)
        assertEquals(2f, pb.rate)
        pb.boost(false)
        assertEquals(1.5f, pb.rate)
        pb.close()
        assertEquals(1f, pb.rate)
    }
}
