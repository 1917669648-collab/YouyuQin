package cn.youyuqin.mobile;
import java.util.*;
import java.util.regex.*;

// No Android dependencies. Every stroke in one batch begins at the same instant.
final class Plan {
 static final String KEYS="QWERTYUASDFGHJZXCVBNM";
 static final int GAP=30;
 static class Hit {
  int key,at,extra,until;
  Hit(int k,int a,int e){key=k;at=a;extra=e;}
 }
 static class Batch {
  int at,end;
  ArrayList<Hit> hits=new ArrayList<>();
  Batch(int a){at=a;}
 }
 static final Pattern TOKEN=Pattern.compile("([DU])([A-Z]+|@)([0-9]+)(?:~(.+))?");
 static int value(String s){
  if(!s.matches("[0-9]{1,8}"))throw new IllegalArgumentException("时值格式错误");
  return Integer.parseInt(s);
 }
 static void need(boolean ok,String why){if(!ok)throw new IllegalArgumentException(why);}
 static ArrayList<Batch> read(String notes,double bpm,double ticks){
  return parse(notes,bpm,ticks,100);
 }
 static ArrayList<Batch> parse(String notes,double bpm,double ticks,int speed){
  need(speed>=50&&speed<=150,"倍速无效");
  need(ticks>=1&&ticks<=32767&&ticks==Math.rint(ticks),"ticks 无效");
  need(notes.length()<=4000000,"曲谱过长");
  ArrayList<Batch> out=new ArrayList<>();
  Hit[] held=new Hit[21],last=new Hit[21];
  double ms=0;
  int tokens=1;for(int i=0;i<notes.length();i++)if(notes.charAt(i)=='|')need(++tokens<=150000,"按键事件过多");
  int hits=0;
  for(String raw:notes.trim().split("\\|",-1)){
   String s=raw.trim();
   if(s.startsWith("*"))bpm=Double.parseDouble(s.substring(1));
   need(bpm>=20&&bpm<=400,"BPM 无效");
   if(s.startsWith("*"))continue;
   Matcher m=TOKEN.matcher(s);
   need(m.matches(),"仅支持 MIDI 型 notes");
   ms+=value(m.group(3))*60000.0/bpm/ticks;
   need(ms<=7200000,"曲谱超过两小时");
   int at=(int)Math.round(ms*100/speed);
   String keys=m.group(2).replace("K",""),tail=m.group(4);
   boolean down=m.group(1).equals("D");
   int[] extra=new int[21];
   if(tail!=null){
    need(down&&!keys.equals("@"),"延音须写在按下指令后");
    if(tail.contains(":")){
     for(String part:tail.split(",",-1)){
      need(!part.isEmpty(),"无效延音");int k=KEYS.indexOf(part.charAt(0));
      need(k>=0&&part.startsWith(":",1)&&keys.indexOf(part.charAt(0))>=0,"延音音位无效");
      need(extra[k]==0,"重复延音");extra[k]=value(part.substring(2));need(extra[k]>0,"延音不能为零");
     }
    }else{need(keys.length()==1,"和弦须指定延音键");need(value(tail)>0,"延音不能为零");Arrays.fill(extra,value(tail));}
   }
   if(keys.equals("@"))continue;
   for(char c:keys.toCharArray()){
    int k=KEYS.indexOf(c);need(k>=0,"不是 21 键琴谱");
    if(down&&held[k]==null){
     need(++hits<=150000,"音符过多");
     if(last[k]!=null)last[k].until=Math.min(last[k].until,at-Math.min(GAP,(at-last[k].at)/2));
     need(extra[k]<=5000,"延音超过 5000 ms");
     if(out.isEmpty()||out.get(out.size()-1).at!=at)out.add(new Batch(at));
     else if(last[k]!=null&&last[k].at==at)throw new IllegalArgumentException("同一毫秒内重复触发相同琴键，请降速");
     Hit h=held[k]=last[k]=new Hit(k,at,(int)Math.round(extra[k]*100.0/speed));
     out.get(out.size()-1).hits.add(h);
    }else if(!down&&held[k]!=null){
     held[k].until=at+held[k].extra;held[k]=null;
    }
   }
  }
  need(!out.isEmpty(),"没有音符");
  for(Hit h:held)if(h!=null)h.until=(int)Math.round((ms+90)*100/speed)+h.extra;
  for(Batch b:out){
   for(Hit h:b.hits){h.until=Math.max(h.at+1,h.until);b.end=Math.max(b.end,h.until);}
  }
  return out;
 }
 static IllegalArgumentException excess(int at,int count,boolean overlap){
  String pos=String.format(Locale.ROOT,"%02d:%02d.%03d",at/60000,at/1000%60,at%1000);
  return new IllegalArgumentException(pos+(overlap?" 延音叠加":" 同时起音")+"需要 "+count+" 个触点，最多 10 个。"+(overlap?"请缩短重叠音。":"请拆分和弦。"));
 }
 // Android 14 keeps touch identifiers until all fingers are up. A long
 // overlapping chain can exhaust them even when only three keys sound.
 // Split at the least costly release before the next chord runs out of IDs.
 // This transient copy is never used for preview, editing or MIDI export.
 static ArrayList<Batch> touchNotes(ArrayList<Batch> source){
  ArrayList<Batch> notes=new ArrayList<>(source.size());
  for(Batch b:source){
   Batch copy=new Batch(b.at);
   for(Hit h:b.hits){
    Hit note=new Hit(h.key,h.at,h.extra);note.until=h.until;copy.hits.add(note);
   }
   if(copy.hits.size()>10)throw excess(b.at,copy.hits.size(),false);
   notes.add(copy);
  }
  // Reject actual excess polyphony rather than silently dropping keys.
  int[] ends=new int[21];
  for(Batch b:notes){
   int count=b.hits.size();for(int end:ends)if(end>b.at)count++;
   if(count>10)throw excess(b.at,count,true);
   for(Hit h:b.hits)ends[h.key]=h.until;
  }
  int from=0;
  while(from<notes.size()){
   int j=from,used=0,last=0;
   while(j<notes.size()){
    Batch b=notes.get(j);
    if(j>from&&last<=b.at)break;
    if(used+b.hits.size()>10)break;
    for(Hit h:b.hits)last=Math.max(last,h.until);
    used+=b.hits.size();j++;
   }
   if(j==notes.size())break;
   if(last<=notes.get(j).at){from=j;continue;}
   int best=j;long bestLoss=Long.MAX_VALUE;
   for(int split=j;split>from;split--){
    int boundary=notes.get(split).at;long loss=0;
    for(int k=from;k<split;k++)for(Hit h:notes.get(k).hits)
     if(h.until>boundary)loss+=(h.until-boundary)+(h.extra>0?10000:0);
    if(loss<bestLoss){bestLoss=loss;best=split;}
   }
   int boundary=notes.get(best).at;
   for(int k=from;k<best;k++)for(Hit h:notes.get(k).hits)h.until=Math.min(h.until,boundary);
   from=best;
  }
  return notes;
 }
 // A frame only starts notes due now. Long presses are continued without a new down.
 static ArrayList<Batch> frames(ArrayList<Batch> source){
  ArrayList<Batch> notes=touchNotes(source);
  ArrayList<Batch> result=new ArrayList<>();List<Hit> live=new ArrayList<>();
  int i=0,at=notes.get(0).at;
  while(i<notes.size()||!live.isEmpty()){
   if(live.isEmpty())at=notes.get(i).at;
   if(i<notes.size()&&notes.get(i).at==at)live.addAll(notes.get(i++).hits);
   int next=i==notes.size()?Integer.MAX_VALUE:notes.get(i).at;
   int limit=Math.min(next,at+450);
   Batch frame=new Batch(at);
   for(Iterator<Hit> it=live.iterator();it.hasNext();){
    Hit h=it.next();frame.hits.add(h);
    frame.end=Math.max(frame.end,Math.min(limit,h.until));if(h.until<=limit)it.remove();
   }
   need(frame.hits.size()<=10,"同时触点超过 10 个");
   need(result.size()<180000,"触控组数过多");
   // A stationary continuation with no down or up produces no MotionEvent.
   // Keep the acknowledged pointers untouched until their next real change.
   boolean change=false;
   for(Hit h:frame.hits)if(h.at==frame.at||h.until<=frame.end){change=true;break;}
   if(change)result.add(frame);
   at=limit;
  }
  return result;
 }
 // Start in a rest, exactly on a chord, or partway through a held note.
 // Frames without any changes may be absent for long sustains.
 static final class Cursor {
  final int index;
  final Batch first;
  Cursor(List<Batch> frames,int ms){
   int lo=0,hi=frames.size();
   while(lo<hi){int mid=(lo+hi)>>>1;if(frames.get(mid).at<ms)lo=mid+1;else hi=mid;}
   if(lo>0&&(lo==frames.size()||frames.get(lo).at!=ms)){
    Batch partial=new Batch(ms);
    int limit=Math.min(ms+450,lo==frames.size()?Integer.MAX_VALUE:frames.get(lo).at);
    for(Hit h:frames.get(lo-1).hits)if(h.until>ms){
     partial.hits.add(h);partial.end=Math.max(partial.end,Math.min(limit,h.until));
    }
    if(!partial.hits.isEmpty()){index=lo-1;first=partial;return;}
   }
   index=lo;first=lo==frames.size()?null:frames.get(lo);
  }
 }
 static String touchSummary(ArrayList<Batch> notes,ArrayList<Batch> frames){
  int i=0,changed=0,max=0;
  for(Batch b:frames){
   if(i==notes.size()||b.at!=notes.get(i).at)continue;
   Batch src=notes.get(i++);
   int key=0;
   for(Hit h:b.hits)if(h.at==b.at){
    int cut=src.hits.get(key++).until-h.until;
    if(cut>0){changed++;max=Math.max(max,cut);}
   }
  }
  return changed==0?"":"为避免密集段漏音，游戏中 "+changed+" 个音提前松开，最多 "+max+" ms。原谱不变。";
 }
 static String delayReport(int index,long queued,long focus,long callback){
  return "\n第 "+(index+1)+" 组迟到 "+(queued+focus)+" ms · 进入时 "+queued+" ms · 前台检查 "+focus+" ms"
    +(callback<0?"":" · 上组发送至回调 "+callback+" ms");
 }
 // The first step of a continuation must contain only previously held pointers.
 // New fingers in the same chord start together at +1 ms instead of being
 // counted as continuations. Keep their planned release whenever possible.
 static int startOffset(boolean continuing, boolean hasHeld){
  return !continuing&&hasHeld?1:0;
 }
 // A new pointer joins at +1 ms. If a carried finger ends on that same
 // step Android can dispatch DOWN with an invalid pointer index. Reserve
 // a separate end step even when the callback margin exceeds the interval.
 static long strokeEnd(long original,long delay,long untilNext,boolean joining){
  long end=Math.max(Math.min(12,original),original-delay);
  if(untilNext>=0)end=Math.min(end,Math.max(1,untilNext-18-delay));
  return Math.max(joining?2:1,end);
 }
 static boolean game(String p){return "com.miHoYo.Yuanshen".equals(p)||"com.miHoYo.GenshinImpact".equals(p)||"com.miHoYo.ys.bilibili".equals(p);}
 static float coord(float[] corners,int k,int axis){
  float x=k%7/6f,y=k/7/2f;
  return (corners[axis]*(1-x)+corners[axis+2]*x)*(1-y)+(corners[axis+4]*(1-x)+corners[axis+6]*x)*y;
 }
 static boolean valid(float[] a,int w,int h){
  for(int i=0;i<8;i+=2)if(!(a[i]>0&&a[i]<w&&a[i+1]>h*.18f&&a[i+1]<h))return false;
  return a[2]-a[0]>w*.27&&a[6]-a[4]>w*.27&&a[5]-a[1]>h*.13&&a[7]-a[3]>h*.13
   &&Math.abs(a[1]-a[3])<h*.09&&Math.abs(a[5]-a[7])<h*.09&&Math.abs(a[0]-a[4])<w*.14&&Math.abs(a[2]-a[6])<w*.14;
 }
}
