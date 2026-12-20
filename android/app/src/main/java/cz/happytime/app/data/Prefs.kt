package cz.happytime.app.data

import android.content.Context

/** Lokální stav: token, shareId, offset hodin, cache šťastných minut. */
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

    /** Pevný offset zóny z registrace (minuty); server podle něj počítá okno minuty. */
    var tzOffsetMin: Int
        get() = sp.getInt("tzOffsetMin", 0)
        set(v) = sp.edit().putInt("tzOffsetMin", v).apply()

    /** server - lokální hodiny (ms). */
    var clockOffsetMs: Long
        get() = sp.getLong("clockOffsetMs", 0L)
        set(v) = sp.edit().putLong("clockOffsetMs", v).apply()

    var luckyMinutes: List<String>
        get() = sp.getString("luckyMinutes", "")!!.split(",").filter { it.isNotBlank() }
        set(v) = sp.edit().putString("luckyMinutes", v.joinToString(",")).apply()

    var lastResult: String?
        get() = sp.getString("lastResult", null)
        set(v) = sp.edit().putString("lastResult", v).apply()

    val isRegistered: Boolean get() = token != null
}
