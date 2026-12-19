package cn.youyuqin.mobile;
import java.util.*;
import java.nio.file.*;
import java.util.regex.*;
public class Check {
 static int passed;
 static void ok(boolean condition){if(!condition)throw new AssertionError("check "+(passed+1));passed++;}
 static ArrayList<Plan.Batch> asset(String name,int n)throws Exception{
  String raw=new String(Files.readAllBytes(Paths.get("assets",name+".json")),"UTF-8");
  Matcher m=Pattern.compile("\"notes\"\\s*:\\s*\"([^\"]*)\"").matcher(raw);
  ok(m.find());ArrayList<Plan.Batch> a=Plan.read(m.group(1),120,500);
  ok(a.size()==n);System.out.println(name+": "+a.size()+" groups, last up "+a.get(n-1).end+"ms");return a;
 }
 static void reject(String s){
  try{Plan.read(s,120,500);throw new AssertionError(s);}catch(IllegalArgumentException expected){passed++;}
 }
 public static void main(String[] args)throws Exception{
  for(String edition:new String[]{"手机适配版","电脑高还原版"}){
   String file="溪声（"+edition+"）.json";
   String raw=new String(Files.readAllBytes(Paths.get("..","示例",file)),"UTF-8");
   Matcher events=Pattern.compile("\"notes\"\\s*:\\s*\"([^\"]+)\"").matcher(raw);
   ok(events.find());
   for(int rate:new int[]{50,75,100,125,150}){
    ArrayList<Plan.Batch> notes=Plan.parse(events.group(1),120,500,rate);
    ok(notes.size()==16);
    for(int i=0;i<16;i++){
     Plan.Batch group=notes.get(i);
     ok(group.at==Math.round(i*25000.0/rate));
     boolean found=false;
     for(Plan.Hit note:group.hits)if(Plan.KEYS.charAt(note.key)=="ASDFGHGFDSAQWESA".charAt(i))found=true;
     ok(found);
    }
    ok(Plan.touchSummary(notes,Plan.frames(notes)).isEmpty()==edition.startsWith("手机"));
   }
  }
  ArrayList<Plan.Batch> all=asset("check",14);
  ok(all.get(13).at-all.get(9).at==800);
  ArrayList<Plan.Batch> single=asset("single",3);
  for(int i=0;i<3;i++)ok(single.get(i).hits.get(0).key==i*7);
  for(Plan.Batch b:asset("chord",3))ok(b.hits.size()==3);
  ArrayList<Plan.Batch> a=asset("sustain",3);
  ok(a.get(0).end==240&&a.get(1).at==960&&a.get(1).end==1400);
  ok(a.get(2).at==1920&&a.get(2).hits.get(0).until==2160&&a.get(2).hits.get(1).until==2360);
  a=asset("repeat",5);for(int i=0;i<5;i++)ok(a.get(i).at==200*i);
  a=asset("star",42);ok(a.get(41).end==18555);
  a=Plan.read("DQ0~200|UQ150|DQ20|UQ90",120,500);ok(a.get(0).end==140&&a.get(1).at==170);
  a=Plan.read("DQ0|UQ240|*60|DA240|UA120",120,480);ok(a.get(0).end==250&&a.get(1).at==750&&a.get(1).end==1000);
  reject("DI0|UI100");reject("DQ0~A:100|UQ130");reject("DQ0~6000|UQ100");reject("DQ0~Q:1,Q:2|UQ30");
  a=Plan.frames(Plan.read("DQ0|DA100|UA130|UQ420",120,500));
  ok(a.size()==3&&a.get(0).end==100&&a.get(1).hits.size()==2&&a.get(2).hits.size()==1);
  ok(a.get(0).hits.get(0)==a.get(2).hits.get(0)&&a.get(2).end==650);
  ok(Plan.parse("DQ0|UQ150",120,500,150).get(0).end==100);
  ok(Plan.parse("DQ0|UQ150",120,500,50).get(0).end==300);
  // Long stationary holds produce DOWN and UP only. No empty middle gestures.
  a=Plan.frames(Plan.read("DQ0|UQ1800",120,500));
  ok(a.size()==2&&a.get(0).at==0&&a.get(1).at==1350&&a.get(1).end==1800);
  ok(Plan.startOffset(false,false)==0);
  ok(Plan.startOffset(true,true)==0);
  ok(Plan.startOffset(false,true)==1);
  // An old note ends 15 ms after a new bass note/chord. The 18 ms
  // callback margin used to put UP and the new DOWN both at t=1.
  for(String bass:new String[]{"V","CBM"}){
   String fixture="DW0|D"+bass+"228|UW12|DE0|UE240|U"+bass+"240";
   for(int rate:new int[]{50,75,100,125,150}){
    ArrayList<Plan.Batch> frames=Plan.frames(Plan.parse(fixture,100,480,rate));
    Plan.Batch handoff=frames.get(1);
    ok(handoff.hits.size()==1+bass.length());
    ok(handoff.hits.get(0).until==frames.get(2).at);
    int gap=frames.get(2).at-handoff.at;
    ok(rate!=100||gap==15);
    for(int lag:new int[]{0,1,9,18,45,180}){
     long up=Plan.strokeEnd(gap,lag,gap,true);
     ok(up>Plan.startOffset(false,true));
     ok(up==Math.max(2,gap-18-lag));
    }
   }
  }
  ok(Plan.strokeEnd(300,0,300,true)==282);
  ok(Plan.strokeEnd(15,0,15,false)==1);
  ok(Plan.strokeEnd(300,20,-1,false)==280);
  ok(Plan.delayReport(7,175,7,210).contains("第 8 组迟到 182 ms"));
  ok(!Plan.delayReport(0,181,0,-1).contains("上组"));
  // First continuation with a new finger in 8 Letters (V held, E starts).
  a=Plan.frames(Plan.read("DW0|UW420|DVW60|UW80|DE40|UE80|UV240",89,480));
  ok(a.get(3).at==843&&a.get(3).hits.size()==2);
  ok(a.get(3).hits.get(0).key==Plan.KEYS.indexOf('V')&&a.get(3).hits.get(1).key==Plan.KEYS.indexOf('E'));
  ok(Plan.read("DK0|UK40|DQ0|UQ120",120,500).get(0).at==40);
  try{Plan.frames(Plan.read("DQWERTYUASDF0|UQWERTYUASDF80",120,500));throw new AssertionError();}catch(IllegalArgumentException expected){passed++;}
  String[] demo={"(qa)[4] | @[8]e[8-*]","Q[4-8.3]W[4-8.3]E[4-8.$]","Q[4]D[4-#]E[4]","%[60-%]Q[4]","(AQ)- [WE]/T","Q-Q[AW] ","Q[^]E[4]Q[&]"};
  int[] ends={1125,500,1000,1000,600,2000,500};
  for(int i=0;i<demo.length;i++){
   Notation n=new Notation();String normalized=n.convert(i==4||i==5?"keyboard":"yuanqin",demo[i],i==4?500:120,"");
   a=Plan.read(normalized,60,10000);int end=0;for(Plan.Batch b:a)end=Math.max(end,b.end);ok(end==ends[i]);
  }
  for(String bad:new String[]{"Q[0]","Q[4-8.3]","[AQ"})try{new Notation().convert(bad.equals("[AQ")?"keyboard":"yuanqin",bad,120,"");throw new AssertionError();}catch(IllegalArgumentException expected){passed++;}  a=asset("poly",7);ok(a.get(0).end==800&&a.get(3).at==1200&&a.get(6).end==1940);
  ok(Plan.frames(a).get(1).hits.size()==2);
  reject("DAQ0~300|UAQ250");reject("DQ0~0|UQ200");reject("DQ0|UQ0|DQ0|UQ60");
  Chains.cases();for(String id:new String[]{"letters","mirror","moon"}){
   String raw=new String(Files.readAllBytes(Paths.get("assets",id+".json")),"UTF-8");
   Matcher m=Pattern.compile("\"notes\"\\s*:\\s*\"([^\"]+)\"").matcher(raw);
   Matcher bpm=Pattern.compile("\"bpm\"\\s*:\\s*([0-9.]+)").matcher(raw);
   Matcher ticks=Pattern.compile("\"ticks\"\\s*:\\s*([0-9]+)").matcher(raw);
   ok(m.find()&&bpm.find()&&ticks.find());
   for(int speed:new int[]{50,75,100,125,150}){
    ArrayList<Plan.Batch> src=Plan.parse(m.group(1),Double.parseDouble(bpm.group(1)),Double.parseDouble(ticks.group(1)),speed);Chains.check(src,id.equals("letters")&&speed==100);ArrayList<Plan.Batch> frames=Plan.frames(src);
    if(speed==100&&id.equals("letters")){
     ok(Plan.touchSummary(src,frames).contains("10 个音"));
     ok(Plan.touchSummary(src,frames).contains("225 ms"));
    }
    Map<Integer,Plan.Hit> held=new HashMap<>();int prev=0;
    for(Plan.Batch b:frames){
     ok(b.at>=prev&&b.end>b.at&&b.end-b.at<=450);
     prev=b.end;
     boolean carried=!held.isEmpty(),change=false;
     int initiallyPresent=0;
     for(Plan.Hit h:b.hits){
      int offset=Plan.startOffset(h.at<b.at,carried);
      if(offset==0)initiallyPresent++;
      if(h.at==b.at||h.until<=b.end)change=true;
      if(h.at==b.at&&carried)ok(offset==1);
     }
     ok(change);
     ok(initiallyPresent==(carried?held.size():b.hits.size()));
     for(Plan.Hit h:b.hits){
      ok(h.at==b.at?held.remove(h.key)==null:held.remove(h.key)==h);
      if(h.until>b.end)held.put(h.key,h);
     }
     for(Plan.Hit active:held.values())ok(active.until>b.end&&b.hits.contains(active));
    }
    ok(held.isEmpty());
   }
  }
  float[] corners={480,420,1920,420,480,900,1920,900};
  ok(Plan.valid(corners,2400,1080));
  for(int k=0;k<21;k++){ok(Math.abs(Plan.coord(corners,k,0)-(480+240*(k%7)))<.01);ok(Math.abs(Plan.coord(corners,k,1)-(420+240*(k/7)))<.01);}
  ok(!Plan.valid(corners,1080,2400));ok(!Plan.valid(new float[8],2400,1080));
  ok(Plan.game("com.miHoYo.Yuanshen")&&Plan.game("com.miHoYo.GenshinImpact")&&Plan.game("com.miHoYo.ys.bilibili"));
  ok(!Plan.game(null)&&!Plan.game("com.miHoYo.Yuanshen.fake")&&!Plan.game("cn.youyuqin.mobile"));
  a=Plan.read("DAQ0|UAQ200|DQ400|UQ200",120,500);
  String out=Arrange.extend(a,0,0,200);
  ok(!out.contains("~")&&Arrange.end(a)==800);
  ArrayList<Plan.Batch> copy=Plan.read(out,120,500);
  ok(copy.get(0).hits.get(0).until==200&&copy.get(0).hits.get(1).until==400);
  ok(a.get(0).hits.get(1).until==200&&copy.get(1).at==600);
  try{Arrange.extend(a,0,0,400);throw new AssertionError();}catch(IllegalArgumentException expected){passed++;}
  try{Arrange.extend(a,0,100,400);throw new AssertionError();}catch(IllegalArgumentException expected){passed++;}
  Map<String,Boolean> prefs=new HashMap<>();
  Theme fresh=new Theme(prefs);
  ok(fresh.jade&&fresh.sync&&fresh.overlayJade());
  prefs.put("jade",false);ok(!new Theme(prefs).jade&&!new Theme(prefs).overlayJade());
  prefs.put("sync",false);prefs.put("hud",true);
  ok(!new Theme(prefs).jade&&new Theme(prefs).overlayJade());
  prefs.remove("jade");prefs.put("hud",false);
  ok(new Theme(prefs).jade&&!new Theme(prefs).overlayJade());
  prefs.put("sync",true);ok(new Theme(prefs).overlayJade());
  System.out.println(passed+" checks passed");
 }
}







