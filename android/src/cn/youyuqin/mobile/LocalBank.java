package cn.youyuqin.mobile;
import java.io.*;
import java.util.*;
import java.security.*;

// Read only local, explicitly imported PC banks. Never use an input filename as a path.
final class LocalBank implements Preview.Samples {
 static final String[] IDS={"Lyre","Zither","Vintage-Lyre","NightwindHorn","Ukulele","LingeringEuphonia","LeapingSpiritPiano","HarmonicKey","Vodyanitsa"};
 static final String[] NAMES={"风物之诗琴","镜花之琴","老旧的诗琴","晚风圆号","悠可琴","余音","跃律琴","谐律键琴","沃雅妮莎"};
 final int id;
 final short[][] pcm;
 LocalBank(InputStream src)throws Exception{
  MessageDigest sha=MessageDigest.getInstance("SHA-256");
  DigestInputStream hashed=new DigestInputStream(new BufferedInputStream(src),sha);
  DataInputStream in=new DataInputStream(hashed);
  if(in.readLong()!=0x59595150434d3031L||Integer.reverseBytes(in.readInt())!=44100)throw new IOException();
  int count=Integer.reverseBytes(in.readInt());
  StringBuilder name=new StringBuilder();
  for(int c;(c=in.readUnsignedByte())!=0;){if(name.length()>32)throw new IOException();name.append((char)c);}
  id=Arrays.asList(IDS).indexOf(name.toString());
  if(id<0||count!=(id==3||id==8?14:21))throw new IOException();
  pcm=new short[count][];
  int total=0;byte[] buf=new byte[8192];
  for(int k=0;k<count;k++){
   int n=Integer.reverseBytes(in.readInt());
   if(n<4410||n>44100*16||(total+=n)>16*1024*1024)throw new IOException();
   pcm[k]=new short[n];
   for(int i=0;i<n;){
    int size=Math.min(n-i,buf.length/2);in.readFully(buf,0,size*2);
    for(int p=0;p<size;p++)pcm[k][i++]=(short)((buf[2*p]&255)|(buf[2*p+1]<<8));
   }
  }
  hashed.on(false);byte[] sum=new byte[32];in.readFully(sum);
  if(!MessageDigest.isEqual(sum,sha.digest())||in.read()!=-1)throw new IOException();
 }
 public boolean finished(Plan.Hit note,int now){
  if(id==3||id==6||id==7||id==8)return now>=Math.max(note.until,note.at+200)+800;
  return (long)(now-note.at)*441>=pcm[note.key].length*10;
 }
 public double sample(int key,int frame,int duration){
  if(id==3)key=Math.max(0,key/7-1)*7+key%7;
  if(id==8)key=Math.min(1,key/7)*7+key%7;
  short[] s=pcm[key];long i=(long)frame*441/240;
  if(i>=s.length)return 0;
  int tail=id==8?800:id==7?500:id==3||id==6?300:0;
  double gain=tail==0?1:Math.min(1,Math.max(0,1+(Math.max(duration,id==3?200:100)-frame/24.0)/tail));
  return s[(int)i]*gain/8192;
 }
}
