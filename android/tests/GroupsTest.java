package cn.youyuqin.mobile;
import java.util.*;
import java.io.*;
import java.nio.file.*;
import java.security.MessageDigest;

public class GroupsTest {
 static void check(boolean ok){if(!ok)throw new AssertionError();}
 static void reject(Runnable r){
  try{r.run();throw new AssertionError("expected rejection");}catch(IllegalArgumentException expected){}
 }
 static void archives(Path temp)throws Exception{
  File song=temp.resolve("input").toFile(),zip=temp.resolve("test.zip").toFile();
  byte[] data=Files.readAllBytes(Paths.get("assets/letters.json"));Files.write(song.toPath(),data);
  String local="local-"+Archive.hex(MessageDigest.getInstance("SHA-256").digest(data))+".json";
  Set<String> ids=new HashSet<>(Arrays.asList(local,"letters.json","star.json"));
  Properties settings=new Properties();
  for(String key:new String[]{"jade","sync","hud"})settings.setProperty(key,"true");
  settings.setProperty("star"+local,"1");settings.setProperty("starletters.json","1");
  Groups device=new Groups();device.create("常听",null);device.toggle("常听","star.json");
  device.create("只在本机",null);
  for(int v=0;v<2;v++){
   if(v==1){
    Groups src=new Groups();src.create("常听",null);src.create("合奏 ✨",null);src.create("空组",null);
    src.toggle("常听",local);src.toggle("合奏 ✨",local);src.toggle("常听","letters.json");
    src.exportTo(settings,ids);
   }
   Archive.write(zip,Collections.singletonMap(local,song),settings);
   Properties restored=Archive.unpack(zip,Files.createTempDirectory(temp,"restore").toFile());
   String before=device.encode();
   device.merge(restored,ids);device.merge(restored,ids);
   if(v==0)check(before.equals(device.encode()));
   check(restored.getProperty("star"+local).equals("1")&&restored.getProperty("starletters.json").equals("1"));
   check(device.sets.containsKey("只在本机"));
  }
  Groups g=Groups.read(device.encode());
  check(g.sets.get("常听").equals(ids)&&g.sets.get("合奏 ✨").contains(local)&&g.sets.get("空组").isEmpty());
  reject(()->g.create(" 常听 ",null));reject(()->g.create("喜欢",null));
  g.create("演出","常听");g.sets.remove("演出");
  check(g.sets.get("合奏 ✨").contains(local));
  g.removeSong(local);check(g.sets.get("合奏 ✨").isEmpty());
  settings.setProperty(Groups.KEY,"无效\tmissing.json");reject(()->g.merge(settings,ids));
  reject(()->Groups.read("坏\t../x.json"));reject(()->Groups.read("重复\n重复"));
 }
 static void modes(){
  for(int mode=0;mode<=3;mode++){
   Playlist p=new Playlist();p.configure(mode);
   p.visible.addAll(Arrays.asList("A","C","E"));
   check(Objects.equals(p.next("A",true),mode==0?null:mode==3?"A":"C"));
   check(Objects.equals(p.next("E",true),mode<=1?null:mode==2?"A":"E"));
   check(p.next("X",false).equals("A"));check(p.previous("X").equals("E"));
   p.toggle("X");p.toggle("Y");check(p.next("C",false).equals("X"));
   check(p.pending.size()==2);p.started("X");check(p.next("X",false).equals("Y"));p.started("Y");
   check(p.next("Y",false).equals(mode==3?"C":"E"));
   check(p.previous("Y").equals("C"));
   p.visible.clear();check(p.next("Y",false)==null&&p.previous("Y")==null);
   p.visible.add("Z");check(p.next("Y",false).equals("Z"));
   p.visible.add(0,"B");check(p.next("Z",false)==null?mode==1:mode!=1);
  }
 }
 public static void main(String[] args)throws Exception{
  Path temp=Files.createTempDirectory("groups");
  try{archives(temp);modes();}finally{
   try(java.util.stream.Stream<Path> paths=Files.walk(temp)){paths.sorted(Comparator.reverseOrder()).forEach(p->p.toFile().delete());}
  }
  System.out.println("Legacy + grouped archives, favorites, merged groups and four playback modes passed");
 }
}
