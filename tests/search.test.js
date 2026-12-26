const test = require('node:test')
const assert = require('node:assert/strict')
const vm = require('node:vm')
const fs = require('node:fs')

class Element {
  value = ''
  children = []
  classList = { toggle() {} }
  setAttribute() {}
  append(el) { this.children.push(el) }
  replaceChildren() { this.children = [] }
  createTHead() { return new Element() }
  createTBody() { return new Element() }
  insertRow() { return new Element() }
  insertCell() { return new Element() }
}

test('live search combines names and filters locally and resets', async () => {
  const elements = {}
  const document = {
    getElementById: id => elements[id] ??= new Element(),
    querySelector: () => ({}),
    createElement: () => new Element()
  }
  const stacks = [
    {Name:'Demo',Project:'my-stack',Status:{Code:0},Containers:[
      {Name:'api-Test-1',State:'running',Health:'healthy'},
      {Name:'worker-2',State:'exited',Health:''}
    ]},
    {Name:'Empty',Project:'empty',Status:{Code:0},Containers:[]}
  ]
  let requests = 0
  const fetch = async () => {
    requests++
    return {ok:true, json:async () => stacks}
  }
  const code = fs.readFileSync(require.resolve('../web/app.js'),'utf8')
  vm.runInNewContext(code,{document,window:{},Node:Element,fetch,t:x=>x,russian:false})
  await new Promise(resolve=>setImmediate(resolve))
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
  assert.equal(requests,1)
})
