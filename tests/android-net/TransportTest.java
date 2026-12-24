package com.toha.homecloud;
import java.io.*;import java.net.*;import java.security.SecureRandom;import java.util.*;import java.util.concurrent.atomic.*;
import javax.net.ssl.HttpsURLConnection;
public class TransportTest {
  interface Check { void run() throws Exception; }
  static int checks;
  static void ok(boolean b) { if(!b)throw new AssertionError("case "+checks); checks++; }
  static void denies(Check c) throws Exception { try{c.run();throw new AssertionError("expected refusal (case "+checks+")");}catch(IOException e){checks++;} }
  public static void main(String[] args)throws Exception{
    String port=args[0], hex=args[1], host="192.168.53.11", zeros=new String(new char[43]).replace('\0','A');
    String base="homecloud://pair?v=1&url=https%3A%2F%2F"+host+"%3A"+port+"&token="+zeros+"&pin=";
    String good=base+hex;
    CloudClient.Pair pair=CloudClient.parse(good);
    ok(pair.host.equals(host));ok(pair.baseUrl.equals("https://"+host+":"+port));ok(!pair.toString().contains(zeros));
    for(String h:new String[]{"8.8.8.8","127.0.0.1","169.254.10.3","172.32.0.1","172.15.0.1","100.64.0.1","192.168.053.11","192.168.1.999","localhost","[::1]","192.168.0.5%40example.org","192.168.0.5%2Fevil"}){
      denies(()->CloudClient.parse(good.replace(host,h)));
    }
    for(String test:new String[]{good.replace("https%","http%"),good+"#x",good+"&extra=x",good+"&v=1",good.replace("v=1","v=2"),base+hex.toUpperCase(Locale.ROOT),good.replace(zeros,"bad"),good.replace(zeros,zeros.substring(0,42)+"B"),good.replace("://pair?","://pair/xx?"),good.replace("%3A"+port,""),good+"%",good.replace("%3A"+port,"%3A65536")}){
      denies(()->CloudClient.parse(test));
    }
    // TEST ONLY: the logical Wi-Fi peer is mapped to a loopback-only fixture. The real cert has both IP SANs.
    CloudClient.Link link=(u,h)->(HttpsURLConnection)new URL("https","127.0.0.1",Integer.parseInt(port),u.getFile()).openConnection(Proxy.NO_PROXY);
    CloudClient cl=new CloudClient(pair,link);
    ok(cl.info().getString("name").equals("PC"));
    String special="заметки &+? #.txt";
    ok(cl.list(special).getString("path").equals(special));
    ok(cl.mkdir("",special).getString("name").equals(special));
    byte[] data=new byte[212345];new SecureRandom().nextBytes(data);
    for(boolean known:new boolean[]{false,true}){
      String name=(known?"len-":"chunk-")+special; long len=known?data.length:-1;
      AtomicLong progress=new AtomicLong(); CloudClient.Progress p=(done,total)->progress.set(done);
      ok(cl.upload("",name,new ByteArrayInputStream(data),len,null,p).getLong("size")==data.length);
      ok(progress.get()==data.length);
      ByteArrayOutputStream out=new ByteArrayOutputStream();
      ok(cl.download(name,out,null,null)==data.length);
      ok(Arrays.equals(data,out.toByteArray()));
      denies(()->cl.upload("",name,new ByteArrayInputStream(data),len,null,null));
    }
    denies(()->cl.download("missing",new ByteArrayOutputStream(),null,null));
    denies(()->cl.list("redirect"));denies(()->cl.list("oversized"));denies(()->cl.list("invalid"));
    denies(()->cl.upload("","oversize",new ByteArrayInputStream(data),CloudClient.MAX_UPLOAD+1,null,null));
    denies(()->cl.upload("","cancelled",new ByteArrayInputStream(data),-1,new AtomicBoolean(true),null));
    denies(()->cl.download("chunk-"+special,new ByteArrayOutputStream(),new AtomicBoolean(true),null));
    char first=hex.charAt(0)=='0'?'1':'0';
    denies(()->new CloudClient(CloudClient.parse(base+first+hex.substring(1)),link).info());
    denies(()->new CloudClient(CloudClient.parse(good.replace(host,"192.168.53.12")),link).info());
    String badToken=good.replace(zeros,"B"+zeros.substring(1));
    denies(()->new CloudClient(CloudClient.parse(badToken),link).info());
    System.out.println("OK: "+checks+" JVM LAN transport checks, real TLS fixture");
  }
}
