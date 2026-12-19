package cn.youyuqin.mobile;
import android.media.*;
import java.util.*;
import java.util.concurrent.atomic.AtomicInteger;

// Local sine-tone rehearsal, completely independent of AccessibilityService.
final class Preview {
 private final AtomicInteger generation=new AtomicInteger();
 volatile int position; boolean active;
 void stop(){generation.incrementAndGet();active=false;position=0;}
 void start(int offset,List<Plan.Batch> song,android.app.Activity owner,Runnable started,java.util.function.Consumer<Boolean> done){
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
    for(int t=offset;gen==generation.get()&&(j<song.size()||!live.isEmpty());t+=20){
     while(j<song.size()&&song.get(j).at<t+20){Plan.Batch group=song.get(j++);if(group.end>=t)live.addAll(group.hits);}
     if(gen==generation.get())position=offset+audio.getPlaybackHeadPosition()/24;
     final int now=t;live.removeIf(h->h.until+90<now);
     for(int s=0;s<480;s++){
      double sum=0;
      for(int i=0;i<live.size();i++){
       Plan.Hit h=live.get(i);int a=(t-h.at)*24+s;if(a<0)continue;
       double amp=Math.min(1,a/100.0)*Math.exp(-a/14500.0)*Math.max(0,Math.min(1,((h.until+90-t)*24-s)/2160.0));
       sum+=Math.sin(a*hz[h.key])*amp;
      }
      buffer[s]=(short)Math.max(-30000,Math.min(30000,sum*5100));
     }
     if(audio.write(buffer,0,480)!=480)return;
     if(t==offset)owner.runOnUiThread(()->{if(gen==generation.get())started.run();});
    }
    if(gen==generation.get()){audio.stop();ok=true;}
   }catch(RuntimeException ignored){}finally{
    final boolean ended=ok;if(audio!=null)audio.release();
    owner.runOnUiThread(()->{if(gen==generation.get()){active=false;done.accept(ended);}});
   }
  },"local-audio").start();
 }
}
