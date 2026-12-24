'use strict'
const app=document.querySelector("main"),I=n=>icons[n]||""
let dragging=false;let port,st={},songs=[],page='library',query='',desc=false,letter=0,picked=0,extra=200,notes=[],returnTo='library',scroll=0,menu='',fullList=false,favorites=new Set(),onlyStars=false
const rates=[50,75,100,125,150],keys='QWERTYUASDFGHJZXCVBNM',pages=['library','player','theme','settings'],labels=['曲谱库','演奏','主题','设置'],glyph=['library','audio-lines','palette','settings-2']
const esc=x=>String(x==null?'':x).replace(/[&<>"']/g,k=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[k]))
const clock=(ms,exact=false)=>Math.floor((ms||0)/60000).toString().padStart(2,'0')+':'+(Math.floor((ms||0)/1000)%60).toString().padStart(2,'0')+(exact?'.'+String(ms%1000).padStart(3,'0'):'')
const send=(cmd,opts={})=>port.postMessage(JSON.stringify({cmd,id:st.id,...opts}))
const B=(icon,cmd,cls='',txt='',name='')=>'<button type="button" aria-label="'+esc(name||txt||cmd)+'" class="'+cls+'" data-do="'+cmd+'">'+I(icon)+esc(txt)+'</button>'
const row=(icon,name,desc='',cmd='',tail='')=>'<button class="cardline" '+(cmd?'data-do="'+cmd+'"':'disabled')+'>'+I(icon)+'<div class="grow"><strong>'+esc(name)+'</strong><small>'+esc(desc)+'</small></div>'+(tail||(cmd?I('chevron-right'):''))+'</button>'
const box=x=>'<div class="box">'+x+'</div>',caption=x=>'<div class="caption">'+x+'</div>',title=(a,b='')=>'<h1>'+esc(a)+'</h1><p>'+esc(b)+'</p>',toggle=v=>'<span class="toggle '+(v?'':'off')+'"></span>'
let groups=[],activeGroup='',groupSong=''
function clean(s){
 const meta=/风物之诗琴|晚风圆号|镜花之琴|老旧的诗琴|悠可琴|余音|跃律琴|谐律键琴|沃雅妮莎/
 const name=s.name.replace(/（[^）]*）|\([^)]*\)|【[^】]*】|\[[^\]]*\]/g,text=>meta.test(text)?'':text).trim()
 return {...s,name:name||s.name}
}
function groupPane(){
 const edit=menu==='assign',song=edit&&songs.find(s=>s.id===groupSong)
 if(edit&&!song)return '曲谱已移除'
 let content='<div class="between"><h3 class="grow clip">'+(edit?esc(song.name):'曲谱分组')+'</h3>'+B('plus','groupNew','accent',edit?'新建并加入':'新建分组')+'</div>'
 if(!edit){
  content+=row('library','全部分组','','pickGroup:all',activeGroup?'':I('check'))
  if(activeGroup)content+='<div class="between groupActions"><b class="clip grow">'+esc(activeGroup)+'</b>'+B('pencil-line','groupRename','accent','改名')+B('','groupDelete','','删除')+'</div>'
 }
 content+=groups.map((g,i)=>row('folder-open',g.name,g.ids.size+' 首',(edit?'toggleGroup:':'pickGroup:')+i,(edit?g.ids.has(groupSong):activeGroup===g.name)?I('check'):'')).join('')
 if(edit&&groupSong.startsWith('local-'))content+=row('ellipsis','从曲库移除','同时取消这首歌的收藏和分组','remove:'+groupSong)
 return content+'<div class="hint">'+(edit?'点组名加入或移出，可加入多个分组':'可叠加收藏、曲名与乐器筛选。选中组后可改名或删除。')+'</div>'
}
const sel=()=>songs.find(x=>x.id===st.id)||songs[0]||{name:'正在读取曲谱',instrument:'',type:''}
const cover=()=>st.photo?'cover.png?v='+encodeURIComponent(st.photo):(st.jade?'xiao.webp':'qizhi.webp')
let instrumentFilter='',lastScope=''
const modes=['手动切歌','顺序播放','列表循环','单曲循环']
const parts=s=>(s.rawInstrument||'未标注').split(/[,，、/／;；|]/).map(x=>x.trim()).filter(Boolean)
const instruments=()=>Array.from(new Set(songs.reduce((all,s)=>all.concat(parts(s)),[]))).sort()
const shown=()=>{
 const group=groups.find(g=>g.name===activeGroup)
 const terms=query.trim().toLowerCase().split(/\s+/).filter(Boolean)
 const a=songs.filter(v=>(!group||group.ids.has(v.id))&&(!instrumentFilter||parts(v).includes(instrumentFilter))&&(!onlyStars||favorites.has(v.id))&&terms.every(word=>v.name.toLowerCase().includes(word)))
 return desc?a.reverse():a
}
const rate=()=>Number(st.speed/100).toFixed(2)+'×'
const playButton=cls=>B(st.playing?'pause':'play','listen',cls,'',st.playing?'暂停试听':'开始试听')
window.addEventListener('message',event=>{
 if(event.data!=='init'||port||!event.ports.length)return
 port=event.ports[0]
 port.onmessage=e=>{
  const m=JSON.parse(e.data)
  if(m.studio){window.rollUI.receive(m);return}
  if('time'in m){st.pos=m.time;progress();return}
  if(m.go){activeGroup="";instrumentFilter="";onlyStars=false;scroll=0;query='';go(m.go);return}
  if(m.notes){if(m.key===letter&&st.id===m.id&&page==='edit'){notes=m.notes;picked=0;render()}return}
  if(m.renamed){if(activeGroup===m.renamed)activeGroup=m.to;return}
  if(m.groups){
   groups=m.groups.map(g=>({name:g.name,ids:new Set(g.ids)}))
   if(!groups.some(g=>g.name===activeGroup))activeGroup=''
  }
  if(m.favorites){favorites=new Set(m.favorites);return}
  if(m.songs){songs=m.songs.map(s=>({...clean(s),rawInstrument:s.instrument.trim()}));lastScope='';if(!instruments().includes(instrumentFilter))instrumentFilter=''}
  if(m.state){
   const refresh=st.id!==m.state.id||st.speed!==m.state.speed
   st=m.state
   if(page==='edit'&&(refresh||(!notes.length&&st.ready&&m.songs))){notes=[];if(st.ready)send('notes',{n:letter})}
   render()
  }
 }
})
function go(to){
 if(page==='library'&&to!==page){const el=document.querySelector('.scroll');scroll=el?el.scrollTop:0}
 if(to==='import')returnTo=page
 if(to==='edit'&&!st.ready)return; if(to==='edit'){if(st.playing)send('listen');letter=0;notes=[];send('notes',{n:letter})}
 page=to;menu='';fullList=false;render(true)
}
function back(){
 if(window.rollUI&&window.rollUI.back())return true
 if(menu){menu='';render();return true}
 if(page==='library'&&onlyStars){onlyStars=false;render(true);return true}
 if(page==='library'&&query){query='';render();return true}
 if(page==='library'&&instrumentFilter){instrumentFilter='';render(true);return true}
 if(page==='library'&&activeGroup){activeGroup='';scroll=0;render(true);return true}
 if(page==='library')return false
 go(({ready:'player',edit:'player',help:'settings',updates:'settings',import:returnTo,hud:'settings'})[page]||'library');return true
}
function progress(){
 if(dragging)return
 for(let el of document.querySelectorAll('[data-pos]'))el.textContent=clock(st.pos,st.duration<60000&&page!=='library')
 let range=document.querySelector('input[type=range]')
 if(range){range.value=st.pos||0;range.style.setProperty('--pct',Math.min(100,100*st.pos/(st.duration||1))+'%')}
}
function tools(library){
 const queue=st.queue||[]
 const filter=library?'<select id="instrument" aria-label="乐器筛选"><option value="">全部乐器</option>'+instruments().map(v=>'<option '+(v===instrumentFilter?'selected':'')+'>'+esc(v)+'</option>').join('')+'</select>':''
 const mode='<button id="mode" data-do="menu:modes" aria-label="播放模式">'+modes[st.mode||0]+I('chevron-right')+'</button>'
 const upcoming=songs.find(v=>v.id===queue[0])
 return (!library&&(activeGroup||onlyStars||instrumentFilter||query)?'<div class="upcoming clip">播放范围 · '+esc([activeGroup,onlyStars?'喜欢':'',instrumentFilter,query].filter(Boolean).join(' / '))+' · '+shown().length+' 首</div>':'')+'<div class="flow">'+filter+mode+B('list-music','menu:queue','accent','待播 '+queue.length)+'</div>'+(upcoming?'<div class="upcoming clip">下一首 · '+esc(upcoming.name)+'</div>':'')
}
function modePane(){
 const hints=['播完停止，点下一首切歌','按筛选结果播放，最后一首结束后停止','播到末尾回到列表第一首','循环当前曲目，待播优先']
 return '<h3>播放模式</h3>'+modes.map((v,i)=>row('',v,hints[i],'pickMode:'+i,st.mode===i?I('check'):'')).join('')
}
function queuePane(){
 const q=st.queue||[]
 return '<div class="between"><h3>待播队列</h3>'+B('','clearQueue','accent','清空')+'</div>'+
 (q.map((id,i)=>{const s=songs.find(x=>x.id===id);return s?row('',(i+1)+' · '+s.name,s.instrument,'queue:'+id,'移除'):''}).join('')||'<p>点曲目右侧的 ＋ 加入队列</p>')+
 '<div class="hint">队列优先于筛选和循环。手动切歌需点下一首。</div>'
}
function filter(){
 const list=shown(),ids=list.map(s=>s.id),scope=JSON.stringify(ids)
 if(port&&st.loaded&&!st.busy&&scope!==lastScope){lastScope=scope;send('scope',{ids})}
 const el=document.querySelector('#songs');if(!el)return
 document.querySelector('#num').textContent=list.length+' 首'
 el.innerHTML=list.map((s,i)=>'<div class="song '+(s.id===st.id?'selected':'')+'">'+B('heart','like:'+s.id,'heartBtn '+(favorites.has(s.id)?'fill accent':''),'',favorites.has(s.id)?'取消喜欢':'喜欢')+'<button class="grow row" style="text-align:left" data-do="select:'+s.id+'"><div class="grow"><strong class="clip">'+esc(s.name)+'</strong><small class="clip">'+esc(s.instrument)+(s.id.startsWith('local-')?' · 本地':'')+'</small></div><span class="time">'+clock(s.ms*100/st.speed)+'</span></button>'+B('folder-open','assign:'+s.id,'heartBtn '+(groups.some(g=>g.ids.has(s.id))?'accent':''),'','分组与管理')+queueButton(s)+'</div>').join('')||'<div class="hint">'+(st.busy?'正在读取曲库…':onlyStars?'暂无匹配的收藏，点爱心显示全部':'未找到匹配曲谱')+'</div>'
}
function queueButton(s){
 const pos=(st.queue||[]).indexOf(s.id)
 return B(pos<0?'plus':'','queue:'+s.id,'enqueue accent',pos<0?'':String(pos+1),pos<0?'加入下一首':'移出队列')
}
function step(dir){
 if(dir===1){send('next');return}
 const a=shown();if(!a.length)return
 let i=a.findIndex(s=>s.id===st.id)
 send('select',{id:a[i<0?a.length-1:(i+a.length+dir)%a.length].id})
}
app.addEventListener('input',e=>{if(e.target.type==='range'){
 dragging=true;const v=+e.target.value
 for(const el of document.querySelectorAll('[data-pos]'))el.textContent=clock(v,st.duration<60000)
 e.target.style.setProperty('--pct',100*v/Math.max(1,st.duration)+'%')
 }
 if(e.target.id==='search'){query=e.target.value;filter()}})
