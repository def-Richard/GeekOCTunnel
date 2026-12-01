package com.richard.tunnelkeeper.vpn

import android.app.Activity
import android.content.*
import android.net.VpnService
import android.os.ParcelFileDescriptor
import android.os.SystemClock
import android.system.*
import androidx.test.platform.app.InstrumentationRegistry
import java.net.DatagramPacket
import java.net.DatagramSocket
import java.net.InetAddress
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import org.junit.Assert.*
import org.junit.Assume.assumeTrue
import org.junit.Test

class AppRoutingDeviceTest {
    @Test fun twoUidsAcrossAllModes() {
        // Opt-in because establishing a test TUN replaces any VPN in the current Android user.
        assumeTrue(InstrumentationRegistry.getArguments().getString("routingLab") == "1")
        val instrumentation = InstrumentationRegistry.getInstrumentation()
        val context = instrumentation.targetContext
        val peer = instrumentation.context.packageName
        val original = AppRouting.load(context)
        assertNull("Grant VPN consent on the isolated emulator", VpnService.prepare(context))
        val service = SecureTunnelVpnService()
        ContextWrapper::class.java.getDeclaredMethod("attachBaseContext", Context::class.java)
            .apply { isAccessible = true }.invoke(service, context)
        val config = TunnelConfiguration("App routing verification", 1400,
            listOf(NetworkPrefix("192.0.2.7", 32)), listOf(NetworkPrefix("10.0.2.2", 32)), emptyList(), true)
        try {
            for (mode in AppRouteMode.entries) {
                AppRouting(mode, setOf(context.packageName)).save(context)
                AndroidMultiTunnel(service, setOf("verification-routing"), {}, { throw AssertionError(it) }).use { router ->
                    val platform = router.platform("verification-routing", "routing lab", "test")
                    platform.establishTunnel(config)!!.use { endpoint ->
                        SystemClock.sleep(800)
                        val ownMarker = "goc-${mode.name}-self"
                        val peerMarker = "goc-${mode.name}-peer"
                        DatagramSocket().use { socket ->
                            val bytes = ownMarker.toByteArray()
                            socket.send(DatagramPacket(bytes, bytes.size, InetAddress.getByName("10.0.2.2"), 42881))
                        }
                        val latch = CountDownLatch(1)
                        var result = Activity.RESULT_CANCELED
                        val intent = Intent().setClassName(peer, UdpRouteProbe::class.java.name)
                            .putExtra("marker", peerMarker).addFlags(Intent.FLAG_INCLUDE_STOPPED_PACKAGES)
                        context.sendOrderedBroadcast(intent, null, object : BroadcastReceiver() {
                            override fun onReceive(c: Context, i: Intent) { result = resultCode; latch.countDown() }
                        }, null, Activity.RESULT_CANCELED, null, null)
                        assertTrue(latch.await(8, TimeUnit.SECONDS))
                        assertEquals(Activity.RESULT_OK, result)
                        val seen = mutableSetOf<String>()
                        ParcelFileDescriptor.fromFd(endpoint.rawFd).use { fd ->
                            val poll = StructPollfd().apply { this.fd = fd.fileDescriptor; events = OsConstants.POLLIN.toShort() }
                            val packet = ByteArray(2048)
                            val until = SystemClock.elapsedRealtime() + 1200
                            while (SystemClock.elapsedRealtime() < until && Os.poll(arrayOf(poll), 1200) > 0) {
                                val size = Os.read(fd.fileDescriptor, packet, 0, packet.size)
                                for (marker in listOf(ownMarker, peerMarker))
                                    if (size >= marker.length && String(packet, size-marker.length, marker.length) == marker) seen.add(marker)
                            }
                        }
                        val expected = when (mode) {
                            AppRouteMode.ALL -> setOf(ownMarker, peerMarker)
                            AppRouteMode.INCLUDE -> setOf(ownMarker)
                            AppRouteMode.EXCLUDE -> setOf(peerMarker)
                        }
                        assertEquals(mode.name, expected, seen)
                    }
                }
            }
        } finally { original.save(context) }
    }
}
