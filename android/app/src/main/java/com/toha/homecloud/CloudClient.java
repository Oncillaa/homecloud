package com.toha.homecloud;

import android.content.Context;

import org.json.JSONException;
import org.json.JSONObject;

import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.io.InterruptedIOException;
import java.io.OutputStream;
import java.net.URI;
import java.net.URL;
import java.net.URLDecoder;
import java.net.URLEncoder;
import java.nio.charset.StandardCharsets;
import java.security.GeneralSecurityException;
import java.security.MessageDigest;
import java.security.cert.CertificateException;
import java.security.cert.X509Certificate;
import java.util.Base64;
import java.util.Collection;
import java.util.Collections;
import java.util.HashMap;
import java.util.HashSet;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.concurrent.atomic.AtomicBoolean;

import javax.net.ssl.HttpsURLConnection;
import javax.net.ssl.SSLContext;
import javax.net.ssl.SSLSocketFactory;
import javax.net.ssl.TrustManager;
import javax.net.ssl.X509TrustManager;

/** In-memory pairing and a short-lived, explicitly Wi-Fi-bound HTTPS client. */
public final class CloudClient {
    public static final long MAX_UPLOAD = 2L * 1024 * 1024 * 1024;
    private static final int BUFFER = 64 * 1024, MAX_JSON = 4 * 1024 * 1024;
    private static final String INVALID = "Неверный код подключения. Обнови QR-код на ПК.";
    public static final class Pair {
        public final String baseUrl, host;
        private final String token;
        private final byte[] pin;
        private Pair(String url, String host, String token, byte[] pin) {
            this.baseUrl = url; this.host = host; this.token = token; this.pin = pin;
        }
    }
    public interface Progress { void onProgress(long done, long totalOrMinusOne); }
    interface Link { HttpsURLConnection open(URL url, String host) throws IOException; }
    private final Pair pair;
    private final SSLSocketFactory tls;
    private final Link link;
    private final Set<HttpsURLConnection> active = Collections.synchronizedSet(new HashSet<>());

