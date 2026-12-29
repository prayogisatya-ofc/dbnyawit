// Panel sizes. On a scaled display the pointer reports fractions of a pixel.
const assert = require('node:assert/strict')
const { test } = require('node:test')
const { launch } = require('./harness.cjs')

test('a panel dragged by a fraction of a pixel is stored, and so is every later setting', { timeout: 60000 }, async (t) => {
  let h = await launch()
  t.after(() => h.stop())
  const { data } = h
  const bar = () => h.page.getByRole('separator', { name: 'Ubah lebar panel kiri' })
  const width = () => h.page.locator('aside').evaluate((e) => e.getBoundingClientRect().width)
  const b = await bar().boundingBox()
  await h.page.mouse.move(b.x + 2, 300)
  await h.page.mouse.down()
  for (let i = 1; i <= 10; i++) await h.page.mouse.move(b.x + 2 + i * 3.7999, 300)
  assert.notEqual((await width()) % 1, 0, 'the pointer did not report fractions, so this test proves nothing')
  await h.page.mouse.up()
  await h.page.getByRole('button', { name: 'Pengaturan' }).click()
  await h.page.getByLabel('Tema').selectOption('dark')
  await h.page.getByRole('button', { name: 'Selesai' }).click()
  await h.page.waitForTimeout(300)
  assert.deepEqual(h.problems, [])
  await h.stop()

  h = await launch({ dir: data })
  assert.equal(await width(), 308)
  assert.equal(await h.page.evaluate(() => document.documentElement.dataset.theme), 'dark')
})
