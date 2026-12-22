package cn.youyuqin.mobile;
import android.accessibilityservice.*;
import android.content.*;
import android.content.res.Configuration;
import android.graphics.*;
import android.os.*;
import android.view.*;
import android.view.accessibility.*;
import android.widget.*;
import java.util.*;

public class Piano extends AccessibilityService {
 static Piano current;
 final Handler ui=new Handler(Looper.getMainLooper());
 WindowManager wm;
 SharedPreferences saved;
 boolean armed,playing,visible;
 long deadline,start,maxDelay;
 long previousCallbackMs=-1;
 int width,height,rotation,index,epoch,completed;
 String title,target,geometry,songId; int speed;
 ArrayList<Plan.Batch> plan;
 float[] points;
 LinearLayout panel,controls,timeline;
 SeekBar scrub;
 TextView elapsed;
 boolean dragging;
 Plan.Batch initial;
 int duration,origin,sessionSize;
 TextView text,play,cal;
 Board board; int wash,accent;ImageView logo;
 int d(int n){return Main.dp(this,n);}
 @Override protected void onServiceConnected(){
  super.onServiceConnected();wm=(WindowManager)getSystemService(WINDOW_SERVICE);
  saved=getSharedPreferences("piano",0);current=this;
 }
 void log(String s){saved.edit().putString("status",s).apply();}
 void arm(String name,ArrayList<Plan.Batch> notes){
  stop("等待原神前台");releaseFailed=false;title=name;plan=notes;duration=notes.get(notes.size()-1).end;armed=true;completed=0;
  extend();ui.post(check);
 }
 void extend(){deadline=SystemClock.elapsedRealtime()+180000;}
 void remove(View v){if(v!=null)try{wm.removeViewImmediate(v);}catch(RuntimeException ignored){}}
 void stop(String reason){
  if(playing)remember(reason);
  loading=false;consumeNext=false;resumeAt=restarted=-1;release(held);armed=false;playing=false;visible=false;epoch++;ui.removeCallbacksAndMessages(null);
  dragging=false;scrub=null;initial=null;remove(board);remove(panel);board=null;panel=null;target=null;points=null;
  if(saved!=null)log(reason);
 }
 @Override public void onInterrupt(){stop("服务中断");}
 @Override public boolean onUnbind(Intent i){if(current==this)current=null;stop("服务已断开");return super.onUnbind(i);}
 @Override public void onDestroy(){if(current==this)current=null;stop("服务已关闭");super.onDestroy();}
 @Override public void onConfigurationChanged(Configuration c){super.onConfigurationChanged(c);if(visible)stop("显示设置改变，请重新准备");}
 String foreground(){
  if(!getSystemService(PowerManager.class).isInteractive()||getSystemService(android.app.KeyguardManager.class).isKeyguardLocked())return null;
  try{
   List<AccessibilityWindowInfo> ws=getWindows();
   try{
    for(AccessibilityWindowInfo w:ws)if(w.isFocused()){
     if(w.getType()!=AccessibilityWindowInfo.TYPE_APPLICATION)return null;
     AccessibilityNodeInfo root=w.getRoot();if(root==null)return null;
     try{String p=String.valueOf(root.getPackageName());return Plan.game(p)?p:null;}finally{root.recycle();}
    }
   }finally{for(AccessibilityWindowInfo w:ws)w.recycle();}
  }catch(RuntimeException ignored){}
  return null;
 }
 boolean sizeOK(boolean init){
  Point s=new Point();Display display=wm.getDefaultDisplay();display.getRealSize(s);int r=display.getRotation();
  if(s.x<=s.y)return false;
  if(init){width=s.x;height=s.y;rotation=r;geometry="v1_"+width+"_"+height+"_"+rotation;}
  return width==s.x&&height==s.y&&rotation==r;
 }
 boolean safe(){return armed&&visible&&sizeOK(false)&&target!=null&&target.equals(foreground());}
 @Override public void onAccessibilityEvent(AccessibilityEvent e){
  if(armed){ui.removeCallbacks(check);ui.post(check);}
 }
 final Runnable check=new Runnable(){public void run(){
  if(!armed)return;
  try{
   if(!playing&&SystemClock.elapsedRealtime()>deadline){stop("等待超时，请重新准备");return;}
   if(visible){
    if(playing&&!dragging)displayTime(Math.max(origin,(int)(SystemClock.uptimeMillis()-start)));
    if(!safe()){stop("离开游戏或窗口变化，已停 · 完成 "+completed+" 组");return;}
   }else{
    String p=foreground();
    if(p!=null&&sizeOK(true)){target=p;showPanel();}
   }
   ui.postDelayed(this,visible?180:600);
  }catch(RuntimeException e){stop("控制条不可用 · "+e.getClass().getSimpleName());}
 }};
 WindowManager.LayoutParams params(boolean full){
  int n=full?-1:-2;
  WindowManager.LayoutParams lp=new WindowManager.LayoutParams(n,n,WindowManager.LayoutParams.TYPE_ACCESSIBILITY_OVERLAY,
   WindowManager.LayoutParams.FLAG_NOT_FOCUSABLE|WindowManager.LayoutParams.FLAG_LAYOUT_IN_SCREEN,PixelFormat.TRANSLUCENT);
  lp.gravity=Gravity.TOP|Gravity.CENTER_HORIZONTAL;lp.y=full?0:d(9);
  if(Build.VERSION.SDK_INT>=28)lp.layoutInDisplayCutoutMode=WindowManager.LayoutParams.LAYOUT_IN_DISPLAY_CUTOUT_MODE_SHORT_EDGES;
  if(Build.VERSION.SDK_INT>=30)lp.setFitInsetsTypes(0);
  return lp;
 }
 TextView chip(String s,int color,View.OnClickListener action){
  TextView v=new TextView(this);v.setText(s);v.setTextSize(14);v.setTextColor(color);v.setGravity(Gravity.CENTER);
  v.setPadding(d(11),0,d(11),0);if(action!=null)v.setOnClickListener(action);controls.addView(v,-2,d(44));return v;
 }
 WindowManager.LayoutParams placement;
 Playlist playlist;
 int releasing;boolean releaseFailed,consumeNext;
 int resumeAt=-1,restarted=-1;boolean loading;
 TextView halt,forward;
 TextView action(String name,View.OnClickListener callback){
  TextView v=chip("",accent,callback);v.setPadding(d(10),0,d(10),0);
  v.setLayoutParams(new LinearLayout.LayoutParams(d(40),d(40)));
  HudIcon.set(v,name,accent);return v;
 }
 void togglePlay(){
  if(loading||dragging||!safe())return;
  if(points==null){if(compact)fold();calibrate();return;}
  if(playing){
   int next=Math.max(origin,(int)(SystemClock.uptimeMillis()-start));
   finishPlay("已暂停");
   position(next);
  }else begin();
 }
 void changeSong(int delta,boolean auto){
  if(loading||dragging||!safe())return;
  boolean next=delta>0;
  String id=next?playlist.next(songId,auto):playlist.previous(songId);
  if(id==null){if(!auto&&!playing)text.setText("没有可切换的曲谱");return;}
  if(next&&points==null){if(compact)fold();calibrate();return;}
  if(playing)finishPlay("已停止");else if(resumeAt>=0){position(0);text.setText(title);}
  int stamp=++epoch;loading=true;scrub.setEnabled(false);extend();text.setText("切换中…");
  long limit=SystemClock.uptimeMillis()+4000;
  if(id.equals(songId)){switchReady(stamp,id,title,plan,next,limit);return;}
  final int rate=speed;
  new Thread(()->{
   try{
    Song s=Song.open(this,id);ArrayList<Plan.Batch> frames=Plan.frames(s.score(rate));
    ui.post(()->switchReady(stamp,id,s.name,frames,next,limit));
   }catch(Exception e){ui.post(()->{if(stamp==epoch){loading=false;scrub.setEnabled(true);text.setText("切换失败 · "+title);}});}
  },"read-next").start();
 }
 void switchReady(int stamp,String id,String name,ArrayList<Plan.Batch> frames,boolean next,long limit){
  if(stamp!=epoch||!loading)return;
  if(!safe()){stop("离开游戏，取消切换");return;}
  if(releaseFailed||SystemClock.uptimeMillis()>limit){stop("切换超时或松开失败，请重新准备");return;}
  if(inFlight||releasing>0){
   ui.postDelayed(()->switchReady(stamp,id,name,frames,next,limit),30);return;
  }
  loading=false;scrub.setEnabled(true);title=name;songId=id;plan=frames;completed=index=0;duration=frames.get(frames.size()-1).end;position(0);
  getSharedPreferences("library",0).edit().putString("id",id).apply();
  text.setText(title);
  if(next){begin();consumeNext=playing;}else playlist.resetPosition();
 }
 void haltPlayback(){
  if(loading){epoch++;loading=false;scrub.setEnabled(true);text.setText("已停止");return;}
  if(playing)finishPlay("已停止");else if(resumeAt>=0){position(0);text.setText(title);}
 }
 TextView fold;
 boolean compact;
 void fold(){
  compact=!compact;
  for(int i=0;i<controls.getChildCount();i++){
   View v=controls.getChildAt(i);
   v.setVisibility(v==logo||v==fold||v==halt||v==forward||v==play||!compact?View.VISIBLE:View.GONE);
  }
  timeline.setVisibility(compact?View.GONE:View.VISIBLE);
  HudIcon.set(fold,compact?"展开":"收起",accent);
 }
 void draggable(){
  text.setWidth(Math.max(d(68),Math.min(width-d(360),d(174))));text.setSingleLine();text.setEllipsize(android.text.TextUtils.TruncateAt.END);
  text.setOnTouchListener(new View.OnTouchListener(){
   float sx,sy;int x,y;
   public boolean onTouch(View v,MotionEvent event){
    if(event.getActionMasked()==MotionEvent.ACTION_DOWN){
     sx=event.getRawX();sy=event.getRawY();x=placement.x;y=placement.y;
    }else if(event.getActionMasked()==MotionEvent.ACTION_MOVE){
     int maxX=Math.max(0,(width-Math.max(panel.getWidth(),d(520)))/2);
     int maxY=height/3-panel.getHeight();
     if(points!=null)maxY=(int)Math.min(points[1],points[3])-panel.getHeight()-d(16);
     placement.x=Math.max(-maxX,Math.min(maxX,x+(int)(event.getRawX()-sx)));
     placement.y=Math.max(0,Math.min(maxY,y+(int)(event.getRawY()-sy)));
     wm.updateViewLayout(panel,placement);extend();
    }
    return true;
   }
  });
 }
 void position(int ms){
  resumeAt=Math.max(0,Math.min(ms,duration-1));
  if(scrub!=null){
   displayTime(resumeAt);extend();
   if(resumeAt>0)HudIcon.set(play,"继续",wash);
   else HudIcon.set(play,"播放",wash);
  }
 }
 String time(int ms){return String.format(Locale.ROOT,"%02d:%02d",ms/60000,ms/1000%60);}
 void displayTime(int ms){
  if(scrub==null)return;
  ms=Math.max(0,Math.min(duration,ms));
  if(scrub.getMax()!=duration)scrub.setMax(duration);
  if(!dragging)scrub.setProgress(ms);
  String label=duration<60000?String.format(Locale.ROOT,"%.1f / %.1f s",ms/1000.0,duration/1000.0):time(ms)+" / "+time(duration);
  if(!label.contentEquals(elapsed.getText()))elapsed.setText(label);
 }
 void addTimeline(){
  timeline=new LinearLayout(this);timeline.setGravity(Gravity.CENTER_VERTICAL);
  panel.addView(timeline,-1,d(34));
  scrub=new SeekBar(this);scrub.setContentDescription("演奏进度");
  scrub.setThumbTintList(android.content.res.ColorStateList.valueOf(accent));
  scrub.setProgressTintList(android.content.res.ColorStateList.valueOf(accent));
  timeline.addView(scrub,new LinearLayout.LayoutParams(0,-1,1));
  elapsed=new TextView(this);elapsed.setTextSize(12);elapsed.setTextColor(0xffffffff);
  timeline.addView(elapsed,d(104),-2);
  position(Math.max(0,resumeAt));
  scrub.setOnSeekBarChangeListener(new SeekBar.OnSeekBarChangeListener(){
   public void onStartTrackingTouch(SeekBar bar){
    if(loading||dragging||!safe())return;
    dragging=true;extend();if(playing)finishPlay("定位暂停");
   }
   public void onProgressChanged(SeekBar bar,int ms,boolean user){
    if(user&&dragging){extend();displayTime(ms);}
   }
   public void onStopTrackingTouch(SeekBar bar){
    if(!dragging)return;dragging=false;
    if(loading||!safe())return;
    position(bar.getProgress());text.setText(points==null?"先校准":"已定位 · 点播放");
   }
  });
 }
 void showPanel(){
  panel=new LinearLayout(this);panel.setOrientation(LinearLayout.VERTICAL);
  controls=new LinearLayout(this);controls.setGravity(Gravity.CENTER_VERTICAL);panel.addView(controls,-2,-2);panel.setPadding(d(5),0,d(5),0);
  SharedPreferences theme=getSharedPreferences("library",0);
  boolean green=new Theme(theme.getAll()).overlayJade();
  wash=green?0xd6113d39:0xd6292341;accent=green?0xffb6f6e2:0xffe0dbff;
  panel.setGravity(Gravity.CENTER_VERTICAL);panel.setBackground(Main.bg(this,wash,18));
  logo=new ImageView(this);logo.setImageResource(R.drawable.icon);logo.setPadding(d(4),d(2),0,d(2));controls.addView(logo,d(34),d(34));text=chip(title,0xffffffff,null);
  action("上一首",v->changeSong(-1,false));
  play=action("播放",v->togglePlay());play.setBackground(Main.bg(this,accent,13));HudIcon.set(play,"播放",wash);
  forward=action("下一首",v->changeSong(1,false));
  halt=action("停止",v->haltPlayback());
  cal=action("校准",v->{if(!playing&&!loading&&safe())calibrate();});
  fold=action("收起",v->fold());action("关闭",v->stop("已关闭 · 完成 "+completed+" 组"));
  compact=false;draggable();addTimeline();float[] a=new float[8];for(int j=0;j<8;j++)a[j]=saved.getFloat(geometry+"_"+j,-1);
  points=Plan.valid(a,width,height)?a:null;
  if(points==null)text.setText("先校准");
  placement=params(false);wm.addView(panel,placement);visible=true;
 }
 void calibrate(){
  extend();panel.setVisibility(View.GONE);board=new Board();
  try{wm.addView(board,params(true));}catch(RuntimeException e){stop("无法显示校准层");}
 }
 void closeBoard(boolean keep){
  if(keep){placement.y=0;wm.updateViewLayout(panel,placement);
   points=board.a.clone();SharedPreferences.Editor ed=saved.edit();
   for(int i=0;i<8;i++)ed.putFloat(geometry+"_"+i,points[i]);ed.apply();
  }
  remove(board);board=null;panel.setVisibility(View.VISIBLE);text.setText(points==null?"先校准":title);extend();
 }
 class Board extends View {
  final Paint pen=new Paint(Paint.ANTI_ALIAS_FLAG);
  final float[] a=new float[8];
  final String[] prompt={"第一排最左 · Q","第一排最右 · U","第三排最左 · Z","第三排最右 · M"};
  int step;int[] xy=new int[2];boolean wrong;
  Board(){super(Piano.this);setBackgroundColor(0x24000000);pen.setTextAlign(Paint.Align.CENTER);}
  int bar(){return Math.max(d(52),getHeight()/7);}
  @Override protected void onDraw(Canvas c){
   super.onDraw(c);getLocationOnScreen(xy);int w=getWidth(),b=bar();
   pen.setStyle(Paint.Style.FILL);pen.setColor(wash);c.drawRect(0,0,w,b,pen);pen.setTextSize(d(15));pen.setColor(Color.WHITE);
   String msg=wrong?"位置不匹配，请按顺序重试":step<4?"请点 "+prompt[step]+" 的中心":"检查圆圈是否对准 21 个琴键";
   c.drawText(msg,w*.35f,b*.60f,pen);c.drawText("重来",w*.69f,b*.60f,pen);c.drawText("取消",w*.81f,b*.60f,pen);
   pen.setColor(step==4?accent:0xff789692);c.drawText("保存",w*.93f,b*.60f,pen);
   for(int j=0;j<(step==4?21:step);j++){
    float x=(step==4?Plan.coord(a,j,0):a[j*2])-xy[0],y=(step==4?Plan.coord(a,j,1):a[j*2+1])-xy[1];
    pen.setStyle(Paint.Style.STROKE);pen.setStrokeWidth(d(4));pen.setColor(0xff123f40);c.drawCircle(x,y,d(16),pen);
    pen.setStrokeWidth(d(2));pen.setColor(0xff80ffdb);c.drawCircle(x,y,d(16),pen);pen.setStyle(Paint.Style.FILL);c.drawCircle(x,y,d(3),pen);
   }
  }
  @Override public boolean onTouchEvent(MotionEvent e){
   if(e.getActionMasked()!=MotionEvent.ACTION_UP||!safe())return true;
   extend();float x=e.getX()/getWidth();
   if(e.getY()<bar()){
    if(x>.87f&&step==4){closeBoard(true);return true;}
    if(x>.75f&&x<=.87f){closeBoard(false);return true;}
    if(x>.61f&&x<=.75f){step=0;wrong=false;}
   }else if(step<4){
    wrong=false;a[2*step]=e.getRawX();a[2*step+1]=e.getRawY();step++;
    if(step==4&&!Plan.valid(a,width,height)){step=0;wrong=true;}
   }
   invalidate();return true;
  }
 }
 void begin(){
  if(releaseFailed){stop("松开失败，请重新准备");return;}
  if(inFlight||releasing>0){text.setText("等待松开");return;}maxDelay=0;previousCallbackMs=-1;origin=Math.max(0,resumeAt);
  Plan.Cursor cursor=new Plan.Cursor(plan,origin);
  if(cursor.first==null){position(0);return;}
  initial=cursor.first;restarted=index=cursor.index;completed=0;sessionSize=plan.size()-index;
  playing=true;resumeAt=-1;epoch++;cal.setEnabled(false);cal.setAlpha(.35f);HudIcon.set(play,"暂停",wash);text.setText(title+" · 1 秒");
  start=SystemClock.uptimeMillis()+1000-origin;schedule();
 }
 void remember(String reason){remember(reason,"");}
 void remember(String reason,String details){
  if(saved==null||plan==null||plan.isEmpty())return;
  int i=Math.min(index,plan.size()-1);
  Plan.Batch b=index==restarted&&initial!=null?initial:plan.get(i);
  StringBuilder keys=new StringBuilder();
  for(Plan.Hit h:b.hits)keys.append(Plan.KEYS.charAt(h.key));
  int ms=index==plan.size()?b.end:b.at;
  String summary=String.format(Locale.ROOT,"%s · %.2f× · %s\n已完成 %d/%d 组 · 计划位置 %02d:%02d.%03d · %s",
    title,speed/100.0,reason,completed,sessionSize,ms/60000,ms/1000%60,ms%1000,keys);
  saved.edit().putString("lastPlay",summary+details).apply();
 }
 void finishPlay(String s){finishPlay(s,"");}
 void finishPlay(String s,String details){
  remember(s,details);
  if(!dragging)displayTime(s.equals("完成")?duration:0);
  consumeNext=false;release(held);playing=false;epoch++;extend();cal.setEnabled(true);cal.setAlpha(1f);resumeAt=-1;HudIcon.set(play,"播放",wash);text.setText(s+" "+completed+"/"+sessionSize);log(title+" · "+s+" · 系统完成 "+completed+"/"+sessionSize+" 组 · 最迟发起 +"+maxDelay+" ms");
 }
 void schedule(){
  if(index==plan.size()){finishPlay("完成");changeSong(1,true);return;}
  final int ticket=epoch;Plan.Batch b=index==restarted?initial:plan.get(index);
  ui.postAtTime(()->{if(ticket==epoch&&playing)send(b,ticket);},start+b.at);
 }
 // Keep only handles to pointers actually acknowledged by Android.
 static class Pointer {
  Path path;GestureDescription.StrokeDescription stroke;
  Pointer(Path p,GestureDescription.StrokeDescription s){path=p;stroke=s;}
 }
 Map<Integer,Pointer> held=new HashMap<>();
 boolean inFlight;
 void release(Map<Integer,Pointer> map){
  if(map.isEmpty())return;
  try{
   GestureDescription.Builder g=new GestureDescription.Builder();
   for(Pointer p:map.values())g.addStroke(p.stroke.continueStroke(p.path,0,1,false));
   if(dispatchGesture(g.build(),new GestureResultCallback(){
    @Override public void onCompleted(GestureDescription d){releasing--;}
    @Override public void onCancelled(GestureDescription d){releasing--;releaseFailed=true;}
   },new Handler(Looper.getMainLooper())))releasing++;
   else{releaseFailed=true;log("系统未确认松开，请检查屏幕");}
  }catch(RuntimeException e){releaseFailed=true;log("松开失败，请检查屏幕");}
  map.clear();
 }
 void send(Plan.Batch b,int ticket){
  long entered=SystemClock.uptimeMillis();
  if(!safe()){stop("前台已变化，停止发送");return;}
  long checked=SystemClock.uptimeMillis();
  long delay=checked-start-b.at;
  maxDelay=Math.max(delay,maxDelay);if(delay>180){
   finishPlay("调度超时",Plan.delayReport(index,entered-start-b.at,checked-entered,previousCallbackMs));
   return;
  }
  try{
   GestureDescription.Builder g=new GestureDescription.Builder();
   if(b.hits.size()>GestureDescription.getMaxStrokeCount()){finishPlay("触点过多");return;}
   Map<Integer,Pointer> next=new HashMap<>();
   boolean joining=!held.isEmpty()&&b.hits.size()>held.size();
   long untilNext=index+1<plan.size()?plan.get(index+1).at-b.at:-1;
   int[] loc=new int[2];panel.getLocationOnScreen(loc);
   for(Plan.Hit h:b.hits){
    float x=Plan.coord(points,h.key,0),y=Plan.coord(points,h.key,1);
    if(y<loc[1]+panel.getHeight()+d(5)){finishPlay("请重新校准");return;}
    boolean more=h.until>b.end;
    long original=Math.min(h.until,b.end)-b.at;
    long duration=Plan.strokeEnd(original,delay,untilNext,joining);
    Pointer prev=held.get(h.key);
    if(index!=restarted&&(h.at<b.at)!=(prev!=null)){finishPlay("续按异常");return;}
    Path path=new Path();path.moveTo(x,y);
    int offset=Plan.startOffset(prev!=null,!held.isEmpty());
    GestureDescription.StrokeDescription stroke=prev==null?
     new GestureDescription.StrokeDescription(path,offset,Math.max(1,duration-offset),more):prev.stroke.continueStroke(path,0,duration,more);
    if(more)next.put(h.key,new Pointer(path,stroke));
    g.addStroke(stroke);
   }
   if(index%3==0)text.setText((title.equals("一键连测")?(index<3?"定位":index<6?"和弦":index<9?"延音":"重弹"):title)+" "+(index+1)+"/"+plan.size());
   if(!safe()){stop("前台改变，取消触控");return;}
   final long sentAt=SystemClock.uptimeMillis();
   if(!dispatchGesture(g.build(),new GestureResultCallback(){
    @Override public void onCompleted(GestureDescription desc){
     inFlight=false;
     if(epoch!=ticket||!playing){release(next);return;}
     if(consumeNext){playlist.started(songId);consumeNext=false;}
     previousCallbackMs=SystemClock.uptimeMillis()-sentAt;
     held=next;completed++;index++;schedule();
    }
    @Override public void onCancelled(GestureDescription desc){
     inFlight=false;
     if(epoch==ticket&&playing)finishPlay("系统取消");
    }
   },new Handler(Looper.getMainLooper()))){finishPlay("发送失败");return;}
   held.clear();inFlight=true;
   ui.postDelayed(()->{if(epoch==ticket&&playing&&index<plan.size()&&(index==restarted?initial:plan.get(index))==b){finishPlay("回调超时");release(next);}},b.end-b.at+1200);
  }catch(RuntimeException e){finishPlay("触控异常");}
 }
}
