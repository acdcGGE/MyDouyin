package dev.margbug.mydouyin.tv.ui

import dev.margbug.mydouyin.tv.core.TvDownload
import dev.margbug.mydouyin.tv.core.TvUpdate
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

/** #304: what 版本与更新 shows for each answer of the core's check and download. */
class AppUpdateTest {
    private val found = TvUpdate(current = "0.2.90", latest = "0.2.91", newer = true, notes = "- **画质** 修复", asset = "mydouyin-tv-0.2.91-armeabi-v7a.apk")

    @Test
    fun aCheckFindsTheReleaseOrSaysTheBoxIsCurrent() {
        assertEquals(UpdateUi.Found(found), checked(found))
        assertEquals(UpdateUi.Latest("0.2.91"), checked(TvUpdate(current = "0.2.91", latest = "0.2.91")))
        val noApk = checked(found.copy(asset = ""))
        assertEquals(UpdateUi.Failed("新版本 0.2.91 没有适合这台设备的安装包"), noApk)
        assertNull("no APK: retrying checks again", noApk.release)
    }

    @Test
    fun theDownloadMovesThroughProgressToTheCheckedApk() {
        assertEquals(UpdateUi.Downloading(found, 512, 2048), downloadStep(found, TvDownload("downloading", found.asset, 512, 2048)))
        assertEquals(UpdateUi.Ready(found, "/cache/core/update/1/a.apk"), downloadStep(found, TvDownload("ready", found.asset, 2048, 2048, "/cache/core/update/1/a.apk")))
        val failed = downloadStep(found, TvDownload("failed", found.asset, error = "安装包校验失败（SHA-256 不符），请重试"))
        assertEquals(UpdateUi.Failed("安装包校验失败（SHA-256 不符），请重试", found), failed)
        assertEquals("a failed download retries the same release", found, failed.release)
        assertEquals("cancelled", UpdateUi.Found(found), downloadStep(found, TvDownload()))
    }

    @Test
    fun releaseNotesLoseTheirMarkdownMarks() {
        assertEquals("- 画质 修复", plainNotes(found.notes))
        assertEquals("修复 a.b", plainNotes("  修复 `a.b`\n"))
    }
}
