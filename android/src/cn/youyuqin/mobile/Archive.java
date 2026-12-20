package cn.youyuqin.mobile;

import java.io.*;
import java.nio.file.Files;
import java.security.MessageDigest;
import java.util.*;
import java.util.zip.*;

// Only these names can be written into the private staging directory.
final class Archive {
 static final int MB=1024*1024, LIMIT=256*MB, MAX_FILES=5000;
 static final String SONG="local-[0-9a-f]{64}[.]json";
 static int limit(String name){
  if(name.equals("settings.properties"))return 2*MB;
  if(name.equals("cover.png"))return 24*MB;
  if(name.matches(SONG))return 4*MB;
  throw new IllegalArgumentException("备份包含未知文件");
 }
 static void require(boolean ok){if(!ok)throw new IllegalArgumentException("备份损坏、过大或版本不兼容");}
 static long copy(InputStream in,OutputStream out,long max,MessageDigest hash)throws IOException{
  byte[] b=new byte[32768];long n=0;
  for(int k;(k=in.read(b))!=-1;){
   n+=k;require(n<=max);
   if(hash!=null)hash.update(b,0,k);
   out.write(b,0,k);
  }
  return n;
 }
 static String hex(byte[] data){
  StringBuilder s=new StringBuilder();
  for(byte b:data)s.append(String.format(Locale.ROOT,"%02x",b&255));
  return s.toString();
 }
 static void write(File file,Map<String,File> files,Properties settings)throws Exception{
  require(files.size()<=MAX_FILES);
  settings.setProperty("format","YouyuQinM-1");
  long left=LIMIT;
  try(ZipOutputStream out=new ZipOutputStream(new BufferedOutputStream(new FileOutputStream(file)))){
   for(Map.Entry<String,File> pair:files.entrySet()){
    String name=pair.getKey();MessageDigest digest=MessageDigest.getInstance("SHA-256");
    out.putNextEntry(new ZipEntry(name));
    try(InputStream in=new FileInputStream(pair.getValue())){
     left-=copy(in,out,Math.min(left,limit(name)),digest);
    }
    out.closeEntry();settings.setProperty("file."+name,hex(digest.digest()));
   }
   ByteArrayOutputStream data=new ByteArrayOutputStream();settings.store(data,null);
   require(data.size()<=Math.min(left,2*MB));
   out.putNextEntry(new ZipEntry("settings.properties"));data.writeTo(out);out.closeEntry();
  }
 }
 static Properties unpack(File archive,File folder)throws Exception{
  Set<String> names=new HashSet<>();long left=LIMIT;
  Map<String,String> hashes=new HashMap<>();
  try(ZipFile zip=new ZipFile(archive)){
   require(zip.size()<=MAX_FILES+1);
   Enumeration<? extends ZipEntry> entries=zip.entries();
   while(entries.hasMoreElements()){
    ZipEntry e=entries.nextElement();String name=e.getName();
    int cap=limit(name);
    require(names.add(name)&&e.getSize()>0&&e.getSize()<=Math.min(left,cap));
    MessageDigest digest=MessageDigest.getInstance("SHA-256");CRC32 crc=new CRC32();
    try(InputStream in=zip.getInputStream(e);OutputStream out=new CheckedOutputStream(Files.newOutputStream(new File(folder,name).toPath(),java.nio.file.StandardOpenOption.CREATE_NEW),crc)){
     long count=copy(in,out,e.getSize(),digest);
     require(count==e.getSize()&&crc.getValue()==e.getCrc());left-=count;
    }
    if(!name.equals("settings.properties"))hashes.put(name,hex(digest.digest()));
   }
  }
  Properties p=new Properties();
  try(InputStream in=new FileInputStream(new File(folder,"settings.properties"))){p.load(in);}
  require("YouyuQinM-1".equals(p.getProperty("format")));
  for(String key:p.stringPropertyNames())if(key.startsWith("file.")){
   String name=key.substring(5);String hash=hashes.remove(name);
   require(p.getProperty(key).equals(hash));
   if(!name.equals("cover.png"))require(name.equals("local-"+hash+".json"));
  }
  require(hashes.isEmpty());return p;
 }
}
