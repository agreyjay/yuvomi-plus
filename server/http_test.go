package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func fixture(t *testing.T) *app {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if len(r.Cookies()) != 1 {
			t.Error("unrelated cookies forwarded")
		}
		cookie, err := r.Cookie("yuvomi.sid")
		if err != nil {
			w.WriteHeader(401)
			return
		}
		name := cookie.Value
		if name == "offline" {
			w.WriteHeader(500)
			return
		}
		switch r.URL.Path {
		case "/api/v1/auth/me":
			type grants struct {
				admin                    bool
				cleaning, plus, expenses string
			}
			role := map[string]grants{
				"reader":          {false, "read", "none", "none"},
				"member":          {false, "write", "write", "write"},
				"admin":           {true, "write", "write", "write"},
				"disabled":        {true, "write", "write", "write"},
				"plus-off":        {true, "write", "write", "write"},
				"cleaning-only":   {true, "write", "none", "none"},
				"plus-only":       {true, "none", "write", "none"},
				"plus-reader":     {true, "write", "read", "write"},
				"cleaning-reader": {true, "read", "write", "write"},
				"expenses-off":    {true, "write", "write", "write"},
				"expenses-only":   {true, "none", "none", "write"},
				"expenses-reader": {true, "write", "write", "read"},
				"no-expenses":     {true, "write", "write", "none"},
			}[name]
			fmt.Fprintf(w, `{"user":{"id":1,"display_name":"Alex"},"permissions":{"admin":%t,"modules":{"ext:zone-cleaning":%q,"ext:yuvomi-plus":%q,"ext:expenses":%q}}}`, role.admin, role.cleaning, role.plus, role.expenses)
		case "/api/v1/modules":
			fmt.Fprintf(w, `{"data":[{"id":"zone-cleaning","version":"0.9.0","enabled":%t,"status":"enabled"},{"id":"yuvomi-plus","version":"0.7.0","enabled":%t,"status":"enabled"},{"id":"expenses","version":"0.1.0","enabled":%t,"status":"enabled"}]}`, name != "disabled", name != "plus-off", name != "expenses-off")
		case "/api/v1/family/members":
			io.WriteString(w, `{"data":[{"id":2,"display_name":"Sam","email":"private@example.test"}]}`)
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(upstream.Close)
	return newApp(database(t, ":memory:"), "https://planner.example.test", upstream.URL, func() int { return 0 })
}

func TestAccess(t *testing.T) {
	a := fixture(t)
	get := func(name string, expected int) snapshot {
		r := httptest.NewRequest("GET", cleaningPrefix+"state", nil)
		if name != "" {
			r.Header.Set("Cookie", "other=test; yuvomi.sid="+name)
		}
		w := httptest.NewRecorder()
		a.ServeHTTP(w, r)
		if w.Code != expected || strings.Contains(w.Body.String(), "private@example") {
			t.Fatal(name, w.Code)
		}
		var state snapshot
		if expected == 200 {
			if err := json.Unmarshal(w.Body.Bytes(), &state); err != nil {
				t.Fatal(err)
			}
			c := w.Result().Cookies()[0]
			if !c.HttpOnly || !c.Secure || c.Value != state.CSRF || c.Name != csrfCookie {
				t.Fatal("csrf cookie")
			}
		}
		return state
	}
	get("", 401)
	get("blocked", 403)
	get("disabled", 403)
	get("offline", 503)
	get("plus-off", 200)
	get("cleaning-only", 200)
	get("plus-only", 403)
	for _, name := range []string{"reader", "member", "admin", "plus-off", "cleaning-only"} {
		a = fixture(t)
		state := get(name, 200)
		post := func(action, origin, token, csrf string, input any, expected int) {
			body, _ := json.Marshal(input)
			r := httptest.NewRequest("POST", cleaningPrefix+action, bytes.NewReader(body))
			r.Header.Set("Cookie", "yuvomi.sid="+name+"; "+csrfCookie+"="+token)
			r.Header.Set("X-Plus-CSRF", csrf)
			r.Header.Set("Origin", origin)
			r.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			a.ServeHTTP(w, r)
			if w.Code != expected {
				t.Fatalf("%s %s got %d want %d", name, action, w.Code, expected)
			}
		}
		token := state.CSRF
		input := map[string]any{"day": 0, "revision": state.Revision, "task": state.Due[0][0].Task, "complete": true}
		post("completion", "https://unrelated.example", token, token, input, 403)
		post("completion", a.origin, "bad", token, input, 403)
		post("completion", a.origin, token, "bad", input, 403)
		if name == "reader" {
			post("completion", a.origin, token, token, input, 403)
			continue
		}
		spoofed := maps.Clone(input)
		spoofed["actor"] = 999
		post("completion", a.origin, token, token, spoofed, 400)
		post("completion", a.origin, token, token, input, 200)
		if get(name, 200).Log[0].Actor != 1 {
			t.Fatal("spoofed actor")
		}
		edit := map[string]any{"day": 0, "revision": state.Revision, "zones": state.Zones, "rooms": state.Rooms}
		if name == "member" {
			post("plan", a.origin, token, token, edit, 403)
		} else {
			post("plan", a.origin, token, token, edit, 200)
		}
	}
}

func TestSessionCache(t *testing.T) {
	a := fixture(t)
	calls := map[string]int{}
	a.client.Transport = manifestTransport(func(r *http.Request) (*http.Response, error) {
		calls[strings.TrimPrefix(r.URL.Path, "/api/v1/")]++
		return http.DefaultTransport.RoundTrip(r)
	})
	get := func(user, path string, want int) {
		t.Helper()
		r := httptest.NewRequest("GET", path, nil)
		r.Header.Set("Cookie", "yuvomi.sid="+user)
		w := httptest.NewRecorder()
		a.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s got %d want %d", user, path, w.Code, want)
		}
	}
	check := func(me, modules, members int) {
		t.Helper()
		if calls["auth/me"] != me || calls["modules"] != modules || calls["family/members"] != members {
			t.Fatal(calls)
		}
	}
	// One session shares its answers across features.
	for range 3 {
		get("admin", cleaningPrefix+"state", 200)
		get("admin", expensePrefix+"state", 200)
	}
	check(1, 1, 1)
	// Another session never receives them, and access is still decided per feature.
	get("cleaning-only", cleaningPrefix+"state", 200)
	check(2, 2, 2)
	get("cleaning-only", expensePrefix+"state", 403)
	check(2, 2, 2)
	// Failures aren't kept.
	get("offline", cleaningPrefix+"state", 503)
	get("offline", cleaningPrefix+"state", 503)
	check(4, 2, 2)
	// Expired answers are asked for again and removed.
	for key, old := range a.answers {
		if left := time.Until(old.expires); left > sessionCache || strings.Contains(key, "admin") {
			t.Fatal(key, left)
		}
		a.answers[key] = answer{old.body, time.Now()}
	}
	get("admin", expensePrefix+"state", 200)
	check(5, 3, 2)
	if len(a.answers) != 2 {
		t.Fatal("kept expired answers", len(a.answers))
	}
}

