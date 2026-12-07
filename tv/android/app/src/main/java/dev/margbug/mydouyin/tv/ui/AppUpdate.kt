package dev.margbug.mydouyin.tv.ui

import android.content.ActivityNotFoundException
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.os.Build
import android.provider.Settings
import androidx.core.content.FileProvider
import dev.margbug.mydouyin.tv.BuildConfig
import dev.margbug.mydouyin.tv.core.TvDownload
import dev.margbug.mydouyin.tv.core.TvUpdate
import java.io.File

/**
 * Settings' 版本与更新 (#304). The core checks the release, picks the APK for this box and downloads
 * it with its SHA-256 checked; the app shows where that is and hands the APK to the system installer.
 */
sealed interface UpdateUi {
    data object Idle : UpdateUi
    data object Checking : UpdateUi
    data class Latest(val version: String) : UpdateUi
    data class Found(val update: TvUpdate) : UpdateUi
    data class Downloading(val update: TvUpdate, val done: Long, val total: Long) : UpdateUi
    /** The checked APK; [needsPermission] while the system does not let the app install packages. */
    data class Ready(val update: TvUpdate, val path: String, val needsPermission: Boolean = false) : UpdateUi
    /** With [update], retrying downloads it again; without, it checks again. */
    data class Failed(val message: String, val update: TvUpdate? = null) : UpdateUi
}

/** The release named by [UpdateUi] states past a check. */
val UpdateUi.release: TvUpdate?
    get() = when (this) {
        is UpdateUi.Found -> update
        is UpdateUi.Downloading -> update
        is UpdateUi.Ready -> update
        is UpdateUi.Failed -> update
        else -> null
    }

internal fun checked(r: TvUpdate): UpdateUi = when {
    !r.newer -> UpdateUi.Latest(r.latest)
    r.asset.isEmpty() -> UpdateUi.Failed("新版本 ${r.latest} 没有适合这台设备的安装包")
    else -> UpdateUi.Found(r)
}

/** One poll of the core's download; an empty state is a cancelled one. */
internal fun downloadStep(update: TvUpdate, d: TvDownload): UpdateUi = when (d.state) {
    "downloading" -> UpdateUi.Downloading(update, d.done, d.total)
    "ready" -> UpdateUi.Ready(update, d.path)
    "failed" -> UpdateUi.Failed(d.error.ifEmpty { "下载失败" }, update)
    else -> UpdateUi.Found(update)
}

/** Release notes are the desktop's Markdown: drop the emphasis marks a TV shows as text. */
internal fun plainNotes(notes: String): String = notes.replace("**", "").replace("`", "").trim()

/** 0.2.91 · 标准版 · arm64-v8a */
fun appVersionLine(): String {
    val variant = if (BuildConfig.APPLICATION_ID.endsWith(".legacy")) "API 22 兼容版" else "标准版"
    return listOfNotNull(BuildConfig.VERSION_NAME.substringBefore('-'), variant, Build.SUPPORTED_ABIS.firstOrNull()).joinToString(" · ")
}

/** Hands a checked APK to the system installer, which installs it over this app, keeping its data. */
object ApkInstall {
    /** Android 8 asks the user to let each app install packages. */
    fun allowed(context: Context): Boolean =
        Build.VERSION.SDK_INT < Build.VERSION_CODES.O || context.packageManager.canRequestPackageInstalls()

    /** False when the box has no installer to open. */
    fun start(context: Context, apk: File): Boolean {
        val uri = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.N) {
            FileProvider.getUriForFile(context, "${context.packageName}.update", apk)
        } else {
            // Before Android 7 the installer reads file:// URIs only, as another app.
            readableByOthers(context, apk)
            Uri.fromFile(apk)
        }
        val intent = Intent(Intent.ACTION_VIEW)
            .setDataAndType(uri, "application/vnd.android.package-archive")
            .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_GRANT_READ_URI_PERMISSION)
        return try {
            context.startActivity(intent)
            true
        } catch (_: ActivityNotFoundException) {
            false
        }
    }

    /** The system page that lets this app install packages; false when the box has none. */
    fun openPermissionSettings(context: Context): Boolean {
        val intents = listOf(
            Intent(Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES, Uri.parse("package:${context.packageName}")),
            Intent(Settings.ACTION_SECURITY_SETTINGS),
        )
        return intents.any { intent ->
            try {
                context.startActivity(intent.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
                true
            } catch (_: ActivityNotFoundException) {
                false
            }
        }
    }

    @Suppress("SetWorldReadable")
    private fun readableByOthers(context: Context, apk: File) {
        apk.setReadable(true, false)
        var dir = apk.parentFile
        while (dir != null) {
            dir.setExecutable(true, false)
            if (dir == context.cacheDir) break
            dir = dir.parentFile
        }
    }
}
