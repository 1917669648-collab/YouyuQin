package cn.youyuqin.mobile;
import java.util.*;

// Flatten a copy using 1 ms ticks. Only the selected release is moved.
final class Arrange {
 static int end(List<Plan.Batch> score){
  int end=0;for(Plan.Batch b:score)end=Math.max(end,b.end);return end;
 }
 static String extend(List<Plan.Batch> score,int key,int at,int extra){
  Plan.need(key>=0&&key<21&&extra>=0&&extra<=5000,"延音参数无效");
  TreeMap<Integer,StringBuilder[]> times=new TreeMap<>();
  boolean found=false;int limit=-1;
  for(Plan.Batch b:score)for(Plan.Hit h:b.hits){
   int up=h.until;
   if(h.key==key){
    if(found&&limit>=0){Plan.need(limit+Plan.GAP<=h.at,"与下一个同键音过近，请缩短延音");limit=-1;}
    if(h.at==at){found=true;up+=extra;limit=up;}
   }
   char k=Plan.KEYS.charAt(h.key);
   slot(times,h.at)[1].append(k);slot(times,up)[0].append(k);
  }
  Plan.need(found||extra==0,"未找到该音符");
  StringBuilder text=new StringBuilder();int prev=0;
  for(Map.Entry<Integer,StringBuilder[]> e:times.entrySet())for(int i=0;i<2;i++){
   StringBuilder keys=e.getValue()[i];if(keys.length()==0)continue;
   if(text.length()!=0)text.append('|');
   text.append(i==0?'U':'D').append(keys).append(e.getKey()-prev);prev=e.getKey();
  }
  return text.toString();
 }
 static StringBuilder[] slot(TreeMap<Integer,StringBuilder[]> map,int at){
  StringBuilder[] pair=map.get(at);
  if(pair==null){pair=new StringBuilder[]{new StringBuilder(),new StringBuilder()};map.put(at,pair);}
  return pair;
 }
}
