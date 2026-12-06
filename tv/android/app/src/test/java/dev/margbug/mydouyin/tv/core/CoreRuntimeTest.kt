package dev.margbug.mydouyin.tv.core

import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder

class CoreRuntimeTest {
    @get:Rule val dir = TemporaryFolder()

    @Test fun aStartThatReturnedLeavesNoReport() {
        assertNull(CoreRuntime.previousCrash(dir.root, "Android 9"))
    }

    @Test fun aStartTheProcessDidNotSurviveIsReportedWithGosFatalError() {
        dir.newFile("starting").writeText("start")
        dir.newFile("crash.log").writeText("fatal error: unexpected signal during runtime execution\n[signal SIGSYS: bad system call code=0x1 addr=0x0 pc=0x5c4a0]\n")
        val report = CoreRuntime.previousCrash(dir.root, "Android 9（API 28）· arm")!!
        assertTrue(report, "startCore" in report)
        assertTrue(report, "Android 9（API 28）· arm" in report)
        assertTrue(report, "SIGSYS: bad system call" in report)
    }

    @Test fun aCrashWhileLoadingTheLibrarySaysSo() {
        dir.newFile("starting").writeText("load")
        val report = CoreRuntime.previousCrash(dir.root, "Android 9")!!
        assertTrue(report, "libmydouyin_core.so" in report)
        assertTrue(report, "adb logcat" in report)
    }
}
