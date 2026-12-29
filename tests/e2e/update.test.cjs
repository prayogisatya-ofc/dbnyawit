// The update check asks only when told to, and opens only the project's own releases.
const assert = require('node:assert/strict')
const fs = require('node:fs')
const http = require('node:http')
const path = require('node:path')
const { test } = require('node:test')
const { launch } = require('./harness.cjs')

test('the update check offers a newer release and opens its page', { timeout: 60000 }, async (t) => {
  let asked = 0, reply = [200, [{ tag_name: 'v1.2.3', body: '- Lebih cepat\n- <img src=x onerror=alert(1)>', html_url: 'https://evil.example', assets: [] }]]
  const server = http.createServer((_, res) => { asked++; res.writeHead(reply[0]); res.end(JSON.stringify(reply[1])) })
  await new Promise((ok) => server.listen(0, '127.0.0.1', ok))
  process.env.DBN_E2E_RELEASES = `http://127.0.0.1:${server.address().port}/`
  const h = await launch()
  t.after(async () => { await h.stop(); server.close() })
  const { page } = h, opened = path.join(h.data, 'dialog.txt.url')
  const check = async () => { await page.getByRole('button', { name: 'Tampilan' }).click(); await page.getByRole('menuitem', { name: /^Cek pembaruan/ }).click() }
  await page.waitForTimeout(1500)
  assert.equal(asked, 0, 'the application asked without being told to')

  await check()
  const d = page.getByRole('dialog', { name: 'DBNyawit 1.2.3 sudah tersedia' })
  await d.getByText('<img src=x onerror=alert(1)>').waitFor() // shown as text
  assert.equal(await page.getByText('Mengecek pembaruan…').count(), 0)
  await h.shot('update')
  await d.getByRole('button', { name: 'Nanti' }).click()
  assert.equal(fs.existsSync(opened), false)

  await check()
  await d.getByRole('button', { name: 'Buka halaman rilis' }).click()
  for (let i = 0; i < 50 && !fs.existsSync(opened); i++) await page.waitForTimeout(50)
  assert.equal(fs.readFileSync(opened, 'utf8'), 'https://github.com/prayogisatya-ofc/dbnyawit/releases/tag/v1.2.3')

  reply = [200, []]
  await check()
  await page.getByText(/sudah versi terbaru/).waitFor()
  reply = [404, {}]
  await check()
  await page.getByText(/Daftar rilis tidak bisa dibaca dari GitHub \(HTTP 404\)/).waitFor()
  assert.equal(asked, 4)
  assert.deepEqual(h.problems, [])
})
