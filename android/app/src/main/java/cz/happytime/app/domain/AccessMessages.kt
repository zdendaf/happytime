package cz.happytime.app.domain

/**
 * Texty k odepřenému přístupu (403): účet zablokovaný správcem hry (`account_banned`) a zablokovaná
 * adresa nebo zařízení (`blocked`). Server je vrací vždy s HTTP 403 a klient je nikdy neopakuje.
 */
object AccessMessages {
    private const val BANNED = "account_banned"
    private const val BLOCKED = "blocked"

    /** Je kód odepřením přístupu, které nemá smysl zkoušet znovu? */
    fun isDenied(code: String): Boolean = code == BANNED || code == BLOCKED

    /** Srozumitelný text pro kódy `account_banned` a `blocked`; pro ostatní null. */
    fun message(code: String): String? = when (code) {
        BANNED -> "Tvůj účet zablokoval správce hry, takže teď nejde hrát. Účet můžeš v nastavení smazat."
        BLOCKED -> "Přístup z tohoto zařízení nebo připojení je zablokován. Zkus to z jiné sítě."
        else -> null
    }
}
