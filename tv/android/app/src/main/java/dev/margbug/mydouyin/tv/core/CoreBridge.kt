package dev.margbug.mydouyin.tv.core

/**
 * JNI entry points of libmydouyin_core.so (contract §3). The class must keep this exact
 * package, name and signatures: cmd/tvcore exports `Java_dev_margbug_mydouyin_tv_core_CoreBridge_*`.
 */
object CoreBridge {
    /** Why the library failed to load, or null when it loaded. */
    val loadError: Throwable?

    init {
        loadError = try {
            System.loadLibrary("mydouyin_core")
            null
        } catch (e: UnsatisfiedLinkError) {
            e
        } catch (e: SecurityException) {
            e
        }
    }

    val isLoaded: Boolean get() = loadError == null

    external fun startCore(dataDir: String, cacheDir: String, configJson: String): String
    external fun stopCore()
    external fun trimMemory(level: Int)
}
