package cn.youyuqin.mobile;
import java.util.*;

final class Chains {
 static int check(ArrayList<Plan.Batch> source,boolean report){
  ArrayList<Plan.Batch> adapted=Plan.touchNotes(source);
  int shortened=0,peak=0,lost=0,touched=0,heldUntil=0,notes=0;
  for(int i=0;i<adapted.size();i++){
   Plan.Batch b=adapted.get(i),original=source.get(i);
   if(b.at!=original.at||b.hits.size()!=original.hits.size())throw new AssertionError("changed chord");
   if(heldUntil<=b.at)touched=0;
   for(int k=0;k<b.hits.size();k++){
    Plan.Hit a=original.hits.get(k),h=b.hits.get(k);
    if(a.at!=h.at||a.key!=h.key||h.until<=h.at||h.until>a.until)throw new AssertionError("changed onset");
    heldUntil=Math.max(heldUntil,h.until);touched++;notes++;
    if(touched>10)throw new AssertionError("invalid pointer budget");
    if(a.until==h.until)continue;
    shortened++;peak=Math.max(peak,a.until-h.until);lost+=a.until-h.until;
    if(report)System.out.println("  "+Plan.KEYS.charAt(a.key)+" at "+h.at+" ms: release "+a.until+" -> "+h.until);
   }
  }
  if(report)System.out.printf("notes=%d releaseCuts=%d peakMs=%d totalMs=%d%n",notes,shortened,peak,lost);
  return shortened;
 }
 static void cases(){
  ArrayList<Plan.Batch> src=Plan.read("DQ0|DA100|UA40|DA60|UA40|DA60|UA40|DA60|UA40|DA60|UA40|DA60|UA40|DA60|UA40|DA60|UA40|DA60|UA40|DA60|UA40|UQ60",120,500);
  if(check(src,false)!=1||src.get(0).hits.get(0).until!=1100)throw new AssertionError("lost notes or modified source");
  if(Plan.touchNotes(src).get(0).hits.get(0).until!=1000)throw new AssertionError("unexpected split");
 }
}
