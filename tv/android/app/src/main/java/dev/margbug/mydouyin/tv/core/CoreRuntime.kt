package dev.margbug.mydouyin.tv.core

import android.content.Context
import android.os.Build
import android.provider.Settings
import dev.margbug.mydouyin.tv.BuildConfig
import java.io.File
import java.util.UUID
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext

/** Outcome of starting the in-process Go core. */
sealed interface CoreStart {
    data class Ready(val endpoint: CoreEndpoint) : CoreStart
    /** The APK was built without libmydouyin_core.so (e.g. `--skip-core`). */
    data class LibraryMissing(val reason: String) : CoreStart
    data class Failed(val message: String) : CoreStart
}

/** Starts and stops the Go core through [CoreBridge]; both calls are idempotent on the Go side. */
object CoreRuntime {
    /**
     * A native crash while starting kills the process before any catch runs (#224). [start] notes the
     * step it is in in this file and deletes it once the start returns, so a file left behind means the
     * last start crashed. cmd/tvcore writes Go's fatal error to [CRASH_LOG] beside it.
     */
    private const val STARTING = "starting"
    private const val CRASH_LOG = "crash.log"
    private const val PHASE_LOAD = "load"
    private const val PHASE_START = "start"
    private const val CRASH_LINES = 16

    fun dataDir(context: Context): File = context.filesDir.resolve("core").apply { mkdirs() }

    suspend fun start(context: Context, systemProxy: String): CoreStart = withContext(Dispatchers.IO) {
        val dataDir = dataDir(context)
        val marker = dataDir.resolve(STARTING)
        dataDir.resolve(CRASH_LOG).delete()
        marker.writeText(PHASE_LOAD)
        try {
            CoreBridge.loadError?.let { return@withContext CoreStart.LibraryMissing(it.message ?: it.toString()) }
            marker.writeText(PHASE_START)
            val config = CoreStartConfig(
                deviceId = deviceId(context),
                deviceName = deviceName(context),
                appVersion = BuildConfig.VERSION_NAME,
                systemProxy = systemProxy,
            )
            val raw = runCatching {
                CoreBridge.startCore(
                    dataDir.absolutePath,
                    context.cacheDir.resolve("core").apply { mkdirs() }.absolutePath,
                    CoreJson.encodeToString(CoreStartConfig.serializer(), config),
                )
            }.getOrElse { return@withContext CoreStart.Failed(it.message ?: it.toString()) }
            parse(raw)
        } finally {
            marker.delete()
        }
    }

    /** What to show for a start the process did not survive, or null when the last start returned. */
    fun previousCrash(dataDir: File, device: String): String? {
        val phase = dataDir.resolve(STARTING).takeIf { it.exists() }?.readText()?.trim() ?: return null
        val step = if (phase == PHASE_LOAD) "加载 libmydouyin_core.so" else "启动内核（startCore）"
        val log = dataDir.resolve(CRASH_LOG).takeIf { it.exists() }?.readLines()?.filter { it.isNotBlank() }.orEmpty()
        return buildString {
            appendLine("上次打开时，应用在「$step」这一步被系统关闭了。")
            appendLine(device)
            appendLine()
            if (log.isEmpty()) {
                appendLine("内核没有留下崩溃日志：崩溃不在 Go 代码里，或发生在内核接管之前。用 adb logcat 抓取 DEBUG 段可以看到原因。")
            } else {
                log.take(CRASH_LINES).forEach(::appendLine)
                if (log.size > CRASH_LINES) appendLine("…（共 ${log.size} 行）")
            }
            appendLine()
            append("把这一屏拍照发到 GitHub issue，可以帮助定位问题。")
        }
    }

    /** The device line of [previousCrash]: what an issue about a crash on start needs to name. */
    fun deviceLine(context: Context): String =
        "Android ${Build.VERSION.RELEASE}（API ${Build.VERSION.SDK_INT}）· ${File(context.applicationInfo.nativeLibraryDir).name}" +
            " · ${Build.MANUFACTURER} ${Build.MODEL} · ${BuildConfig.VERSION_NAME}"

    fun parse(raw: String): CoreStart {
        val endpoint = runCatching { CoreJson.decodeFromString(CoreEndpoint.serializer(), raw) }
            .getOrElse { return CoreStart.Failed("startCore 返回了无法解析的结果") }
        return when {
            endpoint.error.isNotEmpty() -> CoreStart.Failed(endpoint.error)
            endpoint.apiBaseUrl.isEmpty() || endpoint.token.isEmpty() -> CoreStart.Failed("startCore 没有返回 apiBaseUrl/token")
            else -> CoreStart.Ready(endpoint)
        }
    }

    fun stop() {
        if (CoreBridge.isLoaded) runCatching { CoreBridge.stopCore() }
    }

    fun trimMemory(level: Int) {
        if (CoreBridge.isLoaded) runCatching { CoreBridge.trimMemory(level) }
    }

    private fun deviceId(context: Context): String {
        val prefs = context.getSharedPreferences("core", Context.MODE_PRIVATE)
        return prefs.getString("deviceId", null) ?: "android-tv-${UUID.randomUUID()}".also {
            prefs.edit().putString("deviceId", it).apply()
        }
    }

    private fun deviceName(context: Context): String {
        val name = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.N_MR1) {
            runCatching { Settings.Global.getString(context.contentResolver, Settings.Global.DEVICE_NAME) }.getOrNull()
        } else {
            null
        }
        return name?.takeIf { it.isNotBlank() } ?: "${Build.MANUFACTURER} ${Build.MODEL}".trim()
    }
}
