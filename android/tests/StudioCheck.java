package cn.youyuqin.mobile;
import java.io.*;
import java.nio.file.*;
import java.util.*;
public final class StudioCheck {
 static String notes(ArrayList<Plan.Batch> batches){
  StringJoiner result=new StringJoiner(",","[","]");
  for(Plan.Batch b:batches){
   b.hits.sort(Comparator.comparingInt(h->h.key));
   for(Plan.Hit h:b.hits)result.add("["+h.key+","+h.at+","+h.until+"]");
  }
  return result.toString();
 }
 public static void main(String[] args)throws Exception{
  if(args[0].equals("bank")){
   for(int i=0;i<LocalBank.IDS.length;i++){
    File f=new File(args[1],LocalBank.IDS[i]+".yyqpcm");
    try(InputStream s=new FileInputStream(f)){
     if(new LocalBank(s).id!=i)throw new AssertionError();
    }
   }
   System.out.println("9 banks validated");return;
  }
  for(String line:Files.readAllLines(Paths.get(args[1]))){
   String[] parts=line.split("\\t");
   String n=notes(Plan.read(parts[0],Double.parseDouble(parts[1]),Double.parseDouble(parts[2])));
   if(args[0].equals("read"))System.out.println(n);
   else if(!n.equals(parts[3]))throw new AssertionError("round trip");
  }
 }
}
