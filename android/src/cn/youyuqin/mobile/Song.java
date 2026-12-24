package cn.youyuqin.mobile;
import java.io.*;
import java.util.*;
import org.json.JSONObject;
import android.content.*;
import android.net.Uri;
import java.security.MessageDigest;
import java.nio.file.Files;

final class Song {
 int duration;String id,name,instrument,type,notes,signature;
 boolean warning;
 double bpm,ticks;
 ArrayList<Plan.Batch> score(int rate){
  Notation n=new Notation();
  String midi=n.convert(type,notes,bpm,signature);
  warning=n.warning||midi.contains("K");
  boolean direct=type.equals("midi");
  return Plan.parse(midi,direct?bpm:60,direct?ticks:10000,rate);
 }
 String meta(){return instrument+"  ·  "+(type.isEmpty()?"yuanqin":type);}
 static byte[] bytes(InputStream input)throws Exception{
  try(InputStream in=input;ByteArrayOutputStream o=new ByteArrayOutputStream()){
   byte[] buf=new byte[8192];int size;while((size=in.read(buf))!=-1){
    Plan.need(size+o.size()<=4*1024*1024,"单个文件上限 4 MB");o.write(buf,0,size);
   }return o.toByteArray();
  }
 }
 static Song read(String id,byte[] data)throws Exception{
  JSONObject o=new JSONObject(new String(data,"UTF-8").replaceFirst("^\\uFEFF",""));
  Song s=new Song();s.id=id;s.type=o.optString("type","").trim();
  s.name=o.optString("name","未命名").trim();if(s.name.isEmpty())s.name="未命名";
  s.instrument=o.optString("instrument","未标注");s.notes=o.getString("notes");
  s.signature=o.optString("time_signature","");s.bpm=o.has("bpm")?o.getDouble("bpm"):120;
  s.ticks=o.has("ticks")?o.getDouble("ticks"):480;return s;
 }
 static File folder(Context c){return c.getDir("music",0);}
 static Song open(Context c,String id)throws Exception{
  InputStream stream=id.startsWith("local-")?new FileInputStream(new File(folder(c),id)):c.getAssets().open(id);
  return read(id,bytes(stream));
 }
 static String add(Context c,Uri uri)throws Exception{
  byte[] raw=bytes(c.getContentResolver().openInputStream(uri));
  return save(c,raw);
 }
 static String save(Context c,byte[] raw)throws Exception{
  Plan.need(raw.length<=4194304,"文件过大");
  StringBuilder digest=new StringBuilder("local-");
  for(byte b:MessageDigest.getInstance("SHA-256").digest(raw))digest.append(String.format(Locale.ROOT,"%02x",b&255));
  String id=digest+".json";File file=new File(folder(c),id);if(file.exists())return null;
  Song s=read(id,raw);if(Edition.STUDIO)s.score(100);else Plan.frames(s.score(100));
  File tmp=File.createTempFile("new",".tmp",folder(c));
  try{Files.write(tmp.toPath(),raw);if(!tmp.renameTo(file))throw new IOException("保存失败");}finally{tmp.delete();}
  return id;
 }
}
