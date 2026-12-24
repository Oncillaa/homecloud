package com.toha.homecloud;

import android.content.Context;
import android.net.ConnectivityManager;
import android.net.LinkAddress;
import android.net.LinkProperties;
import android.net.Network;
import android.net.NetworkCapabilities;

import java.io.IOException;
import java.net.Inet4Address;
import java.net.Proxy;
import java.net.URL;

import javax.net.ssl.HttpsURLConnection;

/** Opens only on an actual Wi-Fi link with the PC on its own local IPv4 subnet. */
final class WifiLink implements CloudClient.Link {
    private final ConnectivityManager cm;
    WifiLink(Context context) {
        cm = (ConnectivityManager)context.getApplicationContext().getSystemService(Context.CONNECTIVITY_SERVICE);
    }
    @Override public HttpsURLConnection open(URL url,String host) throws IOException {
        if (!CloudClient.privateV4(host)) throw new IOException("Нужен локальный IPv4-адрес ПК.");
        if (cm == null) throw new IOException("Не удалось проверить подключение к Wi-Fi.");
        String[] parts = host.split("\\.");
        int address = 0; for (String s : parts) address = (address << 8) | Integer.parseInt(s);
        try {
            for (Network network : cm.getAllNetworks()) {
                NetworkCapabilities cap = cm.getNetworkCapabilities(network);
                if (cap == null || !cap.hasTransport(NetworkCapabilities.TRANSPORT_WIFI)
                        || !cap.hasCapability(NetworkCapabilities.NET_CAPABILITY_NOT_VPN)) continue;
                LinkProperties props = cm.getLinkProperties(network);
                if (props == null) continue;
                for (LinkAddress local : props.getLinkAddresses()) {
                    if (!(local.getAddress() instanceof Inet4Address)) continue;
                    int bits = local.getPrefixLength();
                    if (bits < 1 || bits > 32) continue;
                    byte[] oct = local.getAddress().getAddress(); int here = 0;
                    for (byte b : oct) here = (here << 8) | (b & 255);
                    int mask = -1 << (32 - bits);
                    if ((here & mask) == (address & mask)) return (HttpsURLConnection) network.openConnection(url,Proxy.NO_PROXY);
                }
            }
        } catch (SecurityException e) { throw new IOException("Приложению нужен доступ к локальной сети Wi-Fi."); }
        throw new IOException("Подключи телефон и ПК к одной домашней сети Wi-Fi.");
    }
}
