import { writeFileSync } from 'node:fs'
import assert from 'node:assert/strict'
import { setTimeout as delay } from 'node:timers/promises'
import { chromium } from 'playwright'

const origin = process.env.WEB_ORIGIN
const mail = 'http://127.0.0.1:' + process.env.MAILPIT_HTTP_PORT + '/api/v1/'
const password = 'Сосновая тропа у озера 315'
const field = (page, name) => page.locator('[name="' + name + '"]')
const button = (page, name) => page.getByRole('button', { name, exact: true })
const see = (page, text) => page.getByText(text, { exact: true }).first().waitFor()
const settings = (id) => '/app/organizations/' + id + '/settings'
const api = (id) => '/api/v1/organizations/' + id

async function letter(email, path) {
  const deadline = Date.now() + 15000
  while (Date.now() < deadline) {
    const { messages } = await (await fetch(mail + 'messages')).json()
    for (const message of messages.filter((m) => m.To.some((to) => to.Address === email))) {
      const { Text } = await (await fetch(mail + 'message/' + message.ID)).json()
      const link = new URL(Text.trim().split('\n').at(-1))
      assert.equal(link.origin, origin)
      if (link.pathname === path) {
        assert.ok(new URLSearchParams(link.hash.slice(1)).get('token'))
        return link.href
      }
    }
    await delay(200)
  }
  throw new Error('Mailpit did not receive ' + path + ' for ' + email)
}

async function login(page, email) {
  await page.goto('/login')
  await field(page, 'email').fill(email)
  await field(page, 'password').fill(password)
  await button(page, 'Войти').click()
}

async function user(browser, name, width) {
  const context = await browser.newContext({
    baseURL: origin,
    viewport: { width, height: 850 },
  })
  context.setDefaultTimeout(30000)
  await context.route('https://**', (route) => route.abort())
  const page = await context.newPage()
  const email = name.toLowerCase() + '@example.invalid'
  await page.goto('/register')
  for (const [key, value] of Object.entries({
    name,
    email,
    password,
    repeat: password,
  })) {
    await field(page, key).fill(value)
  }
  await button(page, 'Зарегистрироваться').click()
  await page.goto(await letter(email, '/verify-email'))
  await page.locator('form button').click()
  await see(page, 'Email подтверждён. Войдите в кабинет.')
  await login(page, email)
  await field(page, 'organization').fill(name)
  await button(page, 'Создать организацию').click()
  await see(page, 'Удаление организации')
  const id = new URL(page.url()).pathname.split('/').at(-2)
  return { page, email, id }
}

async function invite(owner, guest, role) {
  const { page, id } = owner
  await page.goto('/app/organizations/' + id + '/members')
  await field(page, 'email').fill(guest.email)
  await page.locator('form select').selectOption(role)
  await button(page, 'Пригласить').click()
  const link = await letter(guest.email, '/invitations/accept')
  assert.equal((await guest.page.request.get(api(id))).status(), 404)
  const tab = await guest.page.context().newPage()
  await tab.goto(link)
  await button(tab, 'Принять приглашение').click()
  await tab.waitForURL(settings(id))
  await see(tab, 'Ваша роль · ' + (role === 'admin' ? 'Администратор' : 'Наблюдатель'))
  return tab
}

async function update(tab, status) {
  const response = await tab.evaluate(async () => {
    const id = location.pathname.split('/').at(-2)
    const result = await fetch('/api/v1/organizations/' + id, {
      method: 'PATCH',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ timezone: 'Asia/Yekaterinburg' }),
    })
    return result.status
  })
  assert.equal(response, status)
}

async function checkScenarios(anna, boris, admin, viewer) {
  const headers = { Origin: origin }
  const path = api(anna.id) + '/scenarios'
  const data = { templateId: 'order-confirmation', title: 'Заказы магазина' }
  const created = await admin.request.post(path, { headers, data })
  assert.equal(created.status(), 200)
  const { scenario } = await created.json()
  assert.equal(scenario.revision, 1)
  assert.equal(scenario.updatedBy, 'Boris')
  assert.ok(Date.parse(scenario.updatedAt))
  assert.equal(scenario.texts.agreement, 'Спасибо за согласие!')
  const { members } = await (await admin.request.get(api(anna.id) + '/members')).json()
  const { events } = await (await admin.request.get(api(anna.id) + '/audit')).json()
  const event = events.find((e) => e.action === 'create_scenario' && e.objectId === scenario.id)
  assert.equal(event.organizationId, anna.id)
  assert.equal(event.actorId, members.find((m) => m.email === boris.email).userId)
  assert.equal(event.objectType, 'scenario')
  assert.ok(event.occurredAt && event.success)
  console.log('Scenario creation and audit passed')

  const other = api(boris.id) + '/scenarios'
  const copy = (await (await boris.page.request.post(other, { headers, data })).json()).scenario
  const item = other + '/' + copy.id
  const edit = {
    headers,
    data: {
      title: 'Новая версия',
      expectedRevision: 1,
      texts: { question: '' },
      results: { refusal: { code: 'shop_decline', name: 'Отказ покупателя' } },
    },
  }
  const denied = async () => {
    assert.equal((await viewer.request.post(other, { headers, data })).status(), 403)
    assert.equal((await viewer.request.put(item, edit)).status(), 403)
  }
  await denied()
  assert.equal((await viewer.request.get(item)).status(), 404)
  assert.deepEqual((await (await viewer.request.get(other)).json()).scenarios ?? [], [])
  const wrong = other + '/' + scenario.id
  assert.equal((await admin.request.get(wrong)).status(), 404)
  assert.equal((await admin.request.put(wrong, edit)).status(), 404)
  const original = path + '/' + scenario.id
  const results = await Promise.all([admin, anna.page].map((p) => p.request.put(original, edit)))
  assert.deepEqual(results.map((r) => r.status()).sort(), [200, 409])
  const read = async (page, url) => (await (await page.request.get(url)).json()).scenario
  assert.equal((await read(anna.page, original)).texts.question ?? '', '')
  assert.deepEqual(await read(admin, item), copy)
  assert.deepEqual((await read(admin, original)).results, {
    ...scenario.results,
    ...edit.data.results,
  })
  const invalid = await admin.request.put(original, {
    headers,
    data: {
      ...edit.data,
      expectedRevision: 2,
      results: { question: edit.data.results.refusal },
    },
  })
  assert.equal(invalid.status(), 400)
  const variables = {
    items: [
      {
        name: 'amount',
        type: 'rubles',
        description: 'Сумма',
        example: '21.02',
        required: true,
      },
      { name: 'day', type: 'date', defaultValue: '2028-02-29' },
      { name: 'hour', type: 'time', example: '14:30' },
      { name: 'count', type: 'number', example: '2' },
      { name: 'order', type: 'text', example: '001452' },
    ],
  }
  const texts = {
    ...scenario.texts,
    greeting: '{{agent_name}}, {{organization_name}}.',
    refusal: '{{amount}} {{day}}',
  }
  const saved = await admin.request.put(original, {
    headers,
    data: { title: 'Новая версия', texts, expectedRevision: 2, variables },
  })
  assert.equal(saved.status(), 200)
  assert.deepEqual((await read(admin, original)).results.refusal, edit.data.results.refusal)
  assert.deepEqual(
    (await read(admin, original)).variables.items,
    variables.items.map((v) => ({
      description: '',
      required: false,
      example: '',
      defaultValue: '',
      ...v,
    })),
  )
  const preview = (page, url, values, expectedRevision = 3, agentId) =>
    page.request.post(url + '/preview', {
      headers,
      data: { expectedRevision, values, agentId },
    })
  assert.equal((await preview(viewer, item, {})).status(), 404)
  assert.equal((await preview(admin, wrong, {})).status(), 404)
  assert.equal((await preview(admin, original, {}, 2)).status(), 409)
  const bad = await (await preview(admin, original, { amount: 'private' })).json()
  assert.equal(bad.step, 'refusal')
  assert.equal(bad.field, 'amount')
  assert.ok(!JSON.stringify(bad).includes('private') && !Object.keys(bad.replies ?? {}).length)
  const ok = await (
    await preview(admin, original, {
      amount: '21.02',
      agent_name: 'X',
      organization_name: 'Y',
    })
  ).json()
  assert.equal(ok.replies.question, 'Алиса, Anna. Подтверждаете заказ?')
  assert.equal(ok.replies.refusal, '21 рубль 2 копейки 2028-02-29')
  console.log('Scenario permissions and concurrent saves passed')
  await checkScenarioEditor(admin, anna.id, original)
  await checkJsonEditor(admin, viewer, anna.id, boris.id, item)
  return async () => {
    await denied()
    // Operators have no access to the organization directory.
    assert.deepEqual(await read(viewer, item), { ...copy, updatedBy: '' })
    assert.equal((await preview(viewer, item, {}, 1)).status(), 200)
    const agentsIn = async (org) =>
      (await (await admin.request.get(api(org) + '/agents')).json()).agents
    const values = { amount: '5', agent_name: 'Подмена' }
    const foreign = (await agentsIn(boris.id))[0].id
    assert.equal((await preview(admin, original, values, 3, foreign)).status(), 404)
    const own = (await agentsIn(anna.id)).find((a) => a.name === 'Анна').id
    const selected = await (await preview(admin, original, values, 3, own)).json()
    assert.equal(selected.replies.question, 'Анна, Anna. Подтверждаете заказ?')
    const tab = await admin.context().newPage()
    await tab.goto('/app/organizations/' + anna.id + '/scenarios/' + scenario.id)
    await tab.getByLabel('Имя агента для проверки').selectOption(own)
    await button(tab, 'Проверить подстановку').click()
    await see(tab, 'Отказ · amount · Заполните обязательное поле')
    await button(tab, 'Заполнить примерами').click()
    await button(tab, 'Проверить подстановку').click()
    await see(tab, 'Анна, Anna. Подтверждаете заказ?')
    await see(tab, '21 рубль 2 копейки 2028-02-29')
    assert.equal(await field(tab, 'test-0').inputValue(), '21.02')
    await tab.close()
    assert.ok((await (await viewer.request.get(other)).json()).scenarios.some((s) => s.id === copy.id))
    const custom = await boris.page.request.post(other, {
      headers,
      data: { templateId: 'custom', title: 'Проверка оператором' },
    })
    const operatorTab = await viewer.context().newPage()
    const customId = (await custom.json()).scenario.id
    await operatorTab.goto('/app/organizations/' + boris.id + '/scenarios/' + customId)
    await see(operatorTab, 'question · transitions.silence · Не задана обработка молчания')
    assert.equal(await button(operatorTab, 'Сохранить черновик').count(), 0)
    await button(operatorTab, 'Проверить подстановку').click()
    await see(operatorTab, 'Здравствуйте! Вам удобно говорить?')
    await operatorTab.close()
  }
}

async function checkScenarioEditor(admin, org, original) {
  const tab = await admin.context().newPage()
  const base = '/app/organizations/' + org + '/scenarios'
  await tab.goto(base)
  await see(tab, 'Новая версия')
  await tab.getByRole('link', { name: 'Шаблоны' }).click()
  await see(tab, 'Подтверждение заказа')
  await field(tab, 'title').fill('Покупки')
  await button(tab, 'Создать черновик').click()
  await tab.waitForURL(/scenarios\/[a-f0-9-]{36}$/)
  await field(tab, 'question').waitFor()
  assert.equal(await field(tab, 'question').inputValue(), 'Подтверждаете заказ?')
  const texts = {
    greeting: 'Добрый день!',
    question: 'Заказ верный?',
    clarification: 'Скажите да или нет.',
    agreement: 'Спасибо!',
    refusal: 'Понятно.',
    undecided: '',
    'agreement-code': 'buyer_yes',
    'agreement-name': 'Покупатель согласен',
    'refusal-code': 'buyer_no',
    'refusal-name': 'Покупатель отказался',
    'undecided-code': 'pending',
    'undecided-name': 'Ответ не получен',
  }
  for (const [key, value] of Object.entries(texts)) await field(tab, key).fill(value)
  await button(tab, 'Сохранить черновик').click()
  await see(tab, 'Черновик сохранён')
  await tab.reload()
  for (const [key, value] of Object.entries(texts))
    assert.equal(await field(tab, key).inputValue(), value)
  await field(tab, 'undecided').fill('Уточним позже.')
  await see(tab, 'Черновик сохранён')
  await tab.reload()
  assert.equal(await field(tab, 'undecided').inputValue(), 'Уточним позже.')
  assert.equal(
    (await (await admin.request.get(original)).json()).scenario.texts.greeting,
    '{{agent_name}}, {{organization_name}}.',
  )
  await field(tab, 'question').fill('Сохранить заказ?')
  await tab.getByRole('link', { name: '← Все сценарии' }).click()
  const row = tab.getByRole('row').filter({ hasText: 'Покупки' })
  await row.waitFor()
  assert.deepEqual(await row.locator('td').allTextContents(), [
    'Покупки',
    'Scripted',
    '—',
    '0',
    'Черновик',
  ])
  await row.getByRole('link').click()
  assert.equal(await field(tab, 'question').inputValue(), 'Сохранить заказ?')
  await button(tab, 'Добавить переменную').click()
  await field(tab, 'variable-0').fill('order_id')
  await field(tab, 'example-0').fill('001452')
  await button(tab, 'Добавить переменную').click()
  await field(tab, 'variable-1').fill('text')
  await field(tab, 'question').fill('Заказ {{order_id}}?')
  await button(tab, 'Сохранить черновик').click()
  await see(tab, 'Черновик сохранён')
  await tab.reload()
  await button(tab, 'Заполнить примерами').click()
  await button(tab, 'Проверить подстановку').click()
  await see(tab, 'Добрый день! Заказ 001452?')
  await field(tab, 'test-0').fill('Я'.repeat(4090))
  await button(tab, 'Проверить подстановку').click()
  await see(tab, 'Приветствие и вопрос · Текст реплики · Реплика превышает 8192 байта')
  // Model a draft loaded before the results field was introduced.
  const endpoint = api(org) + '/scenarios/' + tab.url().split('/').pop()
  await tab.route(
    '**' + endpoint,
    async (route) => {
      const response = await route.fetch()
      const json = await response.json()
      delete json.scenario.results
      await route.fulfill({ response, json })
    },
    { times: 1 },
  )
  await tab.reload()
  assert.equal(await field(tab, 'agreement-code').inputValue(), '')
  await field(tab, 'greeting').fill('Здравствуйте!')
  const update = tab.waitForRequest((r) => r.method() === 'PUT' && r.url().endsWith(endpoint))
  await button(tab, 'Сохранить черновик').click()
  assert.deepEqual((await update).postDataJSON().results ?? {}, {})
  await see(tab, 'Черновик сохранён')
  await tab.close()
  console.log('Scenario template and independent drafts passed')
}

