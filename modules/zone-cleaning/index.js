import { request } from './client.js'
import { schedule } from './schedule.js'

const days=['Monday','Tuesday','Wednesday','Thursday','Friday','Saturday','Sunday']
const colors=['#cd4463','#cd6623','#a47710','#21875e','#3977cc','#7254c8','#b34296']
const frequencies={weekly:'Weekly',biweekly:'Biweekly',monthly:'Monthly',quarterly:'Quarterly',semiannual:'Semiannual',annual:'Annual'}
const routineColors={weekly:colors[0],biweekly:colors[5],monthly:colors[1],quarterly:colors[2],semiannual:colors[3],annual:colors[4]}
const periods={weekly:'Monday through Sunday',biweekly:'Once every two weeks, from Monday through the second Sunday.',monthly:'Each calendar month',quarterly:'Jan–Mar, Apr–Jun, Jul–Sep and Oct–Dec',semiannual:'Jan–Jun and Jul–Dec',annual:'January through December'}
const dates=new Intl.DateTimeFormat(undefined,{year:'numeric',month:'short',day:'numeric',timeZone:'UTC'})
// Match the companion's household day zero, Monday 1970-01-05.
const dateLabel=day=>dates.format(new Date(Date.UTC(1970,0,5+day)))
const id=()=>crypto.randomUUID()

