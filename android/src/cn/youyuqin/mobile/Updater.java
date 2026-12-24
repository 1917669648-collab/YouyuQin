package cn.youyuqin.mobile;

import android.content.*;
import android.content.pm.*;
import android.net.Uri;
import android.os.Build;
import android.provider.Settings;
import java.io.*;
import java.net.URL;
import javax.net.ssl.HttpsURLConnection;
import java.nio.file.*;
import java.security.*;
import java.util.*;
import org.json.*;

final class Updater {
 static final String PROJECT="1917669648-collab/YouyuQin";
 static final String PAGE="https://github.com/"+PROJECT+"/releases";
 static final String INDEX="https://api.github.com/repos/"+PROJECT+"/releases?per_page=100";
 final Main a;
 final SharedPreferences prefs;
 final PackageInfo current;
 boolean running,checked,notify,ready;
 String status="";
 JSONObject offer;
 Updater(Main app){
  a=app;prefs=a.getSharedPreferences("updates",0);
  try{current=a.getPackageManager().getPackageInfo(a.getPackageName(),PackageManager.GET_SIGNATURES);}
  catch(Exception e){throw new IllegalStateException(e);}
 }
 static File snapshot(Context c){return new File(c.getFilesDir(),"before-update.zip");}
 boolean test(){return prefs.getBoolean("test",current.versionName.contains("-test"));}
 boolean auto(){return prefs.getBoolean("auto",false);}
 boolean idle(){return a.foreground&&a.loaded&&!a.busy&&!a.armed()&&!a.preview.active&&!a.isFinishing()&&!a.isDestroyed();}
 JSONObject state(){
  return Main.obj("auto",auto(),"test",test(),"status",status,"offer",offer,"ready",ready,"running",running,
    "notify",notify,"backup",snapshot(a).isFile(),"last",prefs.getLong("last",0),"version",current.versionName);
 }
 static void require(boolean ok)throws IOException{if(!ok)throw new IOException("invalid update");}
 static void download(String url,long limit,OutputStream out)throws Exception{
  URL next=new URL(url);
  for(int i=0;i<5;i++){
   require("https".equals(next.getProtocol())&&next.getPort()==-1&&next.getUserInfo()==null&&
     Arrays.asList("github.com","api.github.com","release-assets.githubusercontent.com","objects.githubusercontent.com").contains(next.getHost()));
   HttpsURLConnection c=(HttpsURLConnection)next.openConnection();
   try{
    c.setConnectTimeout(12000);c.setReadTimeout(20000);c.setInstanceFollowRedirects(false);
    c.setRequestProperty("User-Agent","YouyuQinM-Updates");
    int code=c.getResponseCode();
    if(code==301||code==302||code==307||code==308){next=new URL(next,c.getHeaderField("Location"));continue;}
    require(code==200);
    try(InputStream in=new BufferedInputStream(c.getInputStream())){Archive.copy(in,out,limit,null);}
    return;
   }finally{c.disconnect();}
  }
  throw new IOException();
 }
 static String fetch(String url,int limit)throws Exception{
  ByteArrayOutputStream out=new ByteArrayOutputStream();download(url,limit,out);return out.toString("UTF-8");
 }
 JSONObject verify(String doc,String tag,Set<String> names)throws Exception{
  JSONObject box=new JSONObject(doc);
  Base64.Decoder decoder=Base64.getDecoder();
  byte[] data=decoder.decode(box.getString("data"));
  try(InputStream in=a.getAssets().open("release.b64");BufferedReader reader=new BufferedReader(new InputStreamReader(in,"US-ASCII"))){
   require(ReleasePolicy.trusted(reader.readLine(),data,decoder.decode(box.getString("signature"))));
  }
  JSONObject m=new JSONObject(new String(data,"UTF-8"));
  String file=m.getString("asset");
  require(tag.equals(m.getString("tag"))&&m.getString("version").equals(tag.substring(7)+"-"+Edition.NAME)&&
    "android".equals(m.getString("platform"))&&(tag.endsWith("-test")?"test":"stable").equals(m.getString("channel"))&&
    file.matches("[A-Za-z0-9][A-Za-z0-9._-]{0,95}[.]apk")&&file.endsWith("-"+Edition.NAME+".apk")&&names.contains(file)&&
    m.getInt("min")>=26&&m.getLong("size")>0&&m.getLong("size")<=128L*Archive.MB&&m.getString("sha256").matches("[0-9a-f]{64}"));
  return m;
 }
 JSONObject find(boolean includeTest)throws Exception{
  JSONArray all=new JSONArray(fetch(INDEX,8*Archive.MB));
  Set<Boolean> seen=new HashSet<>();JSONObject best=null;int build=current.versionCode;
  for(int i=0;i<all.length();i++){
   JSONObject r=all.getJSONObject(i);String tag=r.getString("tag_name");boolean pre=r.getBoolean("prerelease");
   if(!ReleasePolicy.accepts(tag,r.getBoolean("draft"),pre,includeTest)||seen.contains(pre))continue;
   JSONArray assets=r.getJSONArray("assets");Set<String> names=new HashSet<>();
   for(int k=0;k<assets.length();k++)names.add(assets.getJSONObject(k).getString("name"));
   String manifest="yyq-android-"+Edition.NAME+".json";if(!names.contains(manifest))continue;
   JSONObject m=verify(fetch(PAGE+"/download/"+tag+"/"+manifest,16384),tag,names);
   seen.add(pre);
   if(ReleasePolicy.newer(build,m.getInt("build"),m.getInt("min"),Build.VERSION.SDK_INT)){best=m;build=m.getInt("build");}
  }
  return best;
 }
 void validate(File f,JSONObject m)throws Exception{
  require(f.length()==m.getLong("size"));
  MessageDigest hash=MessageDigest.getInstance("SHA-256");
  try(InputStream in=new FileInputStream(f)){
   byte[] buf=new byte[65536];int n;while((n=in.read(buf))!=-1)hash.update(buf,0,n);
  }
  require(Archive.hex(hash.digest()).equals(m.getString("sha256")));
  PackageInfo p=a.getPackageManager().getPackageArchiveInfo(f.getPath(),PackageManager.GET_SIGNATURES);
  require(p!=null&&current.packageName.equals(p.packageName)&&p.versionCode>current.versionCode&&
    p.versionCode==m.getInt("build")&&m.getString("version").equals(p.versionName)&&
    p.applicationInfo!=null&&p.applicationInfo.minSdkVersion<=Build.VERSION.SDK_INT&&
    p.signatures!=null&&p.signatures.length>0&&Arrays.equals(p.signatures,current.signatures));
 }
 void backup()throws Exception{
  File tmp=Files.createTempDirectory(a.getFilesDir().toPath(),"pre-").toFile();
  try{
   File file=new File(tmp,"backup.zip");new Backup(a).snapshot(file);Archive.unpack(file,tmp);
   Files.move(file.toPath(),snapshot(a).toPath(),StandardCopyOption.ATOMIC_MOVE,StandardCopyOption.REPLACE_EXISTING);
  }finally{
   File[] files=tmp.listFiles();if(files!=null)for(File f:files)f.delete();tmp.delete();
  }
 }
 void autoCheck(){
  if(checked||!idle())return;
  checked=true;if(auto()&&System.currentTimeMillis()-prefs.getLong("last",0)>=86400000L)check(false);
 }
 void finish(String text){
  running=false;status=text;if(!a.isDestroyed())a.publish(false);
 }
 void check(boolean manual){
  running=true;offer=null;ready=notify=false;status="正在检查 GitHub…";a.publish(false);
  boolean includeTest=test();
  prefs.edit().putLong("last",System.currentTimeMillis()).apply();
  new Thread(()->{
   try{
    JSONObject m=find(includeTest);
    a.runOnUiThread(()->{
     if(m!=null&&(manual||m.optInt("build")!=prefs.getInt("skip",0))){offer=m;notify=true;finish("发现新版本");}
     else finish("暂无可用更新");
    });
   }catch(Exception e){a.runOnUiThread(()->finish("连接或版本校验失败，请稍后重试"));}
  },"ReleaseCheck").start();
 }
 void prepare(boolean install){
  JSONObject m=offer;running=true;a.busy=install;
  status=install?"正在复核安装包并备份…":"正在下载并校验…";a.publish(false);
  new Thread(()->{
   File apk=UpdateFile.apk(a);
   try{
    if(!install)try(OutputStream out=new FileOutputStream(apk)){
     download(PAGE+"/download/"+m.getString("tag")+"/"+m.getString("asset"),m.getLong("size"),out);
    }
    validate(apk,m);
    if(install)backup();
    a.runOnUiThread(()->{
     if(install)a.busy=false;
     ready=true;
     if(!install){finish("安装包已校验，安装前将自动备份");return;}
     if(!idle()){finish("已备份，请返回本页重新确认安装");return;}
     try{
      Intent intent=new Intent(Intent.ACTION_VIEW).setDataAndType(UpdateFile.URI,UpdateFile.MIME)
       .addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION);
      intent.setClipData(ClipData.newRawUri("APK",UpdateFile.URI));
      a.startActivity(intent);finish("已备份，请在系统窗口确认更新");
     }catch(Exception e){finish("无法打开安装器，请从发布页下载");}
    });
   }catch(Exception e){a.runOnUiThread(()->{
    if(install)a.busy=false;ready=false;finish(install?"复核或备份失败，已取消安装，请检查空间":"下载或安装包校验失败，已取消");
   });}
  },"ReleaseDownload").start();
 }
 void action(String cmd)throws Exception{
  if(running||!idle()){a.message("请先停止演奏，等待当前操作完成");return;}
  switch(cmd){
   case "updateCheck":check(true);return;
   case "updateAuto":prefs.edit().putBoolean("auto",!auto()).apply();break;
   case "updateChannel":prefs.edit().putBoolean("test",!test()).remove("last").apply();offer=null;ready=notify=false;status="已切换，请重新检查";break;
   case "updateLater":notify=false;break;
   case "updateSkip":if(offer!=null){prefs.edit().putInt("skip",offer.optInt("build")).apply();offer=null;notify=ready=false;status="已跳过，手动检查可再次查看";}break;
   case "updateRestore":if(snapshot(a).isFile())a.confirmRestore(null);return;
   case "updateWeb":a.startActivity(new Intent(Intent.ACTION_VIEW,Uri.parse(PAGE)));return;
   case "updateDownload":
    if(offer==null)return;
    if(ready&&!a.getPackageManager().canRequestPackageInstalls()){
     status="如允许本应用安装更新，返回后请再点安装";
     a.startActivity(new Intent(Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES,Uri.parse("package:"+a.getPackageName())));
     break;
    }
    prepare(ready);return;
  }
  a.publish(false);
 }
}