async function checkJsonEditor(admin, viewer, org, foreignOrg, foreignItem) {
  const headers = { Origin: origin }
  const list = api(org) + '/scenarios'
  const post = async (url, data, status = 200) => {
    const response = await admin.request.post(url, { headers, data })
    assert.equal(response.status(), status)
    return status === 200 ? (await response.json()).scenario : undefined
  }
  const read = async (url) => (await (await admin.request.get(url)).json()).scenario
  const putSource = (url, data) => admin.request.put(url + '/source', { headers, data })

  const blank = await post(list, { templateId: 'custom', title: 'С нуля' })
  assert.ok(!blank.formAvailable && !blank.sourceInvalid)
  assert.equal(blank.validation.canPublish, true)
  assert.ok(blank.validation.warnings.some((w) => w.field === 'transitions.silence'))
  const example = JSON.parse(blank.source)
  assert.equal(example.nodes[example.start_node].type, 'message')
  const graph = {
    start_node: 'hello',
    max_clarifications: 2,
    nodes: {
      hello: { type: 'message', text: 'Добрый день', next: 'ask' },
      ask: {
        type: 'question',
        text: 'Вам удобно?',
        transitions: { yes: 'done', no: 'bye', unknown: 'again', repeat: 'ask', silence: 'again' },
      },
      again: {
        type: 'question',
        text: 'Повторите, да или нет?',
        transitions: { yes: 'done', no: 'bye', unknown: 'bye', silence: 'bye' },
      },
      done: { type: 'finish', text: 'Спасибо', result: { code: 'agreed', name: 'Согласие' } },
      bye: { type: 'finish', text: 'До свидания' },
    },
  }
  const imported = await post(list, {
    templateId: 'custom',
    title: 'Импорт',
    source: JSON.stringify({ ...graph, editor: { layout: { hello: [10, 20] } } }),
  })
  assert.equal(imported.validation.canPublish, false)
  assert.equal(imported.validation.error.step, 'bye')
  assert.equal(imported.validation.error.field, 'result')
  assert.deepEqual(JSON.parse(imported.source), {
    ...graph,
    editor: { layout: { hello: [10, 20] } },
  })
  await post(list, { templateId: 'order-confirmation', title: 'Два источника', source: '{}' }, 400)
  await post(list, { templateId: 'custom', title: 'Ноль', source: 'a\u0000b' }, 400)

  const unfinished = '{"start_node": "a", "nodes": {'
  const broken = await post(list, { templateId: 'custom', title: 'Черновик', source: unfinished })
  assert.ok(broken.sourceInvalid && !broken.formAvailable)
  assert.equal((await read(list + '/' + broken.id)).source, unfinished)

  const fresh = await post(list, { templateId: 'order-confirmation', title: 'Круг' })
  assert.ok(fresh.formAvailable)
  const url = list + '/' + fresh.id
  const roundTrip = await (
    await putSource(url, { expectedRevision: 1, source: fresh.source })
  ).json()
  assert.ok(!roundTrip.requiresConfirmation)
  assert.deepEqual(roundTrip.scenario.texts, fresh.texts)
  assert.deepEqual(roundTrip.scenario.results, fresh.results)
  assert.equal(roundTrip.scenario.source, fresh.source)
  assert.equal(roundTrip.scenario.formAvailable, true)

  const base = JSON.parse(fresh.source)
  const custom = JSON.stringify({
    ...base,
    nodes: { ...base.nodes, extra: { type: 'finish', text: 'x' } },
  })
  const asked = await (await putSource(url, { expectedRevision: 2, source: custom })).json()
  assert.ok(asked.requiresConfirmation && !asked.scenario)
  assert.equal((await read(url)).revision, 2)
  assert.ok((await read(url)).formAvailable)
  const half = await (await putSource(url, { expectedRevision: 2, source: unfinished })).json()
  assert.ok(
    !half.requiresConfirmation && half.scenario.sourceInvalid && !half.scenario.formAvailable,
  )
  const stale = await putSource(url, { expectedRevision: 2, source: custom, confirmCustom: true })
  assert.equal(stale.status(), 409)
  const saved = await (
    await putSource(url, { expectedRevision: 3, source: custom, confirmCustom: true })
  ).json()
  assert.ok(!saved.scenario.sourceInvalid && !saved.scenario.formAvailable)
  assert.ok(JSON.parse(saved.scenario.source).nodes.extra)
  const form = await admin.request.put(url, {
    headers,
    data: { title: 'Круг', expectedRevision: 4, texts: fresh.texts },
  })
  assert.equal(form.status(), 400)

  const second = await post(url + '/duplicate', { title: 'Копия круга' })
  assert.notEqual(second.id, fresh.id)
  assert.equal(second.revision, 1)
  assert.equal(second.source, saved.scenario.source)
  await post(list + '/' + second.id + '/duplicate', { title: '' }, 400)
  const renamed = await admin.request.put(list + '/' + second.id, {
    headers,
    data: { title: 'Другое', expectedRevision: 1 },
  })
  assert.equal(renamed.status(), 200)
  assert.equal((await read(url)).title, 'Круг')
  assert.equal((await read(url)).revision, 4)
  await post(list + '/' + foreignItem.split('/').at(-1) + '/duplicate', { title: 'Чужая' }, 404)
  await post(api(foreignOrg) + '/scenarios/' + fresh.id + '/duplicate', { title: 'Чужая' }, 404)
  assert.equal(
    (
      await viewer.request.post(foreignItem + '/duplicate', { headers, data: { title: 'Копия' } })
    ).status(),
    403,
  )
  assert.equal(
    (
      await viewer.request.put(foreignItem + '/source', {
        headers,
        data: { expectedRevision: 1, source: '{}' },
      })
    ).status(),
    403,
  )
  console.log('JSON editor API, duplicates and isolation passed')

  const tab = await admin.context().newPage()
  const scenarios = '/app/organizations/' + org + '/scenarios'
  await tab.goto(scenarios + '/templates')
  await field(tab, 'custom-title').fill('Расширенный')
  await button(tab, 'Создать в JSON-редакторе').click()
  await tab.waitForURL(/scenarios\/[a-f0-9-]{36}$/)
  await field(tab, 'source').waitFor()
  assert.ok((await field(tab, 'source').inputValue()).includes('"start_node"'))
  assert.equal(await button(tab, 'Форма').isDisabled(), true)
  await see(tab, 'question · transitions.silence · Не задана обработка молчания')
  await button(tab, 'Проверить подстановку').click()
  await see(tab, 'Здравствуйте! Вам удобно говорить?')
  const typed = '{"start_node": "a",'
  await field(tab, 'source').fill(typed)
  await button(tab, 'Сохранить JSON').click()
  await see(tab, 'JSON не разобран. Текст сохранён как черновик. Исправьте его и сохраните снова.')
  await tab.reload()
  assert.equal(await field(tab, 'source').inputValue(), typed)
  await tab.getByText(/байт .*Ошибка синтаксиса JSON/).waitFor()
  await field(tab, 'source').fill(JSON.stringify(graph, null, 2))
  await button(tab, 'Сохранить JSON').click()
  await see(tab, 'JSON сохранён')

  const viaForm = await post(list, { templateId: 'order-confirmation', title: 'Через форму' })
  await tab.goto(scenarios + '/' + viaForm.id)
  await field(tab, 'mode').selectOption('hybrid')
  await field(tab, 'greeting').fill('Добрый вечер!')
  await see(tab, 'Черновик сохранён')
  await button(tab, 'JSON').click()
  const text = await field(tab, 'source').inputValue()
  assert.equal(JSON.parse(text).mode, 'hybrid')
  assert.ok(text.includes('Добрый вечер!'))
  await button(tab, 'Сохранить JSON').click()
  await see(tab, 'JSON сохранён')
  await button(tab, 'Форма').click()
  assert.equal(await field(tab, 'greeting').inputValue(), 'Добрый вечер!')
  await tab.reload()
  assert.equal(await field(tab, 'greeting').inputValue(), 'Добрый вечер!')

  const stored = JSON.parse(text)
  const changed = {
    ...stored,
    nodes: { ...stored.nodes, extra: { type: 'finish', text: 'Новый конец' } },
  }
  await button(tab, 'JSON').click()
  await field(tab, 'source').fill(JSON.stringify(changed))
  await button(tab, 'Сохранить JSON').click()
  await see(tab, 'Граф станет пользовательским')
  await button(tab, 'Отмена').click()
  await tab.reload()
  assert.equal(await field(tab, 'greeting').inputValue(), 'Добрый вечер!')
  await button(tab, 'JSON').click()
  assert.ok(!(await field(tab, 'source').inputValue()).includes('Новый конец'))
  await field(tab, 'source').fill(JSON.stringify(changed))
  await button(tab, 'Сохранить JSON').click()
  const before = tab.url()
  await button(tab, 'Создать копию с этим JSON').click()
  await tab.waitForURL((url) => url.href !== before)
  await field(tab, 'source').waitFor()
  assert.ok((await field(tab, 'source').inputValue()).includes('Новый конец'))
  await tab.goto(scenarios + '/' + viaForm.id)
  await field(tab, 'greeting').waitFor()
  await button(tab, 'JSON').click()
  assert.ok(!(await field(tab, 'source').inputValue()).includes('Новый конец'))
  await field(tab, 'source').fill(JSON.stringify(changed))
  await button(tab, 'Сохранить JSON').click()
  await button(tab, 'Сохранить граф').click()
  await see(tab, 'JSON сохранён')
  assert.equal(await button(tab, 'Форма').isDisabled(), true)
  await tab.reload()
  assert.ok((await field(tab, 'source').inputValue()).includes('Новый конец'))
  const previous = tab.url()
  await button(tab, 'Дублировать').click()
  await tab.waitForURL((url) => url.href !== previous)
  await field(tab, 'title').waitFor()
  assert.equal(await field(tab, 'title').inputValue(), 'Через форму (копия)')
  await tab.close()
  console.log('JSON editor in Chromium passed')
}

