package com.toha.homecloud;

import com.google.zxing.BinaryBitmap;
import com.google.zxing.DecodeHintType;
import com.google.zxing.LuminanceSource;
import com.google.zxing.PlanarYUVLuminanceSource;
import com.google.zxing.ReaderException;
import com.google.zxing.common.HybridBinarizer;
import com.google.zxing.qrcode.QRCodeReader;
import java.util.EnumMap;
import java.util.Map;

/** CPU-only decoder. Reads the camera luminance plane; never sends or stores camera frames. */
final class QrFrames {
    private QrFrames() {}
    static String decode(byte[] nv21, int width, int height) {
        if (nv21 == null || width < 24 || height < 24 || (long) width * height > nv21.length) return null;
        final LuminanceSource src = new PlanarYUVLuminanceSource(nv21, width, height, 0, 0, width, height, false);
        final Map<DecodeHintType,Object> hints = new EnumMap<>(DecodeHintType.class);
        hints.put(DecodeHintType.TRY_HARDER, Boolean.TRUE);
        QRCodeReader reader = new QRCodeReader();
        try {
            return reader.decode(new BinaryBitmap(new HybridBinarizer(src)), hints).getText();
        } catch (ReaderException notFound) {
            reader.reset();
            try {
                return reader.decode(new BinaryBitmap(new HybridBinarizer(src.invert())), hints).getText();
            } catch (ReaderException notFoundEither) { return null; }
        } finally { reader.reset(); }
    }
}
