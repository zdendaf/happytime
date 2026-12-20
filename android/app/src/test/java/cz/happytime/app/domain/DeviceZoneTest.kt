package cz.happytime.app.domain

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class DeviceZoneTest {
    @Test fun acceptsIanaIds() {
        assertEquals("Europe/Prague", DeviceZone.ianaOrNull("Europe/Prague"))
        assertEquals("America/Argentina/Buenos_Aires", DeviceZone.ianaOrNull("America/Argentina/Buenos_Aires"))
    }

    @Test fun rejectsCustomAndUnknownIds() {
        assertNull(DeviceZone.ianaOrNull("GMT+01:00"))
        assertNull(DeviceZone.ianaOrNull("Nowhere/Land"))
        assertNull(DeviceZone.ianaOrNull(""))
    }
}