async function checkAgents(browser, anna, boris, admin, viewer) {
  const catalog = async (page, org) => {
    const response = await page.request.get(api(org) + '/model-catalog')
    assert.equal(response.status(), 200)
    return (await response.json()).models
  }
  for (const [page, org] of [
    [admin, anna.id],
    [boris.page, boris.id],
    [viewer, boris.id],
  ]) {
    const models = await catalog(page, org)
    assert.deepEqual(
      models.map((m) => m.id),
      [
        'whisper-small',
        'silero-v5-6-ru',
        'rusmind-4.7',
        'other-asr',
        'other-llm',
        'offline',
        'other-tts',
      ],
    )
    const sample = (model, voice) =>
      page.request.get(api(org) + '/model-catalog/' + model + '/voices/' + voice + '/sample')
    const first = await sample('silero-v5-6-ru', 'eugene')
    assert.equal(first.status(), 200)
    const second = await sample('silero-v5-6-ru', 'aidar')
    assert.equal(second.status(), 200)
    assert.notEqual((await first.json()).wav, (await second.json()).wav)
    assert.equal((await sample('offline', 'aidar')).status(), 404)
    assert.equal((await sample('other-tts', 'test')).status(), 404)
    assert.ok(models.every((m) => m.language === 'ru' && m.unit))
    assert.deepEqual(
      models[1].voices.map((v) => v.id),
      ['eugene', 'aidar'],
    )
  }
  const agents = api(anna.id) + '/agents'
  const draft = {
    title: 'Продажи Москва №3',
    name: 'Анна',
    description: 'Заказы',
  }
  const speech = {
    language: 'ru',
    voice: 'aidar',
    asr: 'whisper-small',
    tts: 'silero-v5-6-ru',
    llm: 'rusmind-4.7',
    speedPercent: 110,
    pitchSemitones: -2,
  }
  const created = await admin.request.post(agents, {
    headers: { Origin: origin },
    data: { ...draft, speech },
  })
  assert.equal(created.status(), 200)
  const { agent } = await created.json()
  const saved = await (await anna.page.request.get(agents + '/' + agent.id)).json()
  assert.deepEqual(saved.agent, {
    scenarioCount: 0,
    published: null,
    updatedBy: 'Boris',
    updatedAt: agent.updatedAt,
    ...draft,
    speech,
    behavior: {
      allowInterruption: true,
      responseTimeoutSeconds: 15,
      maxDurationMinutes: 5,
      classificationContext: '',
    },
    id: agent.id,
    revision: 1,
    status: 'draft',
  })
  const { members } = await (await admin.request.get(api(anna.id) + '/members')).json()
  const { events } = await (await admin.request.get(api(anna.id) + '/audit')).json()
  const event = events.find((e) => e.action === 'create_agent' && e.objectId === agent.id)
  assert.equal(event.organizationId, anna.id)
  assert.equal(event.actorId, members.find((m) => m.email === boris.email).userId)
  assert.equal(event.objectType, 'agent')
  assert.ok(event.success && event.occurredAt)

  const headers = { Origin: origin }
  const invalid = await admin.request.post(agents, {
    headers,
    data: { ...draft, description: 'я'.repeat(4097) },
  })
  assert.equal(invalid.status(), 400)
  const edit = { headers, data: { ...draft, expectedRevision: 1 } }
  const otherAgents = api(boris.id) + '/agents'
  const wrong = otherAgents + '/' + agent.id
  assert.equal((await admin.request.get(wrong)).status(), 404)
  assert.equal((await admin.request.put(wrong, edit)).status(), 404)
  const writes = await Promise.all(
    [admin, anna.page].map((p) => p.request.put(agents + '/' + agent.id, edit)),
  )
  assert.deepEqual(writes.map((r) => r.status()).sort(), [200, 409])

  assert.deepEqual(
    (await (await admin.request.get(agents + '/' + agent.id)).json()).agent.speech,
    speech,
  )
  for (const invalid of [
    { voice: 'unknown' },
    { language: 'en' },
    { asr: speech.llm },
    { llm: 'private' },
    { tts: 'offline' },
    { speedPercent: 130 },
    { pitchSemitones: 5 },
  ]) {
    const response = await admin.request.put(agents + '/' + agent.id, {
      headers,
      data: {
        ...draft,
        expectedRevision: 2,
        speech: { ...speech, ...invalid },
      },
    })
    assert.equal(response.status(), 400)
  }
  const url = agents + '/' + agent.id
  const read = async () => (await (await admin.request.get(url)).json()).agent
  const change = (expectedRevision, behavior) =>
    admin.request.put(url, {
      headers,
      data: { ...draft, expectedRevision, behavior },
    })
  const minimum = {
    allowInterruption: false,
    responseTimeoutSeconds: 1,
    maxDurationMinutes: 1,
    classificationContext: 'ПВЗ — пункт выдачи заказов.',
  }
  assert.equal((await change(2, minimum)).status(), 200)
  assert.deepEqual((await read()).behavior, minimum)
  for (const invalid of [
    { responseTimeoutSeconds: 0 },
    { responseTimeoutSeconds: 61 },
    { maxDurationMinutes: 0 },
    { maxDurationMinutes: 61 },
    { classificationContext: 'я'.repeat(4097) },
    { classificationContext: 'x\0' },
  ]) {
    assert.equal((await change(3, invalid)).status(), 400)
  }
  assert.deepEqual((await read()).behavior, minimum)
  assert.equal((await change(3, { responseTimeoutSeconds: 60 })).status(), 200)
  assert.deepEqual((await read()).behavior, {
    ...minimum,
    responseTimeoutSeconds: 60,
  })
  const context = 'я'.repeat(4095) + '📦'
  assert.equal(
    (
      await change(4, {
        maxDurationMinutes: 60,
        classificationContext: context,
      })
    ).status(),
    200,
  )
  assert.equal((await change(5)).status(), 200)
  assert.deepEqual((await read()).behavior, {
    allowInterruption: false,
    responseTimeoutSeconds: 60,
    maxDurationMinutes: 60,
    classificationContext: context,
  })
  const audit = await admin.request.get(api(anna.id) + '/audit')
  assert.equal(audit.status(), 200)
  assert.ok(!(await audit.text()).includes(minimum.classificationContext))
  const publish = (page, path, expectedRevision) =>
    page.request.post(path + '/publish', {
      headers,
      data: { expectedRevision, comment: 'Выпуск' },
    })
  assert.equal((await publish(admin, wrong, 6)).status(), 404)
  assert.equal((await publish(admin, url, 5)).status(), 409)
  const oversized = await admin.request.post(url + '/publish', {
    headers,
    data: { expectedRevision: 6, comment: 'я'.repeat(4097) },
  })
  assert.equal(oversized.status(), 400)
  const releases = await Promise.all([admin, anna.page].map((p) => publish(p, url, 6)))
  assert.deepEqual(
    releases.map((r) => r.status()),
    [200, 200],
  )
  const firstRelease = await read()
  assert.equal(firstRelease.status, 'published')
  assert.equal(firstRelease.published.number, 1)
  assert.equal(firstRelease.published.comment, 'Выпуск')
  assert.ok(firstRelease.published.author && firstRelease.published.publishedAt)
  assert.deepEqual(firstRelease.published.speech, speech)
  assert.deepEqual(firstRelease.published.behavior, firstRelease.behavior)
  const log = await (await admin.request.get(api(anna.id) + '/audit')).json()
  assert.deepEqual(
    log.events
      .filter((e) => e.action === 'publish_agent' && e.objectId === agent.id)
      .map((e) => e.objectVersion),
    [1],
  )
  assert.ok(!JSON.stringify(log).includes(context))
  const adminList = await admin.context().newPage()
  const path = (org) => '/app/organizations/' + org + '/agents'
  await adminList.goto(path(anna.id))
  await see(adminList, draft.title)
  const tab = await boris.page.context().newPage()
  await tab.goto(settings(boris.id))
  await tab.getByRole('link', { name: 'Агенты' }).click()
  await see(tab, 'Агентов пока нет.')
  assert.equal(await tab.locator('nav [aria-current="page"]').count(), 1)
  await button(tab, 'Создать агента').click()
  for (const [key, value] of Object.entries(draft)) await field(tab, key).fill(value)
  await button(tab, 'Сохранить черновик').click()
  await tab.waitForURL(/agents\/[a-f0-9-]{36}$/)
  const id = new URL(tab.url()).pathname.split('/').at(-1)
  const listen = async (page) => {
    await button(page, 'Прослушать образец').click()
    await page.waitForFunction(() => {
      const audio = document.querySelector('audio')
      return audio?.currentTime > 0 && !audio.error
    })
  }
  assert.equal(await field(tab, 'language').inputValue({ timeout: 3000 }), 'ru')
  const initial = (await (await tab.request.get(otherAgents + '/' + id)).json()).agent.speech
  assert.equal(initial.voice, 'eugene')
  assert.equal(initial.asr, speech.asr)
  assert.equal(initial.tts, speech.tts)
  assert.equal(initial.llm, speech.llm)
  const synthesize = async (page, text) => {
    await field(page, 'previewText').fill(text)
    await button(page, 'Прослушать свой текст').click()
    await page.waitForFunction(() => {
      const audio = document.querySelector('audio[aria-label="Свой текст"]')
      return audio?.currentTime > 0 && !audio.error
    })
  }
  await synthesize(tab, 'Привет')
  const interrupt = field(tab, 'allowInterruption')
  assert.ok(await interrupt.isChecked())
  await interrupt.uncheck()
  for (const [key, initial, next] of [
    ['responseTimeoutSeconds', '15', '60'],
    ['maxDurationMinutes', '5', '1'],
  ]) {
    const input = field(tab, key)
    assert.equal(await input.inputValue(), initial)
    for (const invalid of ['0', '61', '1.5', '']) {
      await input.fill(invalid)
      assert.ok(await input.evaluate((el) => el.matches(':invalid')))
    }
    await input.fill(next)
  }
  const instructions = field(tab, 'classificationContext')
  await instructions.fill(context)
  assert.equal(await instructions.inputValue(), context)
  await instructions.fill(context + 'я')
  assert.ok(await instructions.evaluate((el) => el.matches(':invalid')))
  await instructions.fill(minimum.classificationContext)
  await field(tab, 'voice').selectOption({ label: 'Айдар · silero-v5-6-ru' })
  await listen(tab)
  await tab.getByText('Расширенные настройки', { exact: true }).click()
  await field(tab, 'asr').selectOption('other-asr')
  await field(tab, 'llm').selectOption('other-llm')
  await field(tab, 'tts').selectOption('other-tts')
  await see(tab, 'Для этого голоса нет стандартного образца.')
  assert.equal(await field(tab, 'speedPercent').count(), 0)
  assert.equal(await field(tab, 'pitchSemitones').count(), 0)
  await field(tab, 'tts').selectOption('silero-v5-6-ru')
  await field(tab, 'voice').selectOption({ label: 'Айдар · silero-v5-6-ru' })
  await field(tab, 'speedPercent').fill('110')
  await field(tab, 'pitchSemitones').fill('-2')
  await listen(tab)
  assert.ok(await tab.locator('audio').evaluate((a) => a.playbackRate > 1.2 && a.duration > 1.1))
  await synthesize(tab, 'Заказ')
  await field(tab, 'previewText').fill('Сбой')
  await button(tab, 'Прослушать свой текст').click()
  await see(tab, 'Синтез выбранным голосом недоступен. Попробуйте позже.')
  assert.equal(await tab.locator('audio[src]').count(), 0)
  await field(tab, 'description').fill('Доставка')
  const changed = await boris.page.request.patch(api(boris.id), {
    headers,
    data: { name: 'Boris Shop' },
  })
  assert.equal(changed.status(), 200)
  await tab.evaluate(() => window.dispatchEvent(new Event('focus')))
  await tab.getByRole('button', { name: /Boris Shop/ }).waitFor()
  assert.equal(await field(tab, 'description').inputValue(), 'Доставка')
  await button(tab, 'Сохранить черновик').click()
  await see(tab, 'Черновик сохранён')
  await tab.reload()
  await field(tab, 'name').waitFor()
  assert.equal(await interrupt.isChecked(), false)
  assert.equal(await field(tab, 'responseTimeoutSeconds').inputValue(), '60')
  assert.equal(await field(tab, 'maxDurationMinutes').inputValue(), '1')
  assert.equal(
    await field(tab, 'classificationContext').inputValue(),
    minimum.classificationContext,
  )
  for (const [key, value] of Object.entries({
    ...draft,
    description: 'Доставка',
  }))
    assert.equal(await field(tab, key).inputValue(), value)
  await tab.getByText('Расширенные настройки', { exact: true }).click()
  for (const [key, value] of Object.entries({
    asr: 'other-asr',
    llm: 'other-llm',
    tts: speech.tts,
    speedPercent: '110',
    pitchSemitones: '-2',
  }))
    assert.equal(await field(tab, key).inputValue(), value)
  assert.equal(
    await field(tab, 'voice').locator('option:checked').innerText(),
    'Айдар · silero-v5-6-ru',
  )
  // A catalog refresh must not select a replacement for a previously saved provider.
  const catalogPath = '**/organizations/' + boris.id + '/model-catalog'
  await tab.route(catalogPath, async (route) => {
    const response = await route.fetch()
    const { models } = await response.json()
    const available = models.filter((m) => m.id !== 'other-asr')
    delete available.find((m) => m.id === speech.tts).pitchSemitones
    await route.fulfill({ response, json: { models: available } })
  })
  await tab.reload()
  await tab.getByText('Расширенные настройки', { exact: true }).click()
  assert.equal(await field(tab, 'asr').inputValue(), 'other-asr')
  await field(tab, 'asr').selectOption(speech.asr)
  assert.equal(await field(tab, 'pitchSemitones').count(), 0)
  await button(tab, 'Сбросить неподдерживаемые параметры').click({ timeout: 3000 })
  await button(tab, 'Сохранить черновик').click()
  await see(tab, 'Черновик сохранён')
  const reset = (await (await tab.request.get(otherAgents + '/' + id)).json()).agent.speech
  assert.equal(reset.pitchSemitones, undefined)
  assert.equal(reset.speedPercent, 110)
  assert.equal(reset.llm, 'other-llm')
  await tab.unroute(catalogPath)
  await tab.getByRole('link', { name: 'Агенты', exact: true }).click()
  await field(tab, 'search').fill('нет совпадений')
  await see(tab, 'Агенты не найдены.')
  await field(tab, 'search').fill('мОСКВА')
  await tab.getByLabel('Состояние').selectOption('published')
  await see(tab, 'Агенты не найдены.')
  await tab.getByLabel('Состояние').selectOption('draft')
  await tab.getByText(draft.title, { exact: true }).click()
  await tab.waitForURL('**/agents/' + id)
  const list = async (page, path) => (await (await page.request.get(path)).json()).agents ?? []
  assert.deepEqual(
    (await list(admin, agents)).map((a) => a.id),
    [agent.id],
  )
  assert.deepEqual(
    (await list(tab, otherAgents)).map((a) => a.id),
    [id],
  )
  await adminList.reload()
  await see(adminList, 'Заказы')
  assert.equal(await adminList.getByText('Доставка').count(), 0)
  const item = otherAgents + '/' + id
  const denied = async () => {
    assert.equal((await publish(viewer, item, 1)).status(), 403)
    assert.equal((await viewer.request.post(otherAgents, { headers, data: draft })).status(), 403)
    assert.equal(
      (
        await viewer.request.put(item, {
          headers,
          data: { ...edit.data, behavior: minimum },
        })
      ).status(),
      403,
    )
  }
  const preview = (page, org, text, settings = speech, requestId) =>
    page.request.post(api(org) + '/voice-preview', {
      headers,
      data: { speech: settings, text, requestId },
    })
  assert.equal((await preview(viewer, boris.id, 'Заказ')).status(), 403)
  for (const settings of [{ tts: 'offline' }, { voice: 'test' }, { speedPercent: 126 }]) {
    assert.equal((await preview(admin, anna.id, 'Заказ', { ...speech, ...settings })).status(), 400)
  }
  for (const text of ['  ', 'я'.repeat(201), 'а\0б']) {
    assert.equal((await preview(admin, anna.id, text)).status(), 400)
  }
  const spoken = await preview(admin, anna.id, 'Заказ', speech, 'retry')
  assert.equal((await preview(admin, anna.id, 'Заказ', speech, 'retry')).status(), 409)
  assert.equal(spoken.status(), 200)
  assert.equal(Buffer.from((await spoken.json()).wav, 'base64').toString('ascii', 0, 4), 'RIFF')
  assert.deepEqual(await list(viewer, otherAgents), [])
  assert.equal((await viewer.request.get(item)).status(), 404)
  await denied()
  const reader = await viewer.context().newPage()
  await reader.goto(path(boris.id))
  await see(reader, 'Агентов пока нет.')
  await listen(reader)
  assert.equal(await field(reader, 'previewText').count(), 0)
  assert.equal(await button(reader, 'Создать агента').count(), 0)
  const fresh = await browser.newContext({ baseURL: origin })
  try {
    const page = await fresh.newPage()
    await page.goto(path(anna.id))
    await field(page, 'email').fill(boris.email)
    await field(page, 'password').fill(password)
    await button(page, 'Войти').click()
    await see(page, draft.title)
    await page.getByText(draft.title, { exact: true }).click()
    await field(page, 'name').waitFor()
    assert.equal(await field(page, 'name').inputValue(), draft.name)
  } finally {
    await fresh.close()
  }
  const next = { ...draft, expectedRevision: 6, name: 'Ирина' }
  assert.equal((await admin.request.put(url, { headers, data: next })).status(), 200)
  const [release, save] = await Promise.all([
    publish(anna.page, url, 7),
    admin.request.put(url, { headers, data: { ...next, expectedRevision: 7, name: 'Елена' } }),
  ])
  assert.equal(save.status(), 200)
  assert.ok([200, 409].includes(release.status()))
  const raced = await read()
  assert.equal(raced.name, 'Елена')
  assert.equal(raced.published.name, release.ok() ? 'Ирина' : draft.name)
  assert.ok(raced.hasUnpublishedChanges)
  // Restore the name used in the scenario preview fixture.
  assert.equal((await change(raced.revision)).status(), 200)
  const review = button(tab, 'Проверить перед публикацией')
  await review.click({ timeout: 4000 })
  await see(tab, 'Модели и голос совместимы.')
  await field(tab, 'publicationComment').fill('Первая версия')
  await button(tab, 'Подтвердить публикацию').click()
  await see(tab, 'Первая версия')
  const current = async () => (await (await tab.request.get(item)).json()).agent
  const published = await current()
  assert.equal(published.published.speech.voice, 'aidar')
  assert.equal(published.published.name, draft.name)
  assert.equal(published.published.behavior.classificationContext, minimum.classificationContext)
  const update = async (data) => {
    const expectedRevision = (await current()).revision
    const response = await tab.request.put(item, {
      headers,
      data: { ...draft, description: 'Доставка', expectedRevision, ...data },
    })
    assert.equal(response.status(), 200)
    return (await response.json()).agent
  }
  assert.equal((await update({ title: 'Новый заголовок' })).hasUnpublishedChanges, false)
  const edited = await update({ speech: initial })
  assert.ok(edited.hasUnpublishedChanges)
  assert.deepEqual(edited.published, published.published)
  const visible = (await (await viewer.request.get(item)).json()).agent
  assert.equal(visible.speech.voice, 'aidar')
  assert.ok(!visible.revision && !visible.updatedAt && !visible.hasUnpublishedChanges)
  assert.equal((await list(viewer, otherAgents))[0].speech.voice, 'aidar')
  await tab.reload()
  await review.click()
  await see(tab, 'aidar')
  await see(tab, 'eugene')
  await update({ name: 'Евгений' })
  await button(tab, 'Подтвердить публикацию').click()
  await see(tab, 'Черновик изменился. Загрузите новую редакцию и проверьте её снова.')
  await button(tab, 'Загрузить новую редакцию').click()
  await review.click()
  await button(tab, 'Подтвердить публикацию').click()
  await see(tab, 'Опубликована версия 2')
  assert.equal((await current()).published.name, 'Евгений')
  await update({ name: 'Незавершённая правка' })
  await tab.reload()
  await checkHistoryAccess(viewer, item, false)
  await checkHistory(tab, item, 'agent', agents + '/' + id)
  // Return to the operator's preview settings without changing v3.
  assert.equal((await update({ speech: reset })).published.speech.voice, 'aidar')
  return async () => {
    await denied()
    await catalog(reader, boris.id)
    const operator = (await (await reader.request.get(item)).json()).agent
    await checkHistoryAccess(reader, item, true)
    assert.equal(operator.published.author, 'Boris')
    await reader.goto(tab.url())
    await see(reader, 'Доставка')
    await button(reader, 'История версий').click()
    await reader.locator('.history table').waitFor()
    assert.equal(await reader.locator('.history table button').count(), 0)
    assert.ok(await field(reader, 'allowInterruption').isDisabled())
    assert.equal(
      await field(reader, 'classificationContext').inputValue(),
      minimum.classificationContext,
    )
    await listen(reader)
    await synthesize(reader, 'Оператор')
    const last = await Promise.all([reader, tab].map((page) => preview(page, boris.id, 'Лимит')))
    assert.deepEqual(last.map((r) => r.status()).sort(), [200, 429])
    await field(reader, 'previewText').fill('Лимит')
    await button(reader, 'Прослушать свой текст').click()
    await see(reader, 'Лимит тестирования организации исчерпан.')
    assert.equal(await button(reader, 'Сохранить черновик').count(), 0)
    console.log('Agents, audit, concurrent saves, organization and role isolation passed')
  }
}

