package cn.youyuqin.mobile;
import java.util.*;
import java.util.regex.*;
import static cn.youyuqin.mobile.Plan.*;

// BetterGI's yuanqin and keyboard formats, converted to a shared millisecond timeline.
final class Notation {
 static final Pattern Y=Pattern.compile("(?:\\(([A-Z0-9]*)\\)|([A-Z0-9@%]))\\[([0-9]+(?:\\.[0-9]+)?|[&^])(?:-([*#%36]|[0-9]+\\.[36$]))?\\]");
 static class Event {
  double time;String keys;boolean down;
  Event(double t,String k,boolean d){time=t;keys=k;down=d;}
 }
 static class Note {
  String key,mod;double duration;
  Note(String k,String m,double d){key=k;mod=m;duration=d;}
 }
 ArrayList<Event> events=new ArrayList<>();
 double pos;
 boolean warning;
 void strike(String k,double a,double d){
  if(k.equals("@")||k.equals("0"))return;
  need(events.size()<150000,"事件过多");
  events.add(new Event(a,k,true));events.add(new Event(a+d,k,false));
 }
 String convert(String kind,String notes,double bpm,String sig){
  need(notes.length()<1000000,"谱面过长");
  if(kind.equals("midi"))return notes;
  need(bpm>=1&&bpm<=2000,"速度无效");
  String s=notes.toUpperCase(Locale.ROOT);
  if(kind.equals("keyboard")){
   for(Node n:group(s,'\0',0)){double d=60000*n.n/bpm;emit(n,pos,d);pos+=d;}
  }else{
   need(kind.isEmpty()||kind.equals("yuanqin"),"仅支持 midi / yuanqin / keyboard");
   yuan(s,bpm,sig);
  }
  need(pos<=7200000,"时长超限");
  Collections.sort(events,(a,b)->Double.compare(a.time,b.time));
  if(kind.equals("keyboard")){
   Map<String,Event> last=new HashMap<>();
   for(Event e:events){
    if(!e.down){last.put(e.keys,e);continue;}
    Event prev=last.remove(e.keys);
    if(prev!=null&&Math.abs(e.time-prev.time)<.00001){prev.keys="";e.keys="";}
   }
  }
  StringBuilder out=new StringBuilder();long prev=0;
  for(Event e:events){
   if(e.keys.isEmpty())continue;
   long at=Math.round(e.time*10);if(out.length()>0)out.append('|');
   out.append(e.down?'D':'U').append(e.keys).append(at-prev);prev=at;
  }
  return out.toString();
 }
 void yuan(String s,double bpm,String sig){
  int unit=4;
  if(!sig.isEmpty()){String[] ts=sig.split("/");need(ts.length==2,"拍号错误");unit=value(ts[1]);need(unit>=1&&unit<=128,"拍号无效");}
  String clean=s.replaceAll("[|\\s]","");
  Matcher m=Y.matcher(clean);List<Note> seq=new ArrayList<>();
  for(int offset=0;offset<clean.length();offset=m.end()){
   need(m.region(offset,clean.length()).lookingAt()&&seq.size()<75000,"原琴谱格式错误");
   String k=m.group(1)==null?m.group(2):m.group(1),mod=m.group(4)==null?"":m.group(4),v=m.group(3);
   if(k.matches(".*[0-9].*")||k.isEmpty()){warning=true;k=k.replaceAll("[0-9]","");if(k.isEmpty())k="@";}
   if(k.equals("%")||mod.equals("%")){bpm=Double.parseDouble(v);need(bpm>=1&&bpm<=2000,"变速无效");continue;}
   need(k.length()<=21,"和弦过大");
   if(v.equals("&")||v.equals("^")){seq.add(new Note(k,v,0));continue;}
   double den=Double.parseDouble(v);need(den>0&&den<=100000,"音值无效");
   double d=60000/bpm*unit/den;
   if(mod.equals("*"))d*=1.5;
   if(mod.equals("#"))d=60000/bpm/16;
   if(mod.equals("3")||mod.equals("6"))d/=Integer.parseInt(mod);
   seq.add(new Note(k,mod,d));
  }
  for(int i=0;i<seq.size();i++){
   if(!seq.get(i).mod.contains("."))continue;
   int j=i;double weight=0;
   for(;;j++){
    need(j<seq.size(),"缺少连音组结尾");String mod=seq.get(j).mod;
    int n=value(mod.split("\\.")[0]);need(n>0&&mod.contains("."),"连音组无效");weight+=1.0/n;
    if(mod.endsWith("$"))break;
   }
   double d=seq.get(j).duration;
   for(int t=i;t<=j;t++)seq.get(t).duration=d/weight/value(seq.get(t).mod.split("\\.")[0]);
   i=j;
  }
  for(int i=0;i<seq.size();i++){
   Note n=seq.get(i);
   if(n.mod.equals("&")||n.mod.equals("^")){events.add(new Event(pos,n.key,n.mod.equals("^")));continue;}
   double grace=0;
   if(!n.mod.equals("#"))for(int j=i+1;j<seq.size()&&seq.get(j).mod.equals("#");j++)grace+=seq.get(j).duration;
   if(grace<n.duration)n.duration-=grace;
   strike(n.key,pos,n.duration);pos+=n.duration;
  }
 }
 static class Node{char c;int n=1;List<Node> children;}
 int cursor;
 List<Node> group(String s,char end,int depth){
  need(depth<=24&&s.length()<=300000,"键盘谱过长或嵌套过深");
  List<Node> nodes=new ArrayList<>();
  while(cursor<s.length()){
   char c=s.charAt(cursor++);
   if(end!=0&&c==end)return nodes;
   if("/>\r\n\t|".indexOf(c)>=0)continue;
   if(c=='-'){need(!nodes.isEmpty(),"延长线缺少前音");nodes.get(nodes.size()-1).n++;continue;}
   Node n=new Node();n.c=c==' '?'0':c;int at="([{".indexOf(c);
   if(at>=0){n.children=group(s,")]}".charAt(at),depth+1);need(!n.children.isEmpty(),"空音组");}
   else need(n.c=='0'||KEYS.indexOf(n.c)>=0,"键盘谱包含非琴键");
   nodes.add(n);
  }
  need(end==0,"括号未闭合");return nodes;
 }
 void emit(Node n,double a,double d){
  if(n.children==null){strike(""+n.c,a,d);return;}
  int total=0;for(Node c:n.children)total+=c.n;
  for(Node c:n.children){
   double duration=n.c=='['?d*c.n/total:d;emit(c,a,duration);if(n.c=='[')a+=duration;
  }
 }
}
