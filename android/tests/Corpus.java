package cn.youyuqin.mobile;
import java.io.*;
import java.util.*;
import java.nio.file.*;
class Corpus{
 public static void main(String[] args)throws Exception{
 int pass=0,exact=0,on=0,off=0,warn=0,total=0,shorts=0;
 for(File f:new File(args[0]).listFiles())if(f.getName().endsWith(".case")){
  total++;
  try{
   String[] a=new String(Files.readAllBytes(f.toPath()),"UTF-8").replace("\r","").split("\n=\n",2);
   String[] data=a[0].split("\n");String type=data[0];boolean midi=type.equals("midi");
   Notation n=new Notation();String notes=n.convert(type,a[1],Double.parseDouble(data[1]),data[3]);
   ArrayList<Plan.Batch> b=Plan.read(notes,midi?Double.parseDouble(data[1]):60,midi?Double.parseDouble(data[2]):10000);
   if(n.warning||notes.contains("K"))warn++;
   for(int speed:new int[]{50,75,100,125,150}){
    ArrayList<Plan.Batch> song=Plan.parse(notes,midi?Double.parseDouble(data[1]):60,midi?Double.parseDouble(data[2]):10000,speed);
    Plan.frames(song);Chains.check(song,false);
   }
   int[] indices=new int[21];List<List<Plan.Hit>> actual=new ArrayList<>();for(int j=0;j<21;j++)actual.add(new ArrayList<>());
   int count=0;
   for(Plan.Batch g:b)for(Plan.Hit h:g.hits){actual.get(h.key).add(h);count++;if(h.until-h.at<20)shorts++;}
   int diff=0;
   for(int i=4;i<data.length;i++){
    String[] parts=data[i].split(" ");int k=Plan.KEYS.indexOf(parts[1]);int at=Integer.parseInt(parts[0]);
    if(parts[2].equals("true")){
     if(Math.abs(actual.get(k).get(indices[k]++).at-at)>1)diff++;count--;on++;
    }else{
     Plan.Hit h=actual.get(k).get(indices[k]-1);
     if(Math.abs(h.until-at)>1)off++;
    }
   }
   if(diff==0&&count==0)exact++;else System.out.println(f.getName()+" onset mismatch "+diff+" delta "+count);
   pass++;
  }catch(Exception e){System.out.println(f.getName()+" "+e);}
 }
 System.out.printf("Files %d pass %d onsetMatch %d onsets %d releaseDifferences %d warnings %d short %d%n",total,pass,exact,on,off,warn,shorts);
 }
}

