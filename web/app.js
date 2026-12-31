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
  if (!response.ok) {
    const error = Error(t((await response.text()).trim()))
    error.status = response.status
    throw error
  }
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
      if (headers[index]==='Type') td.textContent = t(item)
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
  for (const item of items) stackCard(item,filtered)
}

function actionButton(parent,label,onclick,disabled=false,style='') {
  const button = add(parent,'button',t(label),style ? 'action '+style : 'action')
  button.disabled = busy || disabled
  button.onclick = onclick
}

function stackMenu(parent,item) {
  const menu = add(parent,'details','','stack-menu')
  menu.name = 'stack-actions'
  const trigger = add(menu,'summary','⋯')
  trigger.setAttribute('aria-label','Stack actions · '+item.Name)
  const panel = add(menu,'div')
  panel.onclick = () => { menu.open = false }
  menu.onkeydown = e => {
    if (e.key==='Escape') {
      menu.open = false
      trigger.focus()
    }
  }
  actionButton(panel,'Edit Compose',()=>openEditor(item))
  actionButton(panel,'Dry run',()=>run('dry',item.Name),!item.Project)
  actionButton(panel,'Apply',()=>run('apply',item.Name),!item.Project)
  for (const label of ['Start','Restart','Stop']) {
    const action = label.toLowerCase()
    actionButton(panel,label,()=>{
      if (action==='start' || confirm(t(label)+' '+item.Name+'?')) run(action,item.Name)
    },!item.Project || (action!=='start' && !item.Containers?.length),action)
  }
  if (!readOnly) actionButton(panel,'Remove',()=>confirmRemoval(item),!item.Project,'stop')
}
document.addEventListener('click',e=>{
  const menu = document.querySelector('.stack-menu[open]')
  if (menu && !menu.contains(e.target)) menu.open = false
})

function stackCard(item,filtered) {
  const card = add($('content'),'section','','stack-card')
  const heading = add(card,'div','','stack-heading')
  add(heading,'h2',item.Name)
  const containers = item.Containers || []
  if (item.Status.Code || !item.Project || !item.Containers) {
    add(heading,'small',t('Error'),'failed')
  } else if (containers.length) {
    let running = 0, unhealthy = false
    for (const c of containers) {
      if (c.State==='running') running++
      if (c.Health==='unhealthy') unhealthy = true
    }
    const state = running===containers.length ? 'running' : running ? 'partial' : 'exited'
    const ratio = running+'/'+containers.length
    const badge = add(heading,'small',ratio,'running-count '+(unhealthy?'unhealthy':state))
    badge.title = t('Running')+' '+ratio+(unhealthy?' · '+t('Unhealthy'):'')
    badge.setAttribute('aria-label',badge.title)
  }
  if (!item.Self) stackMenu(heading,item)
  add(card,'code',item.Path,'stack-path')

  const report = reports.get(item.Name)
  if (item.Self || item.Skip || report) {
    const tags = add(card,'div','','stack-tags')
    if (item.Self) add(tags,'small',t('Self · protected'))
    if (item.Skip) add(tags,'small',t('Pinned · skipped in bulk'))
    if (report) {
      const details = add(tags,'details','','image-report')
      add(details,'summary',t(report.State),report.State==='Update available'?'partial':'')
      for (const [service,v] of Object.entries(report.Services)) {
        add(details,'div',service+' · '+t(v.State)+(v.Detail?' · '+t(v.Detail):''))
      }
      actionButton(details,'Force refresh',()=>checkUpdates(item.Name,true))
    }
  }
  message(card,item.Status)
  const list = add(card,'div','','service-list')
  if (!containers.length && !item.Status.Code && item.Project) add(list,'p',t('No containers'))
  let group = list
  for (const [index,c] of containers.entries()) {
    if (index===3 && !filtered) {
      group = add(list,'details','','more-containers')
      add(group,'summary',t('Containers')+' · '+containers.length)
    }
    serviceRow(group,item,c)
  }

  const tools = add(card,'div','','stack-footer')
  actionButton(tools,'Check updates',()=>checkUpdates(item.Name))
  if (item.Project) add(tools,'button',t('Stack logs')).onclick = ()=>showLogs(item.Name,{Name:item.Name,ID:''})
  if (!item.Self) actionButton(tools,'Update',()=>run('update',item.Name),!item.Project,'primary')
}

function stateLabel(state) {
  return t(state[0].toUpperCase()+state.slice(1))
}
function serviceRow(parent,item,c) {
  const details = add(parent,'details','','service')
  const summary = add(details,'summary')
  const info = add(summary,'span','','service-info')
  add(info,'b',c.Service || c.Name)
  add(info,'code',c.Image)
  const ports = new Set()
  for (const p of c.Publishers || []) {
    if (p.Protocol==='tcp' && p.PublishedPort>0 && p.PublishedPort<=65535) ports.add(p.PublishedPort)
  }
  if (ports.size) {
    const links = add(summary,'span','','ports')
    for (const port of ports) {
      const link = add(links,'a',':'+port)
      link.href = 'http://'+location.hostname+':'+port
      link.target = '_blank'
      link.rel = 'noopener noreferrer'
    }
  }
  const status = c.State==='running' && c.Health ? c.Health : c.State || 'unknown'
  add(summary,'small',stateLabel(status),status)
  const body = add(details,'div','','service-body')
  add(body,'code',c.Name)
  if (c.Health) add(body,'div',stateLabel(c.State || 'unknown')+' · '+stateLabel(c.Health))
  const actions = add(body,'div','','service-actions')
  const logs = add(actions,'button',t('Logs'))
  logs.disabled = !c.ID
  logs.onclick = ()=>showLogs(item.Name,c)
  if (!item.Self && c.Service) {
    for (const label of ['Restart','Stop','Update']) {
      const action = label.toLowerCase()
      actionButton(actions,label,()=>{
        if (confirm(t(label)+' '+item.Name+' / '+c.Service+'?')) run(action,item.Name,null,c.Service)
      },false,action)
    }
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
  $('content').classList.toggle('stack-grid',stacks)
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
      if (view==='proxy' && e.status===503) proxyHelp()
      if (view==='proxy' && e.status===409) proxyConfigHelp()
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
