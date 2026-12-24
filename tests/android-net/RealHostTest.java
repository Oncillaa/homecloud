package com.toha.homecloud;
import java.io.*;import java.net.*;import java.nio.file.*;import java.util.*;import java.util.concurrent.atomic.*;
import javax.net.ssl.HttpsURLConnection;
public class RealHostTest {
 public static void main(String[] args)throws Exception{
  List<String> lines=Files.readAllLines(Paths.get(args[0]));String host="192.168.53.11";
  int port=new URI(lines.get(0)).getPort();
  CloudClient.Pair pair=CloudClient.parse("homecloud://pair?v=1&url=https%3A%2F%2F"+host+"%3A"+port+"&token="+lines.get(2)+"&pin="+lines.get(1));
  CloudClient cl=new CloudClient(pair,(u,h)->(HttpsURLConnection)new URL("https","127.0.0.1",port,u.getFile()).openConnection(Proxy.NO_PROXY));
  boolean sane=cl.info().getLong("max_upload")==CloudClient.MAX_UPLOAD && cl.list("").getJSONArray("entries").length()==0;
  if(!sane)throw new AssertionError();
  String dir="Мои файлы", name="звук + # & 1.bin";
  cl.mkdir("",dir);
  byte[] data=new byte[512321];new Random().nextBytes(data);
  for(boolean known:new boolean[]{false,true}){
   String file=(known?"len":"chunk")+name;
   cl.upload(dir,file,new ByteArrayInputStream(data),known?(long)data.length:-1L,null,null);
   ByteArrayOutputStream out=new ByteArrayOutputStream();if(cl.download(dir+"/"+file,out,null,null)!=data.length || !Arrays.equals(data,out.toByteArray()))throw new AssertionError("roundtrip");
   try{cl.upload(dir,file,new ByteArrayInputStream(data),data.length,null,null);throw new AssertionError("unexpected overwrite");}catch(IOException ok){}
  }
  cl.upload(dir,"empty",new ByteArrayInputStream(new byte[0]),0,null,null);
  AtomicBoolean flag=new AtomicBoolean(false);
  try{
   cl.upload(dir,"cancelled",new ByteArrayInputStream(new byte[1024*1024]),-1L,flag,(done,total)->{if(done>0)flag.set(true);});throw new AssertionError("cancelled upload completed");
  }catch(InterruptedIOException ok){}
  Thread.sleep(150);
  org.json.JSONArray items=cl.list(dir).getJSONArray("entries");
  if(items.length()!=3)throw new AssertionError("cancelled upload must be discarded: "+items);
  System.out.println("OK actual host API: session info, nested Cyrillic folder, 2 byte-exact round trips (fixed/chunked), duplicate rejection, empty file, interrupted chunked upload left no visible partial file");
 }
}
