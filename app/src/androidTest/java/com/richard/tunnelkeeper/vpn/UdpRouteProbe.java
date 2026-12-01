package com.richard.tunnelkeeper.vpn;

import android.app.Activity;
import android.content.BroadcastReceiver;
import android.content.Context;
import android.content.Intent;
import java.net.DatagramPacket;
import java.net.DatagramSocket;
import java.net.InetAddress;
import java.nio.charset.StandardCharsets;

/** Runs in the test APK's own process and UID. Fixed emulator-only destination. */
public final class UdpRouteProbe extends BroadcastReceiver {
    @Override public void onReceive(Context context, Intent intent) {
        final PendingResult pending = goAsync();
        new Thread(() -> {
            try (DatagramSocket socket = new DatagramSocket()) {
                String marker = intent.getStringExtra("marker");
                if (marker == null || !marker.matches("goc-[A-Z]+-peer")) return;
                byte[] bytes = marker.getBytes(StandardCharsets.US_ASCII);
                socket.send(new DatagramPacket(bytes, bytes.length, InetAddress.getByName("10.0.2.2"), 42881));
                pending.setResultCode(Activity.RESULT_OK);
            } catch (Exception e) {
                pending.setResultCode(Activity.RESULT_CANCELED);
            } finally { pending.finish(); }
        }).start();
    }
}
