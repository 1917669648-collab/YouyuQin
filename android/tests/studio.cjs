const fs=require('fs'),path=require('path'),assert=require('assert'),cp=require('child_process')
process.chdir(path.join(__dirname,'..'))
global.window={}
require('../assets/ui/studio.js')
const {encode,inspect}=window.rollUI
const chord=Array.from({length:11},(_,i)=>[i,0,100])
assert(!inspect(chord.slice(0,10)).size)
assert(inspect(chord).get(0).includes('11'))
assert(inspect([[0,0,90],[0,105,300]]).get(105).includes('重弹'))
const pkg='src/cn/youyuqin/mobile/'
cp.execFileSync('javac',['-encoding','UTF-8','-classpath',process.env.ANDROID_JAR||path.join(process.env.ANDROID_HOME,'platforms/android-35/android.jar'),'-d','out/tests',pkg+'Plan.java',pkg+'Preview.java',pkg+'LocalBank.java','tests/StudioCheck.java'])
const run=(mode,file)=>cp.execFileSync('java',['-cp','out/tests','cn.youyuqin.mobile.StudioCheck',mode,file],{maxBuffer:50000000}).toString()
const tmp=path.resolve('out/tests/roundtrip.tsv')
const data=[]
for(const f of fs.readdirSync('../scores')){
 if(!f.endsWith('.json')||/8 letters/i.test(f))continue
 let s=JSON.parse(fs.readFileSync('../scores/'+f,'utf8').replace(/^\uFEFF/,''))
 if(s.type==='midi'&&s.notes&&!/[\r\n\t]/.test(s.notes))data.push([s.notes,s.bpm||120,s.ticks||480].join('\t'))
}
assert(data.length)
fs.writeFileSync(tmp,data.join('\n'))
const rows=run('read',tmp).trim().split(/\r?\n/)
fs.writeFileSync(tmp,rows.map(s=>[encode(JSON.parse(s)),120,500,s].join('\t')).join('\n'))
run('verify',tmp)
fs.unlinkSync(tmp)
console.log(rows.length,'MIDI score round trips passed')
if(process.argv[2])console.log(run('bank',process.argv[2]))