async function checkLinks(anna, boris, admin, viewer) {
  const headers = { Origin: origin }
  const base = api(anna.id)
  const url = base + '/scenario-links'
  const post = (page, path, data) => page.request.post(path, { headers, data })
  const create = async (kind, data, org = anna.id) => {
    const response = await post(admin, api(org) + '/' + kind + 's', data)
    assert.equal(response.status(), 200)
    return (await response.json())[kind].id
  }
  const speech = {
    language: 'ru',
    voice: 'aidar',
    asr: 'whisper-small',
    tts: 'silero-v5-6-ru',
    llm: 'rusmind-4.7',
  }
  const a = await create('agent', { title: 'Связи А', speech, behavior: { classificationContext: 'Контекст магазина' } })
  const b = await create('agent', { title: 'Связи Б', speech })
  const empty = await create('agent', { title: 'Без речи' })
  const x = await create('scenario', {
    title: 'Общий сценарий',
    templateId: 'order-confirmation',
  })
  const y = await create('scenario', {
    title: 'Второй сценарий',
    templateId: 'custom',
  })
  const foreign = await create('agent', { title: 'Чужой агент', speech }, boris.id)
  const other = await create(
    'scenario',
    { title: 'Чужой сценарий', templateId: 'custom' },
    boris.id,
  )
  const change = async (
    page,
    agentId,
    scenarioId,
    action = 'connect',
    status = 200,
    path = url,
  ) => {
    const r = await post(page, path, { agentId, scenarioId, action })
    assert.equal(r.status(), status)
  }
  const denied = () =>
    change(viewer, foreign, other, 'connect', 403, api(boris.id) + '/scenario-links')
  await denied()
  await change(admin, foreign, x, 'connect', 404)
  await change(admin, a, other, 'connect', 404)
  assert.equal((await admin.request.get(url + '?agentId=' + foreign)).status(), 404)
  const tab = await admin.context().newPage()
  const panel = tab.getByRole('region', { name: 'Связи' })
  const open = async (path) => tab.goto('/app/organizations/' + anna.id + path)
  await open('/scenarios/' + x)
  await panel.getByLabel('Выберите агента').selectOption(empty)
  await see(panel, 'Сначала настройте речь агента')
  assert.ok(await button(panel, 'Подключить').isDisabled())
  await change(admin, empty, x, 'connect', 400)
  await panel.getByLabel('Выберите агента').selectOption(a)
  await button(panel, 'Подключить').click()
  await see(panel, 'Связи А')
  await button(panel, 'Сделать по умолчанию').click()
  await see(panel, 'По умолчанию')
  await button(panel, 'Снять выбор').click()
  await button(panel, 'Сделать по умолчанию').waitFor()
  await change(admin, a, x)
  await change(anna.page, b, x)
  await open('/agents/' + a)
  await see(panel, 'Общий сценарий')
  await panel.getByLabel('Выберите сценарий').selectOption(y)
  await button(panel, 'Подключить').click()
  await see(panel, 'Подключённые сценарии · 2')
  const read = async (path) => (await admin.request.get(base + path)).json()
  const counts = async (expectedA, expectedX) => {
    const { agents } = await read('/agents')
    const { scenarios } = await read('/scenarios')
    assert.equal(agents.find((v) => v.id === a).scenarioCount, expectedA)
    assert.equal(agents.find((v) => v.id === b).scenarioCount, 1)
    assert.equal(scenarios.find((v) => v.id === x).agentCount, expectedX)
    assert.equal(scenarios.find((v) => v.id === y).agentCount, 1)
  }
  await counts(2, 2)
  await Promise.all([change(admin, a, x, 'set_default'), change(anna.page, a, y, 'set_default')])
  const links = async () =>
    (await read('/scenario-links?agentId=' + a)).links.filter((l) => l.connected)
  assert.equal((await links()).filter((l) => l.isDefault).length, 1)
  await change(admin, a, x, 'set_default')
  await tab.reload()
  await see(panel, 'По умолчанию')
  const check = async (page, org, data, status = 200) => {
    const response = await post(page, api(org) + '/launch-check', data)
    assert.equal(response.status(), status)
    return response.json()
  }
  const release = async (path, expectedRevision = 1) => {
    assert.equal((await post(admin, path + '/publish', { expectedRevision })).status(), 200)
  }
  const pair = { agentId: a, scenarioId: x }
  await check(admin, anna.id, pair, 400)
  const draft = await check(admin, anna.id, { ...pair, testOnly: true })
  assert.equal(draft.agentRevision, 1)
  assert.equal(draft.scenarioRevision, 1)
  await check(admin, anna.id, { scenarioId: x, testOnly: true })
  await release(base + '/agents/' + a)
  await release(base + '/scenarios/' + x)
  const published = { ...pair, agentVersion: 1, scenarioVersion: 1 }
  await check(admin, anna.id, { ...published, agentId: foreign }, 404)
  await check(admin, anna.id, { ...published, scenarioVersion: 2 }, 404)
  await tab.getByText('Конфигурация запуска', { exact: true }).click()
  await button(tab, 'Проверить конфигурацию').click()
  await tab.getByText(/Пара готова к запуску · Агент v1, сценарий v1/).waitFor()
  await tab.getByRole('combobox', { name: 'Версия сценария', exact: true }).selectOption('0')
  await button(tab, 'Проверить конфигурацию').click()
  await tab.getByText(/Доступно для теста · Агент v1, сценарий · черновик 1/).waitFor()
  const update = await admin.request.put(base + '/scenarios/' + x, {
    headers, data: { title: 'Общий сценарий', mode: 'hybrid', expectedRevision: 1, texts: (await read('/scenarios/' + x)).scenario.texts },
  })
  assert.equal(update.status(), 200)
  await tab.setViewportSize({ width: 390, height: 820 })
  await button(tab, 'Проверить конфигурацию').click()
  await tab.getByText(/черновик 2 · Hybrid/).waitFor()
  await button(tab, 'Начать проверку').click()
  await tab.getByLabel('Ответ абонента').fill('Заберу обязательно')
  await button(tab, 'Ответить').click()
  await see(tab, 'Итог: Согласие абонента (customer_agreed)')
  const hybridChat = tab.locator('.chat')
  await hybridChat.getByLabel('Режим отладки').check()
  const hybridDebug = hybridChat.getByRole('region', { name: 'Отладка' })
  await hybridDebug.getByText('Модель классификации (model)').first().waitFor()
  await hybridDebug.getByText('да (yes)', { exact: true }).first().waitFor()
  await button(hybridChat, 'Начать заново').click()
  await hybridChat.getByLabel('Ответ абонента').fill('Неожиданная фраза')
  const report = await (await anna.page.request.get(base + '/testing-usage')).json()
  assert.deepEqual(report.limits, { agents: 20, scenarios: 100, simulations: 5, characters: '24' })
  assert.deepEqual(report.usage.map(u => [u.purpose, u.model, u.unit, u.quantity, u.costRub]), [
    ['text_simulation', 'rusmind-4.7', 'token', '37', undefined],
    ['voice_preview', 'silero-v5-6-ru', 'character', '5', undefined],
  ])
  const changeLimits = (page, org) => page.request.put(api(org) + '/testing-limits', {
    headers, data: { limits: report.limits },
  })
  assert.equal((await changeLimits(viewer, boris.id)).status(), 403)
  assert.equal((await changeLimits(admin, anna.id)).status(), 403)
  assert.equal((await viewer.request.get(api(boris.id) + '/testing-usage')).status(), 403)
  const owner = await anna.page.context().newPage()
  await owner.goto(settings(anna.id))
  await owner.getByText(/37 ток.*Стоимость неизвестна/).first().waitFor()
  await owner.getByLabel('Токены языковых моделей').fill('37')
  await button(owner, 'Сохранить лимиты').click()
  await see(owner, 'Лимиты сохранены')
  await owner.close()
  await button(hybridChat, 'Ответить').click()
  await see(hybridChat, 'Исчерпан лимит токенов для тестирования в организации.')
  assert.equal((await changeLimits(anna.page, anna.id)).status(), 200)
  await button(hybridChat, 'Ответить').click()
  await see(hybridChat, 'Уточните, пожалуйста, да или нет?')
  await hybridDebug.getByText('Сбой модели (model_failed)').first().waitFor()
  await hybridDebug.getByText(/Сбой классификации модели/).first().waitFor()
  await tab.getByText('Конфигурация запуска', { exact: true }).click()
  await tab.setViewportSize({ width: 1280, height: 900 })
  for (const archived of [true, false]) {
    assert.equal((await post(admin, base + '/agents/' + a + '/archive', { archived })).status(), 200)
    await check(admin, anna.id, published, archived ? 404 : 200)
  }
  await button(panel.locator('.row').filter({ hasText: 'Общий сценарий' }), 'Отключить').click()
  await see(panel, 'Подключённые сценарии · 1')
  await counts(1, 1)
  await check(admin, anna.id, published, 404)
  assert.ok((await links()).every((l) => !l.isDefault))
  const { agent } = await read('/agents/' + a)
  const { scenario } = await read('/scenarios/' + x)
  assert.equal(agent.revision, 1)
  assert.equal(scenario.revision, 2)
  assert.equal(agent.scenarioCount, 1)
  assert.equal(scenario.agentCount, 1)
  const events = (await read('/audit')).events.filter(
    (e) => e.objectId === a && e.linkedScenarioId === x,
  )
  for (const action of ['connect_scenario', 'clear_default_scenario', 'disconnect_scenario']) {
    assert.equal(events.filter((e) => e.action === action).length, 1)
  }
  assert.ok(events.some((e) => e.action === 'set_default_scenario'))
  assert.ok(
    events.every((e) => e.success && e.actorId && e.occurredAt && e.organizationId === anna.id),
  )
  await tab.close()
  console.log('Scenario links, counters, concurrent default and audit passed')
  const otherBase = api(boris.id)
  const agentPath = otherBase + '/agents/' + foreign
  await change(admin, foreign, other, 'connect', 200, otherBase + '/scenario-links')
  const listOptions = async () =>
    (await (await viewer.request.get(otherBase + '/launch-options?agentId=' + foreign)).json()).options ?? []
  assert.equal((await listOptions()).length, 0)
  await release(agentPath)
  await release(otherBase + '/scenarios/' + other)
  const first = { ...published, agentId: foreign, scenarioId: other }
  await check(viewer, boris.id, first)
  await check(viewer, boris.id, { ...first, testOnly: true, agentVersion: 0 }, 403)
  assert.equal((await admin.request.put(agentPath, {
    headers, data: { title: 'Чужой агент', speech, name: 'Мария', expectedRevision: 1 },
  })).status(), 200)
  await check(viewer, boris.id, first)
  await release(agentPath, 2)
  assert.equal((await listOptions())[0].agentVersion, 2)
  await check(viewer, boris.id, first, 404)
  assert.equal((await post(viewer, otherBase + '/simulations', first)).status(), 404)
  assert.equal((await post(viewer, otherBase + '/simulations', {
    ...first, agentVersion: 2, values: { name: 'Подмена' },
  })).status(), 403)
  await check(viewer, boris.id, { ...first, agentVersion: 2 })
  console.log('Launch checks, drafts, default pair and viewer isolation passed')
  return async () => {
    await denied()
    await check(viewer, boris.id, first)
  }
}

