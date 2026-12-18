package cn.youyuqin.mobile;

import java.nio.file.*;
import java.util.*;
import java.util.regex.*;
import java.io.*;

// Verify the event stream recorded by the isolated Android touch receiver.
// Times are relative to first ACTION_DOWN; multi-touch event order is temporal,
// not an assertion that a particular instrument produced sound.
public class TouchTrace {
 static List<Integer> downs=new ArrayList<>(),ups=new ArrayList<>();
 static List<Integer> expectedDown=new ArrayList<>(),expectedUp=new ArrayList<>();
 static void report(String name,List<Integer> expected,List<Integer> seen,PrintWriter writer) {
  Collections.sort(expected);
  ArrayList<Integer> errors=new ArrayList<>();
  int n=Math.min(expected.size(),seen.size());
  for(int i=0;i<n;i++){
   int diff=seen.get(i)-expected.get(i);
   errors.add(Math.abs(diff));
   writer.printf("%s,%d,%d,%d,%d%n",name,i+1,expected.get(i),seen.get(i),diff);
  }
  Collections.sort(errors);
  System.out.printf("%s expected=%d seen=%d absMedian=%d absP95=%d absMax=%d%n",name,expected.size(),seen.size(),errors.get(n/2),errors.get(95*n/100),errors.get(n-1));
 }
 public static void main(String[] args)throws Exception{
  String json=new String(Files.readAllBytes(Paths.get("assets/letters.json")),"UTF-8");
  Matcher note=Pattern.compile("\"notes\"\\s*:\\s*\"([^\"]+)\"").matcher(json);
  if(!note.find())throw new AssertionError();
  ArrayList<Plan.Batch> batches=Plan.read(note.group(1),89,480);
  for(Plan.Batch b:batches)for(Plan.Hit h:b.hits){
   expectedDown.add(h.at);expectedUp.add(h.until);
  }
  List<Integer> mobileUp=new ArrayList<>();for(Plan.Batch b:Plan.touchNotes(batches))for(Plan.Hit h:b.hits)mobileUp.add(h.until);
  int fingers=0,peak=0;
  for(String line:Files.readAllLines(Paths.get(args[0]))){
   String[] cells=line.split(",");
   if(cells.length!=3||cells[0].startsWith("time"))continue;
   int ms=Integer.parseInt(cells[0]),count=Integer.parseInt(cells[2]);
   String action=cells[1];
   if(action.endsWith("DOWN")){downs.add(ms);fingers++;}
   if(fingers!=count||action.contains("CANCEL"))throw new AssertionError("Invalid contact sequence at "+ms);
   peak=Math.max(peak,fingers);
   if(action.endsWith("UP")){ups.add(ms);fingers--;}
  }
  System.out.printf("peak=%d remaining=%d frames=%d%n",peak,fingers,Plan.frames(batches).size());
  try(PrintWriter out=new PrintWriter(args[1],"UTF-8")){
   out.println("kind,ordinal,planned_ms,received_event_ms,delta_ms");
   report("DOWN",expectedDown,downs,out);
   report("UP",expectedUp,ups,out);
   report("TOUCH_UP",mobileUp,ups,out);
  }
  if(fingers!=0||downs.size()!=expectedDown.size()||ups.size()!=expectedUp.size())throw new AssertionError("Incomplete playback");
 }
}

