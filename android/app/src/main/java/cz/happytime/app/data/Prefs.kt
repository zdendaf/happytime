package cz.happytime.app.data

import android.content.Context

/** Lokální stav: token, shareId, nickname a zóna, kterou server o hráči zná. */
class Prefs(context: Context) {
    private val sp = context.getSharedPreferences("happytime", Context.MODE_PRIVATE)

    var token: String?
        get() = sp.getString("token", null)
        set(v) = sp.edit().putString("token", v).apply()

    var shareId: String?
        get() = sp.getString("shareId", null)
        set(v) = sp.edit().putString("shareId", v).apply()

    var nickname: String?
        get() = sp.getString("nickname", null)
        set(v) = sp.edit().putString("nickname", v).apply()

    /** Pevný offset zóny z registrace (minuty); záloha, dokud server nezná IANA zónu. */
    var tzOffsetMin: Int
        get() = sp.getInt("tzOffsetMin", 0)
        set(v) = sp.edit().putInt("tzOffsetMin", v).apply()

    /** IANA zóna, kterou server o hráči zná (null = jen pevný offset z registrace). */
    var zoneName: String?
        get() = sp.getString("zoneName", null)
        set(v) = sp.edit().putString("zoneName", v).apply()

    /** Zapomene účet na tomto zařízení (po přenosu na jiné zařízení nebo neplatném tokenu). */
    fun clear() = sp.edit().clear().apply()

    val isRegistered: Boolean get() = token != null
}
