package cn.youyuqin.mobile;
import android.app.*;
import android.content.*;
import android.graphics.*;
import android.graphics.drawable.*;
import android.os.*;
import android.net.Uri;
import android.provider.Settings;
import android.view.*;
import android.webkit.*;
import android.widget.*;
import org.json.*;
import java.io.*;
import java.util.*;
import java.util.concurrent.*;

public class Main extends Activity {
 static int dp(Context c,int v){return Math.round(c.getResources().getDisplayMetrics().density*v);}
 static GradientDrawable bg(Context c,int color,int radius){GradientDrawable g=new GradientDrawable();g.setColor(color);g.setCornerRadius(dp(c,radius));return g;}
 static final String ORIGIN="https://appassets.androidplatform.net";
 static final String HOME=ORIGIN+"/index.html";
 static final String[] SAMPLES={"letters.json","poly.json","mirror.json","moon.json","star.json","check.json","single.json","sustain.json","repeat.json","chord.json"};
 final ExecutorService worker=Executors.newSingleThreadExecutor();
 final Playlist playlist=new Playlist();
 final Preview preview=new Preview();
 final Studio studio=new Studio(this);
 final List<Song> library=new ArrayList<>();
 SharedPreferences prefs;
 WebView web;
 WebMessagePort port;
 Song current;
 ArrayList<Plan.Batch> plan,normal,prepared;
 String touchNotice="";
 int speed,revision,offset;
 Updater updates;
 boolean busy,foreground,loaded;
 String transferStatus="";
 String selected,problem="",status="",jsonList="[]",photoId;
 byte[] pending;
 static JSONObject obj(Object... args){
  JSONObject o=new JSONObject();try{for(int i=0;i<args.length;i+=2)o.put((String)args[i],args[i+1]);}catch(JSONException e){throw new IllegalArgumentException(e);}return o;
 }
 @Override protected void onCreate(Bundle state){
  super.onCreate(state);updates=new Updater(this);prefs=getSharedPreferences("library",0);
  playlist.configure(prefs.getInt("mode",0));
  selected=prefs.getString("id","letters.json");speed=prefs.getInt("speed",100);photoId=prefs.getString("photo","");
  web=new WebView(this);FrameLayout base=new FrameLayout(this);
  base.setFitsSystemWindows(true);base.addView(web,-1,-1);setContentView(base);
  WebSettings w=web.getSettings();w.setJavaScriptEnabled(true);w.setAllowContentAccess(false);w.setAllowFileAccess(false);
  w.setMixedContentMode(WebSettings.MIXED_CONTENT_NEVER_ALLOW);w.setCacheMode(WebSettings.LOAD_NO_CACHE);
  web.setBackgroundColor(new Theme(prefs.getAll()).jade?0xfff6fbf9:0xfffaf9fc);web.setWebViewClient(new WebViewClient(){
   @Override public WebResourceResponse shouldInterceptRequest(WebView view,WebResourceRequest req){
    Uri u=req.getUrl();String path=u.getPath();
    if("https".equals(u.getScheme())&&"appassets.androidplatform.net".equals(u.getAuthority())&&path!=null)try{
     if(path.equals("/cover.png"))return new WebResourceResponse("image/png",null,new FileInputStream(Backup.cover(Main.this)));
     if(path.matches("/(index[.]html|ui[.]css|studio[.]css|app[.]js|studio[.]js|icons[.]js|icon[.]png|qizhi[.]webp|xiao[.]webp)")){
      String mime=path.endsWith(".html")?"text/html":path.endsWith(".js")?"application/javascript":path.endsWith(".css")?"text/css":path.endsWith(".webp")?"image/webp":"image/png";
      return new WebResourceResponse(mime,"UTF-8",getAssets().open("ui"+path));
     }
    }catch(IOException ignored){}
    return new WebResourceResponse("text/plain","UTF-8",new ByteArrayInputStream(new byte[0]));
   }
   @Override public boolean shouldOverrideUrlLoading(WebView v,WebResourceRequest r){return true;}
   @Override public void onPageFinished(WebView v,String url){
    if(!HOME.equals(url)||port!=null)return;
    WebMessagePort[] pair=v.createWebMessageChannel();port=pair[0];
    port.setWebMessageCallback(new WebMessagePort.WebMessageCallback(){
     @Override public void onMessage(WebMessagePort p,WebMessage msg){
      if(isDestroyed()||p!=port)return;
      try{handle(new JSONObject(msg.getData()));}catch(Exception ex){message(error(ex));}
     }
    });
    v.postWebMessage(new WebMessage("init",new WebMessagePort[]{pair[1]}),Uri.parse(ORIGIN));
    publish(true);
   }
  });
    web.loadUrl(HOME);reload();
 }
 void post(String payload){if(port!=null&&!isDestroyed())port.postMessage(new WebMessage(payload));}
 void message(String s){Toast.makeText(this,s,Toast.LENGTH_SHORT).show();}
 String error(Exception e){return e instanceof IllegalArgumentException&&e.getMessage()!=null?e.getMessage():"无法处理文件，请检查格式或权限";}
 boolean armed(){return Piano.current!=null&&Piano.current.armed;}
 void publish(boolean full){
  if(port==null||isDestroyed())return;
  Theme skin=new Theme(prefs.getAll());
  JSONObject state=obj("studioEnabled",Edition.STUDIO,"updates",updates.state(),"transfer",transferStatus,"mode",playlist.mode,"queue",new JSONArray(playlist.pending),"id",selected,"speed",speed,"busy",busy,"loaded",loaded,"problem",problem,"touchNotice",touchNotice,
   "connected",Piano.current!=null,"armed",armed(),"ready",plan!=null,
   "duration",plan==null?0:Arrange.end(plan),"playing",preview.active,"pos",preview.active?preview.position:offset,
   "jade",skin.jade,"sync",skin.sync,"hud",skin.hud,
   "photo",photoId,"lastPlay",getSharedPreferences("piano",0).getString("lastPlay",""),"status",getSharedPreferences("piano",0).getString("status",""),"star",prefs.getBoolean("star"+selected,false));
  if(full){
   JSONArray favorites=new JSONArray();
   for(Song item:library)if(prefs.getBoolean("star"+item.id,false))favorites.put(item.id);
   JSONArray groups=new JSONArray();
   for(Map.Entry<String,Set<String>> e:groups().sets.entrySet())groups.put(obj("name",e.getKey(),"ids",new JSONArray(e.getValue())));
   post(obj("favorites",favorites,"groups",groups).toString());
  }
  post("{\"state\":"+state+(full?",\"songs\":"+jsonList:"")+"}");
 }
 void reload(){
  busy=true;publish(false);
  int ticket=++revision;silence();plan=null;normal=null;prepared=null;touchNotice="";
  worker.execute(()->{
   List<String> ids=new ArrayList<>(Arrays.asList(SAMPLES));File[] files=Song.folder(this).listFiles();
   if(files!=null){Arrays.sort(files,(a,b)->Long.compare(b.lastModified(),a.lastModified()));for(File f:files)if(f.getName().endsWith(".json"))ids.add(f.getName());}
   List<Song> list=new ArrayList<>();JSONArray data=new JSONArray();
   SharedPreferences cache=getSharedPreferences("lengths",0);SharedPreferences.Editor edit=cache.edit();
   for(String id:ids){
    if(Thread.currentThread().isInterrupted())return;
    try{
     Song s=Song.open(this,id);s.duration=cache.getInt(id,-1);
     if(s.duration<0){s.duration=Arrange.end(s.score(100));edit.putInt(id,s.duration);}
     s.notes=null;list.add(s);
     data.put(obj("id",id,"name",s.name,"instrument",s.instrument,"type",s.type.isEmpty()?"yuanqin":s.type,"ms",s.duration));
    }catch(Exception ignored){}
   }
   edit.apply();String serialized=data.toString();
   runOnUiThread(()->{
    if(isDestroyed()||ticket!=revision)return;
    loaded=true;busy=false;library.clear();library.addAll(list);
    playlist.visible.clear();for(Song s:list)playlist.visible.add(s.id);
    playlist.pending.retainAll(new HashSet<>(playlist.visible));
    jsonList=serialized;
    Song chosen=library.isEmpty()?null:library.get(0);for(Song item:library)if(item.id.equals(selected))chosen=item;
    if(chosen!=null)select(chosen,true);else publish(true);
   });
  });
 }
 void silence(){preview.stop();offset=0;}
 void select(Song s,boolean full){select(s,full,false);}
 void select(Song s,boolean full,boolean listen){select(s,full,listen,0);}
 void select(Song s,boolean full,boolean listen,int startMs){
  int token=++revision;silence();selected=s.id;current=s;plan=normal=prepared=null;problem=touchNotice="";
  if(armed()&&(!s.id.equals(Piano.current.songId)||speed!=Piano.current.speed))Piano.current.stop("选曲或倍速改变");
  prefs.edit().putString("id",selected).putInt("speed",speed).apply();publish(full);
  int rate=speed;
  worker.execute(()->{
   try{
    Song src=Song.open(this,s.id);ArrayList<Plan.Batch> raw=src.score(100),parsed=rate==100?raw:src.score(rate);
    ArrayList<Plan.Batch> gestures=Plan.frames(parsed);
    String notice=Plan.touchSummary(parsed,gestures);
    runOnUiThread(()->{if(!isDestroyed()&&token==revision){
     normal=raw;plan=parsed;prepared=gestures;offset=Math.min(startMs,Math.max(0,Arrange.end(parsed)-1));touchNotice=notice;problem=src.warning?"已略过非琴键":"";
     if(listen&&foreground){play(true);}publish(false);
    }});
   }catch(Exception e){runOnUiThread(()->{if(token==revision&&!isDestroyed()){problem=error(e);publish(false);}});}
  });
 }
 void advance(boolean auto){
  String id=playlist.next(selected,auto);
  if(id==null){if(!auto)message("没有下一首");publish(false);return;}
  if(id.equals(selected)&&plan!=null){silence();play(true);publish(false);return;}
  for(Song s:library)if(id.equals(s.id)){select(s,false,true);return;}
 }
 Groups groups(){return Groups.read(prefs.getString(Groups.KEY,""));}
 boolean exists(String id){for(Song s:library)if(s.id.equals(id))return true;return false;}
 void saveGroups(Groups g){
  prefs.edit().putString(Groups.KEY,g.encode()).apply();
  publish(true);
 }
 void groupAction(String cmd,String group,String id){
  if(!loaded||busy)return;
  Groups g=groups();
  if(!cmd.equals("groupNew")&&!g.sets.containsKey(group))return;
  if(cmd.equals("groupToggle")){
   if(exists(id)){g.toggle(group,id);saveGroups(g);}
   return;
  }
  if(cmd.equals("groupDelete")){
   new AlertDialog.Builder(this).setTitle("删除分组「"+group+"」？").setMessage("保留曲谱、收藏和其他分组。")
    .setNegativeButton("取消",null).setPositiveButton("删除",(d,i)->{
     if(busy)return;
     Groups now=groups();now.sets.remove(group);saveGroups(now);
    }).show();return;
  }
  boolean rename=cmd.equals("groupRename");
  if(!rename&&!cmd.equals("groupNew"))return;
  EditText field=new EditText(this);field.setSingleLine(true);field.setHint("分组名称，最多 24 字");
  if(rename){field.setText(group);field.selectAll();}
  boolean add=!rename&&!id.isEmpty();
  AlertDialog dialog=new AlertDialog.Builder(this).setTitle(rename?"重命名分组":add?"新建分组并加入这首歌":"新建分组")
   .setView(field).setNegativeButton("取消",null).setPositiveButton("保存",null).show();
  dialog.getButton(AlertDialog.BUTTON_POSITIVE).setOnClickListener(v->{
   if(busy){message("请等曲库处理完成");return;}
   try{
    String name=Groups.name(field.getText().toString());
    Groups now=groups();now.create(name,rename?group:null);
    if(add&&exists(id))now.toggle(name,id);
    now.encode();
    if(rename)post(obj("renamed",group,"to",name).toString());
    saveGroups(now);dialog.dismiss();message(add?"已加入「"+name+"」":"已保存「"+name+"」");
   }catch(IllegalArgumentException e){field.setError(error(e));}
  });
 }
 void handle(JSONObject msg)throws Exception{
  String cmd=msg.getString("cmd");int n=msg.optInt("n",-1);String id=msg.optString("id");
  if(cmd.startsWith("studio")){if(Edition.STUDIO)studio.handle(cmd,msg);return;}
  if(studio.open)return;
  if(cmd.startsWith("update")){updates.action(cmd);return;}
  if(busy&&cmd.equals("theme"))return;
  if(cmd.equals("theme")){
   boolean jade=msg.optBoolean("jade",true);if(msg.optBoolean("clear"))photoId="";
   prefs.edit().putBoolean("jade",jade).putBoolean("sync",msg.optBoolean("sync",true)).putBoolean("hud",msg.optBoolean("hud")).putString("photo",photoId).apply();
   publish(false);return;
  }
  if(cmd.equals("access")){
   new AlertDialog.Builder(this).setTitle("无障碍服务").setMessage("此权限可查看窗口并发送手势。幽鱼琴只检查前台包名和触控校准点，不读取控件文字。仅版本更新功能联网。应用无法判断你是否进入了乐器界面，请只在演奏界面启动。")
   .setPositiveButton("前往设置",(d,i)->{try{startActivity(new Intent(Settings.ACTION_ACCESSIBILITY_SETTINGS));}catch(Exception e){message("请从系统设置打开无障碍服务");}})
   .setNegativeButton("返回",null).show();return;
  }
  if(cmd.equals("cancel")){if(armed())Piano.current.stop("已取消准备");publish(false);return;}
  if(busy){message("正在处理曲库，请稍候");return;}
  if(cmd.equals("backup")||cmd.equals("restore")){
   if(!loaded||armed()){message("请先等待读谱完成并取消演奏准备");return;}
   boolean restore=cmd.equals("restore");
   Intent action=new Intent(restore?Intent.ACTION_OPEN_DOCUMENT:Intent.ACTION_CREATE_DOCUMENT)
     .addCategory(Intent.CATEGORY_OPENABLE).setType(restore?"*/*":"application/zip");
   if(!restore)action.putExtra(Intent.EXTRA_TITLE,"YouyuQinM-"+new java.text.SimpleDateFormat("yyyyMMdd-HHmmss",Locale.ROOT).format(new Date())+".zip");
   startActivityForResult(action,restore?11:10);return;
  }
  if(cmd.startsWith("group")){groupAction(cmd,msg.optString("group"),id);return;}
  if(cmd.equals("star")){
   if(exists(id)){prefs.edit().putBoolean("star"+id,!prefs.getBoolean("star"+id,false)).apply();publish(true);}
   return;
  }
  if(cmd.equals("scope")){
   JSONArray ids=msg.getJSONArray("ids");Set<String> valid=new HashSet<>();
   for(Song item:library)valid.add(item.id);
   playlist.visible.clear();
   for(int i=0;i<ids.length();i++){String key=ids.getString(i);if(valid.remove(key))playlist.visible.add(key);}
   return;
  }
  if(cmd.equals("queue")||cmd.equals("clearQueue")||cmd.equals("mode")){
   if(cmd.equals("mode")){playlist.configure(n);prefs.edit().putInt("mode",playlist.mode).apply();}
   if(cmd.equals("clearQueue"))playlist.pending.clear();
   if(cmd.equals("queue"))for(Song s:library)if(s.id.equals(id)){playlist.toggle(id);break;}
   publish(false);return;
  }
  if(cmd.equals("next")){if(foreground&&!armed()&&id.equals(selected)&&plan!=null)advance(false);else if(armed())message("请先取消准备");return;}
  if(cmd.equals("import")||cmd.equals("photo")){
   boolean image=cmd.equals("photo");startActivityForResult(new Intent(Intent.ACTION_OPEN_DOCUMENT).setType(image?"image/*":"*/*")
     .putExtra(Intent.EXTRA_ALLOW_MULTIPLE,!image).addCategory(Intent.CATEGORY_OPENABLE),image?8:7);return;
  }
  if(cmd.equals("select")||cmd.equals("remove")){
   for(Song s:library)if(s.id.equals(id)){
    if(cmd.equals("select")){playlist.resetPosition();select(s,false);}else remove(s);return;
   }
  }
  if(current==null)return;
  if(cmd.equals("rate")&&Arrays.asList(50,75,100,125,150).contains(n)){
   int pos=preview.active?preview.position:offset;
   int scaled=(int)Math.round(pos*(double)speed/n);
   speed=n;select(current,false,false,scaled);return;
  }
  if(!id.equals(selected))return;

  if(plan==null){message(problem.isEmpty()?"曲谱加载中":problem);return;}
  switch(cmd){
   case "listen":
    if(preview.active){offset=preview.position;preview.stop();}else play();
    break;
   case "seek":
    if(armed())Piano.current.stop("起点改变，请重新准备");
    preview.stop();offset=Math.max(0,Math.min(n,Arrange.end(plan)-1));break;
   case "arm":
    if(!foreground||armed()||Piano.current==null)return;
    offset=preview.active?preview.position:offset;preview.stop();Piano p=Piano.current;p.playlist=playlist;p.songId=selected;p.speed=speed;p.arm(current.name,prepared);p.position(offset);
    message("准备完成，请在 3 分钟内切回原神");break;
   case "notes":notes(n);return;
   case "edit":copy(n,msg.getInt("at"),msg.getInt("ms"),false);return;
   case "export":copy(0,0,0,true);return;
  }
  publish(false);
 }
 void play(){play(false);}
 void play(boolean consume){
  if(!foreground)return;
  if(offset>=Arrange.end(plan))offset=0;
  preview.start(offset,plan,this,()->{if(consume){playlist.started(selected);publish(false);}},ok->{
   offset=0;
   if(!ok){message("试听输出失败，已停止");publish(false);}
   else if(foreground&&!busy&&!armed())advance(true);else publish(false);
  });
 }
 void notes(int key){
  if(key<0||key>=21)return;
  JSONArray items=new JSONArray();for(Plan.Batch b:normal)for(Plan.Hit h:b.hits)if(h.key==key)items.put(new JSONArray().put(h.at).put(h.until-h.at));
  post(obj("notes",items,"key",key,"id",selected).toString());
 }
 void copy(int key,int at,int ms,boolean export){
  final ArrayList<Plan.Batch> src=normal;final Song original=current;busy=true;publish(false);
  worker.execute(()->{
   try{
    String notes=Arrange.extend(src,key,at,ms);
    byte[] data=obj("name",original.name+(export?"":" · 延音"),"instrument",original.instrument,"type","midi","bpm",120,"ticks",500,"notes",notes).toString().getBytes("UTF-8");
    if(export){
     runOnUiThread(()->{if(isDestroyed())return;busy=false;publish(false);pending=data;
      try{startActivityForResult(new Intent(Intent.ACTION_CREATE_DOCUMENT).addCategory(Intent.CATEGORY_OPENABLE).setType("application/json").putExtra(Intent.EXTRA_TITLE,"YouyuQin.json"),9);}
      catch(Exception e){message("无法选择保存位置");pending=null;}
     });
    }else{
     String id=Song.save(this,data);
     runOnUiThread(()->{if(isDestroyed())return;busy=false;if(id==null){message("曲库已有相同副本");publish(false);return;}
      selected=id;message("已创建延音副本，原谱保留");post("{\"go\":\"player\"}");reload();
     });
    }
   }catch(Exception e){failed(e);}
  });
 }
 void remove(Song s){
  if(!s.id.startsWith("local-")){message("内置示例保留");return;}
  new AlertDialog.Builder(this).setTitle("从曲库移除？").setMessage(s.name+"\n不会删除原文件。")
   .setPositiveButton("移除",(dialog,i)->{if(new File(Song.folder(this),s.id).delete()){Groups g=groups();g.removeSong(s.id);prefs.edit().remove("star"+s.id).putString(Groups.KEY,g.encode()).apply();reload();}else message("移除失败");}).setNegativeButton("取消",null).show();
 }
 void transfer(Uri uri,boolean restore){
  if(busy||armed()){message("请结束当前操作后重试");return;}
  silence();busy=true;transferStatus=restore?"正在检查备份…":"正在备份…";publish(false);
  worker.execute(()->{
   try{
    String result=new Backup(this).run(uri,restore);
    runOnUiThread(()->{
     if(isDestroyed())return;
     busy=false;
     transferStatus=result;
     if(restore){photoId=prefs.getString("photo","");reload();}else publish(false);
     message(result);
    });
   }catch(Exception e){runOnUiThread(()->{
    if(isDestroyed())return;
    busy=false;transferStatus=restore?"恢复失败，请检查备份完整性、格式与剩余空间":"备份失败，请检查文件和剩余空间";
    publish(false);message(transferStatus);
   });}
  });
 }
 void failed(Exception e){runOnUiThread(()->{if(!isDestroyed()){busy=false;publish(false);message(error(e));}});}
 void confirmRestore(Uri uri){new AlertDialog.Builder(this).setTitle("恢复幽鱼琴备份？")
    .setMessage("合并曲谱和收藏，同名分组合并成员，保留本机新增曲谱和分组。主题、背景和相同屏幕规格的校准将使用备份设置。请仅恢复可信文件。")
    .setPositiveButton("恢复",(d,i)->transfer(uri,true)).setNegativeButton("取消",null).show();}
 @Override protected void onActivityResult(int req,int result,Intent data){
  super.onActivityResult(req,result,data);
  if(result!=RESULT_OK||data==null){pending=null;return;}
  Uri uri=data.getData();
  if((req==10||req==11)&&uri!=null){
   if(req==10)transfer(uri,false);
   else confirmRestore(uri);
   return;
  }
  if(req==12){
   ClipData picked=data.getClipData();
   if(picked!=null){for(int i=0;i<Math.min(9,picked.getItemCount());i++)studio.importBank(picked.getItemAt(i).getUri());}
   else if(uri!=null)studio.importBank(uri);
   return;
  }
  if(req==9&&pending!=null&&uri!=null){
   byte[] output=pending;pending=null;
   worker.execute(()->{try(OutputStream stream=getContentResolver().openOutputStream(uri,"wt")){stream.write(output);stream.flush();runOnUiThread(()->{message("已导出兼容 JSON");if(studio.open)studio.emit("saved");});}catch(Exception e){failed(e);}});return;
  }
  if(req==8&&uri!=null){
   busy=true;publish(false);worker.execute(()->{
    try{
     BitmapFactory.Options opt=new BitmapFactory.Options();opt.inJustDecodeBounds=true;
     try(InputStream in=getContentResolver().openInputStream(uri)){BitmapFactory.decodeStream(in,null,opt);}
     Plan.need(opt.outWidth>0&&opt.outHeight>0,"无法识别图片");opt.inSampleSize=1;
     while(Math.max(opt.outWidth,opt.outHeight)/opt.inSampleSize>2048)opt.inSampleSize*=2;
     opt.inJustDecodeBounds=false;Bitmap bitmap;
     try(InputStream in=getContentResolver().openInputStream(uri)){bitmap=BitmapFactory.decodeStream(in,null,opt);}
     Plan.need(bitmap!=null,"图片读取失败");File tmp=new File(getFilesDir(),"cover.tmp");
     try(OutputStream out=new FileOutputStream(tmp)){Plan.need(bitmap.compress(Bitmap.CompressFormat.PNG,100,out),"图片保存失败");}finally{bitmap.recycle();}
     Plan.need(tmp.renameTo(Backup.cover(this)),"图片保存失败");
     runOnUiThread(()->{if(isDestroyed())return;busy=false;photoId=String.valueOf(System.currentTimeMillis());prefs.edit().putString("photo",photoId).apply();publish(false);message("背景已更新");});
    }catch(Exception e){failed(e);}
   });return;
  }
  if(req!=7)return;
  List<Uri> files=new ArrayList<>();ClipData clips=data.getClipData();
  if(clips!=null){for(int i=0;i<clips.getItemCount();i++)files.add(clips.getItemAt(i).getUri());}else if(uri!=null)files.add(uri);
  busy=true;publish(false);worker.execute(()->{
   String last=null;int added=0,duplicates=0,num=0;StringBuilder errors=new StringBuilder();
   for(Uri file:files){
    if(Thread.currentThread().isInterrupted())return;num++;
    try{String id=Song.add(this,file);if(id==null)duplicates++;else{last=id;added++;}}
    catch(Exception e){if(errors.length()<450)errors.append("\n第 ").append(num).append(" 份 · ").append(error(e));}
   }
   String id=last,summary="新增 "+added+"   重复 "+duplicates+"   失败 "+(files.size()-added-duplicates)+errors;
   runOnUiThread(()->{if(isDestroyed())return;if(id!=null){selected=id;post("{\"go\":\"library\"}");}reload();
    new AlertDialog.Builder(this).setTitle("导入结果").setMessage(summary).setPositiveButton("完成",null).show();});
  });
 }
 final Runnable tick=new Runnable(){public void run(){
  if(!foreground||isDestroyed())return;
  if(studio.open){studio.tick();web.postDelayed(this,80);return;}
  updates.autoCheck();
  String key=(Piano.current!=null)+"/"+armed()+"/"+getSharedPreferences("piano",0).getString("status","");
  if(!key.equals(status)){status=key;publish(false);}
  if(preview.active)post("{\"time\":"+preview.position+"}");
  web.postDelayed(this,preview.active?200:500);
 }};
 @Override public void onBackPressed(){if(port==null)super.onBackPressed();else web.evaluateJavascript("back()",value->{if("false".equals(value))moveTaskToBack(true);});}
 @Override protected void onResume(){super.onResume();foreground=true;status="";web.onResume();if(!studio.open&&loaded&&!busy){String id=prefs.getString("id",selected);if(!id.equals(selected))for(Song s:library)if(id.equals(s.id)){select(s,false);break;}}tick.run();}
 @Override protected void onPause(){foreground=false;studio.pause();web.removeCallbacks(tick);if(preview.active){offset=preview.position;preview.stop();publish(false);}web.onPause();super.onPause();}
 @Override protected void onDestroy(){studio.pause();worker.shutdownNow();silence();if(port!=null)port.close();port=null;web.destroy();super.onDestroy();}
}