app.addEventListener('change',e=>{
 if(e.target.type==='range'){dragging=false;send('seek',{n:Number(e.target.value)});e.target.blur()}
 if(e.target.id==='instrument'){instrumentFilter=e.target.value;scroll=0;render(true);return}
 if(e.target.id==='which'){picked=Number(e.target.value);render()}
})
app.addEventListener('click',e=>{
 const el=e.target.closest('[data-do]');if(!el||!port)return
 const [cmd,arg]=el.dataset.do.split(':')
 if(cmd==='go'){go(arg);return}
 if(cmd==='back'){back();return}
 if(cmd==='menu'){menu=arg||'';render();return}
 if(cmd==='pickMode'){menu='';send('mode',{n:+arg});render();return}
 if(cmd==='queue'){send('queue',{id:arg});return}
 if(cmd==='select'||cmd==='remove'){if(cmd==='remove'){menu='';render()}if(cmd==='select'&&arg===st.id)go('player');else send(cmd,{id:arg});return}
 if(cmd==='prev'||cmd==='next'){step(cmd==='next'?1:-1);return}
 if(cmd==='assign'){groupSong=arg;menu='assign';render();return}
 if(cmd==='like'){send('star',{id:arg});return}
 if(cmd==='toggleGroup'){send('groupToggle',{id:groupSong,group:groups[+arg].name});return}
 if(cmd==='pickGroup'){activeGroup=arg==='all'?'':groups[+arg].name;menu='';scroll=0;render(true);return}
 if(['groupNew','groupRename','groupDelete'].includes(cmd)){
  send(cmd,{id:menu==='assign'?groupSong:'',group:activeGroup});menu='';render();return
 }
 if(cmd==='favorites'){onlyStars=!onlyStars;scroll=0;render(true);return}
 if(cmd==='reverse'){desc=!desc;filter();return}
 if(cmd==='rate'){menu='';send('rate',{n:+arg});return}
 if(cmd==='letter'){letter=+arg;notes=[];render();send('notes',{n:letter});return}
 if(cmd==='extra'){extra=+arg;render();return}
 if(cmd==='edit'){if(notes[picked])send(cmd,{at:notes[picked][0],n:letter,ms:extra});return}
 if(cmd==='skin'||cmd==='sync'||cmd==='hud'||cmd==='reset'){
  send('theme',{jade:cmd==='skin'?arg==='1':st.jade,sync:cmd==='sync'?!st.sync:st.sync,hud:cmd==='hud'?!st.hud:st.hud,clear:cmd==='skin'||cmd==='reset'});return
 }
 if(cmd==='arm'&&!st.connected){send('access');return}
 if(cmd==='arm'&&st.armed){send('cancel');return}
 send(cmd)
 if(cmd==='updateLater')go('settings')
})
function render(fresh=false){
 dragging=false
 const old=document.querySelector('.scroll'),top=fresh?(page==='library'?scroll:0):(old?old.scrollTop:0)
 const focus=document.activeElement&&document.activeElement.id==='search',caret=focus?document.activeElement.selectionStart:0
 const s=sel(),name=esc(s.name),instrument=esc(s.instrument),dur=clock(st.duration||s.ms),pic=cover(),nested=!pages.includes(page)
 document.body.classList.toggle('jade',!!st.jade)
 document.body.style.setProperty('--pic','url("'+pic+'")')
 const up=st.updates||{}
 const head=nested?'<header>'+B('arrow-left','back','','','返回')+'<b class="clip">'+(page==='edit'?name:'YOUYUQIN M')+'</b></header>':'<header><img src="icon.png"><div class="brand grow">YOUYUQIN<i>M</i></div><button class="status '+(st.connected?'':'off')+'" data-do="'+(st.connected?'go:settings':'access')+'">'+(st.armed?'已准备':st.connected?'触控已连接':'触控未连接')+'</button></header>'
 const nav='<nav>'+labels.map((a,i)=>B(glyph[i],'go:'+pages[i],pages[i]===page?'active':'',i===3&&up.notify?'设置 •':a)).join('')+'</nav>'
 const warn=st.problem?'<div class="hint accent">'+esc(st.problem)+'</div>':''
 let html='',bottom=''
 if(page==='library'){
  html='<div class="hero" data-do="go:player"><div class="grow"><div class="kicker">当前曲谱</div><h1 class="clip">'+name+'</h1><small>'+instrument+' &nbsp; · &nbsp; '+dur+(st.speed===100?'':' · '+rate())+'</small></div>'+B('play','go:player','round fill','','打开演奏台')+'</div>'+
  '<div class="between section"><div><b>曲谱库</b> &nbsp; <small id="num"></small></div>'+'<div class="row">'+B('folder-open','menu:groups','groupPick',activeGroup||'分组','曲谱分组')+B('heart','favorites',onlyStars?'fill':'','','筛选收藏')+B('plus','go:import','','导入')+'</div>'+'</div><div class="row search">'+I('search')+'<input id="search" placeholder="搜索曲名" value="'+esc(query)+'">'+B('arrow-up-down','reverse','','','倒序')+'</div>'+tools(true)+'<div id="songs"></div>'
  bottom='<div class="bar"><img src="'+pic+'"><div class="grow" data-do="go:player"><strong class="clip" style="display:block">'+name+'</strong><small><span data-pos></span> &nbsp; / &nbsp; '+dur+'</small></div>'+playButton('fill')+B('skip-forward','next','fill','','下一首')+B('gamepad-2','go:ready','','','准备演奏')+'</div>'
 }else if(page==='player'){
  html='<div class="between" style="margin:3px 0 16px"><h2>演奏台</h2>'+B('list-music','go:library','accent small','换曲')+'</div><div class="cover"><span>幽鱼琴</span></div><div class="between title"><div class="grow"><h1>'+name+'</h1><span class="low">'+instrument+' &nbsp; · &nbsp; '+esc(s.type.toUpperCase())+'</span></div>'+B('heart','star',st.star?'fill accent':'accent','',st.star?'取消喜欢':'喜欢')+'</div>'+warn+
  '<input type="range" aria-label="试听与游戏演奏起点" min="0" max="'+(st.duration||1)+'" value="'+st.pos+'"><div class="between low"><span data-pos></span><span>'+dur+'</span></div><div class="controls">'+B('skip-back','prev','fill','','上一首')+playButton('round fill')+B('skip-forward','next','fill','','下一首')+'</div>'+tools(false)+'<div class="tools">'+B('timer','menu:speed','',rate()+' 倍速')+(st.studioEnabled?B('pencil-line','studioOpen','','工作室'):B('pencil-line','go:edit','','延音编辑'))+B('headphones','listen','',st.playing?'试听中':'试听')+'</div>'+B('gamepad-2','go:ready','primary',st.armed?'查看准备状态':'准备游戏演奏')+(st.studioEnabled?B('pencil-line','go:edit','accent small','延音编辑'):'')+'<div class="hint">拖动设置试听和游戏演奏起点，松手后点播放</div>'
 }else if(page==='theme'){
  html=title('主题','为曲谱库和游戏小窗选择配色。')+[1,0].map(i=>'<button class="art '+(i?'j ':'')+(st.jade===!!i?'chosen':'')+'" data-do="skin:'+i+'"><div><h2>'+(i?'晴岚 · 魈':'祁栀')+'</h2><div class="dots">'+(i?['aae3d6','ffe894','30695d']:['f5d7c1','e2d7ff','675991']).map(c=>'<i style="background:#'+c+'"></i>').join('')+'</div></div>'+(st.jade===!!i?'<div class="round">'+I('check')+'</div>':'')+'</button>').join('')+
   caption('个性化')+box(row('image-plus','自定义背景',st.photo?'已启用 · 点击更换':'从相册选择一张图片','photo')+(st.photo?row('rotate-ccw','恢复主题插画','','reset'):'')+row('panel-top-open','游戏小窗跟随主题',st.sync?'当前使用'+(st.jade?'晴岚':'祁栀'):'独立配色','sync',toggle(st.sync))+(!st.sync?row('swatch-book','小窗配色','','hud',st.hud?'晴岚':'祁栀'):''))
 }else if(page==='updates'){
  const m=up.offer
  html=title('版本与更新')+box(row('download',up.running?'请稍候…':'检查更新','当前版本  '+up.version,up.running?'':'updateCheck'))+
   '<div class="hint" role="status">'+esc(up.status||(up.last?'上次检查 '+new Date(up.last).toLocaleString():'尚未检查'))+'</div>'+
   (m?box(row('download',(up.ready?'备份并安装':'下载更新')+'  '+m.version+' · '+(m.size/1048576).toFixed(1)+' MB',m.notes,up.running?'':'updateDownload')+row('timer','稍后提醒','','updateLater')+row('arrow-right','跳过此版','','updateSkip')):'')+
   caption('检查偏好')+box(row('timer','启动时自动检查','每天最多一次','updateAuto','<small>'+(up.auto?'开启':'关闭')+'</small>')+row('settings-2','更新通道','','updateChannel','<small>'+(up.test?'含测试版':'正式版')+'</small>'))+
   caption('安装与恢复')+box((up.backup?row('folder-open','恢复更新前备份','合并曲谱、收藏和分组，恢复主题和校准','updateRestore'):'')+row('arrow-right','GitHub 发布页','无法安装时可手动下载','updateWeb'))+
   '<div class="hint">检查和下载通过 GitHub 完成，不上传曲谱或设置。安装需系统确认，请保留旧版直接更新。</div>'
 }else if(page==='settings'){
  html=title('设置')+'<button class="row connected" style="width:100%;text-align:left" data-do="access">'+I('shield-check')+'<div class="grow"><h3>'+(st.connected?'触控服务已连接':'设置无障碍服务')+'</h3><small>仅在原神前台接受播放指令</small></div>'+I('chevron-right')+'</button>'+
   box(row('download','版本与更新',up.notify?'发现新版本 · '+up.offer.version:'v'+(up.version||'1.3.0-test'),'go:updates'))+
   caption('演奏')+box(row('crosshair','琴键校准','横屏 · 21 键','go:help')+row('timer','默认倍速','','menu:speed','<small>'+rate()+'</small>'+I('chevron-right'))+row('hand','切出游戏自动停止','','','<small>始终开启</small>'))+
   caption('备份与恢复')+box(row('download','一键备份','曲谱、收藏、分组、主题、背景和校准','backup')+row('folder-open','恢复备份','选择 ZIP，合并曲库、收藏和分组','restore'))+(st.transfer?'<div class="hint" role="status">'+esc(st.transfer)+'</div>':'')+
   caption('曲库与外观')+box(row('folder-open','导入本地曲谱','支持多选 JSON','go:import')+row('palette','主题与小窗','','go:theme','<small>'+(st.jade?'晴岚':'祁栀')+'</small>'+I('chevron-right'))+row('gamepad-2','预览悬浮窗','','go:hud'))+
   (st.lastPlay?caption('最近一次演奏')+box('<div class="lastplay">'+esc(st.lastPlay)+'</div>'):'')+'<div class="hint">'+esc(st.status)+'</div><div class="hint">YOUYUQIN M &nbsp; · &nbsp; v1.3.0-test-'+(st.studioEnabled?'Studio':'Play')+'</div>'
 }else if(page==='import'){
  html=title('导入曲谱','支持电脑端曲谱和 BetterGI 弹琴 JSON。')+'<div class="drop">'+I('file-up')+'<h3>从手机中选择曲谱</h3><p>可批量导入 · 单个文件不超过 4 MB</p>'+B('plus','import','primary',st.busy?'正在处理…':'选择文件')+'</div>'+caption('支持格式')+box(row('file-music','MIDI 型 JSON','保留曲谱中的延音标记','',I('check'))+row('music-4','原琴谱','yuanqin · 支持变速与连音','',I('check'))+row('piano','键盘谱','keyboard · 支持和弦与延长线','',I('check')))+'<div class="hint">导入时保存本机副本，重复文件自动跳过。</div>'
 }else if(page==='edit'){
  html=title('延音编辑','按原速选择起音时间，只推迟这个音的松开。')+caption('选择音位')+'<div class="grid">'+[...keys].map((k,i)=>'<button class="'+(letter===i?'on':'')+'" data-do="letter:'+i+'">'+k+'<small>'+'CDEFGAB'[i%7]+(5-Math.floor(i/7))+'</small></button>').join('')+'</div>'+caption('定位音符')+
  (notes.length?box('<select id="which" aria-label="定位音符">'+notes.map((a,i)=>'<option value="'+i+'" '+(picked===i?'selected':'')+'>'+keys[letter]+'  ·  '+clock(a[0],true)+'  /  '+a[1]+' ms</option>').join('')+'</select>')+caption('延长时间（毫秒）')+'<div class="chips">'+[100,200,300,500].map(v=>B('','extra:'+v,extra===v?'on':'','+'+v)).join('')+'</div><div class="between" style="margin:0 0 20px"><span class="low">调整后按住时长</span><h2 class="accent">'+(notes[picked][1]+extra)+' ms</h2></div>'+B('check','edit','primary','保存延音副本'):'<p class="hint">此音位没有音符，请换一个键</p>')+'<br>'+B('download','export','outline','导出当前曲谱的兼容 JSON')+'<div class="hint">保留原谱，先保存副本再导出修改。</div>'
 }else if(page==='help'){
  html=title('琴键校准','首次使用或键位变化时需要校准。')+caption('四点定位  ·  按序点击琴键中心')+'<div class="grid">'+Array.from({length:21},(_,i)=>{let k=[0,6,14,20].indexOf(i);return '<button disabled class="'+(k>=0?'on':'')+'">'+(k>=0?k+1:'·')+'</button>'}).join('')+'</div>'+box(row('smartphone','横屏打开乐器','选择 21 键演奏界面','',I('check'))+row('crosshair','点按悬浮窗的「校准」','顶排左、右，再点底排左、右','',I('check'))+row('circle-check','核对 21 个圆圈','位置都对齐后保存','',I('check'))) +'<br>'+B('gamepad-2','go:ready','primary','前往准备演奏')
 }else if(page==='ready'){
  html=title(st.armed?'已准备':'准备演奏','拖动设置起点。调整起点后请重新准备。')+
  '<div class="cover" style="margin-top:18px;aspect-ratio:2.05"></div><div class="between title"><div class="grow"><h1>'+name+'</h1><span class="low">'+instrument+'  ·  '+dur+'</span></div>'+B('list-music','go:library','accent small','换曲')+'</div>'+warn+
  '<div class="between low"><span>演奏起点 · <span data-pos></span></span><span>'+dur+'</span></div><input aria-label="游戏演奏起点" type="range" min="0" max="'+(st.duration||1)+'" value="'+st.pos+'">'+tools(false)+(st.touchNotice?'<div class="hint" style="text-align:left">'+esc(st.touchNotice)+'</div>':'')+box(row('timer','演奏倍速','','menu:speed','<b class="accent">'+rate()+'</b>')+row('shield-check','无障碍服务','','access','<span class="status '+(st.connected?'':'off')+'">'+(st.connected?'已连接':'未连接')+'</span>')+row('crosshair','琴键校准','','go:help','<span class="low">查看说明</span>'+I('chevron-right')))+
  '<div class="connected" style="padding:14px 16px;font-size:13px;margin-bottom:20px">'+(st.armed?'请在 3 分钟内切回原神，打开乐器后再点击悬浮窗中的播放键。':'确认准备后切回原神。请只在乐器界面按播放。')+'</div>'+B('gamepad-2','arm','primary',st.armed?'取消准备':st.connected?'确认准备':'打开无障碍设置')+'<div class="hint">离开游戏时自动停止</div>'
 }else if(page==='hud'){
  html=title('小窗预览','实际浮窗仅在准备后、原神横屏前台显示。')+'<div class="scene"><div class="sample '+((st.sync?st.jade:st.hud)?'green':'')+'"><img src="icon.png"><div class="grow clip">'+name+'</div>'+I('skip-back')+I('play')+I('skip-forward')+I('square')+I('crosshair')+I('shrink')+I('x')+'</div></div>'+box(row('skip-forward','上一首与下一首','上一首选曲，下一首按筛选和模式播放')+row('move','拖动曲名','移动到不遮挡琴键的位置')+row('shrink','收起控制条','保留播放、暂停和停止操作')+row('palette','独立小窗配色','跟随主题或单独设置','go:theme'))
 }
 app.innerHTML=head+'<div class="scroll '+(page==='library'?'wrap':'page')+'">'+html+'</div>'+bottom+(nested?'':nav)+(menu?'<div class="mask" data-do="menu"></div><aside>'+(menu==='groups'||menu==='assign'?groupPane():menu==='modes'?modePane():menu==='queue'?queuePane():'<h3>演奏倍速</h3><div class="chips">'+rates.map(n=>B('','rate:'+n,n===st.speed?'on':'',n/100+'×')).join('')+'</div>')+'</aside>':'')
 filter();progress()
 document.querySelector('.scroll').scrollTop=top
 if(focus&&page==='library'){const input=document.getElementById('search');input.focus();input.setSelectionRange(caret,caret)}
}


