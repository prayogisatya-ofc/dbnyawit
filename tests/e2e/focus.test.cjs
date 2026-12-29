// A tab that closes in the background must not take the keyboard from a dialog.
const assert = require('node:assert/strict')
const { test } = require('node:test')
const { launch, connect, type, cell } = require('./harness.cjs')

test('typing stays in a dialog that opened while a tab was closing', { timeout: 60000 }, async (t) => {
  const h = await launch()
  t.after(() => h.stop())
  const { page } = h
  await connect(h, 'mysql', 'My')
  await page.getByRole('button', { name: 'SQL baru', exact: true }).click()
  for (let i = 0; i < 8; i++) {
    await page.getByRole('button', { name: 'SQL baru', exact: true }).click()
    await type(h, `SELECT 'run ${i}' AS r`)
    await page.keyboard.press('Control+Enter')
    await cell(h, `run ${i}`).waitFor()
    await page.keyboard.press('Control+w')
    await page.getByRole('dialog').getByRole('button', { name: 'Jangan simpan' }).click()
    await page.keyboard.press('Control+Shift+P') // the tab still ends its session on the server
    const box = page.getByRole('combobox', { name: 'Cari perintah' })
    await box.waitFor()
    await page.waitForFunction(() => document.querySelectorAll('[role=tab]').length <= 1 || !document.querySelector('[role=tablist]'), null, { timeout: 2000 }).catch(() => {})
    await page.keyboard.type('sesi')
    assert.equal(await box.inputValue(), 'sesi', `round ${i}`)
    await page.keyboard.press('Escape')
  }
  assert.deepEqual(h.problems, [])
})