async function checkWidth(page) {
  const width = await page.evaluate(() => document.documentElement.scrollWidth)
  assert.ok(width <= page.viewportSize().width, page.url() + ' width ' + width)
}

async function checkOrderPair(tab, version, greeting) {
  const toggle = tab.getByText('Конфигурация запуска', { exact: true })
  await toggle.click()
  const versions = tab.getByRole('combobox', {
    name: 'Версия сценария',
    exact: true,
  })
  if (version !== null) await versions.selectOption(String(version))
  await button(tab, 'Проверить конфигурацию').click()
  const label = version === null ? 'Агент · черновик 1' : 'Агент v1'
  await tab
    .getByText(new RegExp(label + ', сценарий ' + (version ? 'v' + version : '· черновик')))
    .waitFor()
  const chat = tab.locator('.chat')
  for (const [answer, result] of [
    ['да', 'customer_agreed'],
    ['нет', 'order_declined'],
  ]) {
    await button(chat, answer === 'да' ? 'Начать проверку' : 'Начать заново').click()
    await see(chat, greeting)
    await chat.getByLabel('Ответ абонента').fill(answer)
    await button(chat, 'Ответить').click()
    await chat.getByRole('status').filter({ hasText: result }).waitFor()
  }
  if (tab.viewportSize().width <= 720) {
    const panel = tab.locator('details.launch[open]')
    const { width, height } = tab.viewportSize()
    assert.deepEqual(await panel.boundingBox(), { x: 0, y: 0, width, height })
    assert.ok(await panel.evaluate((el) => el.scrollWidth <= el.clientWidth))
    await toggle.click()
    await panel.waitFor({ state: 'hidden' })
    await checkWidth(tab)
  }
}

async function checkOrderJourney(admin, org) {
  const tab = await admin.context().newPage()
  await tab.setViewportSize({ width: 1280, height: 900 })
  const root = '/app/organizations/' + org
  const publish = async (number) => {
    await button(tab, 'Проверить перед публикацией').click()
    await button(tab, 'Подтвердить публикацию').waitFor()
    await checkWidth(tab)
    await button(tab, 'Подтвердить публикацию').click()
    await see(tab, 'Опубликована версия ' + number)
  }
  const agentTitle = 'Помощник доставки'
  await tab.goto(root + '/agents')
  await button(tab, 'Создать агента').click()
  await field(tab, 'title').fill(agentTitle)
  await field(tab, 'name').fill('Иван')
  await field(tab, 'classificationContext').fill('Контекст магазина')
  await button(tab, 'Сохранить черновик').click()
  await tab.waitForURL(/agents\/[a-f0-9-]{36}$/)
  const agent = tab.url()
  const agentId = agent.split('/').at(-1)
  await field(tab, 'previewText').fill('Привет')
  await button(tab, 'Прослушать свой текст').click()
  await tab.waitForFunction(
    () => document.querySelector('audio[aria-label="Свой текст"]')?.currentTime > 0,
  )

  await tab.getByRole('link', { name: 'Сценарии', exact: true }).click()
  await tab.getByRole('link', { name: 'Шаблоны' }).click()
  await field(tab, 'title').fill('Проверка заказа')
  await button(tab, 'Создать черновик').click()
  await tab.waitForURL(/scenarios\/[a-f0-9-]{36}$/)
  const scenario = tab.url()
  const links = tab.getByRole('region', { name: 'Связи' })
  await links.getByLabel('Выберите агента').selectOption(agentId)
  await button(links, 'Подключить').click()
  await see(links, agentTitle)

  const original = 'Здравствуйте! Подтверждаете заказ?'
  const checkPair = async (version, greeting = original) => {
    await tab.goto(scenario)
    await see(tab, agentTitle)
    await checkOrderPair(tab, version, greeting)
  }
  await checkPair(null)
  await tab.goto(agent)
  await publish(1)
  await tab.goto(scenario)
  await publish(1)
  await checkPair(1)
  await tab.setViewportSize({ width: 375, height: 850 })
  await tab.goto(scenario)
  await field(tab, 'greeting').fill('Добрый вечер!')
  await button(tab, 'Сохранить черновик').click()
  await see(tab, 'Черновик сохранён')
  const changed = 'Добрый вечер! Подтверждаете заказ?'
  await checkPair(0, changed)
  await checkPair(1)
  await tab.goto(scenario)
  await publish(2)
  await checkPair(2, changed)
  await tab.goto(scenario)
  await button(tab, 'История версий').click()
  tab.once('dialog', (dialog) => dialog.accept())
  await button(tab, 'Восстановить версию 1').click()
  await see(tab, 'Есть неопубликованные изменения')
  await publish(3)
  await checkPair(2, changed)
  await checkPair(3)
  await tab.goto(scenario)
  await button(tab, 'Архивировать').click()
  await tab.waitForURL('**/scenarios/archive')
  await tab.getByText('Проверка заказа', { exact: true }).first().click()
  await button(tab, 'Вернуть в работу').click()
  await tab.waitForURL('**/scenarios')
  await checkPair(3)
  await tab.close()
  console.log('Order journey through drafts, releases, rollback and archive passed')
  return { agentId, scenarioId: scenario.split('/').at(-1) }
}

// Capture actual cabinet responses for Session.Run on the same graphs and inputs.
async function captureDialogues(tab, org, order) {
  const post = async (path, data) => {
    const response = await tab.request.post(api(org) + path, {
      headers: { Origin: origin },
      data,
    })
    assert.equal(response.status(), 200, path)
    return response.json()
  }
  const finish = (text, code) => ({
    type: 'finish',
    text,
    result: { code, name: text },
  })
  const nodes = {
    ask: {
      type: 'question',
      text: 'Подтверждаете заказ?',
      transitions: {
        yes: 'when',
        no: 'refused',
        unknown: 'ask',
        repeat: 'ask',
        silence: 'silent',
      },
    },
    when: {
      type: 'question',
      text: 'Удобно завтра?',
      transitions: {
        yes: 'agreed',
        no: 'moved',
        unknown: 'unclear',
        repeat: 'when',
      },
    },
    agreed: finish('До завтра', 'agreed'),
    moved: finish('Перенос', 'moved'),
    refused: finish('Отказ', 'refused'),
    silent: finish('Нет ответа', 'silent'),
    unclear: finish('Нет решения', 'unclear'),
  }
  const cases = []
  const capture = async (label, graph, selection, name, answers) => {
    let { simulation } = await post('/simulations', selection)
    const replies = [simulation.text]
    const events = []
    for (const text of answers) {
      const kind = text === null ? 'silence' : text === 'повторите' ? 'repeat' : 'text'
      events.push(text === null ? { type: 'silence' } : { type: 'text', text })
      const result = await post('/simulations/' + simulation.id + '/events', {
        kind,
        text: kind === 'text' ? text : '',
        eventId: 'turn-' + events.length,
        expectedPosition: simulation.position,
      })
      simulation = result.simulation
      if (simulation.text) replies.push(simulation.text)
    }
    assert.equal(simulation.result?.code ?? simulation.outcome, name, label)
    assert.equal(simulation.modelFailed, name === 'unclear')
    const { currentStep, path } = simulation.debug
    assert.equal(path.length, answers.length + 1)
    if (label === 'hybrid' && name === 'agreed') assert.equal(path[1].decisionSource, 'model')
    const want = {
      replies,
      node: currentStep,
      outcome: simulation.outcome,
      intent: simulation.intent,
      result: simulation.result,
      model_failed: simulation.modelFailed,
    }
    // With no silence edge Run returns ErrSilence at the unanswered question.
    if (name === 'no_response') {
      assert.equal(want.intent, 'unknown')
      assert.equal(want.node, '')
      want.node = path.at(-1).fromStep
      want.reason = 'silence'
      want.outcome = ''
      want.intent = ''
    }
    cases.push({
      name: label + '/' + name,
      input: { scenario: graph, events },
      want,
    })
  }
  // After publishing v3, reload each older graph by its immutable version.
  for (const scenarioVersion of [1, 2]) {
    const url = api(org) + '/scenarios/' + order.scenarioId + '/versions/' + scenarioVersion
    const response = await tab.request.get(url)
    assert.equal(response.status(), 200)
    const { version } = await response.json()
    await capture(
      'published-v' + scenarioVersion,
      JSON.parse(version.source),
      { ...order, agentVersion: 1, scenarioVersion },
      'customer_agreed',
      ['да'],
    )
  }
  for (const mode of ['scripted', 'hybrid']) {
    const graph = {
      mode,
      start_node: 'ask',
      max_steps: 3,
      max_clarifications: 1,
      nodes,
    }
    const { scenario } = await post('/scenarios', {
      title: 'Доставка ' + mode,
      templateId: 'custom',
      source: JSON.stringify(graph),
    })
    const pair = { agentId: order.agentId, scenarioId: scenario.id }
    await post('/scenario-links', { ...pair, action: 'connect' })
    const examples = [
      ['refused', ['нет']],
      ['moved', ['да', 'нет']],
      ['silent', [null]],
      ['no_response', ['да', null]],
      ['max_clarifications', ['повторите', 'повторите']],
      ['max_steps', ['повторите', 'да', 'повторите']],
    ]
    if (mode === 'hybrid') {
      examples.push(
        ['agreed', ['Заберу обязательно', 'да']],
        ['unclear', ['да', 'Неожиданная фраза']],
      )
    }
    for (const [name, answers] of examples) {
      await capture(mode, graph, { ...pair, testOnly: true }, name, answers)
    }
  }
  writeFileSync(process.env.CABINET_PARITY_FILE, JSON.stringify(cases))
}

