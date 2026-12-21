package cz.happytime.app.domain

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class QrMatrixTest {
    @Test
    fun encodesSquareMatrixWithQuietZone() {
        val m = QrMatrix.of(PartyCode.format("abcDEF-_123"))
        assertTrue(m.size >= 21 + 8)
        // Tichá zóna (4 moduly) je světlá, vzor vyhledávače v rohu (za zónou) tmavý.
        for (i in 0 until m.size) {
            assertFalse(m[i, 0]); assertFalse(m[0, i]); assertFalse(m[i, 3]); assertFalse(m[3, i])
        }
        assertTrue(m[4, 4])
        assertTrue(m[m.size - 5, 4])
        assertTrue(m[4, m.size - 5])
    }

    @Test
    fun sameTextGivesSameMatrixDifferentTextDiffers() {
        val a = QrMatrix.of("ht1:abcDEF-_123")
        val b = QrMatrix.of("ht1:abcDEF-_123")
        val c = QrMatrix.of("ht1:zzzzzzzzzzz")
        assertEquals(a.size, b.size)
        var same = true; var diff = false
        for (y in 0 until a.size) for (x in 0 until a.size) {
            if (a[x, y] != b[x, y]) same = false
            if (a[x, y] != c[x, y]) diff = true
        }
        assertTrue(same); assertTrue(diff)
    }
}
