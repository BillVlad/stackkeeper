'use strict'
function convertRun(input) {
  function invalid(){throw Error('Unsupported docker run command')}
  const words=[]
  let word='', quote='', active=false
  const source=input.replace(/\\\r?\n/g,'').trim()
  for(let i=0;i<source.length;i++){
    const c=source[i]
    if(!quote && /\s/.test(c)){
      if(active) words.push(word)
      active=false
      word=''
      continue
    }
    active=true
    if(c===quote) quote=''
    else if(!quote && (c==="'"||c==='"')) quote=c
    else if(c==='\\' && quote!=="'"){
      if(++i>=source.length) invalid()
      word+=source[i]
    } else word+=c
  }
  if(quote) invalid()
  if(active) words.push(word)
  if(words.shift()!=='docker'||words.shift()!=='run') invalid()
  const keys=new Map(Object.entries({'-p':'ports','--publish':'ports','-v':'volumes','--volume':'volumes','-e':'environment','--env':'environment','--name':'container_name','--restart':'restart','--network':'network_mode'}))
  const service={}, volumes=new Set()
  while(words[0]?.startsWith('-')){
    const flag=words.shift()
    if(['-d','--detach','-it','-i','-t'].includes(flag)){
      if(flag.includes('i')) service.stdin_open=true
      if(flag.includes('t')&&flag!=='--detach') service.tty=true
      continue
    }
    const key=/^-[pve]/.test(flag)?flag.slice(0,2):flag.split('=')[0]
    const field=keys.get(key)
    if(!field) invalid()
    const value=flag===key?words.shift():flag.slice(key.length).replace(/^=/,'')
    if(!value) invalid()
    if(['ports','volumes','environment'].includes(field)) (service[field]??=[]).push(value)
    else service[field]=value
    if(field==='volumes'&&/^[a-zA-Z0-9][\w.-]*:/.test(value)) volumes.add(value.split(':')[0])
  }
  service.image=words.shift()
  if(!service.image) invalid()
  if(words.length) service.command=words
  const lines=['services:','  app:']
  const literal=value=>JSON.stringify(value).replaceAll('$',()=>'$$')
  for(const [key,value] of Object.entries(service)){
    if(Array.isArray(value)) lines.push('    '+key+':',...value.map(x=>'      - '+literal(x)))
    else lines.push('    '+key+': '+literal(value))
  }
  if(volumes.size) lines.push('volumes:',...Array.from(volumes,v=>'  '+literal(v)+': {}'))
  return lines.join('\n')+'\n'
}
if(typeof document!=='undefined') $('convert').onclick=()=>{
  try {
    const draft=convertRun($('dockerRun').value)
    if($('composeText').value&&!confirm(t('Replace Compose draft?'))) return
    $('composeText').value=draft
    $('createError').textContent=''
  } catch(e){$('createError').textContent=t(e.message)}
}