async function checkSimulation(anna, boris, admin, viewer) {
  const headers = { Origin: origin }
  const base = api(anna.id)
  const post = (page, path, data) => page.request.post(path, { headers, data })
  const create = async (data, org = anna.id, page = admin) => {
    const response = await post(page, api(org) + '/scenarios', data)
    assert.equal(response.status(), 200)
    return (await response.json()).scenario
  }
  const order = await create({ title: 'Чат заказа', templateId: 'order-confirmation' })
  const source = JSON.stringify({
    start_node: 'ask',
    nodes: {
      ask: {
        type: 'question',
        text: 'Заказ {{order_number}}?',
        transitions: { yes: 'ok', no: 'ok', unknown: 'ok', silence: 'ok' },
      },
      ok: { type: 'finish', text: 'Спасибо', result: { code: 'done', name: 'Готово' } },
    },
  })
  const custom = await create({ title: 'Чат с номером', templateId: 'custom', source })
  const variables = {
    items: [{ name: 'order_number', type: 'text', required: true, example: '001452' }],
  }
  const saved = await admin.request.put(base + '/scenarios/' + custom.id + '/source', {
    headers,
    data: { expectedRevision: custom.revision, source, variables },
  })
  assert.equal(saved.status(), 200)
  const deliverySource = JSON.stringify({
    start_node: 'ask',
    max_clarifications: 2,
    nodes: {
      ask: {
        type: 'question',
        text: 'Заказ {{order_number}}?',
        transitions: { yes: 'when', no: 'refused', unknown: 'ask', repeat: 'ask', silence: 'ask' },
      },
      when: {
        type: 'question',
        text: 'Удобно завтра?',
        transitions: { yes: 'agreed', no: 'moved', unknown: 'when' },
      },
      agreed: {
        type: 'finish',
        text: 'До завтра',
        result: { code: 'agreed', name: 'Согласие' },
      },
      moved: {
        type: 'finish',
        text: 'Перенесём',
        result: { code: 'moved', name: 'Перенос' },
      },
      refused: { type: 'finish', text: 'Отменяем', result: { code: 'refused', name: 'Отказ' } },
    },
  })
  const delivery = await create({ title: 'Доставка', templateId: 'custom', source: deliverySource })
  const deliverySaved = await admin.request.put(base + '/scenarios/' + delivery.id + '/source', {
    headers,
    data: { expectedRevision: delivery.revision, source: deliverySource, variables },
  })
  assert.equal(deliverySaved.status(), 200)

  await admin.context().grantPermissions(['clipboard-read', 'clipboard-write'], { origin })
  const tab = await admin.context().newPage()
  const chat = tab.locator('.chat')
  const open = async (id) => {
    await tab.goto('/app/organizations/' + anna.id + '/scenarios/' + id)
    await tab.getByText('Конфигурация запуска', { exact: true }).click()
    await button(tab, 'Проверить конфигурацию').click()
    await tab.getByText(/Доступно для теста · Без агента, сценарий · черновик/).waitFor()
  }
  const answer = async (text) => {
    await chat.getByLabel('Ответ абонента').fill(text)
    await button(chat, 'Ответить').click()
  }
  const outcome = (text) => chat.getByRole('status').filter({ hasText: text }).waitFor()
  await open(order.id)
  await button(chat, 'Начать проверку').click()
  await see(chat, 'Здравствуйте! Подтверждаете заказ?')
  await answer('да')
  await outcome('Итог: Согласие абонента (customer_agreed)')
  await button(chat, 'Начать заново').click()
  await answer('нет')
  await outcome('Итог: Отказ от заказа (order_declined)')
  await button(chat, 'Начать заново').click()
  await answer('не знаю')
  await see(chat, 'Уточните, пожалуйста, да или нет?')
  await button(chat, 'Молчание').click()
  await outcome('Итог: Нет решения (no_decision)')
  await button(chat, 'Начать заново').click()
  await answer('не знаю')
  await see(chat, 'Уточните, пожалуйста, да или нет?')
  // A restart during a running test begins again from the greeting.
  await button(chat, 'Начать заново').click()
  await chat.getByRole('listitem').nth(1).waitFor({ state: 'detached' })
  await button(chat, 'Просьба повторить').click()
  await see(chat, 'Уточните, пожалуйста, да или нет?')
  await button(chat, 'Остановить').click()
  await outcome('Проверка остановлена')

  // A second client advances the same test before the tab sends its answer.
  const starting = tab.waitForResponse((r) => r.url().endsWith('/simulations') && r.request().method() === 'POST')
  await button(chat, 'Начать заново').click()
  const active = (await (await starting).json()).simulation
  const advanced = await post(admin, base + '/simulations/' + active.id + '/events', {
    kind: 'repeat', eventId: 'other-tab', expectedPosition: 0,
  })
  assert.equal(advanced.status(), 200)
  await answer('нет')
  await see(chat, 'Уточните, пожалуйста, да или нет?')
  await chat.getByRole('alert').filter({ hasText: 'Шаг изменился' }).waitFor()
  await answer('да')
  await outcome('Итог: Согласие абонента (customer_agreed)')

  await open(custom.id)
  await button(chat, 'Начать проверку').click()
  await chat.getByRole('alert').filter({ hasText: 'order_number · Заполните обязательное поле' }).waitFor()
  assert.equal(await chat.getByRole('list', { name: 'Диалог' }).count(), 0)
  await button(chat, 'Заполнить примерами').click()
  await button(chat, 'Начать проверку').click()
  await see(chat, 'Заказ 001452?')

  let mutations = 0
  let requests = 0
  const countSimulationWrites = (request) => {
    requests++
    if (request.url().includes('/simulations') && request.method() !== 'GET') mutations++
  }
  tab.on('request', countSimulationWrites)
  await open(delivery.id)
  const debugToggle = chat.getByLabel('Режим отладки')
  assert.equal(await debugToggle.count(), 1)
  assert.equal(await chat.getByRole('region', { name: 'Отладка' }).count(), 0)
  await button(chat, 'Заполнить примерами').click()
  await button(chat, 'Начать проверку').click()
  await see(chat, 'Заказ 001452?')
  assert.equal(await chat.getByRole('region', { name: 'Отладка' }).count(), 0)
  const beforeToggle = mutations
  const requestsBeforeToggle = requests
  const dialogBeforeToggle = await chat.getByRole('list', { name: 'Диалог' }).getByRole('listitem').allTextContents()
  await debugToggle.check()
  assert.equal(mutations, beforeToggle)
  assert.equal(requests, requestsBeforeToggle)
  assert.deepEqual(
    await chat.getByRole('list', { name: 'Диалог' }).getByRole('listitem').allTextContents(),
    dialogBeforeToggle,
  )
  const debug = chat.getByRole('region', { name: 'Отладка' })
  await debug.getByText('Текущий шаг', { exact: true }).waitFor()
  for (const label of [
    'Путь разговора',
    'Следующий шаг',
    'Намерение',
    'Источник решения',
    'Тестовые переменные',
    'Ошибки',
    'Время обработки',
  ]) {
    await debug.getByText(label, { exact: true }).waitFor()
  }
  await debug.getByText(/order_number: 001452/).waitFor()
  await debug.getByText(/да \(yes\) → when/).waitFor()
  await debug.getByText(/Старт: ask/).waitFor()
  await answer('да')
  await see(chat, 'Удобно завтра?')
  await debug.getByText('ask → when', { exact: true }).waitFor()
  await debug.getByText('when', { exact: true }).waitFor()
  await answer('нет')
  await outcome('Итог: Перенос (moved)')
  await debug.getByText('when → moved', { exact: true }).waitFor()
  await debug.getByText('moved', { exact: true }).waitFor()
  await debug.getByText('нет (no)', { exact: true }).waitFor()
  await debug.getByText('Правило сценария (rule)', { exact: true }).waitFor()
  await debug.getByText('Нет', { exact: true }).last().waitFor()
  await button(chat, 'Скопировать диалог').click()
  await outcome('Диалог скопирован')
  const copied = await tab.evaluate(() => navigator.clipboard.readText())
  assert.equal(
    copied,
    'Агент: Заказ 001452?\nАбонент: да\nАгент: Удобно завтра?\nАбонент: нет\nАгент: Перенесём',
  )
  assert.ok(!copied.includes('Текущий шаг') && !copied.includes('order_number'))
  const afterAnswers = mutations
  const requestsAfterAnswers = requests
  assert.equal(afterAnswers, beforeToggle + 2)
  assert.equal(
    await chat.getByRole('list', { name: 'Диалог' }).getByRole('listitem').count(),
    dialogBeforeToggle.length + 4,
  )
  await debugToggle.uncheck()
  assert.equal(await chat.getByRole('region', { name: 'Отладка' }).count(), 0)
  await debugToggle.check()
  assert.equal(mutations, afterAnswers)
  assert.equal(requests, requestsAfterAnswers)
  assert.equal(await chat.getByRole('status').filter({ hasText: 'Итог: Перенос (moved)' }).count(), 1)
  await debug.getByText('when → moved', { exact: true }).waitFor()

  await button(chat, 'Начать заново').click()
  await see(chat, 'Заказ 001452?')
  await answer('нет')
  await outcome('Итог: Отказ (refused)')
  await debug.getByText('ask → refused', { exact: true }).waitFor()
  await debug.getByText('refused', { exact: true }).waitFor()
  await debug.getByText('нет (no)', { exact: true }).waitFor()

  await button(chat, 'Начать заново').click()
  await answer('да')
  await see(chat, 'Удобно завтра?')
  await button(chat, 'Молчание').click()
  await outcome('Остановлено: абонент не ответил')
  await debug.getByText('Молчание (silence)', { exact: true }).waitFor()
  await debug.getByText(/Абонент не ответил, перехода на молчание нет\. \(no_response\)/).waitFor()
  await debug.getByText('when → остановлено (no_response)', { exact: true }).waitFor()

  await button(chat, 'Начать заново').click()
  await see(chat, 'Заказ 001452?')
  const dialog = chat.getByRole('list', { name: 'Диалог' })
  for (let i = 0; i < 2; i++) {
    await answer('не знаю')
    await dialog.getByRole('listitem').nth(2 + i * 2).waitFor()
  }
  await answer('не знаю')
  await outcome('Остановлено: исчерпан лимит уточнений')
  await debug.getByText(/Исчерпан предел уточнений\. \(max_clarifications\)/).waitFor()
  await debug.getByText('не определено (unknown)', { exact: true }).waitFor()
  await debug.getByText('ask → остановлено (max_clarifications)', { exact: true }).waitFor()
  tab.off('request', countSimulationWrites)
  await tab.close()

  const started = await post(admin, base + '/simulations', { scenarioId: order.id, testOnly: true })
  assert.equal(started.status(), 200)
  const { simulation } = await started.json()
  assert.ok(simulation.debug?.path?.length)
  const event = (page, org = anna.id) =>
    post(page, api(org) + '/simulations/' + simulation.id + '/events', { kind: 'silence' })
  assert.equal((await event(anna.page)).status(), 404)
  assert.equal((await event(viewer, boris.id)).status(), 404)
  const adminEvent = await event(admin)
  assert.equal(adminEvent.status(), 200)
  const adminState = (await adminEvent.json()).simulation
  assert.ok(adminState.debug?.path?.length >= 2)
  const foreign = await create({ title: 'Чужой чат', templateId: 'order-confirmation' }, boris.id)
  const draftTest = () =>
    post(viewer, api(boris.id) + '/simulations', { scenarioId: foreign.id, testOnly: true })
  assert.equal((await draftTest()).status(), 403)
  const publish = await post(admin, api(boris.id) + '/scenarios/' + foreign.id + '/publish', {
    expectedRevision: foreign.revision,
  })
  assert.equal(publish.status(), 200)
  const publishedTest = await post(viewer, api(boris.id) + '/simulations', {
    scenarioId: foreign.id,
    scenarioVersion: 1,
    testOnly: true,
  })
  assert.equal(publishedTest.status(), 200)
  const viewerSimulation = (await publishedTest.json()).simulation
  assert.ok(viewerSimulation.text)
  assert.equal(viewerSimulation.debug, null)
  const viewerEvent = (page, eventId = 'viewer-event') =>
    post(page, api(boris.id) + '/simulations/' + viewerSimulation.id + '/events', {
      eventId,
      expectedPosition: 0,
      kind: 'silence',
    })
  for (let i = 0; i < 2; i++) {
    const response = await viewerEvent(viewer)
    assert.equal(response.status(), 200)
    const state = (await response.json()).simulation
    assert.equal(state.debug, null)
  }
  const conflict = await viewerEvent(viewer, 'viewer-conflict')
  assert.equal(conflict.status(), 409)
  const [current] = (await conflict.json()).details
  assert.equal(current['@type'], 'type.googleapis.com/platform.v1.Simulation')
  assert.equal(current.position, 1)
  assert.equal(current.debug, null)
  const reader = await viewer.context().newPage()
  await reader.goto('/app/organizations/' + boris.id + '/scenarios')
  await reader.getByRole('link', { name: 'Чужой чат' }).click()
  await reader.getByText('Конфигурация запуска', { exact: true }).click()
  await button(reader, 'Проверить конфигурацию').click()
  assert.equal(await reader.locator('.chat').getByLabel('Режим отладки').count(), 0)
  await button(reader, 'Начать проверку').click()
  await see(reader, 'Здравствуйте! Подтверждаете заказ?')
  assert.equal(await reader.locator('.chat').getByRole('region', { name: 'Отладка' }).count(), 0)
  await reader.close()
  console.log('Scripted chat: agreement, refusal, unclear answer, silence, repeat, stop and access passed')
  return async () => {
    const response = await draftTest()
    assert.equal(response.status(), 200)
    const draft = (await response.json()).simulation
    const own = await post(anna.page, base + '/simulations', { scenarioId: order.id, testOnly: true })
    assert.equal(own.status(), 200)
    const personal = (await own.json()).simulation
    return async (status) => {
      const path = status === 401 ? base + '/simulations/' + personal.id : api(boris.id) + '/simulations/' + draft.id
      const result = await post(viewer, path + '/events', { kind: 'repeat', eventId: 'revoked' })
      assert.equal(result.status(), status)
      assert.equal((await viewer.request.delete(path, { headers })).status(), status)
    }
  }
}

async function checkArchive(tab, url, kind, foreign) {
  const headers = { Origin: origin }
  const list = url.slice(0, url.lastIndexOf('/'))
  const page = new URL(tab.url()).pathname
  const base = page.slice(0, page.lastIndexOf('/'))
  const archive = (path, archived) =>
    tab.request.post(path + '/archive', { headers, data: { archived } })
  const remove = (path, revision) =>
    tab.request.delete(path + '?expectedRevision=' + revision, { headers })
  const read = async (path) => (await (await tab.request.get(path)).json())[kind]
  const before = await read(url)
  const listed = async (suffix) =>
    (await (await tab.request.get(list + suffix)).json())[kind + 's']?.find(
      (item) => item.id === before.id,
    )
  assert.equal((await remove(url, before.revision)).status(), 400)
  assert.equal((await archive(foreign, true)).status(), 404)
  assert.equal((await remove(foreign, 1)).status(), 404)
  await tab.goto(page)
  await button(tab, 'Архивировать').click()
  await tab.waitForURL('**' + base + '/archive')
  await see(tab, before.title)
  assert.equal(await listed(''), undefined)
  const archived = await listed('?archived=true')
  assert.equal(archived.status, 'archived')
  assert.equal(archived.hasUnpublishedChanges, before.hasUnpublishedChanges)
  assert.equal((await remove(url, before.revision)).status(), 400)
  assert.equal((await archive(url, true)).status(), 200)
  await tab.getByText(before.title, { exact: true }).first().click()
  await button(tab, 'Вернуть в работу').click()
  await tab.waitForURL('**' + base)
  assert.deepEqual(await read(url), before)
  assert.equal((await listed('')).status, 'published')
  assert.equal(await listed('?archived=true'), undefined)
  const audit = await (
    await tab.request.get(list.slice(0, list.lastIndexOf('/')) + '/audit')
  ).json()
  for (const prefix of ['archive_', 'unarchive_']) {
    assert.deepEqual(
      audit.events
        .filter((e) => e.action === prefix + kind && e.objectId === before.id)
        .map((e) => e.objectVersion),
      [3],
    )
  }
  const data = { title: 'Удаляемый черновик' }
  if (kind === 'scenario') data.templateId = 'order-confirmation'
  const draft = (await (await tab.request.post(list, { headers, data })).json())[kind]
  const target = list + '/' + draft.id
  assert.equal((await archive(target, true)).status(), 400)
  assert.equal((await remove(target, 2)).status(), 409)
  await tab.goto(base + '/' + draft.id)
  await button(tab, 'Удалить черновик').click()
  await button(tab.getByRole('dialog'), 'Отмена').click()
  assert.equal((await read(target)).revision, 1)
  await button(tab, 'Удалить черновик').click()
  await button(tab, 'Удалить навсегда').click()
  await tab.waitForURL('**' + base)
  assert.equal((await tab.request.get(target)).status(), 404)
  await tab.goto(page)
  console.log(kind + ' archive, history, audit and draft deletion passed')
}

