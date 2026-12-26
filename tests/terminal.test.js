// Run with node --test tests/terminal.test.js
const test = require('node:test')
const assert = require('node:assert/strict')
const vm = require('node:vm')
const fs = require('node:fs')
const source = fs.readFileSync(require.resolve('../web/terminal.js'), 'utf8')
const {ComposeTerminal, LogTerminal} = vm.runInNewContext(source+'\n;({ComposeTerminal, LogTerminal})', {
  document: {createElement: () => ({style:{}})}
})

function output() {
  return {
    childNodes: [],
    get firstChild() { return this.childNodes[0] },
    get text() { return this.childNodes.map(n => n.textContent).join('') },
    append(node) {
      node.remove = () => this.childNodes.splice(this.childNodes.indexOf(node),1)
      this.childNodes.push(node)
    }
  }
}

test('parallel Docker pulls update the same nodes across split SSE chunks', () => {
  const out = output()
  const term = new ComposeTerminal(out)
  const ids = ['a6928962743c','d13f882670af','95e67d9a68c4']
  for (const id of ids) term.write(' '+id+' Pulling fs layer\n')
  const initial = [...out.childNodes]
  for (let i=0;i<1000;i++) {
    for (const id of ids) {
      term.write(' '+id+' Down')
      term.write('loading [==>   ]  '+i+'MB/1000MB\r')
      term.write('\n')
    }
  }
  assert.equal(out.childNodes.length,3)
  ids.forEach((id,i) => {
    assert.equal(out.childNodes[i],initial[i])
    assert.match(out.childNodes[i].textContent,/999MB\/1000MB/)
    term.write(id+' Extracting [====>]\n'+id+' Pull complete\n')
  })
  assert.equal(out.text,ids.map(id=>id+'  Pull complete\n').join(''))
  assert.equal(term.length,out.text.length)
})

test('preserve diagnostics and command boundaries, including unterminated output', () => {
  const out = output()
  const term = new ComposeTerminal(out)
  term.write('abcdef012345 Downloading 1MB\nabcdef012345 Error: unavailable\n[exit 1]\n')
  term.write('$ docker compose pull\nabcdef012345 Already exists\nlast message')
  term.finish()
  assert.match(out.text,/Downloading.*1MB\nabcdef012345 Error: unavailable\n\[exit 1\]\n\$ docker compose pull\nabcdef012345  Already exists\nlast message$/)
})

test('ordinary container logs keep repeated lines and ANSI colors', () => {
  const out = output()
  const term = new LogTerminal(out)
  const line = 'abcdef012345 Downloading 1MB\n'
  term.write(line+line+'\x1b[31merror\x1b[0m')
  assert.equal(out.text,line+line+'error')
  assert.equal(out.childNodes.at(-1).style.color,term.palette[1])
})
