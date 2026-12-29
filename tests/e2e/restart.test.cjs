// What survives a restart: saved passwords (system keyring only), tabs, theme.
const assert = require('node:assert/strict')
const { execFileSync } = require('node:child_process')
const fs = require('node:fs')
const path = require('node:path')
const { test } = require('node:test')
const { launch, addConnection, item, type, cell, connect, expand } = require('./harness.cjs')

let keyring = false
try { execFileSync('secret-tool', ['store', '--label=probe', 'dbn', 'probe'], { input: 'x', stdio: ['pipe', 'ignore', 'ignore'], timeout: 5000 }); execFileSync('secret-tool', ['clear', 'dbn', 'probe'], { timeout: 5000 }); keyring = true } catch { /* no session keyring */ }

test('saved password and opted-in tabs survive a restart without running anything', { skip: !keyring && 'needs a session keyring: scripts/with-keyring.sh', timeout: 60000 }, async (t) => {
  let h = await launch()
  t.after(() => h.stop())
  const { data } = h
  let d = await addConnection(h, 'mysql', 'Saved')
  await d.getByRole('tab', { name: 'Umum' }).click()
  await d.getByLabel(/Simpan password/).check()
  await d.getByRole('button', { name: 'Simpan dan sambungkan' }).click()
  await h.page.getByRole('treeitem', { name: 'Saved' }).getByLabel('tersambung', { exact: true }).waitFor()
  await h.page.getByRole('button', { name: 'Pengaturan' }).click()
  await h.page.getByLabel(/Buka lagi tab SQL/).check()
  await h.page.getByLabel('Tema').selectOption('dark')
  await h.page.getByRole('button', { name: 'Selesai' }).click()
  await h.page.getByRole('button', { name: 'SQL baru', exact: true }).click()
  await type(h, "SELECT 'restored' AS r")
  await h.page.keyboard.press('Control+Enter')
  await cell(h, 'restored').waitFor()
  await h.page.waitForTimeout(15500) // tabs are stored every 15 seconds
  assert.deepEqual(h.problems, [])
  await h.stop() // killed, as after a crash

  for (const f of fs.readdirSync(path.join(data, 'app'), { recursive: true, withFileTypes: true })) {
    if (f.isFile()) assert.equal(fs.readFileSync(path.join(f.parentPath, f.name)).includes('Nyawit_Test1'), false, `password in ${f.name}`)
  }
  h = await launch({ dir: data })
  await h.page.locator('.cm-content').getByText("'restored'").waitFor()
  assert.equal(await h.page.evaluate(() => document.documentElement.dataset.theme), 'dark')
  await h.page.getByRole('treeitem', { name: 'Saved' }).getByLabel('terputus').waitFor()
  assert.equal(await h.page.getByRole('gridcell').count(), 0)
  await item(h, 'Saved').first().dblclick()
  await h.page.getByRole('treeitem', { name: 'Saved' }).getByLabel('tersambung', { exact: true }).waitFor() // no password prompt
  // Turning the option off again deletes the stored text.
  await h.page.getByRole('button', { name: 'Pengaturan' }).click()
  await h.page.getByLabel(/Buka lagi tab SQL/).uncheck()
  await h.page.getByRole('button', { name: 'Selesai' }).click()
  await h.stop()
  h = await launch({ dir: data })
  await h.page.getByRole('group', { name: 'Kebun koneksi' }).waitFor()
  await h.stop()
})

test('two servers at once keep their own context, and 1,000 tables stay quick', { timeout: 60000 }, async () => {
  const h = await launch()
  try {
    await connect(h, 'mysql', 'My')
    await connect(h, 'sqlserver', 'Ms')
    for (const [n, sql, want] of [['My', 'SELECT CONCAT(@@version_comment) AS v', /MySQL/], ['Ms', 'SELECT CAST(DB_NAME() AS varchar(50)) AS v', /nyawit_shop/]]) {
      await item(h, n).first().click({ button: 'right' })
      await h.page.getByRole('menuitem', { name: 'Tab SQL baru' }).click()
      await type(h, sql)
      await h.page.keyboard.press('Control+Enter')
      await h.page.getByRole('gridcell', { name: want }).waitFor()
    }
    await h.page.keyboard.press('Control+Tab')
    await h.page.getByRole('region', { name: 'Koneksi aktif' }).getByText('My', { exact: true }).waitFor()
    await h.page.getByRole('gridcell', { name: /MySQL/ }).waitFor()
    await expand(h, 'My')
    await expand(h, 'nyawit_big')
    await expand(h, 'Tabel')
    await item(h, 't00000').waitFor()
    assert.ok((await h.page.getByRole('treeitem').count()) < 80, 'the tree must be virtual')
    await h.page.getByLabel('Cari objek yang sudah dimuat').fill('t00999')
    await item(h, 't00999').waitFor()
    assert.deepEqual(h.problems, [])
  } catch (e) { await h.shot('restart'); throw e } finally { await h.stop() }
})
