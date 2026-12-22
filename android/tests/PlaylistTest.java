package cn.youyuqin.mobile;

import java.util.*;

public class PlaylistTest {
 static void expect(Object got,Object expected){
  if(!Objects.equals(got,expected))throw new AssertionError(got+" != "+expected);
 }
 static void rejected(String notes,String why){
  try{Plan.frames(Plan.read(notes,120,500));throw new AssertionError("limit missing");}
  catch(IllegalArgumentException e){expect(e.getMessage().contains(why),true);}
 }
 public static void main(String[]args){
  Playlist p=new Playlist();
  p.visible.addAll(Arrays.asList("A","C"));
  expect(p.next("C",false),"A");expect(p.next("B",false),"A");
  expect(p.previous("A"),"C");
  p.toggle("B");p.toggle("D");expect(p.next("A",true),null);
  expect(p.next("A",false),"B");p.started("A");expect(p.next("A",false),"B");
  p.started("B");expect(p.next("B",false),"D");p.toggle("D");
  p.configure(1);expect(p.next("A",true),"C");expect(p.next("C",false),null);
  p.configure(2);expect(p.next("C",true),"A");
  p.configure(3);expect(p.next("C",true),"C");p.toggle("A");
  expect(p.next("C",true),"A");p.started("A");expect(p.next("A",false),"A");
  p.configure(-3);expect(p.mode,0);p.visible.clear();expect(p.next("C",false),null);
  Random r=new Random(110);String current="0",base="0";
  Set<String> q=new LinkedHashSet<>();
  for(int i=0;i<159;i+=2)p.visible.add(""+i);
  for(int i=0;i<50000;i++){
   String id=""+r.nextInt(159);
   int mode=r.nextInt(4);p.configure(mode);
   if(r.nextBoolean()){if(!q.add(id))q.remove(id);p.toggle(id);}
   boolean auto=r.nextBoolean();int at=p.visible.indexOf(base)+1;
   String expected=auto&&mode==0?null:!q.isEmpty()?q.iterator().next():mode==3&&at>0?base:
    at==80&&mode==1?null:""+(2*(at%80));
   expect(p.next(current,auto),expected);
   if(expected!=null&&r.nextBoolean()){p.started(expected);q.remove(expected);current=expected;if(p.visible.contains(current))base=current;}
   expect(p.pending,new ArrayList<>(q));
  }
  rejected("DQWERTYUASDF0|UQWERTYUASDF200","同时起音需要 11");
  rejected("DQWERTY0|DUASDF120|UQWERTYUASDF200","00:00.120 延音叠加需要 11");
  System.out.println("50000 playlist transitions + guard checks passed");
 }
}