async function checkHistory(tab, url, kind, foreign) {
  const read = async () => (await (await tab.request.get(url)).json())[kind]
  const version = async (n) =>
    (await (await tab.request.get(url + '/versions/' + n)).json()).version
  const first = await version(1)
  const second = await version(2)
  const before = await read()
  assert.deepEqual(second, before.published)
  const restore = (path, expectedRevision) =>
    tab.request.post(path + '/versions/1/restore', {
      headers: { Origin: origin },
      data: { expectedRevision },
    })
  assert.equal((await tab.request.get(foreign + '/versions/1')).status(), 404)
  assert.equal((await restore(foreign, before.revision)).status(), 404)
  assert.equal((await restore(url, before.revision - 1)).status(), 409)
  await button(tab, 'История версий').click()
  const action = button(tab, 'Восстановить версию 1')
  await action.waitFor()
  assert.ok(await tab.locator('.history tr.changed').count())
  tab.once('dialog', (d) => d.dismiss())
  await action.click()
  assert.deepEqual(await read(), before)
  const response = tab.waitForResponse((r) => r.url().endsWith('/versions/1/restore'))
  tab.once('dialog', (d) => d.accept())
  await action.click()
  assert.equal((await response).status(), 200)
  await see(tab, 'Есть неопубликованные изменения')
  const restored = await read()
  assert.equal(restored.revision, before.revision + 1)
  assert.equal(restored.title, before.title)
  assert.deepEqual(restored.published, second)
  assert.equal((await tab.request.get(url + '/versions/3')).status(), 404)
  await button(tab, 'Проверить перед публикацией').click()
  await button(tab, 'Подтвердить публикацию').click()
  await see(tab, 'Опубликована версия 3')
  const third = await version(3)
  assert.equal(third.number, 3)
  for (const key of kind === 'agent'
    ? ['name', 'speech', 'behavior']
    : ['mode', 'language', 'source', 'variables', 'results'])
    assert.deepEqual(third[key], first[key])
  assert.deepEqual(await version(1), first)
  assert.deepEqual(await version(2), second)
  const attempts = await Promise.all([
    restore(url, restored.revision),
    restore(url, restored.revision),
  ])
  assert.deepEqual(attempts.map((r) => r.status()).sort(), [200, 409])
  const log = await (await tab.request.get(url.split('/' + kind + 's/')[0] + '/audit')).json()
  assert.deepEqual(
    log.events
      .filter((e) => e.action === 'restore_' + kind + '_version' && e.objectId === before.id)
      .map((e) => e.objectVersion),
    [1, 1],
  )
  await checkArchive(tab, url, kind, foreign)
  assert.deepEqual(await version(1), first)
}

async function checkHistoryAccess(page, url, operator) {
  const headers = { Origin: origin }
  for (const archived of [true, false]) {
    assert.equal(
      (await page.request.post(url + '/archive', { headers, data: { archived } })).status(),
      403,
    )
  }
  assert.equal((await page.request.delete(url + '?expectedRevision=1', { headers })).status(), 403)
  assert.equal(
    (await page.request.get(url.slice(0, url.lastIndexOf('/')) + '?archived=true')).status(),
    403,
  )
  const path = url + '/versions/1'
  assert.equal((await page.request.get(path)).status(), operator ? 200 : 403)
  assert.equal(
    (
      await page.request.post(path + '/restore', {
        headers: { Origin: origin },
        data: { expectedRevision: 1 },
      })
    ).status(),
    403,
  )
}

async function checkScenarioPublication(anna, boris, admin, viewer) {
  const headers = { Origin: origin }
  const list = api(anna.id) + '/scenarios'
  const create = async (page, path, data) =>
    (await (await page.request.post(path, { headers, data })).json()).scenario
  const read = async (page, url) => (await (await page.request.get(url)).json()).scenario
  const put = (url, data) => admin.request.put(url, { headers, data })
  const publish = (page, url, expectedRevision, comment) =>
    page.request.post(url + '/publish', {
      headers,
      data: { expectedRevision, comment },
    })
  const order = { templateId: 'order-confirmation' }
  const shop = await create(admin, list, { ...order, title: 'Магазин' })
  const delivery = await create(admin, list, { ...order, title: 'Доставка' })
  const shopUrl = list + '/' + shop.id
  const deliveryUrl = list + '/' + delivery.id
  assert.equal(shop.status, 'draft')
  assert.ok(!shop.published && !shop.version)

  // Errors stop a release through the API and the cabinet. Warnings do not.
  const broken = await create(admin, list, {
    templateId: 'custom',
    title: 'С ошибкой',
    source: '{"start_node":"x","nodes":{"x":{"type":"finish","text":"Пока"}}}',
  })
  const unfinished = await create(admin, list, {
    templateId: 'custom',
    title: 'Не дописан',
    source: '{"nodes": {',
  })
  for (const item of [broken, unfinished]) {
    assert.equal(item.validation.canPublish, false)
    assert.equal((await publish(admin, list + '/' + item.id, 1)).status(), 400)
    assert.equal((await read(admin, list + '/' + item.id)).status, 'draft')
  }
  const tab = await admin.context().newPage()
  const page = (id) => '/app/organizations/' + anna.id + '/scenarios/' + id
  await tab.goto(page(broken.id))
  await button(tab, 'Проверить перед публикацией').click()
  await tab.getByText(/^Публикация заблокирована\./).waitFor()
  assert.equal(await button(tab, 'Подтвердить публикацию').count(), 0)
  const warned = await create(admin, list, {
    templateId: 'custom',
    title: 'Предупреждения',
  })
  await tab.goto(page(warned.id))
  await button(tab, 'Проверить перед публикацией').click()
  await see(tab, 'Предупреждения не блокируют выпуск. Проверьте их и подтвердите публикацию.')
  await field(tab, 'publicationComment').fill('Предупреждения учтены')
  await button(tab, 'Подтвердить публикацию').click()
  await see(tab, 'Опубликована версия 1')
  const released = await read(admin, list + '/' + warned.id)
  assert.equal(released.published.comment, 'Предупреждения учтены')
  assert.equal(released.hasUnpublishedChanges, false)

  // Invalid requests and other organizations.
  assert.equal((await publish(admin, shopUrl, 1, 'я'.repeat(4097))).status(), 400)
  assert.equal((await publish(admin, shopUrl, 1, 'x\0')).status(), 400)
  assert.equal((await publish(admin, api(boris.id) + '/scenarios/' + shop.id, 1)).status(), 404)
  assert.equal((await publish(admin, shopUrl, 7)).status(), 409)
  assert.ok(!(await read(admin, shopUrl)).published)

  // Concurrent confirmations make one version. Two scenarios both get v1.
  const releases = await Promise.all(
    [admin, anna.page].map((p) => publish(p, shopUrl, shop.revision, 'Первый выпуск')),
  )
  assert.deepEqual(
    releases.map((r) => r.status()),
    [200, 200],
  )
  assert.equal((await publish(admin, deliveryUrl, delivery.revision)).status(), 200)
  const v1 = await read(admin, shopUrl)
  const other = await read(admin, deliveryUrl)
  assert.equal(v1.status, 'published')
  assert.equal(v1.version, 1)
  assert.equal(other.published.number, 1)
  assert.ok(v1.published.graphId && other.published.graphId)
  assert.notEqual(v1.published.graphId, other.published.graphId)
  assert.equal(v1.published.comment, 'Первый выпуск')
  assert.equal(v1.published.language, 'ru')
  assert.equal(v1.published.mode, 'scripted')
  assert.ok(v1.published.author && v1.published.publishedAt)
  assert.deepEqual(v1.published.results, v1.results)
  assert.deepEqual(v1.published.variables, v1.variables)
  assert.equal(v1.hasUnpublishedChanges, false)

  // Renaming needs no release. Other edits leave v1 as released.
  assert.equal(
    (
      await put(deliveryUrl, {
        title: 'Доставка заказов',
        expectedRevision: 1,
        texts: other.texts,
      })
    ).status(),
    200,
  )
  assert.equal((await read(admin, deliveryUrl)).hasUnpublishedChanges, false)
  const texts = { ...v1.texts, greeting: 'Новое приветствие' }
  assert.equal(
    (
      await put(shopUrl, {
        title: 'Магазин',
        expectedRevision: 1,
        texts,
        mode: 'hybrid',
      })
    ).status(),
    200,
  )
  const edited = await read(admin, shopUrl)
  assert.equal(edited.hasUnpublishedChanges, true)
  assert.deepEqual(edited.published, v1.published)
  assert.equal((await publish(admin, shopUrl, 1)).status(), 409)

  // A revision changed after review cannot be released.
  await tab.goto(page(shop.id))
  await button(tab, 'Проверить перед публикацией').click()
  await see(tab, 'Проверка редакции 2')
  await see(tab, 'Изменённые шаги')
  assert.equal(
    (
      await put(shopUrl, {
        title: 'Магазин',
        expectedRevision: 2,
        texts: { ...texts, question: 'Вопрос после просмотра' },
        mode: 'hybrid',
      })
    ).status(),
    200,
  )
  await button(tab, 'Подтвердить публикацию').click()
  await see(tab, 'Черновик изменился. Загрузите новую редакцию и проверьте её снова.')
  assert.equal((await read(admin, shopUrl)).published.number, 1)
  await button(tab, 'Загрузить новую редакцию').click()
  await button(tab, 'Проверить перед публикацией').click()
  await see(tab, 'Проверка редакции 3')
  await field(tab, 'publicationComment').fill('Второй выпуск')
  await button(tab, 'Подтвердить публикацию').click()
  await see(tab, 'Опубликована версия 2')
  const v2 = await read(admin, shopUrl)
  assert.equal(v2.published.number, 2)
  assert.equal(v2.published.mode, 'hybrid')
  assert.notEqual(v2.published.graphId, v1.published.graphId)
  assert.ok(v2.published.source.includes('Вопрос после просмотра'))
  assert.ok(!v1.published.source.includes('Вопрос после просмотра'))
  assert.equal(v2.hasUnpublishedChanges, false)

  const log = await (await admin.request.get(api(anna.id) + '/audit')).json()
  const versions = (id) =>
    log.events
      .filter((e) => e.action === 'publish_scenario' && e.objectId === id)
      .map((e) => e.objectVersion)
      .sort()
  assert.deepEqual(versions(shop.id), [1, 2])
  assert.deepEqual(versions(delivery.id), [1])
  assert.ok(!JSON.stringify(log).includes('Вопрос после просмотра'))
  assert.ok(!JSON.stringify(log).includes('Второй выпуск'))

  // A release racing an edit may only publish the reviewed greeting.
  const race = await create(admin, list, {
    ...order,
    title: 'Одновременная правка',
  })
  const raceUrl = list + '/' + race.id
  const [release, save] = await Promise.all([
    publish(anna.page, raceUrl, race.revision),
    put(raceUrl, {
      title: race.title,
      expectedRevision: race.revision,
      texts: { ...race.texts, greeting: 'Правка после просмотра' },
    }),
  ])
  assert.equal(save.status(), 200)
  assert.ok([200, 409].includes(release.status()))
  const latest = await read(admin, raceUrl)
  assert.equal(latest.texts.greeting, 'Правка после просмотра')
  assert.equal(latest.revision, race.revision + 1)
  if (release.ok()) {
    assert.equal(latest.published.number, 1)
    assert.ok(latest.published.source.includes(race.texts.greeting))
    assert.ok(latest.hasUnpublishedChanges)
  } else {
    assert.equal(latest.published, null)
  }

  await checkHistory(tab, shopUrl, 'scenario', api(boris.id) + '/scenarios/' + shop.id)
  await tab.close()

  // Only the owner and administrators release. Another organization is untouched.
  const mine = await create(boris.page, api(boris.id) + '/scenarios', {
    ...order,
    title: 'Чужой',
  })
  const mineUrl = api(boris.id) + '/scenarios/' + mine.id
  const denied = async () => {
    assert.equal((await publish(viewer, mineUrl, 1)).status(), 403)
    assert.equal((await read(boris.page, mineUrl)).status, 'draft')
  }
  await denied()
  await checkHistoryAccess(viewer, mineUrl, false)
  console.log('Scenario publication, versions and audit passed')
  return async () => {
    await denied()
    assert.equal((await publish(boris.page, mineUrl, 1, 'Выпуск владельца')).status(), 200)
    await checkHistoryAccess(viewer, mineUrl, true)
    const seen = await read(viewer, mineUrl)
    assert.equal(seen.published.number, 1)
    assert.equal(seen.published.author, 'Boris')
    const operatorTab = await viewer.context().newPage()
    await operatorTab.goto('/app/organizations/' + boris.id + '/scenarios/' + mine.id)
    await see(operatorTab, 'Опубликована версия 1')
    await button(operatorTab, 'История версий').click()
    await operatorTab.locator('.history table').waitFor()
    assert.equal(await operatorTab.locator('.history table button').count(), 0)
    assert.equal(await button(operatorTab, 'Проверить перед публикацией').count(), 0)
    await operatorTab.close()
    console.log('Scenario publication is closed to operators and viewers')
  }
}

