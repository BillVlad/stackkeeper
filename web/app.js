'use strict'
const $ = id => document.getElementById(id)
const readOnly=document.querySelector('meta[name=readonly]').content==='true'
const csrf = document.querySelector('meta[name=csrf]').content
let view = 'stacks', busy = false, generation = 0
function add(parent, tag, text, cls = '') {
  const el = document.createElement(tag)
  el.textContent = text ?? ''
  el.className = cls
  parent.append(el)
  return el
}
async function request(path, data) {
  const response = await fetch(path, data ? {method:'POST', body:new URLSearchParams({...data, csrf})} : {})
  if ([401,403].includes(response.status)) {
    if ($('editor').open || $('creator').open) throw Error(t('Session expired. Copy your edits before signing in again.'))
    location.replace('/login')
  }
  if (!response.ok) throw Error(t((await response.text()).trim()))
  return response
}
function table(parent, headers, rows) {
  const grid = add(add(parent,'div','','scroll'),'table')
  const head = grid.createTHead().insertRow()
  headers.forEach(h => add(head,'th',t(h)))
  const body = grid.createTBody()
  for (const row of rows) {
    const tr = body.insertRow()
    for (const [index,item] of row.entries()) {
      const td = tr.insertCell()
      if (item instanceof Node) td.append(item)
      else if (item && ['State','Health'].includes(headers[index])) add(td,'span',t(item[0].toUpperCase()+item.slice(1)),item)
      else if (headers[index]==='Type') td.textContent = t(item)
      else td.textContent = item || (item === 0 ? '0' : '—')
    }
  }
}
function message(parent, result) {
  if (result.Code || result.Error || result.Output)
    add(parent,'pre',t('Exit')+' '+result.Code+'\n'+result.Error+result.Output)
}
const reports = new Map()
async function checkUpdates(name='',force=false) {
  if (busy) return
  busy=true
  $('error').textContent=''
  $('notice').textContent=t('Checking images…')
  try {
    const data=await (await request('/api/check',{name,force})).json()
    for(const [key,value] of Object.entries(data)) reports.set(key,value)
  } catch(e) { $('error').textContent=e.message }
  finally { busy=false; $('notice').textContent=''; if(view==='stacks') renderStacks() }
}
$('check').onclick=()=>checkUpdates()
$('force').onclick=()=>checkUpdates('',true)
$('outdated').onclick=()=>run('outdated')
let stacksData = []
function matchStack(item,state,health,query='') {
  const rows = item.Containers || []
  const named = [item.Name,item.Project].some(name => (name||'').toLowerCase().includes(query))
  const error = item.Status.Code !== 0 || !item.Project || !item.Containers
  if (state==='error') return named && error && !health
  if (!rows.length) return named && !health && (!state || (!error && state==='no containers'))
  return rows.some(c => (named || (c.Name||'').toLowerCase().includes(query)) &&
    (!state || c.State.toLowerCase()===state) &&
    (!health || (c.Health || 'no check').toLowerCase()===health))
}
const search = $('search')
search.placeholder = t('Stack or container name')
search.setAttribute('aria-label',search.placeholder)
search.oninput = renderStacks
function renderStacks() {
  const state = $('state').value.toLowerCase(), health = $('health').value.toLowerCase()
  const query = search.value.trim().toLowerCase()
  const items = stacksData.filter(x => matchStack(x,state,health,query))
  $('content').replaceChildren()
  $('count').textContent = russian ? 'Стеков показано '+items.length+' из '+stacksData.length : items.length+' of '+stacksData.length+' stacks'
  const filtered = !!(state || health || query)
  $('reset').disabled = !filtered
  if (!items.length) add($('content'),'section',t(stacksData.length ? 'No stacks match these filters.' : 'No Compose files found in first-level stack directories.'))
  $('outdated').disabled = $('all').disabled = busy || filtered || !items.some(x => !x.Self && !x.Skip)
  $('all').title = filtered ? t('Reset filters to update all stacks') : ''
  for (const item of items) {
    const card = add($('content'),'section')
    const row = add(card,'div','','row')
    const info = add(row,'div','','info')
    const h = add(info,'h2',item.Name)
    if(item.Skip) add(h,'small',t('Pinned · skipped in bulk'))
    if (item.Self) add(h,'small',t('Self · protected'))
    add(info,'code',item.Path)
    const report=reports.get(item.Name)
    if(report) {
      add(h,'small',t(report.State))
      for(const [service,v] of Object.entries(report.Services)) add(info,'small',service+' · '+t(v.State)+(v.Detail?' · '+t(v.Detail):''))
    }
    const check=add(row,'button',t('Check updates'),'action')
    check.onclick=()=>checkUpdates(item.Name)
    if(report) add(row,'button',t('Force refresh'),'action').onclick=()=>checkUpdates(item.Name,true)
    if (!item.Self) {
      const tools = add(card,'div','','controls')
      for (const action of ['start','stop','restart']) {
        const label = t(action[0].toUpperCase()+action.slice(1))
        const button = add(tools,'button',label,'action '+action)
        button.disabled = busy || !item.Project || (action!=='start' && !item.Containers?.length)
        button.onclick = () => {
          if (action==='start' || confirm(label+' '+item.Name+'?')) run(action,item.Name)
        }
      }
      for(const [action,label] of [['apply','Apply'],['dry','Dry run']]){
        const b=add(tools,'button',t(label),'action')
        b.disabled=busy||!item.Project
        b.onclick=()=>run(action,item.Name)
      }
      const edit = add(tools,'button',t('Edit Compose'),'action edit')
      edit.disabled = busy
      edit.onclick = () => openEditor(item)
      const b = add(tools,'button',t('Update'),'action primary')
      b.disabled = busy || !item.Project
      b.onclick = () => run('update',item.Name)
      const remove = add(tools,'button',t('Remove'),'action stop')
      remove.hidden=readOnly
      remove.disabled = busy || !item.Project
      remove.onclick = () => confirmRemoval(item)
    }
    if(item.Project) add(row,'button',t('Stack logs')).onclick=()=>showLogs(item.Name,{Name:item.Name,ID:''})
    message(card,item.Status)
    if (item.Containers?.length) table(card,['Service','Container','Image','State','Health',''],item.Containers.map(c=>{
      const button = document.createElement('button')
      button.textContent = t('Logs')
      button.disabled = !c.ID
      button.onclick = () => showLogs(item.Name,c)
      const links=document.createElement('div')
      links.className='controls'
      links.append(button)
      for(const port of new Set((c.Publishers||[]).filter(p=>p.Protocol==='tcp'&&p.PublishedPort>0&&p.PublishedPort<=65535).map(p=>p.PublishedPort))){
        const a=add(links,'a',String(port))
        a.href='http://'+location.hostname+':'+port
        a.target='_blank'
        a.rel='noopener noreferrer'
      }
      if(!item.Self&&c.Service) for(const [action,label] of [['restart','Restart'],['stop','Stop'],['update','Update']]){
        const b=add(links,'button',t(label),'action')
        b.disabled=busy
        b.onclick=()=>{if(confirm(t(label)+' '+item.Name+' / '+c.Service+'?'))run(action,item.Name,null,c.Service)}
      }
      return [c.Service,c.Name,c.Image,c.State,c.Health,links]
    }))
    else if (!item.Status.Code && item.Project) add(card,'p',t('No containers'))
  }
}
$('state').onchange = $('health').onchange = renderStacks
$('reset').onclick = () => {
  search.value = $('state').value = $('health').value = ''
  renderStacks()
}
const removal = $('removeStack'), removeForm = $('removeForm')
removal.oncancel = e => { if (busy) e.preventDefault() }
removal.onclose = () => removeForm.reset()
$('cancelRemove').onclick = () => removal.close()
function confirmRemoval(item) {
  removeForm.reset()
  $('removeTransport').hidden = location.protocol==='https:'
  $('removeName').textContent = item.Name+' · '+item.Project
  $('removePath').textContent = item.Path
  $('removeError').textContent = ''
  removeForm.onsubmit = e => {
    e.preventDefault()
    if (busy) return
    const password = $('removePassword').value
    $('removePassword').value = ''
    $('removeError').textContent = t('Preparing…')
    run('remove',item.Name,{name:item.Name,project:item.Project,path:item.Path,password})
  }
  removal.showModal()
}
const editor = $('editor'), yaml = $('yaml')
let hiddenDirty=false
let original = '', saving = false
function dirty() { return editor.open && (yaml.readOnly ? hiddenDirty : yaml.value !== original) }
function dismiss() {
  if (!saving && (!dirty() || confirm(t('Discard unsaved changes?')))) editor.close()
}
editor.oncancel = e => { e.preventDefault(); dismiss() }
$('cancel').onclick = dismiss
window.onbeforeunload = e => { if (dirty() || newDraft()) { e.preventDefault(); e.returnValue = true } }
const creator = $('creator'), createForm = $('createForm')
const createFields = [$('stackName'),$('composeText'),$('envText')]
function newDraft() { return creator.open && (createFields.some(field=>field.value)||$('dockerRun').value) }
$('newStack').onclick = () => {
  if (busy) return
  $('createError').textContent = ''
  $('transport').hidden = location.protocol==='https:'
  creator.showModal()
}
creator.oncancel = e => {
  e.preventDefault()
  if (!busy && (!newDraft() || confirm(t('Discard unsaved changes?')))) {
    createForm.reset()
    creator.close()
  }
}
$('discard').onclick = () => creator.dispatchEvent(new Event('cancel',{cancelable:true}))
createForm.onsubmit = e => {
  e.preventDefault()
  if (busy) return
  const [name,text,env] = createFields.map(field=>field.value)
  $('createError').textContent = t('Validating…')
  run('create',name,{name,text,env,start:e.submitter?.value==='start'})
}
yaml.oninput = () => { $('save').disabled = !dirty() }
yaml.onkeydown = e => {
  if (e.key==='Tab' && !e.shiftKey && !yaml.readOnly) {
    e.preventDefault()
    yaml.setRangeText('  ',yaml.selectionStart,yaml.selectionEnd,'end')
    yaml.oninput()
  }
}
editor.onclose=()=>{yaml.value=original=''; $('reveal').onclick=$('save').onclick=null}
async function openEditor(item,env=false) {
  if(saving || (dirty()&&!confirm(t('Discard unsaved changes?')))) return
  $('envTab').onclick=()=>openEditor(item,true)
  $('baseTab').onclick=()=>openEditor(item,false)
  $('envTab').disabled=env
  $('baseTab').disabled=!env
  $('reveal').hidden=true
  $('preview').onclick=()=>{
    if(dirty()) { $('validation').textContent=t('Save changes first'); return }
    if(!saving&&confirm(t('Preview uses saved files and may reveal secrets.'))){editor.close();run('preview',item.Name)}
  }
  $('error').textContent = ''
  hiddenDirty=false
  $('filename').textContent = item.Path
  $('validation').textContent = t('Reading file…')
  yaml.value = original = ''
  yaml.readOnly = $('save').disabled = true
  if(!editor.open) editor.showModal()
  const seq = ++editorSeq
  try {
    const file = await (await request('/api/compose?name='+encodeURIComponent(item.Name)+(env?"&file=env":""))).json()
    if (!editor.open || seq!==editorSeq) return
    $('filename').textContent = file.path
    original=file.text.replace(/\r\n?/g,'\n')
    $('save').hidden=readOnly
    let masked=env, draft=original
    const display=()=>{
      hiddenDirty=masked&&draft!==original
      yaml.readOnly=masked||readOnly
      yaml.value=masked?'••••••••':draft
      $('reveal').textContent=t(masked?'Reveal':'Mask')
      $('save').disabled=masked||!dirty()
    }
    $('reveal').hidden=!env
    $('reveal').onclick=()=>{
      if(saving)return
      if(!masked) draft=yaml.value
      masked=!masked
      display()
    }
    display()
    $('validation').textContent = ''
    yaml.focus()
    $('save').onclick = async () => {
      if (saving || !dirty()) return
      saving = yaml.readOnly = $('save').disabled = $('cancel').disabled = true
      $('validation').textContent = t('Validating…')
      try {
        await request('/api/compose',{name:item.Name,file:env?'env':'compose',version:file.version,text:yaml.value})
        editor.close()
        reports.delete(item.Name)
        load()
        $('notice').textContent = item.Name+(russian ? ' — файл сохранён. Нажмите «Применить».' : ' saved. Use Apply to deploy changes.')
      } catch(e) { $('validation').textContent = t(e.message) }
      finally { saving = yaml.readOnly = $('save').disabled = $('cancel').disabled = false }
    }
  } catch(e) { if (seq===editorSeq) $('validation').textContent = t(e.message) }
}
let editorSeq = 0
const actions = [
 ['dangling','Dangling images','Remove untagged images unused by containers.'],
 ['images','All unused images','Images of stopped stacks with removed containers will be deleted. You may need to pull or rebuild them.'],
 ['cache','Dangling build cache','Remove dangling build cache entries.'],
 ['allcache','All unused build cache','Future builds may take longer.'],
 ['containers','Stopped containers','All stopped containers and their writable layers will be lost.'],
 ['networks','Unused networks','Remove networks with no attached containers.'],
 ['system','Safe system cleanup','Remove stopped containers, unused networks, dangling images and unused build cache. Stopped container writable layers will be lost.']
]
function renderDisk(data) {
  const card = add($('content'),'section')
  add(card,'h2',t('Docker disk usage'))
  message(card,data.df)
  table(card,['Type','Total','Active','Size','Reclaimable'],(data.items||[]).map(d=>[d.Type,d.TotalCount,d.Active,d.Size,d.Reclaimable]))
  const details = add(card,'details')
  add(details,'summary',t(data.buildx.Code ? 'Buildx unavailable · see details' : 'BuildKit cache'))
  message(details,data.buildx)
  const clean = add($('content'),'section')
  add(clean,'h2',t('Cleanup'))
  add(clean,'p',t('Applies to the entire Docker host. Volumes are preserved.'))
  for (const [action,title,warning] of actions) {
    const row = add(clean,'div','','row option')
    add(row,'b',t(title))
    const b = add(row,'button',t('Prune'),'action')
    b.disabled = busy
    b.onclick = () => {
      $('question').textContent = russian ? t(title)+' — подтвердить очистку?' : 'Prune '+title.toLowerCase()+'?'
      $('warning').textContent = t(warning)+(russian ? ' Действие затрагивает весь хост и необратимо.' : ' This affects the entire host and cannot be undone.')
      const modal = $('cleanup')
      modal.returnValue = ''
      modal.onclose = () => { if (modal.returnValue==='yes') run(action) }
      modal.showModal()
    }
  }
}
async function load(next=view) {
  $('notice').textContent = ''
  view = next
  const n = ++generation, stacks = view==='stacks'
  const views = {external:'External stacks',stacks:'Compose stacks',disk:'Disk & cache',archive:'Archive',proxy:'Docker proxy'}
  for (const key of Object.keys(views)) $(key).classList.toggle('active',key===view)
  $('title').textContent = t(views[view])+(readOnly?' · '+t('Files read-only'):'')
  $('flags').hidden = $('checks').hidden = $('buildLabel').hidden = $('all').hidden = !stacks
  $('newStack').hidden=readOnly||!stacks
  $('filters').hidden = true
  $('outdated').disabled = $('all').disabled = true
  $('error').textContent = ''
  $('content').textContent = t('Reading Docker…')
  try {
    const data = await (await request('/api/'+view)).json()
    if (n!==generation) return
    $('content').replaceChildren()
    if (stacks) {
      stacksData = data
      $('filters').hidden = false
      renderStacks()
    }
    else if(view==='external') table(add($('content'),'section'),['Project','Status','Config files'],data.map(p=>[p.Name,p.Status,p.ConfigFiles]))
    else if (view==='archive') renderArchive(data)
    else if (view==='proxy') renderProxy(data)
    else renderDisk(data)
  } catch(e) {
    if (n===generation) {
      $('content').textContent = t(e.message)
      if (view==='proxy') proxyHelp()
    }
  }
}
async function* eventsFrom(response) {
  const reader = response.body.getReader()
  const decoder = new TextDecoder()
  let pending = ''
  try {
    while (true) {
      const {done,value} = await reader.read()
      if (done) return
      const events = (pending+decoder.decode(value,{stream:true})).split('\n\n')
      pending = events.pop()
      for (const event of events) {
        const [type,data] = event.split('\n')
        yield [type.slice(7),JSON.parse(data.slice(6))]
      }
    }
  } finally { reader.releaseLock() }
}
const viewer = $('viewer'), output = $('output')
let logStream
viewer.onclose = () => logStream?.abort()
$('endLogs').onclick = () => viewer.close()
function filterLogs(){
  const q=$('findLogs').value, matches=$('matches')
  output.hidden=!!q
  matches.hidden=!q
  const target=q?matches:output
  if(q){
    const y=matches.scrollTop
    try {
      const re=$('regex').checked?new RegExp(q,'i'):null
      matches.textContent=output.textContent.split('\n').filter(line=>re?re.test(line):line.toLowerCase().includes(q.toLowerCase())).join('\n')
    } catch { matches.textContent=t('Invalid regex') }
    matches.scrollTop=y
  }
  if($('follow').checked) target.scrollTop=target.scrollHeight
}
$('findLogs').oninput=$('regex').onchange=$('follow').onchange=filterLogs
async function showLogs(name,container) {
  logStream?.abort()
  logStream = new AbortController()
  const {signal} = logStream
  $('logTitle').textContent = t('Logs')+' · '+container.Name
  $('live').textContent = t('Connecting…')
  $('download').onclick=()=>{
    const a=document.createElement('a')
    a.href=URL.createObjectURL(new Blob([empty?'':output.textContent],{type:'text/plain'}))
    a.download=container.Name+'.log'
    a.click()
    setTimeout(()=>URL.revokeObjectURL(a.href),1000)
  }
  $('tail').onchange=$('reconnect').onclick = () => showLogs(name,container)
  $('follow').checked = true
  output.textContent = t('Waiting for logs…')
  filterLogs()
  if (!viewer.open) viewer.showModal()
  let empty = true
  const terminal = new LogTerminal(output)
  try {
    const query = new URLSearchParams({name,id:container.ID,mode:container.ID?'container':'stack',tail:$('tail').value})
    const response = await fetch('/api/logs?'+query,{signal})
    if (response.status===401) location.replace('/login')
    if (!response.ok) throw Error(t((await response.text()).trim()))
    for await (const [type,value] of eventsFrom(response)) {
      if (signal.aborted) return
      if (type==='connected') $('live').textContent = t('Live')
      if (type==='log') {
        if (empty) output.replaceChildren()
        empty = false
        terminal.write(value)
        filterLogs()
      }
      if (type==='done') {
        $('live').textContent = t('Stream ended')+' · '+t('Exit')+' '+value
        if (empty) output.textContent = '—'
        filterLogs()
        return
      }
    }
    if (!signal.aborted) $('live').textContent = t('Disconnected')
  } catch(e) {
    if (!signal.aborted) {
      $('live').textContent = t('Disconnected')
      if (empty) output.textContent = ''
      output.append('\n'+t(e.message))
    }
  }
}
async function run(action,name='',draft=null,service='') {
  if (busy) return
  busy = true
  $('newStack').disabled = language.disabled = true
  if(name) reports.delete(name); else reports.clear()
  const deleting = action==='remove'
  const form = deleting ? removeForm : createForm
  if (draft) for (const field of form.elements) field.disabled = true
  document.querySelectorAll('.action,#all,#close,#build').forEach(b=>b.disabled=true)
  $('activity').hidden = false
  $('interrupt').hidden = false
  $('interrupt').disabled = false
  $('operation').textContent = t('Running…')
  $('summary').replaceChildren()
  const logs = $('logs')
  const terminal = new ComposeTerminal(logs)
  logs.textContent = ''
  $('activity').scrollIntoView({block:'nearest'})
  let done = false, cancelled = false
  try {
    const response = draft ? await request('/api/'+action,draft) :
      await request('/api/run',{action,name,service,...Object.fromEntries(['build','wait','remove-orphans','force-recreate'].map(id=>[id,$(id).checked]))})
    if (deleting) removal.close()
    for await (const [type,value] of eventsFrom(response)) {
      if (type==='created') {
        createForm.reset()
        creator.close()
        search.value = $('state').value = $('health').value = ''
        $('activity').scrollIntoView({block:'nearest'})
      }
      if (type==='cancelled') cancelled = true
      if (type==='log') {
        const follow = logs.scrollHeight - logs.scrollTop - logs.clientHeight < 24
        terminal.write(russian && value==='Starting…\n' ? 'Начало операции…\n' : value)
        if (follow) logs.scrollTop = logs.scrollHeight
      } else if (type==='done') {
        terminal.finish()
        done = true
        $('operation').textContent = t(cancelled?'Cancelled':'Finished')
        for (const [key,status] of Object.entries(value)) {
          const label = name || action==='all' ? key : t(actions.find(x=>x[0]===key)?.[1] || key)
          add($('summary'),'div',label+' · '+t(action==='create' && status==='Failed' ? 'Stack saved. Start failed.' : status),status==='Failed'||status==='Archive failed after down'?'failed':'')
        }
      }
    }
    if (!done) throw Error(t('Stream interrupted. Check Docker status before retrying.'))
  } catch(e) {
    if (draft && (creator.open || removal.open)) {
      $(deleting?'removeError':'createError').textContent = t(e.message)
      $('activity').hidden = true
      return
    }
    $('operation').textContent = t('Operation error')
    terminal.finish()
    logs.append('\n'+t(e.message))
  } finally {
    busy = false
    $('interrupt').hidden = true
    $('newStack').disabled = language.disabled = false
    if (draft) for (const field of form.elements) field.disabled = false
    if (removal.open) $('removePassword').focus()
    $('build').disabled = $('close').disabled = false
    if (deleting && removal.open) renderStacks()
    else load()
  }
}
$('stacks').onclick = () => load('stacks')
$('external').onclick=()=>load('external')
$('disk').onclick = () => load('disk')
$('refresh').onclick = () => load()
$('all').onclick = () => run('all')
$('close').onclick = () => { $('activity').hidden = true; $('logs').replaceChildren() }
$('logout').onclick = async () => {
  try { await request('/logout',{}); location.replace('/login') }
  catch(e) { $('error').textContent = t(e.message) }
}
load()
