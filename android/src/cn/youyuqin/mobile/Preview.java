package cn.youyuqin.mobile;
import android.media.*;
import java.util.*;
import java.util.concurrent.atomic.AtomicInteger;

// Local sine-tone rehearsal, completely independent of AccessibilityService.
final class Preview {
 interface Samples { double sample(int key,int frame,int duration); boolean finished(Plan.Hit hit,int now); }
 private final AtomicInteger generation=new AtomicInteger();
 volatile int position; boolean active;
 void stop(){generation.incrementAndGet();active=false;position=0;}
 void start(int offset,List<Plan.Batch> song,android.app.Activity owner,Runnable started,java.util.function.Consumer<Boolean> done){
  range(offset,song,owner,started,done,Integer.MAX_VALUE,-1,null);
 }
 void range(int offset,List<Plan.Batch> song,android.app.Activity owner,Runnable started,java.util.function.Consumer<Boolean> done,int end,int loop,Samples bank){
  stop();position=offset;int gen=generation.get();active=true;
  new Thread(()->{
   AudioTrack audio=null;boolean ok=false;
   try{
    final int rate=24000;
    audio=new AudioTrack(AudioManager.STREAM_MUSIC,rate,AudioFormat.CHANNEL_OUT_MONO,AudioFormat.ENCODING_PCM_16BIT,
     Math.max(4800,AudioTrack.getMinBufferSize(rate,AudioFormat.CHANNEL_OUT_MONO,AudioFormat.ENCODING_PCM_16BIT)),AudioTrack.MODE_STREAM);
    double[] hz=new double[21];int[] scale={0,2,4,5,7,9,11};
    for(int k=0;k<21;k++)hz[k]=2*Math.PI*261.626*Math.pow(2,1-k/7+scale[k%7]/12.0)/rate;
    List<Plan.Hit> live=new ArrayList<>();int j=0;short[] buffer=new short[480];audio.play();
    boolean first=true;int segment=offset;
    for(int t=offset;gen==generation.get()&&(end!=Integer.MAX_VALUE?t<end:(j<song.size()||!live.isEmpty()));){
     int frames=Math.min(20,end-t)*24;
     while(j<song.size()&&song.get(j).at<t+20){Plan.Batch group=song.get(j++);for(Plan.Hit hit:group.hits)if(hit.until>segment)live.add(hit);}
     if(gen==generation.get()){
      int pos=offset+audio.getPlaybackHeadPosition()/24;
      position=loop>=0&&pos>=end?loop+(pos-end)%(end-loop):pos;
     }
     final int now=t;live.removeIf(h->bank==null?h.until+90<now:bank.finished(h,now));
     for(int s=0;s<frames;s++){
      double sum=0;
      for(int i=0;i<live.size();i++){
       Plan.Hit h=live.get(i);int a=(t-h.at)*24+s;if(a<0)continue;
       if(bank!=null){sum+=bank.sample(h.key,a,h.until-h.at);continue;}
       double amp=Math.min(1,a/100.0)*Math.exp(-a/14500.0)*Math.max(0,Math.min(1,((h.until+90-t)*24-s)/2160.0));
       sum+=Math.sin(a*hz[h.key])*amp;
      }
      buffer[s]=(short)Math.max(-30000,Math.min(30000,sum*5100));
     }
     if(audio.write(buffer,0,frames)!=frames)return;
     t+=frames/24; if(loop>=0&&t>=end){t=loop;segment=loop;j=0;live.clear();}
     if(first)owner.runOnUiThread(()->{if(gen==generation.get())started.run();});first=false;
    }
    if(gen==generation.get()){audio.stop();ok=true;}
   }catch(RuntimeException ignored){}finally{
    final boolean ended=ok;if(audio!=null)audio.release();
    owner.runOnUiThread(()->{if(gen==generation.get()){active=false;done.accept(ended);}});
   }
  },"local-audio").start();
 }
}
