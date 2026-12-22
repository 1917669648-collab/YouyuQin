package cn.youyuqin.mobile;

import java.util.*;

// Shared on the main looper by the WebView and the accessibility service.
// Only song IDs from the scanned library can enter either list.
final class Playlist {
 static final int MANUAL=0, ORDER=1, LOOP=2, ONE=3;
 final List<String> pending=new ArrayList<>(), visible=new ArrayList<>();
 int mode;
 void configure(int value){mode=value>=MANUAL&&value<=ONE?value:MANUAL;}
 void toggle(String id){if(!pending.remove(id))pending.add(id);}
 // Commit the return position only when the queued song actually starts.
 private String insert,anchor,candidate,origin;
 void resetPosition(){insert=anchor=candidate=origin=null;}
 void started(String id){
  if(!pending.isEmpty()&&pending.get(0).equals(id)){
   pending.remove(0);
   if(id.equals(candidate)&&!visible.contains(id)){insert=id;anchor=origin;}
   else resetPosition();
  }else resetPosition();
  candidate=origin=null;
 }
 String next(String current,boolean auto){
  if(auto&&mode==MANUAL)return null;
  String base=current.equals(insert)&&!visible.contains(current)?anchor:current;
  if(!pending.isEmpty()){
   origin=base;candidate=pending.get(0);return candidate;
  }
  int n=visible.size(),i=visible.indexOf(base)+1;
  if(mode==ONE&&i>0)return base;
  if(n==0||i==n&&mode==ORDER)return null;
  return visible.get(i%n);
 }
 String previous(String current){
  if(current.equals(insert)&&!visible.contains(current)&&visible.contains(anchor))return anchor;
  int n=visible.size(),i=visible.indexOf(current);
  return n==0?null:visible.get(i<=0?n-1:i-1);
 }
}
