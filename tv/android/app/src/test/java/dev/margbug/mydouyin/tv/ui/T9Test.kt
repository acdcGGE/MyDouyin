package dev.margbug.mydouyin.tv.ui

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class T9Test {
    @Test
    fun chineseTitlesMatchByPinyinInitials() {
        assertEquals("st", T9.initials("三体"))
        assertEquals("lldq", T9.initials("流浪地球"))
        assertTrue(T9.matches("78", "三体"))
        assertTrue(T9.matches("5537", "流浪地球"))
        assertTrue("substring, not only prefix", T9.matches("37", "流浪地球"))
        assertFalse(T9.matches("99", "三体"))
    }

    @Test
    fun latinAndMixedTitles() {
        assertTrue(T9.matches("374363", "Friends"))
        assertEquals("st2", T9.initials("三体 2"))
        assertTrue(T9.matches("782", "三体2"))
    }
}
