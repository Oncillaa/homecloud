package com.toha.homecloud;

import android.Manifest;
import android.app.Activity;
import android.content.Intent;
import android.content.pm.PackageManager;
import android.graphics.Color;
import android.graphics.ImageFormat;
import android.graphics.SurfaceTexture;
import android.hardware.Camera;
import android.os.Bundle;
import android.os.Handler;
import android.os.Looper;
import android.view.Gravity;
import android.view.Surface;
import android.view.TextureView;
import android.view.View;
import android.view.WindowManager;
import android.widget.Button;
import android.widget.FrameLayout;
import android.widget.LinearLayout;
import android.widget.TextView;
import java.util.List;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;

/** In-app, explicitly requested QR camera. Receives no external intents and launches no URI. */
@SuppressWarnings("deprecation")
public final class QrActivity extends Activity implements TextureView.SurfaceTextureListener {
    private static final int REQUEST_CAMERA = 760;
    private static final int SCREEN = 0xff101b20, WHITE = 0xfff1f7f5, MINT = 0xff7ee8ca;
    private final Handler main = new Handler(Looper.getMainLooper());
    private final ExecutorService worker = Executors.newSingleThreadExecutor();
    private FrameLayout frame;
    private TextureView preview;
    private TextView message;
    private Button retry;
    private Camera camera;
    private int w,h,displayDegrees,epoch;
    private boolean resumed, finished, asked;

    @Override public void onCreate(Bundle state) {
        super.onCreate(state);
        setResult(RESULT_CANCELED);
        getWindow().addFlags(WindowManager.LayoutParams.FLAG_SECURE);
        getWindow().setStatusBarColor(SCREEN);
        getWindow().setNavigationBarColor(SCREEN);
        asked = state != null && state.getBoolean("asked");
        LinearLayout root = new LinearLayout(this);
        root.setOrientation(LinearLayout.VERTICAL);
        root.setBackgroundColor(SCREEN);
        root.setPadding(dp(18), dp(12), dp(18), dp(12));
        TextView title = new TextView(this);
        title.setText("Сканировать QR"); title.setTextSize(24); title.setTextColor(WHITE);
        root.addView(title);
        message = new TextView(this);
        message.setTextSize(15); message.setTextColor(MINT);
        message.setPadding(0,dp(8),0,dp(10));
        message.setAccessibilityLiveRegion(View.ACCESSIBILITY_LIVE_REGION_POLITE);
        message.setText("Наведи камеру на QR-код из окна «Домашнее облако» на ПК.");
        root.addView(message);
        frame = new FrameLayout(this);
        frame.setBackgroundColor(Color.BLACK);
        root.addView(frame,new LinearLayout.LayoutParams(-1,0,1f));
        preview = new TextureView(this);
        preview.setSurfaceTextureListener(this);
        frame.addView(preview,new FrameLayout.LayoutParams(-1,-1,Gravity.CENTER));
        frame.addOnLayoutChangeListener((v,l,t,r,b,ol,ot,or,ob) -> fitPreview());
        retry = new Button(this);
        retry.setText("Попробовать камеру ещё раз");
        retry.setVisibility(View.GONE);
        retry.setOnClickListener(v -> requestOrStart());
        root.addView(retry);
        Button manual = new Button(this);
        manual.setText("Ввести код вручную");
        manual.setOnClickListener(v -> { finished = true; finish(); });
        root.addView(manual);
        setContentView(root);
    }

    private int dp(int value) { return Math.round(getResources().getDisplayMetrics().density * value); }
    @Override protected void onSaveInstanceState(Bundle out) { super.onSaveInstanceState(out); out.putBoolean("asked",asked); }

