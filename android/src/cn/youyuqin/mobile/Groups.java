package cn.youyuqin.mobile;

import java.util.*;

// Separate from the legacy star<song id> booleans. One string also participates
// in Backup's existing atomic settings merge and rollback.
final class Groups {
 static final String KEY="groups.v1";
 final Map<String,Set<String>> sets=new LinkedHashMap<>();
 static String name(String raw){
  String n=raw.trim();
  if(n.isEmpty()||n.codePointCount(0,n.length())>24||n.matches(".*[\\p{Cntrl}].*")||n.indexOf('\n')>=0||n.indexOf('\r')>=0||
     n.equals("全部分组")||n.equals("喜欢")||n.equals("收藏"))throw new IllegalArgumentException("请使用 1 至 24 字的自定义组名");
  return n;
 }
 void create(String raw,String old){
  String n=name(raw);
  if(old!=null&&!sets.containsKey(old))throw new IllegalArgumentException("找不到分组");
  if(n.equals(old))return;
  for(String key:sets.keySet())if(!key.equals(old)&&key.equalsIgnoreCase(n))throw new IllegalArgumentException("已有同名分组");
  sets.put(n,old==null?new LinkedHashSet<>():sets.remove(old));
 }
 void toggle(String n,String id){
  Set<String> members=sets.get(n);
  if(members==null)throw new IllegalArgumentException("找不到分组");
  if(!members.remove(id))members.add(id);
 }
 void removeSong(String id){for(Set<String> set:sets.values())set.remove(id);}
 String encode(){
  StringBuilder text=new StringBuilder();
  for(Map.Entry<String,Set<String>> entry:sets.entrySet()){
   if(text.length()>0)text.append('\n');
   text.append(entry.getKey());
   for(String id:entry.getValue())text.append('\t').append(id);
  }
  if(sets.size()>256||text.length()>1024*1024)throw new IllegalArgumentException("分组数据过多，请精简后重试");
  return text.toString();
 }
 static Groups read(String data){
  Groups g=new Groups();
  Archive.require(data.length()<=1024*1024);
  if(!data.isEmpty())for(String line:data.split("\n",-1)){
   String[] a=line.split("\t",-1);
   Archive.require(g.sets.size()<256&&a[0].equals(name(a[0]))&&!g.sets.containsKey(a[0]));
   g.create(a[0],null);
   Set<String> members=g.sets.get(a[0]);
   for(int i=1;i<a.length;i++)Archive.require(a[i].matches("[a-zA-Z0-9_-]{1,80}[.]json")&&members.add(a[i]));
  }
  return g;
 }
 void exportTo(Properties p,Set<String> valid){
  for(Set<String> members:sets.values())members.retainAll(valid);
  p.setProperty(KEY,encode());
 }
 void merge(Properties p,Set<String> valid){
  Groups imported=read(p.getProperty(KEY,""));
  for(Map.Entry<String,Set<String>> e:imported.sets.entrySet()){
   Archive.require(valid.containsAll(e.getValue()));
   String n=e.getKey();
   for(String local:sets.keySet())if(local.equalsIgnoreCase(n)){n=local;break;}
   if(!sets.containsKey(n))create(n,null);
   sets.get(n).addAll(e.getValue());
  }
 }
}
