package cn.youyuqin.mobile;

import android.graphics.*;
import android.graphics.drawable.Drawable;
import android.widget.TextView;

final class HudIcon extends Drawable {
 final String name;
 final Paint pen=new Paint(Paint.ANTI_ALIAS_FLAG);
 HudIcon(String name,int color){this.name=name;pen.setColor(color);pen.setStrokeWidth(2);pen.setStrokeJoin(Paint.Join.ROUND);pen.setStrokeCap(Paint.Cap.ROUND);}
 static void set(TextView view,String name,int color){
  HudIcon glyph=new HudIcon(name,color);int size=Main.dp(view.getContext(),20);
  glyph.setBounds(0,0,size,size);view.setContentDescription(name);view.setText("");view.setCompoundDrawables(glyph,null,null,null);
 }
 @Override public void draw(Canvas c){
  c.save();c.translate(getBounds().left,getBounds().top);c.scale(getBounds().width()/24f,getBounds().height()/24f);
  switch(name){
   case "上一首": c.scale(-1,1,12,12);
   case "下一首":c.drawLine(20,5,20,19,pen);triangle(c,4,16);break;
   case "播放":case "继续":triangle(c,6,20);break;
   case "暂停":c.drawRoundRect(5,4,10,20,1,1,pen);c.drawRoundRect(14,4,19,20,1,1,pen);break;
   case "停止":c.drawRoundRect(5,5,19,19,2,2,pen);break;
   case "关闭":c.drawLine(6,6,18,18,pen);c.drawLine(6,18,18,6,pen);break;
   case "校准":pen.setStyle(Paint.Style.STROKE);c.drawCircle(12,12,9,pen);for(int i=0;i<4;i++){c.drawLine(12,1,12,6,pen);c.rotate(90,12,12);}break;
   default:
    boolean fold=name.equals("收起");
    for(int j=0;j<4;j++){
     int x=fold?9:4,y=fold?4:9;
     c.drawLine(x,x,x,y,pen);c.drawLine(x,x,y,x,pen);c.rotate(90,12,12);
    }
  }c.restore();
 }
 void triangle(Canvas c,int x,int right){Path p=new Path();p.moveTo(x,4);p.lineTo(right,12);p.lineTo(x,20);p.close();c.drawPath(p,pen);}
 @Override public int getOpacity(){return PixelFormat.TRANSLUCENT;}
 @Override public void setAlpha(int a){pen.setAlpha(a);}
 @Override public void setColorFilter(ColorFilter f){pen.setColorFilter(f);}
}