export async function render(container,context={}){
 let reading=null,data,back=null,day,actor,people=[],busy=false,stopped=false
 let routinesOpen=false
 let tab='Today',one=false,mine=false,preview=false,detail=null
 const week=()=>Math.floor(day/7)
 const localDay=()=>data.day
 const display=i=>people.find(p=>p.id===i)?.name||'Member #'+i
 const mayUndo=e=>data.write&&(data.admin||e.actor===actor)
 const body=document.createElement('div')
 body.className='app-page__body'
 const root=document.createElement('section')
 root.className='zp page-section page-measure'
 body.append(root)
 container.replaceChildren(body)
 const el=(parent,tag,cls='',text)=>{
  const a=document.createElement(tag);a.className=cls
  if(text!=null)a.textContent=text
  parent.append(a);return a
 }
 const div=(p,c='',s)=>el(p,'div',c,s)
 function btn(p,s,fn,c='',label=s){
  const b=el(p,'button',c,s);b.type='button';b.onclick=fn;b.setAttribute('aria-label',label);return b
 }
 const line=p=>div(p,'line')
 const hint=(p,s)=>div(p,'hint',s)
 const room=i=>data.rooms.find(r=>r.id===i)
 const zones=r=>data.zones.filter(z=>z.rooms.includes(r.id))
 const inherited=r=>[...new Set(zones(r).flatMap(z=>z.days))].sort()
 const names=list=>list.length===7?'Every day':list.length?list.map(d=>list.length===1?days[d]:days[d].slice(0,3)).join(' · '):'Unscheduled'
 function save(){
  return sync('plan',{zones:data.zones,rooms:data.rooms,routines:data.routines||[]})
 }
 function failure(status,writing){
  root.replaceChildren()
  const messages={
   400:'Check task names, notes and member assignments.',
   401:'Sign in to Yuvomi again.',
   403:'Check your access and whether Zone Cleaning is enabled.',
   409:'The plan or task changed. Reload before trying again.',
   412:'Zone Cleaning and the Plus companion are different versions. Nothing was saved. Update both, then reload this page.',
   413:'The plan exceeds the request size limit.',
   429:'Yuvomi is busy. Wait a moment and reload.'
  }
  const panel=div(root,'panel')
  el(panel,'h3','',writing?'Save unconfirmed':'Zone Cleaning unavailable')
  hint(panel,messages[status]||'Open the household HTTPS address and check the Plus service and proxy route.')
  btn(panel,'Reload',()=>sync(),'solid')
 }
 async function sync(action='state',body){
  if(stopped)return
  if(busy)return
  if(reading){
   if(!body)return
   reading.abort()
  }
  busy=!!body
  root.inert=!!body
  root.setAttribute('aria-busy','true')
  const controller=new AbortController()
  reading=body?null:controller
  const abort=()=>controller.abort()
  context.signal?.addEventListener('abort',abort,{once:true})
  const timeout=setTimeout(abort,20000)
  try{
   if(body)Object.assign(body,{revision:data.revision,day:data.day})
   const result=await request(controller.signal,action,body,data?.csrf)
   if(stopped||(!body&&(reading!==controller||root.querySelector('dialog'))))return
   if(!body&&data&&root.querySelector('.nav')&&JSON.stringify(data)===JSON.stringify(result))return
   if(data?.day!==result.day)preview=false
   data=result
   actor=data.actor.id
   people=data.members
   if(tab==='Routines'&&detail&&!data.routines?.some(r=>r.frequency===detail))detail=null
   if(tab==='Zones'&&detail&&detail!=='rooms'&&!room(detail)&&!data.zones.some(z=>z.id===detail))detail=null
   draw()
  }catch(error){
   if(!stopped&&(body||reading===controller))failure(error.status,!!body)
  }finally{
   clearTimeout(timeout)
   context.signal?.removeEventListener('abort',abort)
   if(body||reading===controller){
    reading=null
    root.inert=false
    root.setAttribute('aria-busy','false')
    busy=false
   }
  }
 }
 function select(p,values,value,fn,label){
  const s=el(p,'select');s.setAttribute('aria-label',label)
  values.forEach((v,i)=>{const opt=el(s,'option','',v);opt.value=i;opt.selected=v===value})
  s.onchange=()=>fn(values[+s.value]);return s
 }
 function completion(task,complete){
  return sync('completion',{task,complete,expected:data.versions[task]??0})
 }
 function toggle({t,done}){return completion(t.id,!done)}
 function change(page,object=null){if(page!=='Today')preview=false;back=page==='Zones'&&room(object)?detail:null;tab=page;detail=object;draw()}
 function draw(){
  if(!preview)day=localDay()
  root.replaceChildren()
  const head=line(root)
  el(head,'h1','','Zone Cleaning')
  hint(head,data.actor.name+(data.write?'':' · Read only'))
  const nav=div(root,'nav')
  for(const name of ['Today','Zones','Routines','History'])btn(nav,name,()=>change(name),tab===name?'on':'').setAttribute('aria-pressed',String(tab===name))
  if(data.outdated){
   const notice=div(root,'panel compact')
   notice.setAttribute('role','status')
   el(notice,'b','','Changes are paused')
   hint(notice,data.outdated==='companion'?'Update the Yuvomi Plus companion to match this version of Zone Cleaning, then reload.':'Update the Zone Cleaning module in Settings → Modules to match the companion, then reload.')
  }
  if(tab==='Today'){today();if(!preview)outstandingRoutines()}
  if(tab==='Routines')routines()
  if(tab==='Zones')manage()
  if(tab==='History')history()
  const foot=div(root,'foot')
  hint(foot,data.admin?'Household plan · Administrator':'Shared household plan')
  btn(foot,'Refresh',()=>sync(),'link')
 }
 function today(){
  const all=schedule(data,day),list=all.filter(({t})=>!mine||!t.people.length||t.people.includes(actor))
  const done=list.filter(x=>x.done).length
  const hero=div(root,'hero')
  const meta=line(hero)
  div(meta,'eyebrow',preview?'SCHEDULE PREVIEW  /  WEEK +'+(week()-Math.floor(localDay()/7)):'TODAY')
  btn(meta,preview?'Back to today':'Preview week',()=>{preview=!preview;day=localDay();draw()},'glass')
  el(hero,'h2','',days[day%7])
  div(hero,'summary',list.length?done+' of '+list.length+' zone tasks complete':'No zone tasks scheduled')
  const bar=div(hero,'bar');div(bar).style.width=(list.length?done/list.length*100:0)+'%'
  if(preview){
   const box=div(root,'panel')
   const controls=line(box)
   el(controls,'b','','Try another week')
   select(controls,['This week','Next week','Week +2','Week +3','Week +4'],'This week',v=>{day=7*(Math.floor(localDay()/7)+['This week','Next week','Week +2','Week +3','Week +4'].indexOf(v))+day%7;draw()},'Preview week').selectedIndex=week()-Math.floor(localDay()/7)
   const strip=div(box,'strip')
   days.forEach((d,i)=>btn(strip,d.slice(0,3),()=>{day=week()*7+i;draw()},i===day%7?'solid':'',d))
   hint(box,'Read-only schedule preview. Return to Today to check off tasks.')
  }
  const filters=line(root)
  const group=div(filters,'group')
  for(const [label,value] of [['Everyone',false],['Mine',true]])btn(group,label,()=>{mine=value;draw()},mine===value?'tint':'').setAttribute('aria-pressed',String(mine===value))
  btn(filters,'One Thing',()=>{one=!one;draw()},one?'solid':'outline').setAttribute('aria-pressed',String(one))
  const visible=one?list.filter(x=>!x.done).slice(0,1):list
  if(!visible.length){
   const empty=div(root,'panel')
   el(empty,'h3','',list.length?'Zone tasks complete!':'No zone tasks on this list')
   hint(empty,mine?'Mine includes unassigned tasks and your own.':'You can adjust weekdays in Zones.')
   btn(empty,'View zones',()=>change('Zones'),'link')
  }
  let prevZ,prevR,card
  for(const x of visible){
   const {z,r,t,done}=x
   if(z!==prevZ){const h=div(root,'section');div(h,'dot').style.background=z.color;el(h,'b','',z.name);prevZ=z}
   if(r!==prevR){
    card=div(root,'panel');const title=line(card);el(title,'h3','',r.name)
    const tasks=list.filter(x=>x.r===r)
    hint(title,tasks.filter(x=>x.done).length+' / '+tasks.length)
    prevR=r
   }
   const b=btn(card,'',()=>toggle(x),'check'+(done?' complete':''),t.name)
   b.disabled=preview||!data.write||!!(done&&!mayUndo(done));b.setAttribute('role','checkbox');b.setAttribute('aria-checked',String(!!done))
   el(b,'span','box',done?'✓':'')
   const body=el(b,'span','grow')
   el(body,'span','task',t.name)
   if(t.notes)el(body,'span','hint',t.notes)
   el(body,'span','hint',done?'Completed by '+done.by:[t.people.map(display).join(' & ')||'Anyone',t.every>1?'Every '+t.every+' weeks':''].filter(Boolean).join(' · '))
  }
  if(one&&!preview){
   const last=data.log.slice().reverse().find(e=>e.actor===actor&&list.some(x=>x.done===e))
   if(last&&mayUndo(last))btn(root,'Undo last completion',()=>completion(last.task,false),'link')
  }
 }
 function routineRow(card,r,compact=false){
  const state=data.routineStatus[r.id]
  const row=div(card,'row routine')
  const b=btn(row,'',()=>completion(r.id,!state.done),'check grow'+(state.done?' complete':''),r.name)
  const event=state.done&&state.last===localDay()&&data.log.find(e=>e.day===localDay()&&e.task===r.id)
  b.disabled=!data.write||(!state.done&&state.offDay)||(state.done&&(!event||!mayUndo(event)))
  b.setAttribute('role','checkbox')
  b.setAttribute('aria-checked',String(state.done))
  el(b,'span','box',state.done?'✓':'')
  const body=el(b,'span','grow')
  el(body,'span','task',r.name)
  const meta=[compact?frequencies[r.frequency]:null,room(r.room)?.name,r.people.map(display).join(' & ')||'Anyone']
  el(body,'span','hint',meta.filter(Boolean).join(' · '))
  if(!compact&&r.days?.length)el(body,'span','hint',names(r.days))
  if(r.notes)el(body,'span','routine-note',r.notes)
  const dates=el(body,'span','hint routine-dates')
  if(!compact){
   const last=state.last==null?'Never completed':'Last done '+dateLabel(state.last)
   dates.append(last+' · ')
  }
  el(dates,'span',!state.done&&state.dueBy===localDay()?'deadline':'',
   state.done||state.dueBy<localDay()?'Next due '+dateLabel(state.next):state.dueBy===localDay()?'Due today':'Due by '+dateLabel(state.dueBy))
  if(!compact&&data.admin)btn(row,'Edit',()=>edit('routine',r),'link','Edit '+r.name)
  return row
 }
 function outstandingRoutines(){
  const pending=(data.routines||[]).filter(r=>!data.routineStatus[r.id].offDay && !data.routineStatus[r.id].done&&(!mine||!r.people.length||r.people.includes(actor)))
  if(!pending.length)return
  const details=el(root,'details','panel routines')
  details.open=routinesOpen
  details.ontoggle=()=>{routinesOpen=details.open}
  const summary=el(details,'summary')
  el(summary,'span','','Routines')
  el(summary,'span','pending',pending.length+' remaining')
  pending.sort((a,b)=>data.routineStatus[a.id].dueBy-data.routineStatus[b.id].dueBy)
  for(const r of pending)routineRow(details,r,true)
 }
 function routines(){
  if(detail)btn(root,'‹ All routines',()=>change('Routines'),'link')
  const top=line(root)
  el(top,'h2','',frequencies[detail]||'Routines')
  if(!data.routineStatus){
   hint(root,'Update the Yuvomi Plus companion to 0.7.0 or later to use routines.')
   return
  }
  if(data.admin)btn(top,'+ Routine',()=>edit('routine'),'solid')
  if(!data.routines?.length){
   const empty=div(root,'panel compact')
   el(empty,'h3','','No routines yet')
   hint(empty,'Use routines for tasks you do once per period, like washing bedding weekly or cleaning a filter monthly.')
   if(!data.admin)hint(empty,'A household administrator can add routines.')
   return
  }
  if(detail){
   hint(root,periods[detail])
   const list=data.routines.filter(r=>r.frequency===detail)
   const card=div(root,'panel')
   for(const r of list){
    const row=routineRow(card,r)
    order(row,list,r,data.routines)
   }
   return
  }
  hint(root,'Complete each routine once per period. Unfinished routines appear on Today on eligible weekdays.')
  const card=div(root,'panel')
  for(const [key,label] of Object.entries(frequencies)){
   const list=data.routines.filter(r=>r.frequency===key)
   if(!list.length)continue
   const done=list.filter(r=>data.routineStatus[r.id].done).length
   const row=div(card,'row')
   const b=btn(row,'',()=>change('Routines',key),'open',label)
   div(b,'dot').style.background=routineColors[key]
   const body=div(b,'grow')
   el(body,'b','',label)
   hint(body,done+' of '+list.length+' complete')
  }
 }
 function history(){
  el(root,'h2','','Completion history')
  if(data.log.length>=500)hint(root,'Showing the most recent 500 completions plus all of today’s tasks.')
  if(!data.log.length)div(root,'panel','Check off a task in Today to see who completed it here.')
  let last
  for(const e of [...data.log].reverse()){
   if(e.day!==last){
    const ago=Math.floor(localDay()/7)-Math.floor(e.day/7)
    div(root,'section',days[e.day%7]+' · '+(ago===0?'This week':ago===1?'Last week':ago+' weeks ago'));last=e.day
   }
   const box=div(root,'panel compact')
   el(box,'b','',e.name);hint(box,e.room+' · '+e.by)
   if(e.day===localDay()&&mayUndo(e))btn(box,'Undo',()=>completion(e.task,false),'link')
  }
 }
 function order(p,arr,item,source=arr){
  if(!data.admin)return
  const i=arr.indexOf(item)
  for(const n of [-1,1]){
   const b=btn(p,n<0?'↑':'↓',()=>{
    // Swap the two visible neighbors in the saved plan, leaving other groups in place.
    const from=source.indexOf(item),to=source.indexOf(arr[i+n])
    source[from]=arr[i+n]
    source[to]=item
    save()
   },'small','Move '+(item.name||room(item).name)+(n<0?' up':' down'))
   b.disabled=i+n<0||i+n>=arr.length
  }
 }
 function manage(){
  const z=data.zones.find(z=>z.id===detail),r=room(detail)
  if(!detail){
   const row=line(root);el(row,'h2','','Zones');if(data.admin)btn(row,'+ Zone',()=>edit('zone'),'solid')
   const card=div(root,'panel')
   data.zones.forEach((zone,i)=>{
    const row=div(card,'row')
    const b=btn(row,'',()=>change('Zones',zone.id),'open',zone.name)
    div(b,'badge',i+1).style.background=zone.color
    const body=div(b,'grow')
    el(body,'b','',zone.name+' · '+names(zone.days))
    hint(body,zone.rooms.map(i=>room(i).name).join(', ')||'No rooms assigned')
    order(row,data.zones,zone)
   })
   if(!data.zones.length)hint(card,'Add a zone to schedule rooms.')
   const rooms=line(root)
   btn(rooms,'All rooms ('+data.rooms.length+') ›',()=>change('Zones','rooms'),'outline')
   if(data.admin)btn(rooms,'+ Room',()=>edit('room'),'tint')
   const unused=data.rooms.filter(r=>!zones(r).length)
   if(unused.length)hint(root,'Unassigned rooms · '+unused.map(r=>r.name).join(', '))
   return
  }
  const returnZone=data.zones.find(z=>z.id===back)
  if(r&&(returnZone||back==='rooms'))btn(root,'‹ '+(returnZone?.name||'All rooms'),()=>change('Zones',back),'link')
  btn(root,'‹ All zones',()=>change('Zones'),'link')
  if(r){
   const row=line(root);el(row,'h2','',r.name);if(data.admin)btn(row,'Edit room',()=>edit('room',r),'tint')
   hint(root,(zones(r).map(z=>z.name).join(', ')||'Unassigned')+' · '+names(inherited(r)))
   const card=div(root,'panel')
   if(!r.tasks.length)hint(card,'Add a task to this room.')
   for(const t of r.tasks){
    const row=div(card,'row')
    const b=data.admin?btn(row,'',()=>edit('task',t,r),'grow left',t.name):div(row,'grow left')
    el(b,'b','',t.name)
    const eligible=inherited(r).filter(d=>!t.days.length||t.days.includes(d))
    hint(b,[t.enabled?names(eligible):'Disabled',t.every>1?'Every '+t.every+' weeks':'',t.people.map(display).join(' & ')||'Anyone'].filter(Boolean).join(' · '))
    order(row,r.tasks,t)
   }
   if(data.admin)btn(root,'+ Task',()=>edit('task',null,r),'solid')
   if(data.admin)btn(root,'Duplicate room',()=>{const copy=structuredClone(r);copy.id=id();copy.name=copy.name.slice(0,155)+' copy';copy.tasks.forEach(t=>t.id=id());data.rooms.push(copy);detail=copy.id;save()},'link')
   return
  }
  const row=line(root);el(row,'h2','',z?z.name:'All rooms')
  if(z){if(data.admin)btn(row,'Edit zone',()=>edit('zone',z),'tint');hint(root,names(z.days)+(data.admin?' · Edit zone to assign existing rooms.':''))}
  else hint(root,'Select a room to manage tasks and zone assignments.')
  const card=div(root,'panel')
  const rooms=z?z.rooms.map(room):data.rooms
  if(!rooms.length)hint(card,'No rooms yet.')
  for(const r of rooms){
   const row=div(card,'row')
   const b=btn(row,'',()=>change('Zones',r.id),'grow left',r.name)
   el(b,'b','',r.name);hint(b,r.tasks.length+' tasks · '+(zones(r).map(z=>z.name).join(', ')||'Unassigned'))
   if(z)order(row,z.rooms,r.id)
   else el(row,'b','','›')
  }
  if(data.admin)btn(root,'+ Room',()=>edit('room',null,z),'solid')
 }
 function edit(kind,original,parent){
  if(reading){reading.abort();reading=null;root.setAttribute('aria-busy','false')}
  const isZone=kind==='zone',isRoom=kind==='room',isRoutine=kind==='routine'
  const item=original?structuredClone(original):{
   id:(isRoutine?'routine-':'')+id(),name:'',
   ...(isZone?{days:[],rooms:[],color:colors[data.zones.length%7]}:
    isRoom?{tasks:[]}:isRoutine?{frequency:detail||'monthly',room:'',notes:'',people:[]}:
    {days:[],enabled:true,every:1,notes:'',people:[]})
  }
  const modal=el(root,'dialog')
  modal.setAttribute('aria-label',(original?'Edit ':'New ')+kind)
  const form=el(modal,'form')
  const header=line(form)
  el(header,'h3','',(original?'Edit ':'New ')+kind)
  function close(){modal.close();modal.remove()}
  btn(header,'×',close,'small','Cancel')
  function field(label,prop){
   const l=el(form,'label','field',label),input=el(l,'input')
   input.type='text';input.maxLength=prop==='name'?160:2000;input.value=item[prop];input.required=prop==='name'
   input.oninput=()=>{item[prop]=input.value.trim();input.setCustomValidity(input.required&&!item[prop]?'Enter a name':'')}
  }
  function choices(title,options,arr,strip=false){
   el(form,'b','field',title)
   const box=div(form,strip?'strip':'choices')
   for(const [v,name] of options){
    const b=btn(box,strip?name.slice(0,3):name,()=>{
     if(arr.includes(v))arr.splice(arr.indexOf(v),1)
     else arr.push(v)
     if(strip)arr.sort()
     refresh()
    },'',name)
    function refresh(){b.className=arr.includes(v)?'solid':'outline';b.setAttribute('aria-pressed',String(arr.includes(v)))}
    refresh()
   }
  }
  field('Name','name')
  let assigned,target=parent
  if(!isRoom){
   item.days??=[]
   choices(isZone?'Assigned weekdays':'Limit to selected weekdays',days.map((d,i)=>[i,d]),item.days,true)
   if(isRoutine)hint(form,'Leave all days clear for any day. Complete once per period on a selected weekday.')
   else if(!isZone)hint(form,'Leave all days clear to inherit room days. Selected days only apply when the room is scheduled.')
  }
  if(isZone){
   const l=el(form,'label','field','Zone color')
   const color=el(l,'input');color.type='color';color.value=item.color;color.oninput=()=>item.color=color.value
   choices('Rooms',data.rooms.map(r=>[r.id,r.name]),item.rooms)
  }else if(isRoom){
   assigned=original?zones(original).map(z=>z.id):parent?[parent.id]:[]
   choices('Assign to zones',data.zones.map(z=>[z.id,z.name]),assigned)
   hint(form,'A shared room uses the same tasks and history in every zone.')
  }else{
   field('Notes (optional)','notes')
   choices('Assigned to',[...new Set([...people.map(v=>v.id),...item.people])].map(i=>[i,display(i)]),item.people)
   hint(form,'Leave everyone unselected to make this task available to anyone.')
   if(isRoutine){
    const frequency=el(form,'label','field','Frequency')
    const keys=Object.keys(frequencies)
    const labels=Object.values(frequencies)
    const info=hint(form,periods[item.frequency])
    select(frequency,labels,frequencies[item.frequency],label=>{
     item.frequency=keys[labels.indexOf(label)]
     info.textContent=periods[item.frequency]
    },'Frequency')
    const dest=el(form,'label','field','Room (optional)')
    const rooms=['No room',...data.rooms.map((r,i)=>(i+1)+' · '+r.name)]
    select(dest,rooms,rooms[data.rooms.findIndex(r=>r.id===item.room)+1],label=>{
     item.room=data.rooms[rooms.indexOf(label)-1]?.id||''
    },'Room (optional)')
    hint(form,'Room weekdays do not affect routines.')
   }else{
    const l=el(form,'label','field','Frequency')
    const opts=['Every occurrence','Every other week','Every third week','Every fourth week']
    select(l,opts,opts[item.every-1],v=>item.every=opts.indexOf(v)+1,'Frequency')
    hint(form,'Repeating weeks begin on Monday. Changing frequency starts a new cycle this week.')
    if(original){
     const dest=el(form,'label','field','Room')
     const labels=data.rooms.map((r,i)=>(i+1)+' · '+r.name)
     select(dest,labels,labels[data.rooms.indexOf(parent)],v=>target=data.rooms[labels.indexOf(v)],'Room')
    }
    const l2=el(form,'label','field','Enabled ')
    const enabled=el(l2,'input');enabled.type='checkbox';enabled.checked=item.enabled;enabled.onchange=()=>item.enabled=enabled.checked
   }
  }
  if(original&&kind==='task'){
   btn(form,'Duplicate task',()=>{
    const copy=structuredClone(original)
    copy.id=id()
    copy.name=copy.name.slice(0,155)+' copy'
    parent.tasks.push(copy)
    close()
    save()
   },'link')
  }
  const controls=line(form)
  if(original)btn(controls,'Delete',()=>{
   const prompts={
    zone:'Delete this zone? Rooms and tasks will be kept.',
    room:'Delete this room and its zone tasks? Linked routines and history will remain.',
    routine:'Delete this routine? History will remain.',
    task:'Delete this task? History will remain.'
   }
   if(!confirm(prompts[kind]))return
   if(isZone)data.zones=data.zones.filter(z=>z!==original)
   else if(isRoutine)data.routines=data.routines.filter(r=>r!==original)
   else if(isRoom){
    for(const z of data.zones)z.rooms=z.rooms.filter(i=>i!==item.id)
    for(const r of data.routines||[])if(r.room===item.id)r.room=''
    data.rooms=data.rooms.filter(r=>r!==original)
   }
   else parent.tasks=parent.tasks.filter(t=>t!==original)
   if(isRoom||isZone)detail=null
   close();save()
  },'danger')
  else btn(controls,'Cancel',close,'outline')
  el(controls,'button','solid','Save').type='submit'
  form.onsubmit=e=>{
   e.preventDefault()
   if(!item.name)return
   if(isRoom)for(const z of data.zones){
    if(assigned.includes(z.id)){if(!z.rooms.includes(item.id))z.rooms.push(item.id)}
    else z.rooms=z.rooms.filter(i=>i!==item.id)
   }
   if(original&&target===parent)Object.assign(original,item)
   else if(isRoutine){
    data.routines??=[]
    data.routines.push(item)
   }else{
    if(original)parent.tasks=parent.tasks.filter(t=>t!==original)
    const list=isZone?data.zones:isRoom?data.rooms:target.tasks
    list.push(item)
    detail=isZone||isRoom?item.id:target.id
   }
   if(isRoutine)detail=item.frequency
   close();save()
  }
  modal.oncancel=e=>{e.preventDefault();close()}
  modal.showModal()
 }
 function refresh(){
  if(!document.hidden&&root.querySelector('.nav')&&!root.querySelector('dialog'))sync()
 }
 const poll=setInterval(refresh,30000)
 function cleanup(){
  stopped=true
  clearInterval(poll)
  window.removeEventListener('focus',refresh)
  document.removeEventListener('visibilitychange',refresh)
 }
 window.addEventListener('focus',refresh)
 document.addEventListener('visibilitychange',refresh)
 context.signal?.addEventListener('abort',cleanup,{once:true})
 hint(root,'Loading household plan…')
 await sync()
 return cleanup
}