// Chrome treats localhost as a trustworthy origin for Secure cookies.
func TestModuleBrowser(t *testing.T) {
	chrome, err := exec.LookPath("google-chrome")
	if err != nil {
		t.Skip("Chrome unavailable")
	}
	for _, size := range []string{"780,1688", "802,900", "1280,900"} {
		a := fixture(t)
		mockManifests(a, `{"id":"zone-cleaning","version":"0.10.0"}`)
		mux := http.NewServeMux()
		mux.Handle(apiRoot, a)
		mux.HandleFunc("/tick", func(http.ResponseWriter, *http.Request) { time.Sleep(10 * time.Millisecond) })
		// Give a changed backup a matching checksum.
		mux.HandleFunc("/seal", func(w http.ResponseWriter, r *http.Request) {
			data, _ := io.ReadAll(r.Body)
			json.NewEncoder(w).Encode(archive{data, checksum(data)})
		})
		mux.Handle("/assets/", http.StripPrefix("/assets/", http.FileServer(http.Dir("../modules"))))
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			http.SetCookie(w, &http.Cookie{Name: "yuvomi.sid", Value: "admin", Path: "/"})
			w.Header().Set("Content-Type", "text/html")
			io.WriteString(w, `<!doctype html><meta charset="utf-8"><meta name="viewport" content="width=device-width"><link rel="stylesheet" href="/assets/zone-cleaning/style.css">
<link rel="stylesheet" href="/assets/expenses/style.css"><style>
 /* Model Yuvomi's column flex shell, sidebar, page measure and body gutters. */
 body{margin:0}
 main.app-page{display:flex;flex-direction:column;--page-measure:760px}
 @media(min-width:760px){main.app-page{margin-left:222px}}
 .app-page__body{display:flex;flex-direction:column;padding-inline:16px}
 .page-measure{box-sizing:border-box;width:100%;max-width:var(--page-measure)}
</style>
<main class="app-page app-page--reading"></main><aside></aside>
<script type="module">
import { render } from '/assets/zone-cleaning/index.js'
import { monthNumber, next, due, schedule } from '/assets/expenses/schedule.js'
import { render as expenses } from '/assets/expenses/index.js'
import { render as adminEntry } from '/assets/yuvomi-plus/index.js'
import { render as settings } from '/assets/yuvomi-plus/settings.js'
import { renderWidget } from '/assets/zone-cleaning/widget.js'
const root=document.querySelector('main')
const realFetch=window.fetch
const click = name => {
 const button=root.querySelector('button[aria-label="'+name+'"]')
 if(!button||button.disabled)throw Error('Cannot activate '+name)
 button.click()
}
try {
 const cleanup=await render(root)
 const check=condition=>{if(!condition)throw Error("check failed")}
 function checkLayout(){
  const panel=root.querySelector('.zp')
  const expected=Math.min(760,root.clientWidth-32)
  check(Math.abs(panel.getBoundingClientRect().width-expected)<1)
  check(panel.scrollWidth<=panel.clientWidth && root.scrollWidth<=root.clientWidth)
  const heading=panel.querySelector('h1')
  check(heading.offsetHeight<2*parseFloat(getComputedStyle(heading).lineHeight))
 }
 checkLayout()
 click("One Thing")
 check(root.querySelectorAll('[role=checkbox]').length===1)
 const button=root.querySelector('[role=checkbox]')
 button.click()
 async function wait(){
  for(let i=0;i<200 && root.querySelector('.zp').inert;i++)await new Promise(r=>setTimeout(r,20))
  check(!root.querySelector('.zp').inert)
 }
 await wait()
 let destination
 await renderWidget(document.querySelector('aside'),{app:{navigate:path=>{destination=path}}})
 const tile=document.querySelector('aside')
 tile.style.cssText='display:flex;flex-direction:column;width:414px;height:284px'
 const widget=tile.querySelector('button')
 check(widget.offsetHeight===284 && widget.scrollWidth<=414)
 check(widget.querySelector('.zcw-task').textContent && widget.querySelector('.zcw-room').textContent)
 check(Math.abs(parseFloat(widget.querySelector('.zcw-fill').style.width)-100/6)<0.01)
 widget.click()
 check(destination==='/m/zone-cleaning')
 check(document.querySelector('aside').innerText.includes('1 / 6'))
 click("History")
 click("Undo")
 await wait()
 click('Zones')
 checkLayout()
 click('Zone 2')
 click('Edit zone')
 click('Kitchen')
 root.querySelector('form').requestSubmit()
 await wait()
 click('Kitchen')
 click('Clean the microwave')
 click('Tuesday')
 click('Sam')
 root.querySelector('form').requestSubmit()
 await wait()
 click('Today')
 click('One Thing')
 click('Preview week')
 checkLayout()
 click('Tuesday')
 check(root.querySelector('[role=checkbox]').disabled)
 check(root.innerText.includes('Clean the microwave'))
 click('Routines')
 check(root.innerText.includes('No routines yet'))
 click('+ Routine')
 const setValue=(selector,value)=>{
   const field=root.querySelector('dialog '+selector)
   field.value=value
   field.dispatchEvent(new Event(field.tagName==='SELECT'?'change':'input'))
 }
 setValue('input[type=text]','Clean filter')
 const frequency='select[aria-label=Frequency]'
 const options=Array.from(root.querySelector('dialog '+frequency).options,o=>o.text)
 check(options.join(',')==='Weekly,Biweekly,Monthly,Quarterly,Semiannual,Annual')
 setValue(frequency,String(options.indexOf('Biweekly')))
 check(root.innerText.includes('Once every two weeks'))
 setValue('select[aria-label="Room (optional)"]','1')
 click('Sam')
 root.querySelector('form').requestSubmit()
 await wait()
 checkLayout()
 check(root.innerText.includes('Biweekly') && root.innerText.includes('Kitchen · Sam'))
 click('Today')
 check(!root.querySelector('details').open)
 root.querySelector('summary').click()
 check(root.innerText.includes('Clean filter') && root.innerText.includes('Biweekly'))
 click('Mine')
 check(!root.querySelector('details'))
 click('Everyone')
 root.querySelector('details').open=true
 click('Clean filter')
 await wait()
 check(!root.querySelector('details'))
 click('Routines')
 click('Biweekly')
 check(root.innerText.includes('Next due'))
 check(root.querySelector('[role=checkbox]').getAttribute('aria-checked')==='true')
 click('History')
 check(root.innerText.includes('Routine · Kitchen'))
 click('Undo')
 await wait()
 click('Routines')
 click('Biweekly')
 check(root.querySelector('.routine-dates').textContent.startsWith('Never completed · Due by '))
 click('Edit Clean filter')
 check(root.querySelector('dialog '+frequency).selectedOptions[0].text==='Biweekly')
 setValue(frequency,String(options.indexOf('Quarterly')))
 setValue('input[type=text]','Clean vent')
 root.querySelector('form').requestSubmit()
 await wait()
 check(root.innerText.includes('Quarterly'))
 click('Clean vent')
 await wait()
 check(root.querySelector('.routine-dates').textContent.includes(' · Next due '))
 async function addRoutine(name,period){
   click('+ Routine')
   setValue('input[type=text]',name)
   if(period)setValue(frequency,String(options.indexOf(period)))
   else check(root.querySelector('dialog '+frequency).selectedOptions[0].text==='Quarterly')
   root.querySelector('form').requestSubmit()
   await wait()
 }
 await addRoutine('Wash towels','Weekly')
 click('‹ All routines')
 const groups=()=>Array.from(root.querySelectorAll('.open b'),e=>e.textContent).join(',')
 check(groups()==='Weekly,Quarterly' && !root.querySelector('.small,[role=checkbox]'))
 checkLayout()
 click('Quarterly')
 await addRoutine('Dust blinds')
 click('Edit Dust blinds')
 click('Tuesday')
 root.querySelector('form').requestSubmit()
 await wait()
 check(root.querySelector('[aria-label="Dust blinds"]').disabled)
 click('Today')
 check(!root.querySelector('[aria-label="Dust blinds"]') && root.querySelector('[aria-label="Wash towels"]'))
 await renderWidget(document.querySelector('aside'),{app:{}})
 check(tile.querySelector('.zcw-footer').textContent==='1 routine remaining')
 tile.style.width='220px'
 check(tile.scrollWidth<=220 && tile.scrollHeight<=284)
 click('Routines')
 click('Quarterly')
 const tasks=()=>Array.from(root.querySelectorAll('.routine .task'),e=>e.textContent).join(',')
 check(tasks()==='Clean vent,Dust blinds')
 check(root.querySelector('[aria-label="Move Clean vent up"]').disabled)
 check(root.querySelector('[aria-label="Move Dust blinds down"]').disabled)
 click('Move Dust blinds up')
 await wait()
 check(tasks()==='Dust blinds,Clean vent')
 checkLayout()
 click('Move Dust blinds down')
 await wait()
 check(tasks()==='Clean vent,Dust blinds')
 click('Move Clean vent down')
 await wait()
 check(tasks()==='Dust blinds,Clean vent')
 cleanup()
 const sheet=document.createElement('section')
 root.replaceChildren(sheet)
 adminEntry(sheet)
 check(!sheet.querySelector('input,button'))
 sheet.replaceChildren()
 settings(sheet,{section:'mine'})
 check(!sheet.childElementCount)
 const leave=settings(sheet,{section:'household'})
 const css=sheet.querySelector('link[rel=stylesheet]')
 if(!css.sheet)await new Promise((resolve,reject)=>{
   css.onload=resolve
   css.onerror=()=>reject(Error('Missing settings stylesheet'))
 })
 const [save,restore]=sheet.querySelectorAll('button')
 const input=sheet.querySelector('input')
 const message=sheet.querySelector('[role=status]')
 check(restore.disabled && sheet.scrollWidth<=sheet.clientWidth)
 const updates=sheet.querySelector('.yp-updates')
 const runCheck=updates.querySelector('button')
 check(!updates.querySelector('.yp-module'))
 runCheck.click()
 for(let i=0;i<200 && runCheck.disabled;i++)await new Promise(r=>setTimeout(r,10))
 const rows=updates.querySelectorAll('.yp-module')
 check(rows.length===3 && rows[1].textContent.includes('Expenses') && rows[0].textContent.includes('Current'))
 check(rows[2].textContent.includes('Zone Cleaning') && rows[2].textContent.includes('Update available') && rows[2].textContent.includes('0.10.0'))
 check(sheet.scrollWidth<=sheet.clientWidth)
 let copied
 Object.defineProperty(navigator,'clipboard',{configurable:true,value:{writeText:async value=>{copied=value}}})
 await rows[2].querySelector('button').onclick()
 check(copied==='https://github.com/agreyjay/yuvomi-plus/tree/main/modules/zone-cleaning')
 navigator.clipboard.writeText=async()=>{throw Error('blocked')}
 await rows[0].querySelector('button').onclick()
 check(updates.querySelector('input').value==='https://github.com/agreyjay/yuvomi-plus/tree/main/modules/yuvomi-plus')
 delete navigator.clipboard
 check(save.offsetHeight>=44 && getComputedStyle(save).display==='flex')
 input.focus()
 check(document.activeElement===input)
 function choose(file){
   const transfer=new DataTransfer()
   transfer.items.add(file)
   input.files=transfer.files
   input.dispatchEvent(new Event('change'))
 }
 choose(new File(['test'],'wrong.txt'))
 check(restore.disabled && message.textContent.includes('JSON'))
 choose(new File([],'empty.json'))
 check(restore.disabled && message.textContent.includes('empty'))
 let blob
 HTMLAnchorElement.prototype.click=function(){blob=fetch(this.href).then(r=>r.blob())}
 async function finish(){
   // Timers run on Chrome's virtual clock, which can outrun reading a file.
   for(let i=0;i<300 && save.disabled;i++)await realFetch('/tick')
   check(!save.disabled)
 }
 save.click()
 await finish()
 check(blob && message.textContent.includes('Download started') && message.textContent.includes('Zone Cleaning and Expenses'))
 const filename='household-'.repeat(12)+'test.json'
 choose(new File([await blob],filename))
 check(!restore.disabled && sheet.textContent.includes(filename))
 check(sheet.scrollWidth<=sheet.clientWidth)
 window.confirm=()=>false
 restore.click()
 await finish()
 check(message.textContent.includes('cancelled'))
 window.confirm=()=>true
 restore.click()
 await finish()
 check(message.textContent.includes('restored') && restore.disabled)
 check(!input.files.length && !sheet.textContent.includes(filename))
 // A file with one feature, made at the household's earlier address.
 async function reseal(change){
   const {data}=await (await realFetch('/api/extensions/yuvomi-plus/backup')).json()
   change(data)
   const sealed=await realFetch('/seal',{method:'POST',body:JSON.stringify(data)})
   return new File([await sealed.text()],'moved.json')
 }
 let question
 window.confirm=text=>{question=text;return true}
 choose(await reseal(data=>{data.origin='https://old.example.test';delete data.features.expenses}))
 restore.click()
 await finish()
 check(message.textContent.includes('restored'))
 check(question.includes('Replace all Zone Cleaning data') && question.includes('not in this file: Expenses.') && question.includes('https://old.example.test'))
 // Expenses turns read-only for this administrator.
 const expensesFile=await reseal(data=>{delete data.features['zone-cleaning']})
 const fullFile=await reseal(()=>{})
 window.fetch=async(...args)=>{
  const response=await realFetch(...args)
  const headers=new Headers(response.headers)
  headers.set('X-Plus-Features','zone-cleaning')
  return new Response(null,{status:response.status,headers})
 }
 question=''
 choose(expensesFile)
 restore.click()
 await finish()
 check(!question && message.textContent.includes('This backup contains Expenses'))
 window.confirm=text=>{question=text;return false}
 choose(fullFile)
 restore.click()
 await finish()
 check(question.includes('read-only for you: Expenses.') && !question.includes('earlier address'))
 window.fetch=realFetch
 window.confirm=()=>true
 leave()
 check(!sheet.childElementCount)
 const finishPage=await render(root)
 click('Routines')
 check(groups()==='Weekly,Quarterly')
 click('Quarterly')
 check(tasks()==='Dust blinds,Clean vent')
 check(root.innerText.includes('Clean vent') && root.innerText.includes('Next due'))
 click('Edit Clean vent')
 click('Delete')
 await wait()
 check(tasks()==='Dust blinds')
 click('Edit Dust blinds')
 check(root.querySelector('dialog [aria-label="Tuesday"]').getAttribute('aria-pressed')==='true')
 click('Tuesday')
 root.querySelector('form').requestSubmit()
 await wait()
 check(!root.querySelector('[aria-label="Dust blinds"]').disabled)
 click('Edit Dust blinds')
 click('Delete')
 await wait()
 check(groups()==='Weekly')
 click('Weekly')
 check(tasks()==='Wash towels')
 click('Edit Wash towels')
 click('Delete')
 await wait()
 check(root.innerText.includes('No routines yet'))
 click('History')
 check(root.innerText.includes('Clean vent'))
 finishPage()
 // Pretend the companion is older, then newer, than both modules.
 let served
 window.fetch=async(...args)=>{
  const response=await realFetch(...args)
  if(!String(args[0]).endsWith('/state'))return response
  const state=await response.json()
  state.contract=served
  return new Response(JSON.stringify(state))
 }
 for(const [value,advice] of [[undefined,'Update the Yuvomi Plus companion'],[2,'module in Settings']]){
  served=value
  const leaveCleaning=await render(root)
  check(root.innerText.includes('Changes are paused') && root.innerText.includes(advice))
  const boxes=Array.from(root.querySelectorAll('[role=checkbox]'))
  check(boxes.length && boxes.every(b=>b.disabled))
  checkLayout()
  click('Zones')
  check(!root.innerText.includes('+ Zone'))
  leaveCleaning()
  const leave=await expenses(root)
  check(root.innerText.includes('Changes are paused') && root.innerText.includes(advice))
  check(!root.innerText.includes('+ Expense') && root.scrollWidth<=root.clientWidth)
  leave()
 }
 window.fetch=realFetch
 const leap=monthNumber('2028-02')
 const sample={start:'2027-12',day:31,period:2}
 check(due(sample,leap).toISOString().startsWith('2028-02-29'))
 check(due(sample,leap+12).toISOString().startsWith('2029-02-28'))
 for(const period of [1,2,3,12]){
  const row={...sample,period}
  const start=monthNumber(row.start)
  check(next(row,start-1)===start && next(row,start+1)===start+period)
  for(let n=-1;n<=24;n++) check(schedule([row],start+n).length===(n>=0&&n%period===0?1:0))
 }
 const leaveExpenses=await expenses(root)
 const exp=root.querySelector('.yp-exp')
 const expClick=label=>{
  const btn=Array.from(exp.querySelectorAll('button')).find(b=>(b.getAttribute('aria-label')||b.textContent)===label)
  if(!btn||btn.disabled)throw Error('Missing '+label)
  btn.click()
 }
 const saved=async()=>{
  for(let i=0;i<200&&exp.hasAttribute('aria-busy');i++)await new Promise(r=>setTimeout(r,10))
  if(exp.querySelector('.notice:not(:empty)'))throw Error(exp.innerText)
  check(exp.scrollWidth<=exp.clientWidth && root.scrollWidth<=root.clientWidth)
 }
 const submitExpense=async()=>{
  exp.querySelector('dialog:last-of-type form').requestSubmit()
  await saved()
 }
 check(exp.querySelector('.money').textContent==='$0.00')
 expClick('Bills')
 expClick('+ Bill')
 const fields=exp.querySelectorAll('input')
 fields[0].value='Example <Water>'
 fields[1].value='39.95'
 expClick('+ Add category')
 exp.querySelector('dialog:last-of-type input').value='Household'
 await submitExpense()
 check(fields[0].value==='Example <Water>')
 check(exp.querySelectorAll('select')[1].selectedOptions[0].text==='Household')
 await submitExpense()
 check(exp.querySelector('.name b').textContent==='Example <Water>')
 expClick('Subscriptions')
 expClick('+ Subscription')
 exp.querySelectorAll('input')[0].value='Books'
 exp.querySelectorAll('input')[1].value='5.10'
 exp.querySelectorAll('select')[2].value='3'
 await submitExpense()
 expClick('Overview')
 check(exp.querySelector('.money').textContent==='$45.05')
 expClick('Next month')
 check(exp.querySelector('.money').textContent==='$39.95')
 expClick('Back to this month')
 expClick('Categories')
 const categoryNames=()=>Array.from(exp.querySelectorAll('.catrow strong'),el=>el.textContent)
 check(categoryNames()[0]==='Entertainment')
 expClick('Edit Household')
 check(exp.querySelectorAll('.icon-list button').length===20)
 expClick('Water')
 const water=exp.querySelector('.icon-list [aria-pressed=true] path').getAttribute('d')
 exp.querySelector('dialog input').value='Aqua'
 await submitExpense()
 check(categoryNames()[0]==='Aqua')
 expClick('Bills')
 check(exp.querySelector('.entry .ico path').getAttribute('d')===water && exp.innerText.includes('Aqua'))
 expClick('Categories')
 expClick('Remove Aqua')
 exp.querySelector('dialog select').value='category-utilities'
 await submitExpense()
 expClick('Bills')
 check(exp.innerText.includes('Utilities'))
 exp.querySelector('.entry').click()
 exp.querySelectorAll('input')[1].value='40.00'
 await submitExpense()
 expClick('Overview')
 check(exp.querySelector('.money').textContent==='$45.10')
 expClick('Subscriptions')
 exp.querySelector('.entry').click()
 expClick('Delete')
 await saved()
 check(!exp.querySelector('.entry'))
 for(const type of ['Bill','Subscription']){
  expClick(type+'s')
  for(const company of ['Zeta','Alpha']){
   expClick('+ '+type)
   exp.querySelectorAll('input')[0].value=company
   exp.querySelectorAll('input')[1].value='1.00'
   await submitExpense()
  }
  check(exp.querySelector('.name b').textContent==='Alpha')
 }
 leaveExpenses()
 check(!root.childElementCount)
 document.body.dataset.result='passed'
} catch(e){document.body.dataset.result=String(e)+' '+e.stack}
</script>`)
		})
		srv := httptest.NewUnstartedServer(mux)
		a.origin = "http://" + srv.Listener.Addr().String()
		srv.Start()
		defer srv.Close()

		scale := "1"
		if size == "780,1688" {
			scale = "2"
		}
		out, err := exec.Command(chrome, "--force-device-scale-factor="+scale, "--headless", "--disable-gpu", "--disable-background-networking", "--user-data-dir="+t.TempDir(), "--window-size="+size, "--virtual-time-budget=8500", "--dump-dom", srv.URL).Output()
		if err != nil || !bytes.Contains(out, []byte(`data-result="passed"`)) {
			t.Fatalf("browser %s %v %.1200s", size, err, out)
		}
	}
}