async function checkDrafts(owner, admin) {
  for (const kind of ['agent', 'scenario']) {
    const path = api(owner.id) + '/' + kind + 's'
    const scenario = kind === 'scenario'
    const key = scenario ? 'greeting' : 'description'
    const data = { title: 'Две вкладки' }
    if (scenario) data.templateId = 'order-confirmation'
    const created = await admin.request.post(path, { headers: { Origin: origin }, data })
    const { id } = (await created.json())[kind]
    const url = path + '/' + id
    if (!scenario) {
      const review = await (await admin.request.get(url)).json()
      assert.equal(review.compatible, false)
      const blocked = await admin.request.post(url + '/publish', {
        headers: { Origin: origin },
        data: { expectedRevision: review.agent.revision },
      })
      assert.equal(blocked.status(), 400)
    }
    const read = async () => (await (await admin.request.get(url)).json())[kind]
    const first = await owner.page.context().newPage()
    const second = await admin.context().newPage()
    for (const page of [first, second]) {
      await page.goto(url.replace('/api/v1/', '/app/'))
      await field(page, key).waitFor()
    }
    await field(first, 'title').fill('Продажи ')
    await field(first, key).fill('Версия Анны')
    await see(first, 'Черновик сохранён')
    assert.equal(await field(first, 'title').inputValue(), 'Продажи ')
    const winner = await read()
    assert.equal(winner.updatedBy, 'Anna')
    assert.equal(winner.revision, 2)
    assert.equal(winner.status, 'draft')
    assert.ok(Date.parse(winner.updatedAt))
    await first.reload()
    assert.equal(await field(first, key).inputValue(), 'Версия Анны')
    await first.locator('time[datetime="' + winner.updatedAt + '"]').waitFor()
    const intercept = async (route) =>
      route.request().method() === 'GET' ? route.abort() : route.continue()
    await second.route('**' + url, intercept)
    await field(second, key).fill('Версия Бориса')
    await button(second, 'Сохранить черновик').click()
    await button(second, 'Повторить загрузку').waitFor()
    assert.ok(await button(second, 'Сохранить черновик').isDisabled())
    await second.unroute('**' + url, intercept)
    await button(second, 'Повторить загрузку').click()
    await second.getByText(/Изменил.*Anna/).waitFor()
    await button(second, 'Сравнить').click()
    await see(second, 'Версия Анны')
    await see(second, 'Версия Бориса')
    await button(second, 'Загрузить актуальную редакцию').click()
    await second.waitForFunction(
      (name) => document.getElementsByName(name)[0]?.value === 'Версия Анны',
      key,
    )
    await field(first, key).fill('Ещё правка')
    await button(first, 'Сохранить черновик').click()
    await see(first, 'Черновик сохранён')
    if (scenario) {
      await button(second, 'Добавить переменную').click()
      await field(second, 'variable-0').fill('local_value')
    }
    await field(second, key).fill('Своя копия')
    await button(second, 'Сохранить копию').click()
    await second.waitForURL((u) => !u.pathname.endsWith(id))
    assert.equal(await field(second, key).inputValue(), 'Своя копия')
    if (scenario) assert.equal(await field(second, 'variable-0').inputValue(), 'local_value')
    assert.equal((await read()).revision, 3)
    // Abort the first write, then hold the retry response while typing.
    const pattern = '**' + url
    await first.route(pattern, (route) => route.abort(), { times: 1 })
    await field(first, key).fill('Повторить')
    await button(first, 'Сохранить черновик').click()
    await first.getByText(/Не удалось связаться с сервером/).waitFor()
    assert.equal(await field(first, key).inputValue(), 'Повторить')
    // A background refresh on tab focus must also keep the editor mounted offline.
    await first.route('**/api/v1/identity/profile', (route) => route.abort(), { times: 1 })
    await first.evaluate(() => window.dispatchEvent(new Event('focus')))
    await first.getByText(/Не удалось обновить кабинет/).waitFor()
    assert.equal(await field(first, key).inputValue(), 'Повторить')
    const received = first.waitForRequest(
      (request) => request.url().endsWith(url) && request.method() === 'PUT',
    )
    const release = Promise.withResolvers()
    await first.route(
      pattern,
      async (route) => {
        const response = await route.fetch()
        await release.promise
        await route.fulfill({ response })
      },
      { times: 1 },
    )
    await button(first, 'Сохранить черновик').click()
    await received
    await field(first, key).fill('Новее ответа')
    release.resolve()
    await see(first, 'Черновик сохранён')
    assert.equal(await field(first, key).inputValue(), 'Новее ответа')
    const latest = await read()
    assert.equal(latest.revision, 5)
    assert.equal((scenario ? latest.texts : latest)[key], 'Новее ответа')
    if (scenario) {
      const source = JSON.stringify({
        ...JSON.parse(latest.source),
        editor: { note: 'Другая схема' },
      })
      const changed = await admin.request.put(url + '/source', {
        headers: { Origin: origin },
        data: { source, expectedRevision: 5 },
      })
      assert.equal(changed.status(), 200)
      await button(first, 'Сохранить черновик').click()
      await button(first, 'Сравнить').click()
      await first.getByText(/Другая схема/).waitFor()
    }
    const { events } = await (await admin.request.get(api(owner.id) + '/audit')).json()
    assert.deepEqual(
      events.filter((e) => e.objectId === id).map((e) => e.action),
      ['create_' + kind],
    )
    await first.close()
    await second.close()
  }
  console.log('Draft conflicts, comparison, reload and local copies passed')
}
async function checkRestrictedWizard(tab, org) {
  await tab.goto('/app/organizations/' + org + '/onboarding')
  await tab.waitForURL(settings(org))
  await see(tab, 'Настройки организации')
  assert.equal(await button(tab, 'Пропустить мастер').count(), 0)
}

async function checkOnboarding(browser) {
  const { page, id, email } = await user(browser, 'Wizard', 390)
  const root = '/app/organizations/' + id
  const link = (name) => page.getByRole('link', { name, exact: true })
  await link('Начать мастер').click()
  await field(page, 'task').check()
  await button(page, 'Далее к агенту').click()
  await field(page, 'title').fill('Первый агент')
  await field(page, 'name').fill('Иван')
  await button(page, 'Создать и перейти к сценарию').click()
  await button(page, 'Создать черновик сценария').click()
  await field(page, 'greeting').fill('Добрый день!')
  await button(page, 'Назад').click()
  await button(page, 'К сценарию').waitFor()
  await page.goto(root + '/agents')
  await see(page, 'Первый агент')
  await checkWidth(page)
  await page.goto(root + '/scenarios')
  const scenarioPath = await link('Подтверждение заказа').getAttribute('href')
  await checkWidth(page)

  await page.goto('/app/organizations')
  await field(page, 'organization').fill('Вторая организация')
  await button(page, 'Создать организацию').click()
  await link('Начать мастер').click()
  await field(page, 'task').check()
  await button(page, 'Далее к агенту').click()
  await field(page, 'title').waitFor()
  assert.ok(await button(page, 'Выбрать существующего').isDisabled())
  assert.equal(await field(page, 'title').inputValue(), '')
  await page.getByRole('button', { name: /Вторая организация/ }).click()
  await page.getByRole('link', { name: new RegExp(id) }).click()
  await link('Продолжить мастер').click()
  await button(page, 'К сценарию').click()
  assert.equal(await field(page, 'greeting').inputValue(), 'Добрый день!')
  await button(page, 'К проверке диалога').click()
  await button(page, 'Начать проверку').click()
  await see(page, 'Добрый день! Подтверждаете заказ?')
  assert.ok(await button(page, 'К публикации').isDisabled())
  await page.getByLabel('Ответ абонента').fill('да')
  await button(page, 'Ответить').click()
  await page.getByText(/customer_agreed/).first().waitFor()
  await button(page, 'К публикации').click()
  const agent = page.getByRole('group', { name: 'Публикация агента' })
  const scenario = page.getByRole('group', { name: 'Публикация сценария' })
  const publish = async (panel) => {
    await button(panel, 'Проверить перед публикацией').click()
    await button(panel, 'Подтвердить публикацию').click()
  }
  await publish(agent)
  await see(agent, 'Опубликована версия 1')
  await page.route('**/scenarios/*/publish', (route) => route.abort(), { times: 1 })
  await publish(scenario)
  await scenario.getByRole('alert').waitFor()
  await button(page, 'Профиль').click()
  await button(page, 'Выйти').click()
  await page.waitForURL('/login')
  await login(page, email)
  await page.waitForURL(settings(id))
  await link('Продолжить мастер').click()
  await see(agent, 'Опубликована версия 1')
  assert.equal(await button(agent, 'Проверить перед публикацией').count(), 0)
  // A colleague edits the scenario after the first test.
  const editor = await page.context().newPage()
  await editor.goto(scenarioPath)
  await field(editor, 'greeting').fill('Добрый вечер!')
  await button(editor, 'Сохранить черновик').click()
  await see(editor, 'Черновик сохранён')
  await editor.close()
  await button(scenario, 'Проверить перед публикацией').click()
  await button(scenario, 'Загрузить новую редакцию').click()
  await button(page, 'К проверке диалога').waitFor()
  await page.waitForFunction(
    () => document.querySelector('[name=greeting]')?.value === 'Добрый вечер!',
  )
  await button(page, 'К проверке диалога').click()
  await button(page, 'Начать проверку').click()
  await see(page, 'Добрый вечер! Подтверждаете заказ?')
  assert.ok(await button(page, 'К публикации').isDisabled())
  await page.getByLabel('Ответ абонента').fill('нет')
  await button(page, 'Ответить').click()
  await button(page, 'К публикации').click()
  await see(agent, 'Опубликована версия 1')
  await publish(scenario)
  await page.waitForURL(/agents\/[a-f0-9-]{36}$/)
  await see(page, 'Опубликована версия 1')
  await see(page.getByRole('region', { name: 'Связи' }), 'Подтверждение заказа')
  const agentId = page.url().split('/').at(-1)
  await checkWidth(page)
  await checkOrderPair(page, 1, 'Добрый вечер! Подтверждаете заказ?')
  const { agents } = await (await page.request.get(api(id) + '/agents')).json()
  const { scenarios } = await (await page.request.get(api(id) + '/scenarios')).json()
  assert.deepEqual(agents.map((a) => [a.id, a.published.number]), [[agentId, 1]])
  assert.deepEqual(scenarios.map((s) => [s.id, s.version]), [[scenarioPath.split('/').at(-1), 1]])
  await page.goto(settings(id))
  await see(page, 'Удаление организации')
  assert.equal(await link('Продолжить мастер').count(), 0)
  await page.goto(root + '/onboarding')
  await field(page, 'task').check()
  await button(page, 'Далее к агенту').click()
  await field(page, 'agent').selectOption(agentId)
  await button(page, 'К сценарию').click()
  await button(page, 'Создать черновик сценария').waitFor()
  await page.context().close()
  console.log('Onboarding, organization isolation, re-login and published pair passed')
}

const browser = await chromium.launch()
try {
  await checkOnboarding(browser)
  const anna = await user(browser, 'Anna', 1280)
  const boris = await user(browser, 'Boris', 375)
  await button(anna.page, 'Пропустить мастер').click()
  await anna.page.reload()
  await see(anna.page, 'Удаление организации')
  assert.equal(await button(anna.page, 'Пропустить мастер').count(), 0)
  assert.notEqual(anna.id, boris.id)
  const admin = await invite(anna, boris, 'admin')
  await admin.getByRole('link', { name: 'Начать мастер' }).waitFor()
  const viewer = await invite(boris, anna, 'viewer')
  await anna.page.goto(settings(anna.id))
  await see(anna.page, 'Ваша роль · Владелец')
  assert.equal(await button(viewer, 'Сохранить настройки').count(), 0)
  await checkRestrictedWizard(viewer, boris.id)
  await Promise.all([update(anna.page, 200), update(viewer, 403), update(admin, 200)])
  console.log('Mailpit verification, mutual invitations and independent tabs passed')

  const checkOperatorScenarios = await checkScenarios(anna, boris, admin, viewer)
  const checkOperatorAgents = await checkAgents(browser, anna, boris, admin, viewer)
  const checkOperatorPublication = await checkScenarioPublication(anna, boris, admin, viewer)
  const checkOperatorLinks = await checkLinks(anna, boris, admin, viewer)
  const order = await checkOrderJourney(admin, anna.id)
  await captureDialogues(admin, anna.id, order)
  const checkOperatorSimulation = await checkSimulation(anna, boris, admin, viewer)
  await boris.page.reload()
  await boris.page.getByLabel('Роль · ' + anna.email).selectOption('operator')
  await see(boris.page, 'Роль изменена')
  await checkRestrictedWizard(viewer, boris.id)
  await checkOperatorScenarios()
  await checkOperatorAgents()
  await checkOperatorPublication()
  await checkOperatorLinks()
  const checkRevocation = await checkOperatorSimulation()
  await checkDrafts(anna, admin)
  await boris.page.reload()
  await boris.page.getByLabel('Роль · ' + anna.email).selectOption('viewer')
  await see(boris.page, 'Роль изменена')
  await checkRevocation(403)

  await boris.page.reload()
  await boris.page.getByLabel('Роль · ' + anna.email).selectOption('admin')
  await see(boris.page, 'Роль изменена')
  await update(viewer, 200)
  await viewer.reload()
  await see(viewer, 'Ваша роль · Администратор')
  await button(viewer, 'Сохранить настройки').waitFor()
  await button(boris.page, 'Исключить').click()
  await button(boris.page.getByRole('dialog'), 'Исключить').click()
  await see(boris.page, 'Участник исключён')
  await checkRevocation(404)
  await update(viewer, 404)
  await update(anna.page, 200)

  const sessions = '/api/v1/identity/sessions'
  const { sessions: active } = await (await anna.page.request.get(sessions)).json()
  const cookie = await anna.page.context().cookies()
  assert.ok(
    cookie.some(
      (c) => c.name === '__Host-session' && c.httpOnly && c.secure && c.sameSite === 'Lax',
    ),
  )
  const revoked = await anna.page.request.delete(
    sessions + '/' + active.find((s) => s.current).id,
    {
      headers: { Origin: origin },
    },
  )
  assert.equal(revoked.status(), 200)
  // Replay the original cookie to check server-side revocation.
  await anna.page.context().addCookies(cookie)
  await checkRevocation(401)
  assert.equal((await anna.page.request.get(api(anna.id))).status(), 401)
  await update(admin, 200)
  console.log('HTTP 401/403/404, promotion, removal and session revocation passed')
  assert.equal((await anna.page.request.get(api(anna.id) + '/agents')).status(), 401)
} finally {
  await browser.close()
}
