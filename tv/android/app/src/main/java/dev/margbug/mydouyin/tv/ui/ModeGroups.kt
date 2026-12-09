package dev.margbug.mydouyin.tv.ui

import dev.margbug.mydouyin.tv.core.Mode

/** Scheme B's 6 top-level mode groups on Android TV, preserving all 10 underlying [Mode] engines. */
enum class ModeGroup(
    val title: String,
    val modes: List<Mode>,
) {
    SHORT_VIDEO("短视频", listOf(Mode.DOUYIN, Mode.TIKTOK)),
    HONGGUO("红果短剧", listOf(Mode.HONGGUO)),
    VIDEO_COMMUNITY("视频社区", listOf(Mode.BILI, Mode.YOUTUBE)),
    VOD_DRAMA("影视剧集", listOf(Mode.RENREN, Mode.TVBOX)),
    LIVE_HUB("聚合直播", listOf(Mode.LIVE)),
    READ_LISTEN("阅读听书", listOf(Mode.FANQIE, Mode.XIMALAYA));

    val isMulti: Boolean get() = modes.size > 1

    /** Modes in this group that are not in [hidden]. */
    fun visibleModes(hidden: Set<Mode> = emptySet()): List<Mode> =
        if (hidden.isEmpty()) modes else modes.filter { it !in hidden }

    /** Returns the alternate visible mode in this group for [mode], or null when no visible sibling exists. */
    fun siblingOf(mode: Mode, hidden: Set<Mode> = emptySet()): Mode? =
        visibleModes(hidden).firstOrNull { it != mode }

    companion object {
        private val byMode: Map<Mode, ModeGroup> = buildMap {
            for (group in ModeGroup.entries) {
                for (mode in group.modes) {
                    put(mode, group)
                }
            }
        }

        fun of(mode: Mode): ModeGroup = byMode.getValue(mode)

        /** Groups that have at least one visible mode after filtering out [hidden]. */
        fun visibleGroups(hidden: Set<Mode> = emptySet()): List<ModeGroup> =
            if (hidden.isEmpty()) entries else entries.filter { it.visibleModes(hidden).isNotEmpty() }

        /** All visible modes in canonical [Mode.entries] order. */
        fun visibleModes(hidden: Set<Mode> = emptySet()): List<Mode> =
            if (hidden.isEmpty()) Mode.entries else Mode.entries.filter { it !in hidden }
    }
}

/**
 * Tracks the last-used [Mode] within each [ModeGroup] so returning to a multi-mode group
 * restores the user's preferred sub-mode.
 */
data class ModeGroupMemory(
    private val remembered: Map<ModeGroup, Mode> = emptyMap(),
) {
    fun remember(mode: Mode): ModeGroupMemory {
        val group = ModeGroup.of(mode)
        return if (remembered[group] == mode) this else ModeGroupMemory(remembered + (group to mode))
    }

    /** Returns [currentMode] if it is visible in [group], else the remembered visible mode, else its first visible mode. */
    fun primaryMode(group: ModeGroup, currentMode: Mode, hidden: Set<Mode> = emptySet()): Mode {
        val visible = group.visibleModes(hidden).ifEmpty { group.modes }
        return when {
            currentMode in visible -> currentMode
            else -> remembered[group]?.takeIf { it in visible } ?: visible.first()
        }
    }

    fun encode(): String = remembered.entries
        .sortedBy { it.key.ordinal }
        .joinToString(",") { (group, mode) -> "${group.name}=${mode.id}" }

    companion object {
        fun decode(raw: String?): ModeGroupMemory {
            if (raw.isNullOrBlank()) return ModeGroupMemory()
            val parsed = buildMap {
                for (entry in raw.split(',')) {
                    val sep = entry.indexOf('=')
                    if (sep <= 0) continue
                    val group = ModeGroup.entries.firstOrNull { it.name == entry.substring(0, sep) } ?: continue
                    val mode = Mode.fromId(entry.substring(sep + 1)) ?: continue
                    if (mode in group.modes) put(group, mode)
                }
            }
            return ModeGroupMemory(parsed)
        }
    }
}
