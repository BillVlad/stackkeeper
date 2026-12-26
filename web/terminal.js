'use strict'

// Only SGR changes presentation. No HTML or terminal commands are executed.
class LogTerminal {
  constructor(target) {
    this.target = target
    this.style = {}
    this.control = ''
    this.length = 0
    this.palette = [
      '#667789','#ff707a','#65d79b','#f2ca74','#7cb7ff','#ce9eff','#63d7e9','#dce5ef',
      '#97a6b8','#ffa0a7','#92f6bc','#ffe693','#a1ccff','#e1baff','#9aeefa','#ffffff'
    ]
  }
  color(n) {
    if (!Number.isInteger(n) || n<0 || n>255) return
    if (n<16) return this.palette[n]
    if (n>=232) return 'rgb('+Array(3).fill(8+(n-232)*10).join(',')+')'
    const steps = [0,95,135,175,215,255]
    return 'rgb('+[36,6,1].map(k=>steps[Math.floor((n-16)/k)%6]).join(',')+')'
  }
  sgr(params) {
    const codes = params.split(';').map(Number)
    for (let i=0;i<codes.length;i++) {
      const n = codes[i]
      if (n===0) this.style = {}
      else if (n===1) this.style.fontWeight = 'bold'
      else if (n===2) this.style.opacity = '0.75'
      else if (n===3) this.style.fontStyle = 'italic'
      else if (n===4) this.style.textDecoration = 'underline'
      else if (n===22) { delete this.style.fontWeight; delete this.style.opacity }
      else if (n===23) delete this.style.fontStyle
      else if (n===24) delete this.style.textDecoration
      else if (n===39) delete this.style.color
      else if (n===49) delete this.style.backgroundColor
      else if (n>=30 && n<=37 || n>=90 && n<=97) this.style.color = this.color(n<90?n-30:n-82)
      else if (n>=40 && n<=47 || n>=100 && n<=107) this.style.backgroundColor = this.color(n<100?n-40:n-92)
      else if (n===38 || n===48) {
        const mode = codes[++i]
        let color
        if (mode===5) color = this.color(codes[++i])
        if (mode===2) {
          const rgb = codes.slice(i+1,i+4)
          if (rgb.length===3 && rgb.every(v=>Number.isInteger(v)&&v>=0&&v<=255))
            color = 'rgb('+rgb.join(',')+')'
          i+=3
        }
        if (color) this.style[n===38?'color':'backgroundColor'] = color
      }
    }
  }
  print(text) {
    if (!text) return
    const node = document.createElement('span')
    node.textContent = text
    Object.assign(node.style,this.style)
    if (!this.style.color) {
      if (/\b(error|fatal|panic|failed|failure|exception|exit [1-9]\d*)\b/i.test(text)) node.style.color = this.palette[9]
      else if (/\b(warn|warning|retrying)\b/i.test(text)) node.style.color = this.palette[3]
      else if (/\b(success|succeeded|started|healthy|done|exit 0)\b/i.test(text)) node.style.color = this.palette[2]
      else if (/\b(info|debug|trace)\b/i.test(text) || text.startsWith('$ docker')) node.style.color = this.palette[6]
    }
    this.target.append(node)
    this.length += text.length
    while (this.target.childNodes.length>5000 || this.length>1048576) {
      const first = this.target.firstChild
      this.length -= first.textContent.length
      first.remove()
    }
  }
  write(chunk) {
    let text = ''
    const flush = () => { this.print(text); text = '' }
    for (const c of chunk) {
      if (this.control) {
        this.control += c
        const kind = this.control[1]
        if (kind==='[' && this.control.length>2 && /[@-~]/.test(c)) {
          if (c==='m' && /^\d*(;\d*)*$/.test(this.control.slice(2,-1))) this.sgr(this.control.slice(2,-1))
          this.control = ''
        } else if (kind===']') {
          if (c==='\x07' || this.control.endsWith('\x1b\\')) this.control = ''
        } else if (kind!=='[') this.control = ''
        if (this.control.length>4096 || c==='\n') this.control = ''
      } else if (c==='\x1b') {
        flush()
        this.control = c
      } else if (c==='\n' || c==='\t' || c>=' ') {
        text+=c
        if (c==='\n') flush()
      }
    }
    flush()
  }
}
