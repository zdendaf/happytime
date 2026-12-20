package cz.happytime.app.domain

import java.time.ZoneId

/** IANA zóna zařízení pro server; null, pokud ji nelze bezpečně poslat (např. vlastní "GMT+01:00"). */
object DeviceZone {
    private val nameRe = Regex("^[A-Za-z0-9_+\\-]+(/[A-Za-z0-9_+\\-]+)*$")

    fun ianaOrNull(id: String = ZoneId.systemDefault().id): String? =
        id.takeIf { it.length <= 64 && nameRe.matches(it) && it in ZoneId.getAvailableZoneIds() }
}
