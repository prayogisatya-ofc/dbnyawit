// Starts the e2e build of the real application (Go backend included) and
// drives its interface in Chromium through the Wails development bridge.
const { spawn } = require('node:child_process')
const fs = require('node:fs')
const net = require('node:net')
const os = require('node:os')
const path = require('node:path')
const { chromium } = require('playwright')

const root = path.resolve(__dirname, '../..')
const PASSWORD = process.env.DBN_TEST_PASSWORD || 'Nyawit_Test1'
const CA = path.join(root, 'tests/fixtures/certs/ca.pem')
const out = path.join(__dirname, 'out')

const freePort = () => new Promise((ok) => { const s = net.createServer().listen(0, '127.0.0.1', () => { const p = s.address().port; s.close(() => ok(p)) }) })

async function launch({ dir, size = { width: 1280, height: 800 } } = {}) {
  const bin = process.env.DBN_E2E_BIN
  if (!bin) throw new Error('Set DBN_E2E_BIN to a binary built with -tags "dev e2e webkit2_41"')
  if (!process.env.DISPLAY) throw new Error('The desktop window needs a display; run under xvfb-run')
  const data = dir || fs.mkdtempSync(path.join(os.tmpdir(), 'dbn-e2e-'))
  const answer = path.join(data, 'dialog.txt')
  const port = await freePort()
  const log = []
  const app = spawn(bin, [], { env: { ...process.env, DBNYAWIT_DATA_DIR: path.join(data, 'app'), DBN_E2E_DIALOG: answer, devserver: `127.0.0.1:${port}`, assetdir: path.join(root, 'frontend/dist') }, cwd: data })
  app.stdout.on('data', (d) => log.push(String(d)))
  app.stderr.on('data', (d) => log.push(String(d)))
  const url = `http://127.0.0.1:${port}/`
  for (let i = 0; ; i++) {
    if (app.exitCode !== null || i > 100) throw new Error('The application did not start:\n' + log.join(''))
    try { if ((await fetch(url)).ok) break } catch { /* not listening yet */ }
    await new Promise((r) => setTimeout(r, 100))
  }
  const browser = await chromium.launch()
  const page = await browser.newPage({ viewport: size })
  page.setDefaultTimeout(6000)
  const problems = []
  // The development-only bridge overlay throws once at load; release builds do
  // not contain it. Errors from the application itself always count.
  page.on('pageerror', (e) => { if (!/^\s+at .*\/wails\/ipc\.js/m.test(e.stack.split('\n')[1] ?? '')) problems.push('page error: ' + e.stack) })
  page.on('console', (m) => { if (m.type() === 'error') problems.push('console: ' + m.text()) })
  page.on('dialog', (d) => { problems.push('native dialog: ' + d.message()); d.dismiss() })
  await page.goto(url)
  await page.getByText('DBNyawit', { exact: true }).waitFor()
  const h = {
    page, data, problems, log, answer: (p) => fs.writeFileSync(answer, p),
    stop: async () => { await browser.close(); if (app.exitCode === null && app.signalCode === null) { app.kill('SIGKILL'); await new Promise((r) => app.once('exit', r)) } },
    notices: async () => '\nNotices on screen: ' + JSON.stringify(await page.locator('.toasts > div').allInnerTexts().catch(() => [])),
    shot: async (name) => { fs.mkdirSync(out, { recursive: true }); await page.screenshot({ path: path.join(out, name + '.png') }) },
  }
  return h
}

const SERVERS = {
  mysql: { label: 'mysql', port: 13384, user: 'root' },
  sqlserver: { label: 'sqlserver', port: 14322, user: 'sa' },
}

/** Fills the connection dialog like a user would and connects. */
async function addConnection(h, engine, name, { environment } = {}) {
  const { page } = h, s = SERVERS[engine]
  await page.getByRole('button', { name: 'Koneksi baru' }).first().click()
  const d = page.getByRole('dialog')
  await d.getByLabel('Nama', { exact: true }).fill(name)
  await d.getByLabel('Jenis database').selectOption(engine)
  await d.getByLabel('Host').fill('localhost')
  await d.getByLabel('Port').fill(String(s.port))
  await d.getByLabel('User').fill(s.user)
  await d.getByLabel('Password', { exact: true }).fill(PASSWORD)
  await d.getByLabel('Database default').fill('nyawit_shop')
  if (environment) await d.getByRole('combobox', { name: 'Lingkungan' }).selectOption(environment)
  await d.getByRole('tab', { name: 'SSL/TLS' }).click()
  h.answer(CA)
  await d.getByRole('button', { name: 'Pilih…' }).click()
  await page.waitForFunction((v) => [...document.querySelectorAll('input')].some((i) => i.value === v), CA)
  return d
}

/** The password is not saved, so the app asks for it on connect. */
async function connect(h, engine, name, opts) {
  const { page } = h
  const d = await addConnection(h, engine, name, opts)
  await d.getByRole('button', { name: 'Simpan dan sambungkan' }).click()
  await password(h, name)
}
async function password(h, name) {
  const { page } = h
  const ask = page.getByRole('dialog', { name: `Sambungkan ke ${name}` })
  await ask.getByLabel('Password').fill(PASSWORD)
  await ask.getByRole('button', { name: 'Sambungkan' }).click()
  await page.getByRole('treeitem', { name }).getByLabel('tersambung', { exact: true }).waitFor()
}

const item = (h, name) => h.page.getByRole('treeitem', { name, exact: false })
const expand = async (h, name) => { await item(h, name).first().getByRole('button', { name: 'Buka' }).click() }

/** Opens the tree down to the tables of the shop database. */
async function openTables(h, engine, name) {
  await expand(h, name)
  await expand(h, 'nyawit_shop')
  if (engine === 'sqlserver') await expand(h, 'dbo')
  await expand(h, 'Tabel')
}

async function type(h, sql) {
  const ed = h.page.locator('.cm-content:visible')
  await ed.click()
  await h.page.keyboard.press('Control+a')
  await h.page.keyboard.press('Delete')
  await h.page.evaluate((t) => { const dt = new DataTransfer(); dt.setData('text/plain', t); document.activeElement.dispatchEvent(new ClipboardEvent('paste', { clipboardData: dt, bubbles: true, cancelable: true })) }, sql)
}
const cell = (h, text) => h.page.getByRole('gridcell', { name: text, exact: true })

module.exports = { launch, connect, addConnection, password, openTables, expand, item, type, cell, PASSWORD, CA, SERVERS, root }
