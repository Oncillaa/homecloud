package com.toha.homecloud;
import java.nio.file.*;
import java.util.Arrays;
import com.google.zxing.BarcodeFormat;
import com.google.zxing.qrcode.QRCodeWriter;
import com.google.zxing.common.BitMatrix;
/** Synthetic interoperability fixtures only; never use these keys for an actual session. */
public class QrSmoke {
    static String repeat(String value,int count){StringBuilder b=new StringBuilder();for(int i=0;i<count;i++) b.append(value);return b.toString();}
    static String fixture = "homecloud://pair?v=1&url=https%3A%2F%2F192.168.10.11%3A8777&token="+repeat("A",43)+"&pin="+repeat("ab",32);
    static void same(String expected, String actual) { if (!java.util.Objects.equals(expected,actual)) throw new AssertionError("Unexpected QR payload"); }
    static void cases(byte[] square) {
        int n=(int)Math.sqrt(square.length);
        if(n*n!=square.length)throw new AssertionError("Not square");
        for (int angle=0;angle<4;++angle) {
            same(fixture,QrFrames.decode(square,n,n));
            byte[] inv=new byte[n*n], rot=new byte[n*n];
            for(int y=0;y<n;y++) for(int x=0;x<n;x++) {
                inv[n*y+x]=(byte)~square[n*y+x];
                rot[n*x+(n-1-y)]=square[n*y+x];
            }
            same(fixture,QrFrames.decode(inv,n,n));
            square=rot;
        }
    }
    public static void main(String[] args) throws Exception {
        cases(Files.readAllBytes(Paths.get(args[0])));
        BitMatrix encoded = new QRCodeWriter().encode(fixture,BarcodeFormat.QR_CODE,480,480);
        byte[] raw=new byte[480*480];
        for(int y=0;y<480;y++) for(int x=0;x<480;x++) raw[y*480+x]=(byte)(encoded.get(x,y)?25:255);
        cases(raw);
        final int width=1280,height=720;
        byte[] nv21=new byte[width*height*3/2]; Arrays.fill(nv21,(byte)148);
        for(int y=0;y<480;y++) System.arraycopy(raw,y*480,nv21,(y+120)*width+400,480);
        same(fixture,QrFrames.decode(nv21,width,height));
        Arrays.fill(nv21,(byte)100);same(null,QrFrames.decode(nv21,width,height));
        same(null,QrFrames.decode(new byte[4],640,480)); same(null,QrFrames.decode(null,0,0));
        System.out.println("Passed: host-rendered QR and ZXing fixtures, all four orientations, inverse polarity, 720p simulated preview, blank and short frame.");
    }
}
