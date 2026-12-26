'use strict'
const language = document.getElementById('language')
language.value = localStorage.getItem('language') || 'ru'
document.documentElement.lang = language.value
const russian = language.value === 'ru'
language.onchange = () => {
  localStorage.setItem('language',language.value)
  location.reload()
}
const translations = new Map(Object.entries({
 'Files read-only':'Файлы только для чтения','Missing image ID':'Нет идентификатора образа','Invalid registry manifest':'Некорректный манифест реестра',
 'Save changes first':'Сначала сохраните изменения',
 'External stacks':'Внешние стеки','Project':'Проект','Status':'Статус','Config files':'Файлы конфигурации','Convert to Compose':'Преобразовать в Compose','Unsupported docker run command':'Неподдерживаемая команда docker run','Replace Compose draft?':'Заменить черновик Compose?',
 'Stack logs':'Логи стека','Tail':'Последние строки','All lines':'Все строки','Filter':'Фильтр','Regex':'Рег. выражение','Download logs':'Скачать логи','Invalid regex':'Ошибка в регулярном выражении',
 'Invalid service':'Недопустимый сервис','Pinned · skipped in bulk':'Закреплён · пропускается при массовом обновлении',
 'Apply':'Применить','Dry run':'Пробный запуск','Reveal':'Показать','Mask':'Скрыть','Preview rendered config':'Итоговая конфигурация','Invalid environment':'Ошибка в .env','Preview uses saved files and may reveal secrets.':'Предпросмотр использует сохранённые файлы и может показать секреты.',
 'Skipped':'Пропущено','Check updates':'Проверить обновления','Checking images…':'Проверка образов…','Force refresh':'Проверить без кеша','Update outdated':'Обновить устаревшие',
 'Local':'Локальный','Unknown':'Неизвестно','Update available':'Доступно обновление','Up to date':'Актуально','No deployed image':'Нет развёрнутого образа',
 'Archive':'Архив','Restore':'Восстановить','Delete permanently':'Удалить навсегда',
 'Cannot open archive':'Не удалось открыть архив','Archive entry changed':'Запись архива изменилась. Обновите список.',
 'Archive contains a mount':'Внутри архива есть точка монтирования. Удаление запрещено.',
 'Docker proxy':'Прокси Docker','Stop operation':'Прервать','Cancelled':'Прервано',
 'Saved; startup cancelled':'Файлы сохранены, запуск прерван','context canceled':'Прервано',
 'Operation already ended':'Операция уже завершилась','Proxy helper unavailable':'Помощник прокси не подключён',
 'Invalid proxy settings':'Проверьте адреса прокси. Допустимы схемы http:// и https://.',
 'Docker configuration rejected':'Docker отклонил конфигурацию. Проверьте настройки и версию Docker Engine.',
 'Cannot read daemon.json':'Не удалось прочитать daemon.json','Backup failed':'Не удалось сохранить резервную копию',
 'Stack or container name':'Имя стека или контейнера','Remove':'Удалить','Remove stack':'Удаление стека',
 'Compose down removes containers and their writable layers, and removes project networks. Volumes are kept. The stack directory moves to .stackkeeper-archive/.':'Команда docker compose down удалит контейнеры с изменениями внутри них и сети проекта. Тома сохранятся. Папка стека переместится в .stackkeeper-archive/.',
 'Stackkeeper password':'Пароль Stackkeeper','Remove and archive':'Удалить и архивировать',
 'Incorrect password':'Неверный пароль','Wait 2 seconds before trying again':'Повторите попытку через 2 секунды',
 'Stack changed. Refresh and retry.':'Стек изменился. Обновите список и повторите попытку.',
 'Multiple stacks share this project':'Несколько стеков используют одно имя проекта',
 'Archived':'Перенесён в архив','Archive failed after down':'Контейнеры удалены, но перенести папку в архив не удалось',
 'Preparing…':'Подготовка…','Cannot prepare archive':'Не удалось подготовить архив',
 '+ New stack':'+ Новый стек','New stack':'Новый стек','Stack name':'Название стека',
 'Use lowercase letters, digits, hyphens and underscores. Start with a letter or digit.':'Начните с латинской буквы или цифры. Допустимы строчные латинские буквы, цифры, дефис и подчёркивание.',
 'Optional':'Необязательно','Create only':'Только создать','Create and start':'Создать и запустить',
 'HTTP is unencrypted. Use HTTPS or an SSH tunnel for secrets.':'HTTP не шифрует данные. Для передачи секретов используйте HTTPS или SSH-туннель.',
 'Invalid or reserved stack name':'Недопустимое или зарезервированное название стека',
 'Provide valid UTF-8 files up to 1 MiB each':'Нужны файлы UTF-8 размером до 1 МиБ каждый',
 'Stack directory already exists':'Такой каталог уже существует','Compose project already exists':'Такой проект Compose уже существует',
 'Compose project name must match the new stack name':'Проверьте name в YAML и COMPOSE_PROJECT_NAME в .env. Имя проекта должно совпадать с названием стека.',
 'Saved':'Создан без запуска','Stack saved. Start failed.':'Стек сохранён. Запустить его не удалось.',
 'Stacks':'Стеки','Disk & cache':'Диск и кеш','Sign out':'Выйти','Compose stacks':'Стеки Compose',
 '↻ Refresh':'↻ Обновить список','Rebuild (--build)':'Пересобрать (--build)','Update all':'Обновить все',
 'State':'Состояние','All states':'Все состояния','Running':'Запущен','Exited':'Остановлен','Dead':'Мёртвый',
 'Paused':'На паузе','Restarting':'Перезапускается','Created':'Создан','Removing':'Удаляется',
 'No containers':'Нет контейнеров','Error':'Ошибка','Health':'Работоспособность','All health checks':'Все статусы',
 'Healthy':'Исправен','Unhealthy':'Неисправен','Starting':'Запускается','No check':'Без проверки',
 'Reset':'Сбросить','Close':'Закрыть','Cancel':'Отмена','Confirm cleanup':'Подтвердить очистку',
 'Edit Compose':'Редактор Compose','Validate & save':'Проверить и сохранить',
 'Saving validates the file. Use Update afterwards to apply it to the whole stack.':'При сохранении файл пройдёт проверку. Чтобы применить изменения ко всему стеку, нажмите «Обновить».',
 'Auto-scroll':'Автопрокрутка','Reconnect':'Переподключиться','Logs':'Логи','Live':'В эфире',
 'Connecting…':'Подключение…','Disconnected':'Соединение прервано','Stream ended':'Поток завершён',
 'Waiting for logs…':'Ожидание записей…','Start':'Запустить','Stop':'Остановить','Restart':'Перезапустить',
 'Update':'Обновить','Self · protected':'Защищён от изменений','Service':'Сервис','Image':'Образ','Container':'Контейнер',
 'Reset filters to update all stacks':'Сбросьте фильтры, чтобы обновить все стеки',
 'No stacks match these filters.':'Нет стеков с такими параметрами.',
 'No Compose files found in first-level stack directories.':'В подпапках каталога стеков не найдены файлы Compose.',
 'Discard unsaved changes?':'Отменить несохранённые изменения?','Reading file…':'Чтение файла…','Validating…':'Проверка…',
 'Session expired. Copy your edits before signing in again.':'Сессия истекла. Скопируйте изменения перед повторным входом.',
 'Reading Docker…':'Получение данных Docker…','Docker disk usage':'Использование диска Docker',
 'Type':'Тип','Total':'Всего','Active':'Активно','Size':'Размер','Reclaimable':'Можно освободить',
 'Buildx unavailable · see details':'Buildx недоступен · подробности','BuildKit cache':'Кеш BuildKit','Cleanup':'Очистка',
 'Applies to the entire Docker host. Volumes are preserved.':'Очистка затрагивает весь хост Docker. Тома сохраняются.',
 'Dangling images':'Образы без тегов','Remove untagged images unused by containers.':'Будут удалены образы без тегов, которые не используются контейнерами.',
 'All unused images':'Все неиспользуемые образы',
 'Images of stopped stacks with removed containers will be deleted. You may need to pull or rebuild them.':'Образы остановленных стеков с удалёнными контейнерами будут удалены. Может потребоваться повторное скачивание или сборка.',
 'Dangling build cache':'Невостребованный кеш сборки','Remove dangling build cache entries.':'Будут удалены невостребованные записи кеша сборки.',
 'All unused build cache':'Весь неиспользуемый кеш сборки','Future builds may take longer.':'Следующие сборки могут занять больше времени.',
 'Stopped containers':'Остановленные контейнеры','All stopped containers and their writable layers will be lost.':'Остановленные контейнеры и записанные в них изменения будут удалены.',
 'Unused networks':'Неиспользуемые сети','Remove networks with no attached containers.':'Будут удалены сети без подключённых контейнеров.',
 'Safe system cleanup':'Очистка системы','Remove stopped containers, unused networks, dangling images and unused build cache. Stopped container writable layers will be lost.':'Будут удалены остановленные контейнеры вместе с их изменениями, неиспользуемые сети, образы без тегов и неиспользуемый кеш сборки.',
 'Prune':'Очистить','Images':'Образы','Containers':'Контейнеры','Local Volumes':'Локальные тома','Build Cache':'Кеш сборки',
 'Running…':'Выполняется…','Finished':'Завершено','Succeeded':'Успешно','Failed':'Ошибка','Skipped (self)':'Пропущен защищённый стек',
 'Operation error':'Ошибка операции','Exit':'Код выхода',
 'Stream interrupted. Check Docker status before retrying.':'Поток прерван. Перед повтором проверьте состояние Docker.',
 'Another operation is running':'Уже выполняется другая операция','Invalid stack':'Недопустимый стек',
 'Stackkeeper is protected':'Стек Stackkeeper защищён','Stackkeeper project name is reserved':'Имя проекта Stackkeeper зарезервировано',
 'Container not found. Refresh the stack list.':'Контейнер не найден. Обновите список стеков.',
 'Invalid stack or container':'Недопустимый стек или контейнер',
 'File changed on disk. Copy your edits and reopen the editor.':'Файл изменился на диске. Скопируйте свои правки и откройте редактор заново.',
 'File changed during validation. Reopen the editor.':'Файл изменился во время проверки. Откройте редактор заново.',
 'Provide nonempty UTF-8 YAML up to 1 MiB':'Введите непустой YAML в UTF-8 размером до 1 МиБ',
 'Invalid or oversized form':'Недопустимые данные или превышен лимит размера',
 'editor requires UTF-8 files up to 1 MiB':'Редактор поддерживает файлы UTF-8 до 1 МиБ',
 'Failed to fetch':'Ошибка подключения'
}))
function t(text) {
  if (russian && /^Invalid Compose configuration \(exit -?\d+\)$/.test(text))
    return 'Проверьте compose.yml и .env. Код выхода Docker '+text.match(/-?\d+/)[0]
  return russian ? translations.get(text) ?? text : text
}
// Keep filter values independent of the visible labels.
for (const option of document.querySelectorAll('option')) option.value = option.value
const walker = document.createTreeWalker(document.body,NodeFilter.SHOW_TEXT)
while (walker.nextNode()) {
  const node = walker.currentNode
  const label = node.data.trim().replace(/\s+/g,' ')
  if (translations.has(label)) node.data = node.data.replace(node.data.trim(),t(label))
}
