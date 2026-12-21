package cz.happytime.app.domain

import com.google.zxing.BarcodeFormat
import com.google.zxing.EncodeHintType
import com.google.zxing.qrcode.QRCodeWriter
import com.google.zxing.qrcode.decoder.ErrorCorrectionLevel

/** Matice QR kódu (ZXing core); true = tmavý modul. Kreslení do bitmapy obstará UI. */
class QrMatrix(val size: Int, private val modules: BooleanArray) {
    operator fun get(x: Int, y: Int): Boolean = modules[y * size + x]

    companion object {
        /** QR kód textu s okrajem [quietZone] modulů (4 je norma). Text je krátký, `ht1:` + 11 znaků. */
        fun of(text: String, quietZone: Int = 4): QrMatrix {
            val hints = mapOf(
                EncodeHintType.ERROR_CORRECTION to ErrorCorrectionLevel.M,
                EncodeHintType.MARGIN to quietZone,
                EncodeHintType.CHARACTER_SET to "UTF-8",
            )
            // Šířka a výška 0 = přirozená velikost: jeden modul je jeden pixel matice.
            val m = QRCodeWriter().encode(text, BarcodeFormat.QR_CODE, 0, 0, hints)
            val data = BooleanArray(m.width * m.height) { m.get(it % m.width, it / m.width) }
            return QrMatrix(m.width, data)
        }
    }
}
