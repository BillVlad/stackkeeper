const test = require('node:test')
const assert = require('node:assert/strict')
const vm = require('node:vm')
const fs = require('node:fs')

class Element {
  constructor(tag) { this.tag = tag }
  value = ''
  children = []
  classList = { toggle: (cls,on) => { this.className = on ? cls : '' } }
  setAttribute() {}
  append(el) { this.children.push(el) }
  replaceChildren() { this.children = [] }
  *descendants() {
    for (const child of this.children) {
      yield child
      yield* child.descendants()
    }
  }
  find(cls) { return [...this.descendants()].find(el=>el.className===cls) }
  buttons() { return [...this.descendants()].filter(el=>el.tag==='button').map(el=>el.textContent) }
}

async function dashboard(stacks,readOnly=false) {
  const elements = {}
  const document = {
    getElementById: id => elements[id] ??= new Element(),
    querySelector: () => ({content:String(readOnly)}),
    addEventListener() {},
    createElement: tag => new Element(tag)
  }
  let requests = 0
  const fetch = async () => {
    requests++
    return {ok:true, json:async () => stacks}
  }
  const code = fs.readFileSync(require.resolve('../web/app.js'),'utf8')
  const context = vm.createContext({document,window:{},location:{hostname:'localhost'},fetch,t:x=>x,russian:false})
  vm.runInContext(code,context)
  await new Promise(resolve=>setImmediate(resolve))
  return {elements,requests:()=>requests,context}
}

test('proxy configuration errors do not suggest installing the helper', async () => {
  const code = fs.readFileSync(require.resolve('../web/management.js'),'utf8')
  for (const [status,message,heading] of [
    [409,'Cannot read daemon.json','Docker Engine · /etc/docker/daemon.json'],
    [503,'Proxy helper unavailable','Connect the host helper']
  ]) {
    const {elements,context} = await dashboard([])
    vm.runInContext(code,context)
    context.fetch = async () => ({ok:false,status,text:async()=>message})
    await elements.proxy.onclick()
    assert.equal(elements.content.textContent,message)
    const headings = [...elements.content.descendants()].filter(el=>el.tag==='h2')
    assert.deepEqual(headings.map(el=>el.textContent),[heading])
  }
})

test('live search combines names and filters locally and resets', async () => {
  const stacks = [
    {Name:'Demo',Project:'my-stack',Status:{Code:0},Containers:[
      {Name:'api-Test-1',State:'running',Health:'healthy'},
      {Name:'worker-2',State:'exited',Health:''}
    ]},
    {Name:'Empty',Project:'empty',Status:{Code:0},Containers:[]}
  ]
  const {elements,requests} = await dashboard(stacks)
  const {search,reset,content,state,health,all} = elements
  function check(text,count) {
    search.value = text
    search.oninput()
    assert.equal(elements.count.textContent,count+' of 2 stacks')
    assert.equal(all.disabled,!!text.trim() || !!state.value || !!health.value)
  }
  assert.equal(content.children.length,2)
  check('  DEM  ',1)
  check('MY-stack',1)
  check('empty',1)
  check('no-match',0)
  state.value='Running'
  health.value='Healthy'
  check('WORKER',0)
  check('TEST',1)
  reset.onclick()
  assert.equal(search.value,'')
  assert.equal(content.children.length,2)
  assert.equal(all.disabled,false)
  assert.equal(requests(),1)
})

test('stack cards expose ports and service controls and reveal all matches', async () => {
  const port = {Protocol:'tcp',PublishedPort:8080}
  const containers = ['api','db','cache','worker'].map((name,i)=>({
    Name:name+'-1',ID:name,Service:name,State:i?'running':'exited',Image:name+':latest',
    Publishers:i?[]:[port,port,{Protocol:'udp',PublishedPort:53}]
  }))
  const {elements:{content,search,health}} = await dashboard([
    {Name:'Demo',Project:'demo',Status:{Code:0},Containers:containers}
  ])
  assert.equal(content.className,'stack-grid')
  const [card] = content.children
  assert.equal(card.className,'stack-card')
  assert.equal(card.find('running-count partial').textContent,'3/4')
  assert.ok(card.find('stack-menu').buttons().includes('Remove'))
  assert.deepEqual(card.find('service-actions').buttons(),['Logs','Restart','Stop','Update'])
  assert.deepEqual(card.find('ports').children.map(link=>link.href),['http://localhost:8080'])
  assert.ok(card.find('more-containers').find('service'))
  search.value = 'worker'
  search.oninput()
  assert.equal(content.find('more-containers'),undefined)
  assert.equal([...content.descendants()].filter(el=>el.className==='service').length,4)
  containers[3].Health = 'unhealthy'
  search.value = ''
  search.oninput()
  assert.ok(content.find('running-count unhealthy').title.includes('Unhealthy'))
  health.value = 'Unhealthy'
  health.onchange()
  assert.equal(content.find('more-containers'),undefined)
  assert.ok(content.find('unhealthy'))
})

test('cards preserve self protection, pinning and file read-only mode', async () => {
  const stack = {Name:'Demo',Project:'demo',Status:{Code:0},Containers:[{Name:'api',Service:'web',State:'running'}]}
  const {elements:{content,all}} = await dashboard([{...stack,Self:true},{...stack,Skip:true}],true)
  const [self,pinned] = content.children
  assert.deepEqual(self.buttons(),['Logs','Check updates','Stack logs'])
  assert.ok(!pinned.buttons().includes('Remove'))
  assert.ok(pinned.buttons().includes('Update'))
  assert.equal(all.disabled,true)
})
