package dev.margbug.mydouyin.tv.ui

import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/** #306: a QR code naming loopback sends the phone to itself, so the modal asks for a LAN address instead. */
class PhoneRemoteTest {
    @Test
    fun onlyALanAddressIsReachableFromThePhone() {
        assertTrue(phoneCanReach("http://192.168.1.23:39279/remote?k=abc"))
        assertTrue(phoneCanReach("http://10.0.2.16:39279/remote?k=abc"))
        assertFalse(phoneCanReach("http://127.0.0.1:39279/remote?k=abc"))
        assertFalse(phoneCanReach("http://localhost:39279/remote?k=abc"))
        assertFalse(phoneCanReach(""))
    }
}
