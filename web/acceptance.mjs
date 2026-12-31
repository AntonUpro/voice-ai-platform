import assert from 'node:assert/strict'
import { setTimeout as delay } from 'node:timers/promises'
import { chromium } from 'playwright'

const origin = process.env.WEB_ORIGIN
const mail = 'http://127.0.0.1:' + process.env.MAILPIT_HTTP_PORT + '/api/v1/'
const password = 'Сосновая тропа у озера 315'
const field = (page, name) => page.locator('input[name="' + name + '"]')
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

async function user(browser, name, width) {
  const context = await browser.newContext({ baseURL: origin, viewport: { width, height: 850 } })
  context.setDefaultTimeout(10000)
  await context.route('https://**', (route) => route.abort())
  const page = await context.newPage()
  const email = name.toLowerCase() + '@example.invalid'
  await page.goto('/register')
  for (const [key, value] of Object.entries({ name, email, password, repeat: password })) {
    await field(page, key).fill(value)
  }
  await button(page, 'Зарегистрироваться').click()
  await page.goto(await letter(email, '/verify-email'))
  await page.locator('form button').click()
  await see(page, 'Email подтверждён. Войдите в кабинет.')
  await page.goto('/login')
  await field(page, 'email').fill(email)
  await field(page, 'password').fill(password)
  await button(page, 'Войти').click()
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

const browser = await chromium.launch()
try {
  const anna = await user(browser, 'Anna', 1280)
  const boris = await user(browser, 'Boris', 375)
  assert.notEqual(anna.id, boris.id)
  const admin = await invite(anna, boris, 'admin')
  const viewer = await invite(boris, anna, 'viewer')
  await anna.page.goto(settings(anna.id))
  await see(anna.page, 'Ваша роль · Владелец')
  assert.equal(await button(viewer, 'Сохранить настройки').count(), 0)
  await Promise.all([update(anna.page, 200), update(viewer, 403), update(admin, 200)])
  console.log('Mailpit verification, mutual invitations and independent tabs passed')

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
  assert.equal((await anna.page.request.get(api(anna.id))).status(), 401)
  await update(admin, 200)
  console.log('HTTP 401/403/404, promotion, removal and session revocation passed')
} finally {
  await browser.close()
}
