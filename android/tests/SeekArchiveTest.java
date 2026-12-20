package cn.youyuqin.mobile;
import java.util.*;
import java.util.zip.*;
import java.nio.file.*;
import java.security.*;
import java.io.*;

public class SeekArchiveTest {
 static void check(boolean yes){if(!yes)throw new AssertionError();}
 static void seek(){
  for(int rate:new int[]{50,75,100,125,150}){
   ArrayList<Plan.Batch> notes=Plan.parse("D@100|DAQ0|UA180|DW100|UW150|UQ2500|DZ700|UZ300",120,500,rate);
   ArrayList<Plan.Batch> frames=Plan.frames(notes);
   for(int ms=0;ms<=Arrange.end(notes);ms++){
    Plan.Cursor c=new Plan.Cursor(frames,ms);Set<Integer> keys=new HashSet<>();
    int next=Integer.MAX_VALUE;
    for(Plan.Batch b:notes)for(Plan.Hit h:b.hits){
     if(h.at<=ms&&ms<h.until)keys.add(h.key);
     if(h.at>ms)next=Math.min(next,h.at);
    }
    if(keys.isEmpty()){check(c.first==null?next==Integer.MAX_VALUE:c.first.at==next);continue;}
    check(c.first.at==ms&&c.first.end>ms&&c.first.end-ms<=450);
    for(Plan.Hit h:c.first.hits)check(keys.remove(h.key)&&h.until>ms);
    check(keys.isEmpty());
    if(c.index+1<frames.size())check(frames.get(c.index+1).at>=c.first.end);
   }
  }
 }
 static void reject(File f,Path tmp)throws Exception{
  try{Archive.unpack(f,Files.createTempDirectory(tmp,"bad").toFile());throw new AssertionError();}
  catch(IOException|IllegalArgumentException good){}
 }
 static void archive(Path tmp)throws Exception{
  File data=tmp.resolve("song").toFile(),zip=tmp.resolve("out.zip").toFile();
  byte[] b="demo".getBytes("UTF-8");Files.write(data.toPath(),b);
  String name="local-"+Archive.hex(MessageDigest.getInstance("SHA-256").digest(b))+".json";
  Properties p=new Properties();p.setProperty("star"+name,"1");p.setProperty("jade","true");
  Archive.write(zip,Collections.singletonMap(name,data),p);
  Path unpacked=Files.createDirectory(tmp.resolve("ok"));
  check(Archive.unpack(zip,unpacked.toFile()).equals(p));check(Arrays.equals(b,Files.readAllBytes(unpacked.resolve(name))));
  try(RandomAccessFile raf=new RandomAccessFile(zip,"rw")){raf.setLength(raf.length()-20);}
  reject(zip,tmp);
  Archive.write(zip,Collections.singletonMap(name.substring(0,6)+"f"+name.substring(7),data),new Properties());
  reject(zip,tmp);
  try(ZipOutputStream z=new ZipOutputStream(new FileOutputStream(zip))){
   z.putNextEntry(new ZipEntry("../escape"));z.write(b);
  }
  reject(zip,tmp);check(!Files.exists(tmp.resolve("escape")));
  try{Archive.copy(new ByteArrayInputStream(b),new ByteArrayOutputStream(),2,null);throw new AssertionError();}
  catch(IllegalArgumentException expected){}
 }
 public static void main(String[] args)throws Exception{
  seek();Path tmp=Files.createTempDirectory("yyqtest");
  try{archive(tmp);}finally{
   try(java.util.stream.Stream<Path> paths=Files.walk(tmp)){
    paths.sorted(Comparator.reverseOrder()).forEach(f->f.toFile().delete());
   }
  }
  System.out.println("Seek at every millisecond across five rates; archive roundtrip and rejection tests passed");
 }
}
