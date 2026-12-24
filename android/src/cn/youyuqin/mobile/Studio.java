package cn.youyuqin.mobile;
import android.content.*;
import android.content.pm.ActivityInfo;
import android.net.Uri;
import java.util.*;
import java.io.*;
import org.json.*;

// A separate rehearsal session. It never arms Piano or consumes the queue.
final class Studio {
 final Main a;
 final Preview player=new Preview();
 boolean open;
 int generation;
 String id,name,instrument;
 Studio(Main activity){a=activity;}
 void emit(String kind,Object... pairs){
  JSONObject m=Main.obj(pairs);
  try{m.put("studio",kind);}catch(Exception ignored){return;}
  a.post(m.toString());
 }
 void pause(){generation++;player.stop();if(open)emit("stop");}
 void tick(){if(player.active)emit("pos","ms",player.position);}
 File bank(int i){return new File(a.getDir("banks",0),LocalBank.IDS[i]+".yyqpcm");}
 void banks(){
  JSONObject list=new JSONObject();
  for(int i=0;i<LocalBank.IDS.length;i++)if(bank(i).isFile())try{list.put(""+i,LocalBank.NAMES[i]);}catch(Exception ignored){}
  emit("banks","list",list);
 }
 void importBank(Uri uri){
  if(!open)return;
  a.worker.execute(()->{
   File tmp=null;
   try(InputStream input=a.getContentResolver().openInputStream(uri)){
    tmp=File.createTempFile("pcm",".tmp",a.getDir("banks",0));
    try(FileOutputStream out=new FileOutputStream(tmp)){
     int total=0;byte[] block=new byte[32768];
     for(int n;(n=input.read(block))!=-1;){if((total+=n)>33554432)throw new IOException();out.write(block,0,n);}
    }
    int index;
    try(InputStream f=new FileInputStream(tmp)){index=new LocalBank(f).id;}
    if(!tmp.renameTo(bank(index)))throw new IOException();
    a.runOnUiThread(()->{if(open){banks();a.message("已导入 "+LocalBank.NAMES[index]);}});
   }catch(Exception e){a.runOnUiThread(()->a.message("导入失败，请选择完整的 .yyqpcm 音源"));}
   finally{if(tmp!=null)tmp.delete();}
  });
 }
 void handle(String cmd,JSONObject msg)throws Exception{
  if(cmd.equals("studioClose")){
   if(open){pause();open=false;a.setRequestedOrientation(ActivityInfo.SCREEN_ORIENTATION_UNSPECIFIED);a.publish(false);}return;
  }
  if(cmd.equals("studioStop")){pause();return;}
  if(a.armed()||a.busy||!a.foreground){a.message("请先结束游戏演奏或其他操作");return;}
  if(cmd.equals("studioOpen")){
   if(open||a.current==null)return;
   id=a.selected;name=a.current.name;instrument=a.current.instrument;
   if(a.preview.active){a.offset=a.preview.position;a.preview.stop();}
   int ticket=++generation;
   a.worker.execute(()->{
    try{
     ArrayList<Plan.Batch> plan=Song.open(a,id).score(100);
     JSONArray rows=new JSONArray();
     for(Plan.Batch b:plan)for(Plan.Hit h:b.hits)rows.put(new JSONArray().put(h.key).put(h.at).put(h.until));
     String payload=Main.obj("studio","open","rows",rows,"name",name).toString();
     a.runOnUiThread(()->{
      if(ticket!=generation||a.isDestroyed()||!a.foreground||!id.equals(a.selected)||a.armed()||a.busy)return;
      open=true;a.setRequestedOrientation(ActivityInfo.SCREEN_ORIENTATION_SENSOR_LANDSCAPE);
      a.post(payload);banks();
     });
    }catch(Exception e){a.runOnUiThread(()->a.message(a.error(e)));}
   });return;
  }
  if(!open)return;
  generation++;player.stop();
  if(cmd.equals("studioBank")){
   a.startActivityForResult(new Intent(Intent.ACTION_OPEN_DOCUMENT).addCategory(Intent.CATEGORY_OPENABLE).setType("*/*").putExtra(Intent.EXTRA_ALLOW_MULTIPLE,true),12);return;
  }
  boolean export=cmd.equals("studioExport");
  if(!export&&!cmd.equals("studioPlay"))return;
  String notes=msg.getString("notes");int ticket=generation;
  int from=msg.optInt("at"),end=msg.optInt("end"),loop=msg.optInt("loop",-1),tone=msg.optInt("tone",-1);
  a.worker.execute(()->{
   try{
    ArrayList<Plan.Batch> plan=Plan.read(notes,120,500);
    if(export){
     byte[] bytes=Main.obj("name",name+" · 工作室","instrument",instrument,"type","midi","ticks",500,"bpm",120,"notes",notes).toString().getBytes("UTF-8");
     Plan.need(bytes.length<=4194304,"导出超过 4 MB");
     a.runOnUiThread(()->{
      if(ticket!=generation||!open)return;
      a.pending=bytes;
      try{a.startActivityForResult(new Intent(Intent.ACTION_CREATE_DOCUMENT).addCategory(Intent.CATEGORY_OPENABLE).setType("application/json").putExtra(Intent.EXTRA_TITLE,"YouyuQin-Studio.json"),9);}
      catch(Exception ex){a.pending=null;a.message("无法选择保存位置");}
     });return;
    }
    Plan.need(from>=0&&from<end&&end<=7200000&&(loop==-1||loop>=0&&loop<=from&&end-loop>=100),"试听区间无效");
    LocalBank sample=null;
    if(tone>=0)try(InputStream stream=new FileInputStream(bank(tone))){sample=new LocalBank(stream);}
    LocalBank sound=sample;
    a.runOnUiThread(()->{
     if(ticket!=generation||!open||!a.foreground||a.armed())return;
     player.range(from,plan,a,()->emit("pos","ms",from),ok->{emit("stop","ended",ok);if(!ok)a.message("试听设备不可用");},loop<0?end+(sound==null?90:1000):end,loop,sound);
    });
   }catch(Exception e){a.runOnUiThread(()->{if(ticket==generation){emit("stop");a.message(a.error(e));}});}
  });
 }
}
