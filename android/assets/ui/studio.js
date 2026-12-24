'use strict'
window.rollUI=(()=>{
 const clamp=(x,l,h)=>Math.max(l,Math.min(h,x)), keyNames='QWERTYUASDFGHJZXCVBNM'
 const sort=(a,b)=>a[1]-b[1]||a[0]-b[0]
 function encode(rows){
  const events=[]
  for(const [k,a,b] of rows){events.push([a,1,k],[b,0,k])}
  events.sort((a,b)=>a[0]-b[0]||a[1]-b[1])
  let last=0,parts=[]
  for(let i=0;i<events.length;){
   const [at,down]=events[i];let chord=''
   while(i<events.length&&events[i][0]===at&&events[i][1]===down)chord+=keyNames[events[i++][2]]
   parts.push((down?'D':'U')+chord+(at-last));last=at
  }
  return parts.join('|')
 }
 function inspect(rows){
  let ends=new Array(21).fill(-1000),risks=new Map(),prev=-1000,chain=0
  for(let i=0;i<rows.length;){
   let t=rows[i][1],j=i,live=ends.filter(x=>x>t).length
   while(j<rows.length&&rows[j][1]===t)j++
   chain=(live?chain:0)+j-i
   let reason=t-prev<30?'起音密集，间隔不足 30 ms':''
   if(chain>10){reason='连续触控链较长，手机可能缩短延音';chain=j-i}
   for(;i<j;i++){
    let [k,a,b]=rows[i]
    if(a-ends[k]<30)reason=keyNames[k]+' 重弹间隔不足 30 ms'
    ends[k]=b
   }
   const count=ends.filter(x=>x>t).length
   if(count>10)reason='需要 '+count+' 个触点，手机上限 10'
   if(reason)risks.set(t,reason)
   prev=t
  }
  return risks
 }
 let root,canvas,ctx,rows,history,index,saved,mode,selected,view,span,top,at,end,loop,playing,risks,ghost,gesture,oldTap,frame,checking,discard
 const points=new Map(), left=38, head=54, rh=26
 const el=k=>root.querySelector('[data-r="'+k+'"]')
 const button=(id,text)=>'<button data-r="'+id+'">'+text+'</button>'
 const width=()=>Math.max(20,canvas.clientWidth-left)
 const time=x=>clamp(Math.round(view+(x-left)*span/width()),0,7200000)
 const X=t=>left+(t-view)*width()/span
 const key=y=>clamp(Math.floor((y-head+top)/rh),0,20)
 const duration=()=>Math.max(end,span)
 function bounds(){
  view=clamp(view,0,Math.max(0,duration()-span))
  top=clamp(top,0,21*rh-canvas.clientHeight+head)
 }
 function refresh(){
  rows=history[index];selected=null;ghost=null
  end=rows.reduce((m,n)=>Math.max(m,n[2]),0);at=Math.min(at,end)
  if(loop&&loop[1]>end)loop=null
  risks=inspect(rows);bounds();paint()
 }
 function stop(){if(playing)send('studioStop');playing=false;paint()}
 function commit(next){
  if(!next.length||next.length>150000)return hint('至少保留一个音符，最多 15 万个')
  next.sort(sort)
  const until=new Array(21).fill(-1)
  for(const [k,a,b] of next){
   if(b<=a||b>7200000||a<0||a<until[k])return hint('同键音符不能重叠，请换一个位置')
   until[k]=b
  }
  stop();history.splice(index+1);history.push(next)
  if(history.length>Math.max(3,Math.min(50,Math.floor(800000/next.length))))history.shift()
  index=history.length-1;refresh()
 }
 function hint(s){el('hint').textContent=s}
 function open(m){
  if(root)return
  root=document.createElement('section');root.id='roll'
  root.innerHTML='<header>'+button('exit','‹ 返回')+'<b></b>'+button('undo','撤销')+button('redo','重做')+'<select data-r="tone" aria-label="试听音色"><option value="-1">默认试听</option></select>'+button('bank','导入音源')+button('export','导出 JSON')+'</header><canvas></canvas><footer>'+button('play','试听')+button('zero','归零')+button('mode','浏览')+button('delete','删除')+button('loop','A/B')+button('check','检查')+button('risk','下一处')+'<small data-r="time"></small></footer><div data-r="hint"></div><div data-r="confirm" hidden>有未导出的修改。'+button('stay','继续编辑')+button('discard','放弃并退出')+'</div>'
  root.querySelector('b').textContent=m.name;document.body.appendChild(root)
  app.inert=true;canvas=root.querySelector('canvas');ctx=canvas.getContext('2d')
  points.clear();history=[m.rows.sort(sort)];index=0;saved=history[0];view=at=top=0;span=6000;mode=playing=false;checking=true;oldTap=gesture=loop=discard=null
  root.onclick=e=>act(e.target.dataset.r)
  el('tone').onchange=stop
  canvas.onpointerdown=down;canvas.onpointermove=move;canvas.onpointerup=up
  canvas.onpointercancel=()=>{points.clear();ghost=gesture=null;paint()}
  window.addEventListener('resize',paint);refresh()
 }
 function close(){
  stop();send('studioClose');window.removeEventListener('resize',paint)
  root.remove();root=null;app.inert=false;history=rows=risks=discard=saved=null;points.clear()
 }
 function back(){
  if(!root)return false
  if(!el('confirm').hidden)el('confirm').hidden=true
  else if(rows!==saved){stop();el('confirm').hidden=false}
  else close()
  return true
 }
 function act(k){
  if(!k||points.size)return
  oldTap=null
  if(k==='exit')return back()
  if(k==='discard')return close()
  if(k==='stay'){el('confirm').hidden=true;return}
  if(k==='play'){
   if(playing)return stop()
   if(loop&&(at<loop[0]||at>=loop[1]))at=loop[0]
   if(at>=end)at=0
   playing=true;send('studioPlay',{notes:encode(rows),at,end:loop?loop[1]:end,loop:loop?loop[0]:-1,tone:+el('tone').value})
  }
  if(k==='zero'){stop();view=at=0}
  if(k==='undo'&&index>0){stop();index--;refresh()}
  if(k==='redo'&&index+1<history.length){stop();index++;refresh()}
  if(k==='mode'){mode=!mode;selected=null}
  if(k==='delete'&&mode&&selected)return commit(rows.filter(n=>n!==selected))
  if(k==='loop'){stop();if(loop)loop=null;else return hint('在上方时间尺横拖至少 100 ms 设置 A/B 循环')}
  if(k==='check')checking=!checking
  if(k==='risk'&&risks.size){
   stop();const list=Array.from(risks.keys());at=list.find(t=>t>at)??list[0]
   view=at-span/4;top=rows.find(n=>n[1]===at)[0]*rh-50;bounds()
  }
  if(k==='bank'){stop();send('studioBank')}
  if(k==='export'){stop();discard=rows;send('studioExport',{notes:encode(rows)})}
  paint()
 }
 function paint(){if(!frame)frame=requestAnimationFrame(()=>{frame=0;if(root)draw()})}
 function thumb(){
  const w=width(),size=clamp(w*span/duration(),26,w)
  return [left+view/Math.max(1,duration()-span)*(w-size),size]
 }
 function draw(){
  const w=canvas.clientWidth,h=canvas.clientHeight,d=Math.min(devicePixelRatio,2)
  if(!w||!h)return
  bounds()
  if(canvas.width!==Math.round(w*d)||canvas.height!==Math.round(h*d)){canvas.width=Math.round(w*d);canvas.height=Math.round(h*d)}
  const c=ctx,style=getComputedStyle(root),color=k=>style.getPropertyValue('--'+k).trim(),a=color('a'),ink=color('ink'),dim=color('low'),line=color('line')
  c.setTransform(d,0,0,d,0,0);c.font='12px sans-serif'
  const rect=(x,y,b,l,col)=>{c.fillStyle=col;c.fillRect(x,y,b,l)}
  const text=(v,x,y,col)=>{c.fillStyle=col;c.fillText(v,x,y)}
  rect(0,0,w,h,color('paper'))
  const [x,size]=thumb()
  rect(left,12,width(),4,line);rect(x,7,size,14,a)
  rect(left+width()*at/duration()-1,4,2,20,ink)
  text('全曲',5,18,dim);text('时间',5,44,dim)
  for(let k=0;k<21;k++){
   let y=head+k*rh-top;if(y+rh<head||y>=h)continue
   rect(0,Math.max(head,y),w,1,k%7?line:dim)
   if(y+17>head)text(keyNames[k],14,y+17,ink)
  }
  c.save();c.beginPath();c.rect(left,26,width(),h-26);c.clip()
  let step=125;while(step*width()/span<90)step*=2
  for(let t=Math.ceil(view/step)*step;t<=view+span;t+=step){
   rect(X(t),head,1,h,line);text(clock(t,true),X(t)+2,44,dim)
  }
  const region=gesture&&gesture.range||loop
  if(region)rect(X(region[0]),26,X(region[1])-X(region[0]),h,'#36bbaa33')
  c.beginPath();c.rect(left,head,width(),h-head);c.clip()
  const note=(n,on)=>{
   let [k,t,b]=n,y=head+k*rh-top+3,l=X(t),r=Math.max(l+4,X(b)-1)
   if(y>h||y+rh<head||r<left)return
   rect(l,y,r-l,20,on?'#c37a25':checking&&risks.has(t)?'#c14351':a)
   if(r-l>23)text(keyNames[k],l+4,y+14,'white')
   if(on)rect(r-4,y+4,2,12,'white')
  }
  for(const n of rows){if(n[1]>view+span)break;if(n[2]>=view&&n!==selected)note(n,false)}
  if(ghost||selected)note(ghost||selected,true)
  rect(X(at),head,2,h,ink);c.restore()
  el('undo').disabled=index===0;el('redo').disabled=index===history.length-1
  el('mode').classList.toggle('active',mode);el('delete').disabled=!selected||!mode;el('mode').textContent=mode?'编辑中':'浏览'
  el('play').textContent=playing?'暂停':'试听';el('time').textContent=clock(at,true)
  el('loop').textContent=loop?'清除循环':'A/B'
  el('check').textContent=checking?'检查 · '+risks.size:'检查关'
  el('risk').disabled=!checking||!risks.size
  let t=selected?selected[1]:at
  hint(checking&&risks.has(t)?clock(t,true)+'  '+risks.get(t):selected?keyNames[selected[0]]+'  '+clock(t,true)+'  按住 '+(selected[2]-t)+' ms':mode?'双击空白添加 · 拖动音符移调，拖右端改变时长 · 点编辑中返回浏览':'滑动浏览 · 双指缩放 · 横拖时间尺循环 · 点浏览进入编辑')
 }
 function point(e){let box=canvas.getBoundingClientRect();return [e.clientX-box.left,e.clientY-box.top]}
 function pinch(){
  const [[x,y],[u,v]]=Array.from(points.values())
  return [(x+u)/2,Math.max(10,Math.hypot(x-u,y-v))]
 }
 function down(e){
  const p=point(e),[x,y]=p;canvas.setPointerCapture(e.pointerId);points.set(e.pointerId,p)
  if(points.size>=2){
   const [mid,len]=pinch();gesture={pinch:true,len,center:time(mid),span};ghost=null;return
  }
  gesture={x,y,view,top,t:time(x)}
  if(y<27){
   const [l,w]=thumb()
   if(x<l||x>l+w)view=clamp((x-left-w/2)/Math.max(1,width()-w),0,1)*(duration()-span)
   Object.assign(gesture,{bar:true,view,travel:Math.max(1,width()-w)})
  }else if(y<head){stop();gesture.ruler=true}
  else if(mode){
   selected=rows.find(n=>n[0]===key(y)&&X(n[1])-2<=x&&X(n[2])+4>=x)||null
   if(selected){stop();gesture.resize=x>X(selected[2])-Math.min(14,(X(selected[2])-X(selected[1]))*.4)}
  }
  paint()
 }
 function move(e){
  const g=gesture;if(!g||!points.has(e.pointerId))return
  const p=point(e),[x,y]=p;points.set(e.pointerId,p)
  const dx=x-g.x,dy=y-g.y
  if(g.pinch&&points.size>=2){
   const [mid,len]=pinch();span=clamp(g.span*g.len/len,350,180000);view=g.center-(mid-left)*span/width()
  }else if(g.bar)view=g.view+dx*(duration()-span)/g.travel
  else if(g.ruler){const t=time(x);g.range=[Math.min(g.t,t),Math.max(g.t,t)]}
  else if(Math.hypot(dx,dy)>4||g.moved){
   g.moved=true
   if(mode&&selected){
    const [k,a,b]=selected,delta=Math.max(-a,Math.round(dx*span/width()))
    ghost=g.resize?[k,a,Math.max(a+1,b+Math.round(dx*span/width()))]:[key(y),a+delta,b+delta]
   }else{view=g.view-dx*span/width();top=g.top-dy}
  }
  bounds();paint()
 }
 function up(e){
  const g=gesture
  if(!g){points.delete(e.pointerId);return}
  move(e);points.delete(e.pointerId);gesture=null
  if(g.pinch||g.bar)return
  if(g.ruler){
   if(Math.abs(point(e)[0]-g.x)>5&&g.range[1]-g.range[0]>=100&&g.range[0]+100<=end){
    loop=[g.range[0],Math.min(g.range[1],end)];at=loop[0]
   }else{loop=null;at=Math.min(g.t,end)}
  }else if(ghost){
   const n=ghost;ghost=null;commit(rows.map(v=>v===selected?n:v))
  }else if(!g.moved&&mode&&!selected){
   const now=Date.now()
   if(oldTap&&now-oldTap.when<370&&Math.hypot(g.x-oldTap.x,g.y-oldTap.y)<22){
    commit(rows.concat([[key(g.y),g.t,g.t+200]]));oldTap=null
   }else oldTap={...g,when:now}
  }
  paint()
 }
 function receive(m){
  if(m.studio==='open')return open(m)
  if(!root)return
  if(m.studio==='saved')saved=discard
  if(m.studio==='banks'){
   const prev=el('tone').value
   el('tone').innerHTML='<option value="-1">默认试听</option>'
   for(const k of Object.keys(m.list))el('tone').add(new Option(m.list[k],k))
   el('tone').value=prev
  }
  if(m.studio==='pos'&&playing){
   at=Math.min(end,m.ms)
   if(!gesture&&(at<view||at>view+span)){view=at-span*.1;bounds()}
  }
  if(m.studio==='stop'){playing=false;if(m.ended)at=0}
  paint()
 }
 return {back,receive,encode,inspect}
})()
