'use strict'
const local = (en,ru) => russian ? ru : en
$('archive').onclick = () => load('archive')
$('proxy').onclick = () => load('proxy')

const archiveDialog = $('archiveDialog'), archiveForm = $('archiveForm')
$('archiveCancel').onclick = () => archiveDialog.close()
archiveDialog.onclose = () => archiveForm.reset()
archiveDialog.oncancel = e => { if ($('archiveConfirm').disabled) e.preventDefault() }
function renderArchive(entries) {
  if (!entries.length) add($('content'),'section',local('Archive is empty.','Архив пуст.'))
  for (const entry of entries) {
    const row = add($('content'),'section','','row')
    const info = add(row,'div','','info')
    add(info,'h2',entry.Name)
    add(info,'code',new Date(entry.Date).toLocaleString(language.value)+' · '+entry.ID.slice(-12))
    if (entry.Conflict) add(info,'p',local('Original path is occupied.','Исходный путь занят.'))
    if(readOnly) continue
    for (const action of ['restore','purge']) {
      const purge = action==='purge'
      const label = purge ? t('Delete permanently') : t('Restore')
      const button = add(row,'button',label,'action '+(purge?'stop':'primary'))
      button.disabled = busy || (!purge && entry.Conflict)
      button.onclick = () => {
        $('archiveTitle').textContent = label+' · '+entry.Name
        $('archiveDetails').textContent = entry.ID+' — '+(purge ?
          local('All files inside this archived directory, including .env and local data, will be lost permanently. Docker volumes are kept.',
            'Все файлы этой архивной копии, включая .env и локальные данные, будут удалены безвозвратно. Тома Docker сохранятся.') :
          local('Move the directory back without starting containers.','Вернуть папку стека на место без запуска контейнеров.'))
        $('archiveConfirm').className = purge ? 'danger' : 'primary'
        $('archiveConfirm').textContent = label
        $('archiveError').textContent = ''
        archiveForm.onsubmit = async e => {
          e.preventDefault()
          $('archiveConfirm').disabled = $('archiveCancel').disabled = true
          const password = $('archivePassword').value
          $('archivePassword').value = ''
          try {
            await request('/api/archive',{action,id:entry.ID,name:entry.Name,password})
            archiveDialog.close()
            load('archive')
            $('notice').textContent = entry.Name+' · '+(purge ? local('Deleted','Удалено') : local('Restored. Use Start in Stacks.','Восстановлено. Для запуска откройте «Стеки».'))
          } catch (err) {
            $('archiveError').textContent = err.message
            $('archivePassword').focus()
          } finally { $('archiveConfirm').disabled = $('archiveCancel').disabled = false }
        }
        archiveDialog.showModal()
      }
    }
  }
}

async function interruptOperation() {
  const output = creator.open ? $('createError') : removal.open ? $('removeError') : $('error')
  try {
    const {id} = await (await request('/api/operation')).json()
    if (!id) throw Error(t('Operation already ended'))
    if (!confirm(local('Stop the current Docker command and skip remaining steps? Completed work cannot be undone.',
      'Прервать текущую команду Docker и пропустить оставшиеся шаги? Выполненные изменения сохранятся.'))) return
    await request('/api/cancel',{id})
    if (busy) $('interrupt').disabled = true
    else load()
  } catch(e) { output.textContent = e.message }
}
$('interrupt').onclick = interruptOperation
for (const modal of [creator,removal]) {
  const button = add(modal,'button',t('Stop operation'),'danger modalStop')
  button.type = 'button'
  button.onclick = interruptOperation
}
// Keep cancellation available after a reload without starting another operation.
async function pendingOperation() {
  try {
    const {id} = await (await request('/api/operation')).json()
    if (busy || !$('activity').hidden && !$('close').disabled) return
    if (!id) {
      if ($('close').disabled) {
        $('activity').hidden = true
        $('close').disabled = false
        load()
      }
      return
    }
    $('activity').hidden = $('interrupt').hidden = false
    $('close').disabled = true
    $('operation').textContent = t('Running…')
    setTimeout(pendingOperation,2000)
  } catch {}
}
pendingOperation()

