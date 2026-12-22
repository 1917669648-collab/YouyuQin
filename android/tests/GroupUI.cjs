// Optional: run from android/ with playwright-core and Edge, after test.ps1.
const {chromium}=require("playwright-core"),path=require("path"),url=require("url"),assert=require("assert");
(async()=>{
const browser=await chromium.launch({executablePath:process.env.EDGE_PATH||'C:/Program Files (x86)/Microsoft/Edge/Application/msedge.exe',headless:true});
try{
for(const width of [320,393,430]){
 const p=await browser.newPage({viewport:{width,height:850}})
 const errors=[]
 p.on('pageerror',e=>errors.push(e.message))
 await p.goto(url.pathToFileURL(path.resolve('assets/ui/index.html')).href)
 await p.evaluate(()=>{
 window.msgs=[];

 const pair=new MessageChannel()
 window.dispatchEvent(new MessageEvent('message',{data:'init',ports:[pair.port1]}))
 pair.port2.onmessage=e=>msgs.push(JSON.parse(e.data))
 window.emit=m=>pair.port2.postMessage(JSON.stringify(m))
 const songs=['8 Letters（风物之诗琴·A小调）','让风告诉你','起风了','风息的离别诗','送别（晚风圆号·抒情和弦版）'].map((name,i)=>({id:i+'.json',name,instrument:i===4?'晚风圆号':'风物之诗琴',ms:112000,type:'midi'}))
 window.state={id:'1.json',jade:true,speed:100,mode:2,loaded:true,queue:[],ready:true,duration:112000}
 emit({favorites:['1.json'],groups:[{name:'春日歌单',ids:['1.json','2.json']},{name:'<测试>特别特别特别长歌单名',ids:[]}]})
 emit({songs,state})
 })
 const click=s=>p.locator('[data-do="'+s+'"]').first().click({timeout:2000})
 const count=async n=>assert.equal(await p.locator('.song').count(),n)
 await p.locator('#search').fill('风');await count(3)
 await click('menu:modes')
 await p.evaluate(()=>emit({state:{...state,playing:false}}))
 await p.waitForTimeout(80);await click('pickMode:1')
 await p.waitForTimeout(60);assert(await p.evaluate(()=>msgs.some(x=>x.cmd==='mode'&&x.n===1)))
 await click('menu:groups');await click('pickGroup:0');await count(2)
 await click('favorites');await count(1);await click('favorites')
 await click('reverse');await p.waitForTimeout(80)
 assert.deepEqual(await p.evaluate(()=>msgs.filter(m=>m.cmd==='scope').pop().ids),['2.json','1.json'])
 await click('assign:2.json');await click('toggleGroup:0')
 await p.waitForTimeout(60)
 assert.equal(await p.evaluate(()=>msgs.at(-1).group),'春日歌单')
 if(width===393)await p.screenshot({path:'out/menu.png'})
 await click('menu');await click('like:2.json');await p.waitForTimeout(60)
 assert.equal(await p.evaluate(()=>msgs.at(-1).id),'2.json')
 assert(await p.evaluate(()=>document.querySelector('.scroll').scrollWidth<=innerWidth))
 await p.screenshot({path:'out/width'+width+'.png'})
 await click('menu:groups');await click('pickGroup:1');await count(0)
 assert(await p.evaluate(()=>document.querySelector('.scroll').scrollWidth<=innerWidth))
 await click('menu:groups');await click('groupRename')
 await p.waitForTimeout(50)
 assert.equal(await p.evaluate(()=>msgs.at(-1).cmd),'groupRename')
 assert.deepEqual(errors,[]);await p.close();console.log(width,'passed')
}
}finally{await browser.close()}
})().catch(e=>{console.error(e);process.exitCode=1})