    @Override protected void onResume() {
        super.onResume(); resumed = true;
        if (hasPermission() || !asked) requestOrStart();
        else unavailable("Нет доступа к камере. Разреши его в настройках или введи код вручную.");
    }
    private boolean hasPermission() {
        return checkSelfPermission(Manifest.permission.CAMERA) == PackageManager.PERMISSION_GRANTED;
    }
    private void requestOrStart() {
        if (hasPermission()) { startIfReady(); return; }
        asked = true;
        requestPermissions(new String[]{Manifest.permission.CAMERA}, REQUEST_CAMERA);
    }
    @Override public void onRequestPermissionsResult(int code,String[] perm,int[] grants) {
        super.onRequestPermissionsResult(code,perm,grants);
        if (code != REQUEST_CAMERA) return;
        if (hasPermission()) startIfReady();
        else unavailable("Без камеры тоже можно подключиться: вернись к ручному вводу кода.");
    }
    private void unavailable(String text) {
        message.setText(text); retry.setVisibility(View.VISIBLE);
    }
    private static int cameraId() {
        int n = Camera.getNumberOfCameras();
        Camera.CameraInfo info = new Camera.CameraInfo();
        for (int i=0;i<n;++i) {
            Camera.getCameraInfo(i,info);
            if (info.facing == Camera.CameraInfo.CAMERA_FACING_BACK) return i;
        }
        return n == 0 ? -1 : 0;
    }
    private static Camera.Size previewSize(List<Camera.Size> options) {
        if (options == null) return null;
        Camera.Size best = null; double score = Double.MAX_VALUE;
        for (Camera.Size s : options) {
            if (s.width <= 0 || s.height <= 0) continue;
            // Enough detail for dense pairing codes, without processing 4K frames.
            double q = Math.abs(Math.log((double)s.width*s.height / (1280 * 720)));
            if (q < score) { score = q; best = s; }
        }
        return best;
    }
    private void startIfReady() {
        if (!resumed || finished || camera != null || !hasPermission() || !preview.isAvailable()) return;
        try {
            int id = cameraId();
            if (id < 0) { unavailable("Камера не найдена. Код можно ввести вручную."); return; }
            Camera.CameraInfo info = new Camera.CameraInfo();
            Camera.getCameraInfo(id,info);
            camera = Camera.open(id);
            if (camera == null) { unavailable("Камера сейчас недоступна."); return; }
            Camera.Parameters params = camera.getParameters();
            params.setPreviewFormat(ImageFormat.NV21);
            List<String> modes = params.getSupportedFocusModes();
            if (modes != null && modes.contains(Camera.Parameters.FOCUS_MODE_CONTINUOUS_PICTURE))
                params.setFocusMode(Camera.Parameters.FOCUS_MODE_CONTINUOUS_PICTURE);
            else if (modes != null && modes.contains(Camera.Parameters.FOCUS_MODE_CONTINUOUS_VIDEO))
                params.setFocusMode(Camera.Parameters.FOCUS_MODE_CONTINUOUS_VIDEO);
            Camera.Size target = previewSize(params.getSupportedPreviewSizes());
            if (target != null) params.setPreviewSize(target.width,target.height);
            try { camera.setParameters(params); }
            catch (RuntimeException rejected) {
                Camera.Parameters safe = camera.getParameters();
                if (safe.getPreviewFormat() != ImageFormat.NV21) { safe.setPreviewFormat(ImageFormat.NV21); camera.setParameters(safe); }
            }
            Camera.Size actual = camera.getParameters().getPreviewSize();
            w=actual.width; h=actual.height;
            int rot=getWindowManager().getDefaultDisplay().getRotation();
            int device=rot==Surface.ROTATION_90?90:rot==Surface.ROTATION_180?180:rot==Surface.ROTATION_270?270:0;
            displayDegrees=info.facing==Camera.CameraInfo.CAMERA_FACING_FRONT?
                (360-(info.orientation+device)%360)%360:(info.orientation-device+360)%360;
            camera.setDisplayOrientation(displayDegrees);
            fitPreview();
            camera.setPreviewTexture(preview.getSurfaceTexture());
            camera.startPreview();
            retry.setVisibility(View.GONE);
            message.setText("Помести весь QR-код с экрана ПК в кадр. Распознавание идёт на телефоне.");
            if (Camera.Parameters.FOCUS_MODE_AUTO.equals(camera.getParameters().getFocusMode())) {
                try { camera.autoFocus(null); } catch(RuntimeException ignored) {}
                preview.setOnClickListener(v -> {
                    if (camera!=null) try { camera.autoFocus(null); } catch(RuntimeException ignored) {}
                });
            }
            requestFrame();
        } catch (Exception failure) {
            closeCamera(); unavailable("Не удалось открыть камеру. Закрой другие приложения с камерой или введи код вручную.");
        }
    }
    private void fitPreview() {
        if (w<=0 || h<=0 || frame.getWidth()==0 || frame.getHeight()==0) return;
        int pw=(displayDegrees%180==0)?w:h, ph=(displayDegrees%180==0)?h:w;
        float scale=Math.min(frame.getWidth()/(float)pw,frame.getHeight()/(float)ph);
        int targetW=Math.max(1,Math.round(pw*scale)), targetH=Math.max(1,Math.round(ph*scale));
        FrameLayout.LayoutParams p=(FrameLayout.LayoutParams)preview.getLayoutParams();
        if (p!=null && (p.width!=targetW||p.height!=targetH)) {
            p.width=targetW;p.height=targetH;p.gravity=Gravity.CENTER;preview.setLayoutParams(p);
        }
    }
    private void requestFrame() {
        final Camera session=camera;
        final int generation=epoch,width=w,height=h;
        if (session==null || !resumed || finished) return;
        try {
            session.setOneShotPreviewCallback((data,source) -> {
                if (session!=camera || generation!=epoch || !resumed || finished) return;
                worker.execute(() -> {
                    String text=null; boolean wrong=false;
                    try {
                        text=QrFrames.decode(data,width,height);
                        if(text!=null) {
                            if(text.length()>4096) { wrong=true; text=null; }
                            else { try { CloudClient.parse(text); } catch(Exception invalid) { wrong=true; text=null; } }
                        }
                    } catch(RuntimeException ignored) {}
                    final String pair=text; final boolean otherCode=wrong;
                    main.post(() -> {
                        if (generation!=epoch || session!=camera || !resumed || finished || isFinishing()) return;
                        if (pair!=null) {
                            finished=true;
                            setResult(RESULT_OK,new Intent().putExtra("pair",pair)); finish();
                        } else {
                            if (otherCode) message.setText("Это другой QR-код. Покажи код подключения из окна на ПК.");
                            main.postDelayed(() -> { if(generation==epoch) requestFrame(); },otherCode?350:100);
                        }
                    });
                });
            });
        } catch(RuntimeException e) {
            closeCamera(); unavailable("Поток камеры остановился. Попробуй ещё раз или введи код вручную.");
        }
    }
    private void closeCamera() {
        ++epoch;
        final Camera old=camera;camera=null;
        if (old!=null) {
            try { old.setOneShotPreviewCallback(null); } catch(RuntimeException ignored) {}
            try { old.stopPreview(); } catch(RuntimeException ignored) {}
            try { old.release(); } catch(RuntimeException ignored) {}
        }
    }
    @Override protected void onPause() { resumed=false; closeCamera(); main.removeCallbacksAndMessages(null); super.onPause(); }
    @Override protected void onDestroy() { closeCamera(); worker.shutdownNow(); super.onDestroy(); }
    @Override public void onSurfaceTextureAvailable(SurfaceTexture t,int width,int height){ startIfReady(); }
    @Override public void onSurfaceTextureSizeChanged(SurfaceTexture t,int width,int height){}
    @Override public boolean onSurfaceTextureDestroyed(SurfaceTexture t){ closeCamera();return true; }
    @Override public void onSurfaceTextureUpdated(SurfaceTexture t){}
}