function proxyHelp() {
  const card = add($('content'),'section')
  add(card,'h2',local('Connect the host helper','Подключение помощника на хосте'))
  add(card,'p',local('For Linux Docker Engine with systemd. Run from the updated repository on the Docker host. See README for details.',
    'Для Docker Engine на Linux с systemd. Выполните в обновлённом репозитории на хосте Docker. Подробности в README.'))
  add(card,'pre','systemctl is-active stackkeeper-proxy.service\ndoas bash install-proxy.sh\ndocker compose -f compose.yml -f compose.proxy.yml up -d')
}
function proxyConfigHelp() {
  const card = add($('content'),'section')
  add(card,'h2','Docker Engine · /etc/docker/daemon.json')
  add(card,'p','The host helper is connected. Check the file type, permissions and JSON on the Docker host. Keep existing settings and credentials private.')
  add(card,'pre',"stat -c '%F, %s bytes, mode %a' /etc/docker/daemon.json")
  add(card,'p','Older helpers require {} in an empty file. Never replace a non-empty configuration.')
  add(card,'p','After correcting the file, refresh this page.')
}
function renderProxy(data) {
  const card = add($('content'),'section')
  add(card,'h2','Docker Engine · daemon.json')
  add(card,'p',data.enabled ? local('Proxy configured','Прокси задан') : local('Proxy not configured in daemon.json','В daemon.json прокси не задан'))
  const status = {
    restarting:local('Restarting Docker…','Перезапуск Docker…'),
    applied:local('Docker restarted.','Docker перезапущен.'),
    rolled_back:local('Restart failed. Previous configuration restored.','Сбой перезапуска. Возвращены прежние настройки.'),
    restart_failed:local('Restart failed. Check Docker on the host.','Сбой перезапуска. Проверьте Docker на хосте.')
  }
  if (status[data.status]) add(card,'p',status[data.status])
  add(card,'p',local('These settings replace the Docker daemon proxy for image pulls. Existing values are hidden. Restarting Docker can interrupt all stacks and end this session.',
    'Эти настройки заменят прокси Docker для загрузки образов. Текущие значения скрыты. Перезапуск Docker может прервать работу всех стеков и завершить сеанс.'))
  if (location.protocol==='http:') add(card,'p',t('HTTP is unencrypted. Use HTTPS or an SSH tunnel for secrets.'),'failed')
  const form = add(card,'form','','proxyForm')
  if(readOnly)return
  form.method='post'
  const fields = {}
  for(const [key,label,hint] of [
    ['http-proxy','HTTP proxy','http://proxy.example:3128'],
    ['https-proxy','HTTPS proxy','http://proxy.example:3128'],
    ['no-proxy','NO_PROXY','localhost,127.0.0.1,.internal'],
    ['password',t('Stackkeeper password'),'']
  ]) {
    const input = add(add(form,'label',label),'input')
    input.type = key==='password'?'password':'text'
    input.required = key==='password'
    input.autocomplete = 'off'
    input.spellcheck = false
    input.placeholder = hint
    fields[key] = input
  }
  const msg = add(form,'p','','failed')
  const tools = add(form,'div','','row')
  const apply = add(tools,'button',local('Apply and restart Docker','Применить и перезапустить Docker'),'primary')
  const clear = add(tools,'button',local('Remove proxy','Отключить прокси'),'stop')
  apply.disabled = clear.disabled = busy || data.status==='restarting'
  form.onsubmit = async e => {
    e.preventDefault()
    const disable = e.submitter===clear
    const params = {confirm:'restart',disable,password:fields.password.value}
    if (!disable) for (const key of ['http-proxy','https-proxy','no-proxy']) params[key]=fields[key].value
    if (!confirm(e.submitter.textContent+'? '+local('Docker will restart on this host.','Docker на этом хосте будет перезапущен.'))) return
    fields.password.value=''
    apply.disabled = clear.disabled = true
    try {
      await request('/api/proxy',params)
      form.reset()
      msg.className = ''
      msg.textContent = local('Restart requested. Refresh after Docker starts and sign in again.','Перезапуск запрошен. После запуска Docker обновите страницу и войдите снова.')
    } catch (err) {
      msg.textContent = err.message
      apply.disabled = clear.disabled = false
    }
  }
}
