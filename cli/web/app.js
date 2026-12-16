'use strict'
const $ = id => document.getElementById(id)
const all = selector => Array.from(document.querySelectorAll(selector))
const icons = {
 grid:'M3 3h7v7H3zM14 3h7v7h-7zM3 14h7v7H3zM14 14h7v7h-7z',
 clock:'M3 11a9 9 0 1 1 2.5 7M3 5v6h6M12 7v5l3 2',
 code:'m7 7-5 5 5 5m10-10 5 5-5 5M14 4l-4 16',
 refresh:'M21 11a9 9 0 0 0-15-6L3 8m0-5v5h5M3 13a9 9 0 0 0 15 6l3-3m0 5v-5h-5',
 help:'M22 12a10 10 0 1 0-20 0 10 10 0 0 0 20 0M9 9a3 3 0 1 1 5 2.2c-1 .8-2 1-2 2.8M12 17h.01',
 down:'m6 9 6 6 6-6',
 link:'M9.5 14.5 14.5 9.5m-6 1L6 13a4 4 0 1 0 5 5l2.5-2.5m2-2L18 11a4 4 0 1 0-5-5l-2.5 2.5',
 power:'M12 2v10M6 5a9 9 0 1 0 12 0',
 sliders:'M3 6h4m4 0h10M3 18h10m4 0h4M7 3h4v6H7ZM13 15h4v6h-4Z',
 image:'M5 3h14a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2ZM3 17l5-5 4 4 4-5 5 6M14 8a1.5 1.5 0 1 1-3 0 1.5 1.5 0 1 1 3 0',
 dice:'M5 3h14q2 0 2 2v14q0 2-2 2H5q-2 0-2-2V5q0-2 2-2ZM7 7h.3M17 17h.3M12 12h.3M7 17h.3M17 7h.3',
 copy:'M10 9h9a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2h-9a2 2 0 0 1-2-2v-8a2 2 0 0 1 2-2ZM5 15a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h8a2 2 0 0 1 2 2v1',
 server:'M4 3h16a1.5 1.5 0 0 1 1.5 1.5v4A1.5 1.5 0 0 1 20 10H4a1.5 1.5 0 0 1-1.5-1.5v-4A1.5 1.5 0 0 1 4 3Zm0 11h16a1.5 1.5 0 0 1 1.5 1.5v4A1.5 1.5 0 0 1 20 21H4a1.5 1.5 0 0 1-1.5-1.5v-4A1.5 1.5 0 0 1 4 14ZM6 6.5h.3M6 17.5h.3',
 plus:'M12 5v14M5 12h14',x:'M6 6l12 12M18 6 6 18',
 info:'M22 12a10 10 0 1 0-20 0 10 10 0 0 0 20 0M12 11v5M12 7h.01',
 crop:'M7 3H3v4M17 3h4v4M3 17v4h4M21 17v4h-4M7 8h10v8H7Z',
 spark:'M10 4c1.3 6.5 2 7.4 8 9-6 1.4-6.7 2.5-8 9-1.4-6.5-2.1-7.6-8-9 5.9-1.6 6.6-2.5 8-9ZM19 2v6M16 5h6',
 settings:'M10 2h4l.6 2.6 2 .9L19 4.3l2.7 3-1.5 2.2.6 2.2 2 1-.9 4-2.7.1-1.5 1.7.3 2.4-3.8 1.5-1.5-2.1h-2.2L9 22.2l-3.6-1.7.4-2.6-1.5-1.7-2.5-.3-.6-4 2.3-1 .6-2-1.3-2.2L6 4l2.2 1.3 1.6-.6ZM15.5 12a3.5 3.5 0 1 0-7 0 3.5 3.5 0 1 0 7 0',
 arrow:'M5 12h14m-6-6 6 6-6 6',shield:'M12 2 3.5 6v5c0 5.5 4.5 9 8.5 11 4-2 8.5-5.5 8.5-11V6Zm-4 10 3 3 5-6',
 download:'M12 3v12m-5-5 5 5 5-5M4 15v5h16v-5',
 trash:'M3 6h18M9 6V3h6v3M5 6l1 15h12l1-15M10 10v7m4-7v7'
}
function icon(name) {
 const svg=document.createElementNS('http://www.w3.org/2000/svg','svg')
 const path=document.createElementNS(svg.namespaceURI,'path')
 for(const [key,value] of Object.entries({viewBox:'0 0 24 24',fill:'none',stroke:'currentColor','stroke-width':1.75,'stroke-linecap':'round','stroke-linejoin':'round','aria-hidden':'true'}))svg.setAttribute(key,value)
 path.setAttribute('d',icons[name])
 svg.append(path)
 return svg
}
all('[data-icon]').forEach(el=>el.replaceWith(icon(el.dataset.icon)))
const token=document.querySelector('meta[name=nano-flow]').content
const input=$('prompt'), refs=[], historyItems=[]
let state, busy=false, toastTimer, selected, sampleIndex=0
function route(){
 const name=['history','api'].includes(location.hash.slice(1))?location.hash.slice(1):'home'
 for(const id of ['home','history','api'])$(id).hidden=name!==id
 for(const a of all('nav a')){
  if(a.hash==='#'+name)a.setAttribute('aria-current','page')
  else a.removeAttribute('aria-current')
 }
 document.title='Nano Flow · '+document.querySelector('nav [aria-current]').textContent
 window.scrollTo(0,0)
}
window.addEventListener('hashchange',route)
route()
function toast(message){
 clearTimeout(toastTimer)
 $('toast').textContent=message
 $('toast').hidden=false
 toastTimer=setTimeout(()=>$('toast').hidden=true,4500)
}
function warning(message){
 $('warning').textContent=message
 $('warning').hidden=!message
}
async function request(action,body={}){
 const res=await fetch('/'+action,{method:'POST',headers:{'Content-Type':'application/json','X-Nano-Flow':token},body:JSON.stringify(body)})
 if(res.status===403)throw Error('控制台已重启，请刷新页面。')
 if(res.ok&&action==='generate'){
  const blob=await res.blob()
  if(!['image/jpeg','image/png'].includes(blob.type))throw Error('没有收到原图，请检查项目。')
  return {url:URL.createObjectURL(blob),file:'flow-'+res.headers.get('X-Request-ID')+(blob.type==='image/png'?'.png':'.jpg')}
 }
 const data=await res.json()
 if(!res.ok)throw Error(data.error||'操作失败，请刷新状态。')
 return data
}
function setBusy(on,action){
 busy=on
 for(const el of all('.hero button,#generate,#toggle,#refresh,#copyKey,#savePort,#exit'))el.disabled=on
 $('refresh').classList.toggle('loading',on)
 const generating=on&&action==='generate'
 $('generate').classList.toggle('loading',generating)
 $('generate').lastElementChild.textContent=generating?'正在生成…':'生成图片'
 for(const el of all('#prompt,#ratio,#add,.thumb button,#example,#clear'))el.disabled=generating
}
async function refresh(){
 state=await request('state')
 const {page:p,api:a}=state
 $('home').inert=$('api').inert=false
 $('version').textContent='v'+p.version
 $('local').textContent='本机运行'
 document.body.classList.remove('offline')
 const connected=p.connected
 const bound=connected||['BUSY','PROJECT_DETAIL','PROJECT_CHANGED','MULTIPLE_PROJECTS','PAGE_NOT_READY','RECONNECTING'].includes(p.code)
 const hint='首次使用请按连接指南加载扩展，然后打开一个 Flow 项目。'
 $('extensionPath').textContent=p.extensionPath&&!p.updateRequired?p.extensionPath:'请先运行新版安装包中的 Setup'
 document.querySelector('[data-copy=extensionPath]').disabled=!p.extensionPath||p.updateRequired
 $('flowStatus').lastElementChild.textContent=p.code==='BUSY'?'任务中':connected?'已连接':bound?'待恢复':p.code==='BIND_REQUIRED'?'扩展在线':'未连接'
 $('flowStatus').classList.toggle('good',connected)
 $('summary').textContent=connected?[p.project,p.browser==='edge'?'Edge':'Chrome',p.ready?p.settings:p.message].filter(Boolean).join('   ·   '):
  p.code==='FLOW_NOT_CONNECTED'?(p.extensionPath&&!p.updateRequired?'打开一个 Flow 项目，然后连接。':hint):p.message
 $('connectGroup').hidden=bound
 $('prepare').hidden=p.code!=='MODE_SWITCH_REQUIRED'
 $('stop').hidden=p.code==='FLOW_NOT_CONNECTED'
 $('connectionHelp').hidden=connected
 $('base').textContent=a.baseUrl
 $('key').textContent=a.owned?'••••••••••••••••':a.running?'在服务终端输入 c 复制':'启动服务后可复制'
 $('key').classList.toggle('mask',a.owned)
 $('model').textContent=a.modelId||(connected?'未识别图片模型':'连接项目后显示')
 const modelButton=document.querySelector('[data-copy=model]')
 modelButton.title=a.modelId?'复制 Model ID':'查看兼容模型'
 modelButton.setAttribute('aria-label',modelButton.title)
 modelButton.replaceChildren(icon(a.modelId?'copy':'arrow'))
 $('model').classList.toggle('muted',!a.modelId)
 $('server').textContent=a.owned?'运行中':a.running?'外部运行中':a.serverStatus==='unrecognized'?'端口占用':'未启动'
 $('server').classList.toggle('active',a.running)
 $('toggle').setAttribute('aria-checked',String(a.running))
 $('toggle').setAttribute('aria-disabled',String(a.running&&!a.owned))
 $('toggle').title=a.owned?'停止 API 服务':a.running?'外部服务由其启动终端管理':'启动 API 服务'
 $('apiNote').textContent=a.baseUrl+' · '+$('server').textContent+' · '+a.message
 $('sample').textContent='from google import genai\nimport os\n\nclient = genai.Client(\n    api_key=os.environ["FLOW_API_KEY"],\n    http_options={"base_url": "'+a.baseUrl+'"},\n)\nresult = client.models.generate_content(\n    model="'+(a.modelId||a.models[0].id)+'",\n    contents="白色背景上的一只橙色纸船",\n    config={"response_modalities": ["IMAGE"]},\n)'
 $('models').replaceChildren()
 for(const model of a.models){
  const row=document.createElement('div'),value=document.createElement('code'),button=document.createElement('button')
  value.textContent=model.id
  button.className='icon'
  button.title='复制 '+model.id
  button.setAttribute('aria-label',button.title)
  button.append(icon('copy'))
  button.onclick=()=>copy(model.id)
  row.append(model.displayName,value,button)
  $('models').append(row)
 }
}
async function run(action,body={}){
 if(busy)return
 setBusy(true,action)
 if(action==='start')$('summary').textContent='正在等待扩展并检查 Flow 项目…'
 warning('')
 try{
  if(action!=='state'){
   const data=await request(action,body)
   if(action==='exit'){
    document.body.classList.add('offline')
    $('local').textContent='已退出'
    $('home').inert=$('api').inert=true
    $('summary').textContent='控制台已退出。请重新运行 flow web，再刷新此页。'
    $('flowStatus').lastElementChild.textContent='离线'
    $('flowStatus').classList.remove('good')
    $('server').textContent='已断开'
    $('toggle').setAttribute('aria-checked','false')
    location.hash='home'
    toast('控制台已退出，仍可在生成记录中下载原图。')
    return
   }
   if(action==='generate'){
    const item={...data,prompt:body.prompt,ratio:body.ratio}
    historyItems.unshift(item)
    if(historyItems.length>8)URL.revokeObjectURL(historyItems.pop().url)
    renderHistory()
    if(!document.querySelector('dialog[open]'))preview(item)
    else toast('原图已添加至生成记录。')
   }else if(action==='api/copy')toast('API Key 已复制到系统剪贴板')
   else toast(({start:'项目已连接',stop:'已断开连接，浏览器保持打开',prepare:'已切换到直接生图模式','api/start':'API 服务已启动','api/stop':'API 服务已停止','api/port':'端口已更新'})[action])
  }
  await refresh()
 }catch(err){
  const offline=err instanceof TypeError
  if(offline){$('local').textContent='连接中断';document.body.classList.add('offline')}
  const message=(offline?'控制台连接中断，请检查 flow web 是否运行。':err.message)+(action==='generate'?' 请先核对项目，避免重复提交。':'')
  if(action==='generate'||action==='start')warning(message)
  toast(message)
  if(!offline&&action!=='state')await refresh().catch(()=>{})
 }finally{setBusy(false)}
}
function confirmAction(title,detail,fn){
 $('question').textContent=title
 $('detail').textContent=detail
 $('accept').onclick=()=>{$('confirm').close();fn()}
 $('confirm').showModal()
}
$('exit').onclick=()=>{
 $('guide').close()
 confirmAction('退出控制台？','此操作会停止本控制台启动的 API，保留外部服务和浏览器连接。',()=>run('exit'))
}
$('help').onclick=()=>$('guide').showModal()
all('.close').forEach(b=>b.onclick=()=>b.closest('dialog').close())
$('refresh').onclick=()=>run('state')
$('connectionHelp').onclick=()=>{$('copyStatus').textContent='';$('connectGuide').showModal()}
$('prepare').onclick=()=>run('prepare')
$('start').onclick=()=>{if(state?.page.code!=='CHOOSE_BROWSER')run('start')}
$('stop').onclick=()=>confirmAction('断开项目连接？','CLI 和 API 将暂停生图，浏览器和所有标签页保持打开。',()=>run('stop'))
document.addEventListener('click',e=>{
 const open=$('browserMenu').hidden&&($('browserPicker').contains(e.target)||($('start').contains(e.target)&&state?.page.code==='CHOOSE_BROWSER'))
 $('browserMenu').hidden=!open
 $('browserPicker').setAttribute('aria-expanded',String(open))
})
document.addEventListener('keydown',e=>{if(e.key==='Escape'){$('browserMenu').hidden=true;$('browserPicker').setAttribute('aria-expanded','false')}})
all('[data-browser]').forEach(b=>b.onclick=()=>run('start',{browser:b.dataset.browser}))
function portSettings(){
 if(!state)return
 const a=state.api
 $('port').value=a.port
 $('port').disabled=$('savePort').disabled=a.owned
 $('portHelp').textContent=a.owned?'请先关闭当前 API 服务，再更改端口。':a.running?'外部服务由启动它的终端管理。可在这里选择其他端口启动独立的 API。':'仅改变本次控制台使用的 API 端口，默认 8765。'
 $('portDialog').showModal()
}
$('settings').onclick=$('portLink').onclick=portSettings
$('portForm').onsubmit=e=>{e.preventDefault();$('portDialog').close();run('api/port',{port:Number($('port').value)})}
$('toggle').onclick=()=>{
 if(!state)return
 const a=state.api
 if(a.owned)confirmAction('停止 API 服务？','已接入此端口的应用将无法继续调用。',()=>run('api/stop'))
 else if(a.serverStatus!=='unreachable')portSettings()
 else run('api/start')
}
async function copy(value){
 const notify=msg=>{if($('connectGuide').open)$('copyStatus').textContent=msg;else toast(msg)}
 try{await navigator.clipboard.writeText(value);notify('已复制到剪贴板')}catch{notify('复制失败，请手动选择文本复制。')}
}
all('[data-copy]').forEach(b=>b.onclick=()=>{
 const id=b.dataset.copy
 if(id==='model'&&!state?.api.modelId){location.hash='api';return}
 copy($(id).textContent)
})
$('copyKey').onclick=()=>{
 if(state?.api.owned)return run('api/copy')
 toast(state?.api.running?'请在启动该服务的终端输入 c 并回车复制。':'请先启动 API 服务。')
}
const examples=['夕阳下，一只橙色纸船漂在深蓝色的湖面上，远处是层叠的群山，电影感光影。','雨后的东京小巷，暖色灯笼映在水洼上，复古胶片摄影，细腻颗粒。','一座漂浮在云海中的小小图书馆，柔和的晨光，精细的等距插画。']
input.oninput=()=>{$('count').textContent=input.value.length;$('clear').hidden=!input.value}
function fill(value){input.value=value;input.oninput();input.focus()}
$('clear').onclick=()=>fill('')
$('example').onclick=()=>fill(examples[sampleIndex++%examples.length])
$('add').onclick=()=>$('files').click()
function renderRefs(){
 all('.thumb').forEach(e=>e.remove())
 $('add').hidden=refs.length>=4
 $('refCount').textContent=refs.length+' / 4'
 refs.forEach((ref,index)=>{
  const tile=document.createElement('div'),img=new Image(),del=document.createElement('button')
  tile.className='thumb'
  img.src=ref.url
  img.alt=ref.file.name
  del.append(icon('x'))
  del.setAttribute('aria-label','移除 '+img.alt)
  del.onclick=()=>{URL.revokeObjectURL(ref.url);refs.splice(index,1);renderRefs()}
  tile.append(img,del)
  $('add').before(tile)
 })
}
function addFiles(files){
 if(busy)return
 const items=Array.from(files)
 if(items.some(f=>!['image/png','image/jpeg','image/webp'].includes(f.type)))return toast('只支持 PNG、JPEG 和 WebP 图片。')
 if(refs.length+items.length>4||[...refs.map(x=>x.file),...items].reduce((n,f)=>n+f.size,0)>12*1024*1024)return toast('最多 4 张参考图，总大小不超过 12 MiB。')
 items.forEach(file=>refs.push({file,url:URL.createObjectURL(file)}))
 renderRefs()
}
$('files').onchange=e=>{addFiles(e.target.files);e.target.value=''}
const studio=document.querySelector('.studio')
studio.ondragover=e=>{e.preventDefault();studio.classList.add('drag')}
studio.ondragleave=()=>studio.classList.remove('drag')
studio.ondrop=e=>{e.preventDefault();studio.classList.remove('drag');addFiles(e.dataTransfer.files)}
document.addEventListener('paste',e=>{if(!$('home').hidden&&!document.querySelector('dialog[open]')&&e.clipboardData.files.length){e.preventDefault();addFiles(e.clipboardData.files)}})
function encode({file}){
 return new Promise((resolve,reject)=>{
  const reader=new FileReader()
  reader.onload=()=>resolve({mimeType:file.type,data:reader.result.split(',')[1]})
  reader.onerror=()=>reject(Error('无法读取参考图。'))
  reader.readAsDataURL(file)
 })
}
$('generate').onclick=async()=>{
 const p=state?.page
 if(!input.value.trim()){input.focus();return toast('请先填写图片提示词。')}
 if(!p?.connected)return toast('请先连接 Flow 项目。')
 if(!p.ready)return warning(p.code==='MODE_SWITCH_REQUIRED'?'请先点击「切换图片模式」，确认模型和张数。':p.message)
 if(p.count!==1)return warning('请在 Flow 中选择 x1，再刷新状态。')
 setBusy(true,'generate')
 let references
 try{references=await Promise.all(refs.map(encode))}catch(err){return toast(err.message)}finally{setBusy(false)}
 run('generate',{prompt:input.value.trim(),references,ratio:$('ratio').value,project:p.projectKey,settings:p.settings})
}
function preview(item){
 selected=item
 $('full').src=$('download').href=item.url
 $('download').download=item.file
 $('description').textContent=item.prompt
 $('preview').showModal()
}
$('reuse').onclick=()=>{$('preview').close();location.hash='home';fill(selected.prompt);$('ratio').value=selected.ratio}
function renderHistory(){
 $('gallery').replaceChildren()
 $('empty').hidden=!!historyItems.length
 $('removeAll').hidden=!historyItems.length
 for(const item of historyItems){
  const button=document.createElement('button'),img=new Image(),caption=document.createElement('span')
  img.src=item.url
  img.alt='生成结果'
  caption.textContent=item.prompt
  button.append(img,caption)
  button.onclick=()=>preview(item)
  $('gallery').append(button)
 }
}
$('removeAll').onclick=()=>confirmAction('清空本页记录？','未下载的原图将从本页移除，Flow 项目中的图片会保留。',()=>{
 historyItems.splice(0).forEach(item=>URL.revokeObjectURL(item.url))
 $('full').removeAttribute('src')
 $('download').removeAttribute('href')
 selected=null
 renderHistory()
})
run('state')

// Refresh transient connection states only. Never retry an action or a prompt.
document.addEventListener('visibilitychange',()=>{
 if(!document.hidden&&!busy&&state&&!document.body.classList.contains('offline'))run('state')
})
setInterval(()=>{
 if(!busy&&!document.hidden&&!document.body.classList.contains('offline')&&
    ['EXTENSION_OFFLINE','RECONNECTING','PROJECT_DETAIL','PROJECT_CHANGED','PAGE_NOT_READY','BUSY','MULTIPLE_PROJECTS'].includes(state?.page.code))run('state')
},5000)