    public static Pair parse(String input) throws IOException {
        if (input == null || input.length() > 1024) throw new IOException(INVALID);
        try {
            URI u = new URI(input.trim());
            if (!"homecloud".equals(u.getScheme()) || !"pair".equals(u.getRawAuthority())
                    || !"".equals(u.getRawPath()) || u.getRawFragment() != null
                    || u.getRawQuery() == null) throw new IllegalArgumentException();
            Map<String,String> p = new HashMap<>();
            for (String part : u.getRawQuery().split("&", -1)) {
                int eq = part.indexOf('=');
                if (eq < 1) throw new IllegalArgumentException();
                String key = part.substring(0, eq);
                if (!(key.equals("v") || key.equals("url") || key.equals("token") || key.equals("pin"))
                        || p.put(key, URLDecoder.decode(part.substring(eq + 1), "UTF-8")) != null)
                    throw new IllegalArgumentException();
            }
            if (p.size() != 4 || !"1".equals(p.get("v"))) throw new IllegalArgumentException();
            String base = p.get("url");
            URI dest = new URI(base);
            String host = dest.getHost();
            if (!"https".equals(dest.getScheme()) || !privateV4(host) || dest.getPort() < 1
                    || dest.getPort() > 65535 || !base.equals("https://" + host + ":" + dest.getPort()))
                throw new IllegalArgumentException();
            String token = p.get("token");
            if (!token.matches("[A-Za-z0-9_-]{43}")) throw new IllegalArgumentException();
            byte[] decoded = Base64.getUrlDecoder().decode(token);
            if (decoded.length != 32 || !token.equals(Base64.getUrlEncoder().withoutPadding().encodeToString(decoded)))
                throw new IllegalArgumentException();
            String hex = p.get("pin");
            if (!hex.matches("[0-9a-f]{64}")) throw new IllegalArgumentException();
            byte[] pin = new byte[32];
            for (int i = 0; i < pin.length; i++) pin[i] = (byte)Integer.parseInt(hex.substring(i*2,i*2+2),16);
            return new Pair(base,host,token,pin);
        } catch (Exception malformed) {
            // Do not embed the original URI (which contains the credential) in the cause.
            throw new IOException(INVALID);
        }
    }
    static boolean privateV4(String host) {
        if (host == null || !host.matches("[0-9]{1,3}(\\.[0-9]{1,3}){3}")) return false;
        String[] parts = host.split("\\.");
        int[] octets = new int[4];
        for (int i=0; i<4; i++) {
            if (parts[i].length() > 1 && parts[i].startsWith("0")) return false;
            octets[i] = Integer.parseInt(parts[i]); if (octets[i] > 255) return false;
        }
        return octets[0] == 10 || octets[0] == 172 && octets[1] >= 16 && octets[1] <= 31
                || octets[0] == 192 && octets[1] == 168;
    }
    public CloudClient(Context context, Pair pair) throws IOException {
        this(pair, new WifiLink(context));
    }
    // Link is package-private for platform integration tests; the public constructor cannot bypass Wi-Fi.
    CloudClient(final Pair pair, Link link) throws IOException {
        if (pair == null) throw new IOException(INVALID);
        this.pair = pair; this.link = link;
        try {
            SSLContext ctx = SSLContext.getInstance("TLS");
            ctx.init(null, new TrustManager[] {new X509TrustManager() {
                public X509Certificate[] getAcceptedIssuers() { return new X509Certificate[0]; }
                public void checkClientTrusted(X509Certificate[] c, String a) throws CertificateException {
                    throw new CertificateException("Режим клиента недоступен.");
                }
                public void checkServerTrusted(X509Certificate[] chain,String auth) throws CertificateException {
                    if (chain == null || chain.length == 0 || chain[0] == null) throw new CertificateException("Нет сертификата ПК.");
                    X509Certificate leaf = chain[0];
                    leaf.checkValidity();
                    try {
                        byte[] digest = MessageDigest.getInstance("SHA-256").digest(leaf.getEncoded());
                        if (!MessageDigest.isEqual(pair.pin, digest)) throw new CertificateException("Сертификат ПК изменился. Обнови код подключения.");
                    } catch (java.security.NoSuchAlgorithmException e) { throw new CertificateException("Недоступен SHA-256."); }
                    boolean hasIp = false;
                    Collection<List<?>> names = leaf.getSubjectAlternativeNames();
                    if (names != null) for (List<?> x : names) {
                        if (x != null && x.size() >= 2 && Integer.valueOf(7).equals(x.get(0)) && pair.host.equals(x.get(1))) hasIp = true;
                    }
                    if (!hasIp) throw new CertificateException("IP-адрес не совпадает с сертификатом ПК.");
                }
            }}, null);
            tls = ctx.getSocketFactory();
        } catch (GeneralSecurityException e) { throw new IOException("Не удалось настроить защищённое соединение."); }
    }
    private HttpsURLConnection open(String path, String method) throws IOException {
        HttpsURLConnection c = link.open(new URL(pair.baseUrl + path), pair.host);
        c.setSSLSocketFactory(tls);
        // Keep platform hostname verification enabled in addition to the leaf and IP-SAN check above.
        c.setInstanceFollowRedirects(false);
        c.setUseCaches(false);
        c.setConnectTimeout(7000);
        c.setReadTimeout(30000);
        c.setRequestMethod(method);
        c.setRequestProperty("Authorization","Bearer " + pair.token);
        c.setRequestProperty("Accept-Encoding","identity");
        c.setRequestProperty("Cache-Control","no-store");
        active.add(c);
        return c;
    }
    private void close(HttpsURLConnection c) { active.remove(c); c.disconnect(); }
    public void cancelAll() {
        HttpsURLConnection[] snapshot;
        synchronized (active) { snapshot = active.toArray(new HttpsURLConnection[0]); }
        for (HttpsURLConnection c : snapshot) c.disconnect();
    }
    private static String q(String s) throws IOException {
        if (s == null || s.length() > 8192) throw new IOException("Некорректный путь.");
        return URLEncoder.encode(s,"UTF-8").replace("+", "%20");
    }
    private static void cancelled(AtomicBoolean flag) throws IOException {
        if ((flag != null && flag.get()) || Thread.currentThread().isInterrupted()) throw new InterruptedIOException("Передача отменена.");
    }
    private static void status(HttpsURLConnection c) throws IOException {
        int n = c.getResponseCode();
        if (n >= 200 && n < 300) return;
        // Never follow a redirect or expose untrusted server response text in UI.
        String reason;
        if (n == 401 || n == 403) reason = "Доступ закрыт. Включи сеанс на ПК и отсканируй новый код.";
        else if (n == 404) reason = "Файл или папка больше не найдены.";
        else if (n == 409) reason = "Имя уже занято. Переименуй файл или папку.";
        else if (n == 413) reason = "Файл слишком большой (максимум 2 ГиБ).";
        else if (n == 507) reason = "На ПК не хватает места.";
        else if (n >= 300 && n < 400) reason = "Перенаправление заблокировано.";
        else reason = "ПК отклонил запрос (код " + n + ").";
        throw new IOException(reason);
    }
    private static JSONObject json(HttpsURLConnection c) throws IOException {
        status(c);
        if (c.getResponseCode() == 204) return new JSONObject();
        try (InputStream in = c.getInputStream()) {
            ByteArrayOutputStream b = new ByteArrayOutputStream();
            byte[] buf = new byte[8192];
            for (int n; (n = in.read(buf)) != -1;) {
                if (n > MAX_JSON - b.size()) throw new IOException("Ответ ПК слишком большой.");
                b.write(buf,0,n);
            }
            try { return new JSONObject(new String(b.toByteArray(),StandardCharsets.UTF_8)); }
            catch (JSONException e) { throw new IOException("Некорректный ответ ПК."); }
        }
    }
    public JSONObject info() throws IOException {
        HttpsURLConnection c = open("/api/info","GET"); try { return json(c); } finally { close(c); }
    }
    public JSONObject list(String path) throws IOException {
        HttpsURLConnection c = open("/api/list?path=" + q(path),"GET"); try { return json(c); } finally { close(c); }
    }
    public JSONObject mkdir(String dir, String name) throws IOException {
        HttpsURLConnection c = open("/api/mkdir?dir=" + q(dir) + "&name=" + q(name),"POST");
        try {
            c.setDoOutput(true); c.setFixedLengthStreamingMode(0);
            try (OutputStream ignored = c.getOutputStream()) {}
            return json(c);
        } finally { close(c); }
    }
    /** Caller owns in. size == -1 permits an unknown-length (chunked) stream. */
    public JSONObject upload(String dir, String name, InputStream in, long size, AtomicBoolean flag, Progress p) throws IOException {
        if (in == null || size < -1) throw new IOException("Не удалось открыть выбранный файл.");
        if (size > MAX_UPLOAD) throw new IOException("Максимальный размер файла: 2 ГиБ.");
        cancelled(flag);
        HttpsURLConnection c = open("/api/upload?dir=" + q(dir) + "&name=" + q(name),"POST");
        OutputStream out = null; boolean complete = false;
        try {
            c.setDoOutput(true); c.setRequestProperty("Content-Type","application/octet-stream");
            if (size >= 0) c.setFixedLengthStreamingMode(size); else c.setChunkedStreamingMode(BUFFER);
            out = c.getOutputStream();
            byte[] buf = new byte[BUFFER]; long done = 0, lastNanos = 0;
            if (p != null) p.onProgress(0,size);
            for (int n; ; ) {
                cancelled(flag);
                n = in.read(buf); if (n == -1) break;
                if (n == 0) continue;
                if (n > MAX_UPLOAD-done || size >= 0 && n > size-done) throw new IOException("Размер файла изменился или превышает 2 ГиБ.");
                out.write(buf,0,n); done += n;
                long now = System.nanoTime();
                if (p != null && now - lastNanos > 125000000L) { p.onProgress(done,size); lastNanos = now; }
            }
            cancelled(flag);
            if (size >= 0 && done != size) throw new IOException("Файл изменился в процессе передачи.");
            out.close(); out = null; complete = true;
            JSONObject result = json(c);
            if (p != null) p.onProgress(done,done);
            return result;
        } finally {
            // A failed chunked request must be aborted, not closed with a successful EOF marker.
            if (!complete) c.disconnect();
            close(c);
        }
    }
    /** Caller owns out. Callers must discard any partial destination on failure/cancel. */
    public long download(String path, OutputStream out, AtomicBoolean flag, Progress p) throws IOException {
        if (out == null) throw new IOException("Не удалось открыть файл на телефоне.");
        cancelled(flag); HttpsURLConnection c = open("/api/download?path=" + q(path),"GET");
        try {
            status(c); long total = c.getContentLengthLong(), done = 0, lastNanos = 0;
            if (p != null) p.onProgress(0,total);
            try (InputStream in = c.getInputStream()) {
                byte[] buf = new byte[BUFFER]; for (int n; ; ) {
                    cancelled(flag); n = in.read(buf); if (n == -1) break;
                    if (n == 0) continue;
                    out.write(buf,0,n); done += n;
                    long now = System.nanoTime();
                    if (p != null && now - lastNanos > 125000000L) { p.onProgress(done,total); lastNanos = now; }
                }
            }
            cancelled(flag); if (total >= 0 && done != total) throw new IOException("Файл скачан не полностью.");
            out.flush(); if (p != null) p.onProgress(done,done); return done;
        } finally { close(c); }
    }
}
