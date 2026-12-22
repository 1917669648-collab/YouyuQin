package cn.youyuqin.mobile;

import android.content.*;
import android.graphics.*;
import android.net.Uri;
import java.io.*;
import java.nio.file.Files;
import java.util.*;

final class Backup {
 final Context app;
 final SharedPreferences prefs,piano;
 static final String CORNER="v1_[0-9]{1,5}_[0-9]{1,5}_[0-3]_[0-7]";
 Backup(Context c){
  app=c.getApplicationContext();prefs=app.getSharedPreferences("library",0);piano=app.getSharedPreferences("piano",0);
 }
 static File cover(Context c){
  return new File(c.getFilesDir(),c.getSharedPreferences("library",0).getBoolean("altCover",false)?"restore.png":"cover.png");
 }
 static boolean known(String id,Properties p){
  return Arrays.asList(Main.SAMPLES).contains(id)||id.matches(Archive.SONG)&&p.containsKey("file."+id);
 }
 String run(Uri uri,boolean restore)throws Exception{
  File tmp=Files.createTempDirectory(app.getCacheDir().toPath(),"backup-").toFile();
  File zip=new File(tmp,"data.zip");
  try{
   if(!restore)return save(zip,uri);
   try(InputStream in=uri==null?new FileInputStream(Updater.snapshot(app)):app.getContentResolver().openInputStream(uri);OutputStream out=new FileOutputStream(zip)){
    Archive.copy(in,out,Archive.LIMIT+8*Archive.MB,null);
   }
   Properties p=Archive.unpack(zip,tmp);
   return merge(tmp,p);
  }finally{
   File[] files=tmp.listFiles();if(files!=null)for(File f:files)f.delete();tmp.delete();
  }
 }
 int snapshot(File zip)throws Exception{
  Properties p=new Properties();Map<String,File> files=new TreeMap<>();
  File[] all=Song.folder(app).listFiles();if(all==null)throw new IOException();
  for(File f:all)if(f.getName().endsWith(".json")){
   Archive.require(f.getName().matches(Archive.SONG));files.put(f.getName(),f);
  }
  int count=files.size();
  Set<String> ids=new HashSet<>(files.keySet());ids.addAll(Arrays.asList(Main.SAMPLES));
  Groups.read(prefs.getString(Groups.KEY,"")).exportTo(p,ids);
  if(!prefs.getString("photo","").isEmpty())files.put("cover.png",cover(app));
  Theme skin=new Theme(prefs.getAll());
  p.setProperty("jade",""+skin.jade);p.setProperty("sync",""+skin.sync);p.setProperty("hud",""+skin.hud);
  for(String key:prefs.getAll().keySet())if(key.startsWith("star")&&prefs.getBoolean(key,false)){
   String id=key.substring(4);
   if(files.containsKey(id)||Arrays.asList(Main.SAMPLES).contains(id))p.setProperty(key,"1");
  }
  for(Map.Entry<String,?> e:piano.getAll().entrySet())if(e.getKey().matches(CORNER))p.setProperty(e.getKey(),e.getValue().toString());
  Archive.write(zip,files,p);
  return count;
 }
 String save(File zip,Uri uri)throws Exception{
  int count=snapshot(zip);
  try(InputStream in=new FileInputStream(zip);OutputStream out=app.getContentResolver().openOutputStream(uri,"wt")){
   Archive.copy(in,out,Archive.LIMIT+8*Archive.MB,null);
  }
  return "备份完成 · "+count+" 份本地曲谱及收藏、分组、主题、校准";
 }
 String merge(File tmp,Properties p)throws Exception{
  SharedPreferences.Editor lib=prefs.edit(),cal=piano.edit();
  for(String key:new String[]{"jade","sync","hud"}){
   String v=p.getProperty(key);Archive.require("true".equals(v)||"false".equals(v));lib.putBoolean(key,Boolean.parseBoolean(v));
  }
  Set<String> profiles=new HashSet<>();List<File> songs=new ArrayList<>();int stars=0;
  for(String key:p.stringPropertyNames()){
   if(key.startsWith("star")){Archive.require(known(key.substring(4),p)&&"1".equals(p.getProperty(key)));lib.putBoolean(key,true);stars++;}
   if(key.matches(CORNER))profiles.add(key.substring(0,key.length()-2));
   if(key.startsWith("file.local-")){
    String id=key.substring(5);File f=new File(tmp,id);
    Song s=Song.read(id,Song.bytes(new FileInputStream(f)));Plan.frames(s.score(100));songs.add(f);
   }
  }
  Set<String> ids=new HashSet<>(Arrays.asList(Main.SAMPLES));
  for(File file:songs)ids.add(file.getName());
  Groups groups=Groups.read(prefs.getString(Groups.KEY,""));
  groups.merge(p,ids);
  if(p.containsKey(Groups.KEY))lib.putString(Groups.KEY,groups.encode());
  for(String prefix:profiles){
   String[] dim=prefix.split("_");float[] points=new float[8];
   for(int i=0;i<8;i++){String k=prefix+"_"+i;points[i]=Float.parseFloat(p.getProperty(k));cal.putFloat(k,points[i]);}
   Archive.require(Plan.valid(points,Integer.parseInt(dim[1]),Integer.parseInt(dim[2])));
  }
  File image=new File(tmp,"cover.png");
  if(image.exists()){
   BitmapFactory.Options opts=new BitmapFactory.Options();opts.inJustDecodeBounds=true;
   BitmapFactory.decodeFile(image.getPath(),opts);
   Archive.require("image/png".equals(opts.outMimeType)&&opts.outWidth>0&&opts.outHeight>0&&Math.max(opts.outWidth,opts.outHeight)<=4096);
   opts.inJustDecodeBounds=false;opts.inSampleSize=4;
   Bitmap b=BitmapFactory.decodeFile(image.getPath(),opts);Archive.require(b!=null);b.recycle();
   boolean alt=!prefs.getBoolean("altCover",false);
   Files.move(image.toPath(),new File(app.getFilesDir(),alt?"restore.png":"cover.png").toPath(),java.nio.file.StandardCopyOption.REPLACE_EXISTING);
   lib.putBoolean("altCover",alt).putString("photo",""+System.currentTimeMillis());
  }else lib.putString("photo","");
  List<File> added=new ArrayList<>();
  Map<String,?> oldCal=piano.getAll(),oldLib=prefs.getAll();
  try{
   for(File f:songs){
    File dst=new File(Song.folder(app),f.getName());if(dst.exists())continue;
    Files.move(f.toPath(),dst.toPath());added.add(dst);
   }
   if(!cal.commit()||!lib.commit())throw new IOException();
  }catch(Exception ex){
   for(File f:added)f.delete();
   rollback(piano,oldCal);rollback(prefs,oldLib);throw ex;
  }
  return "恢复完成 · 新增 "+added.size()+" 份，重复 "+(songs.size()-added.size())+" 份，合并 "+stars+" 个收藏，现有 "+groups.sets.size()+" 个分组、"+profiles.size()+" 组校准";
 }
 static void rollback(SharedPreferences sp,Map<String,?> snapshot){
  SharedPreferences.Editor ed=sp.edit().clear();
  for(Map.Entry<String,?> e:snapshot.entrySet()){
   String k=e.getKey();Object v=e.getValue();
   if(v instanceof Boolean)ed.putBoolean(k,(Boolean)v);
   else if(v instanceof Integer)ed.putInt(k,(Integer)v);
   else if(v instanceof Float)ed.putFloat(k,(Float)v);
   else if(v instanceof String)ed.putString(k,(String)v);
  }
  ed.commit();
 }
}
