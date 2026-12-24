# In-app QR pairing
Tap **Сканировать QR** after opening the connection screen and point the camera at the code on the Windows host. Grant camera access when asked. No Play Services, Google account, photo-storage permission, gallery export, network scanning service or model download is involved. If the camera is absent, occupied or denied, tap **Ввести код вручную** and paste the full connection code from Windows instead.

Frames exist in RAM only; no QR contents or credentials are logged. Frames are sampled one at a time in NV21, decoded on a single worker, and the camera is released on pause. The QR text is validated by the same strict, local LAN-pair parser used by manual entry before being returned to the calling Activity. Scanning does not open a URL. Permission is requested on opening the scanner, not application start.

**Pinned dependency:** unmodified ZXing core 3.5.3, `com.google.zxing:core:3.5.3`. Maven Central binary and SHA-1 were fetched together and compared; SHA-256 pin is enforced by the included smoke test. Official tagged license is included in `app/src/main/assets/licenses/ZXing-LICENSE.txt`. Source: https://github.com/zxing/zxing/tree/zxing-3.5.3 ; binary: https://repo.maven.apache.org/maven2/com/google/zxing/core/3.5.3/core-3.5.3.jar .

Run `sh qr-tests/run.sh` from the Android directory (JDK with compiler, Node). Tests use only synthetic data and exercise the real Windows QR generator plus the decoder used in the camera Activity. These tests are not a physical camera test.
