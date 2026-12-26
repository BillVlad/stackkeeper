const test=require('node:test')
const assert=require('node:assert/strict')
const convert=require('node:vm').runInNewContext(require('node:fs').readFileSync(require.resolve('../web/convert.js'),'utf8')+'\nconvertRun')
test('docker run draft preserves quoted arguments and declares volumes',()=>{
  const yaml=convert('docker run -d --name web --restart=always --network host -p 80:80 -v data:/data -e "A=a b" nginx echo "$HOME"')
  for(const s of ['"web"','"always"','"host"','"80:80"','"data:/data"','"A=a b"','"nginx"','"echo"','"$$HOME"','"data": {}']) assert.ok(yaml.includes(s),yaml)
  assert.throws(()=>convert('docker run --unknown x'))
  assert.throws(()=>convert('docker run "open'))
})
