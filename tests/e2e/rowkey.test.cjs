// Editing a table without a primary key: the user says which columns tell its rows apart.
const assert = require('node:assert/strict')
const { test } = require('node:test')
const { launch, connect, openTables, item, cell, type } = require('./harness.cjs')

for (const engine of ['mysql', 'sqlserver']) {
  test(`${engine}: rows of a table without a key can be edited by chosen columns`, { timeout: 90000 }, async (t) => {
    const h = await launch()
    t.after(() => h.stop())
    const { page } = h
    await connect(h, engine, 'Toko')
    await openTables(h, engine, 'Toko')
    await item(h, 'stock').first().dblclick()
    const d = page.getByRole('dialog', { name: 'Pilih kolom acuan' })
    const box = (n) => d.getByRole('checkbox', { name: new RegExp(`^${n}`) })
    const only = async (...names) => { await box('item').and(page.locator(':enabled')).waitFor(); for (const n of ['item', 'shelf', 'qty']) await box(n).setChecked(names.includes(n)) }
    const save = async () => {
      await page.getByRole('button', { name: /^Cek dan simpan/ }).click()
      const r = page.getByRole('dialog', { name: /^Simpan \d+ perubahan/ })
      await r.waitFor()
      const text = await r.innerText()
      await r.getByRole('button', { name: 'Simpan ke database' }).click()
      return text
    }
    const reloaded = async () => {
      await page.getByRole('button', { name: /^Cek dan simpan/ }).waitFor({ state: 'detached' })
      await page.locator('[aria-busy=true]').waitFor({ state: 'detached' })
    }

    // Cancelling leaves the row alone.
    await cell(h, 'Egrek').dblclick()
    await d.waitFor()
    assert.equal(await box('weight').isDisabled(), true)
    await page.keyboard.press('Escape')
    await d.waitFor({ state: 'detached' })
    assert.equal(await page.getByLabel('Ubah item').count(), 0)

    // The dialog says when the choice is not enough, then the edit goes on where it began.
    await cell(h, 'Egrek').dblclick()
    await only('shelf')
    await d.getByText(/4 dari 6 baris yang tampil belum bisa dibedakan/).waitFor()
    await only('item')
    await h.shot(`${engine}-rowkey`)
    await d.getByRole('button', { name: 'Pakai acuan ini' }).click()
    await page.getByLabel('Ubah item').fill('Egrek baja')
    await page.keyboard.press('Enter')
    await page.getByRole('button', { name: 'Acuan: item' }).waitFor()
    const edge = await page.getByRole('button', { name: 'Hitung baris' }).boundingBox()
    assert.ok(edge.x + edge.width <= 1280, 'the toolbar runs out of the window')
    const text = await save()
    assert.match(text, /kolom acuan pilihanmu: item/)
    await page.getByText('1 perubahan tersimpan.').waitFor()
    await reloaded()
    await cell(h, 'Egrek baja').waitFor()

    // Two rows have this item: refused, and the dialog comes back to choose better.
    await cell(h, '20').dblclick() // asked once per table, not for every cell
    await page.getByLabel('Ubah qty').fill('25')
    await page.keyboard.press('Enter')
    await save()
    await d.getByText(/Ada 2 baris dengan acuan yang sama \(item\)/).waitFor()
    await only('item', 'shelf')
    await d.getByRole('button', { name: 'Pakai acuan ini' }).click()
    await page.getByRole('button', { name: 'Acuan: item, shelf' }).waitFor()
    await save()
    await reloaded()
    await cell(h, '20').waitFor({ state: 'detached' })
    await cell(h, '25').waitFor()
    await cell(h, '10').waitFor()

    // Identical twins can never be told apart, so neither is touched.
    await cell(h, 'Helm').first().click()
    await page.keyboard.press('Delete')
    await save()
    await d.getByRole('alert').getByText(/Ada 2 baris/).waitFor()
    await page.keyboard.press('Escape')
    await page.getByRole('button', { name: 'Buang', exact: true }).click()
    assert.equal(await cell(h, 'Helm').count(), 2)

    // A row whose key holds NULL.
    await cell(h, 'Dodos').click()
    await page.keyboard.press('Delete')
    await save()
    await reloaded()
    await cell(h, 'Dodos').waitFor({ state: 'detached' })

    // While a save waits for someone else's lock, nothing else can be marked and then lost.
    const sql = async (q, mark) => { await type(h, `${q};\nSELECT '${mark}' AS r`); await page.keyboard.press('Control+Shift+Enter'); await cell(h, mark).waitFor(); await page.getByRole('button', { name: 'Stop', exact: true, disabled: true }).waitFor() }
    await page.getByRole('button', { name: 'SQL baru', exact: true }).click()
    await sql(`${engine === 'mysql' ? 'START TRANSACTION' : 'BEGIN TRANSACTION'};\nUPDATE stock SET qty = qty WHERE item = 'Egrek baja'`, 'locked')
    await page.getByRole('tab', { name: /^stock/ }).click()
    await cell(h, '5').dblclick()
    await page.getByLabel('Ubah qty').fill('6')
    await page.keyboard.press('Enter')
    await save()
    await cell(h, 'Pupuk').first().click()
    await page.keyboard.press('Delete')
    await page.getByText('Perubahan sebelumnya masih disimpan. Tunggu sebentar.').waitFor()
    assert.equal(await page.locator('[data-state=deleted]').count(), 0)
    await page.getByRole('tab', { name: /^Query/ }).click()
    await sql('COMMIT', 'released')
    await page.keyboard.press('Control+w')
    await page.getByRole('dialog').getByRole('button', { name: 'Jangan simpan' }).click()
    await reloaded()
    await cell(h, '6').waitFor()

    // The choice outlives the tab, but the table itself still has no key.
    await page.getByRole('tab', { name: 'Struktur', exact: true }).click()
    await page.getByRole('button', { name: 'Tambah primary key' }).waitFor()
    await page.keyboard.press('Control+w')
    await item(h, 'stock').first().dblclick()
    await page.getByRole('button', { name: 'Acuan: item, shelf' }).waitFor()
    await page.keyboard.press('Control+w')
    await page.getByRole('button', { name: 'SQL baru', exact: true }).click()
    await type(h, 'SELECT COUNT(*) AS n, SUM(qty) AS total FROM stock')
    await page.keyboard.press('Control+Enter')
    await cell(h, '43').waitFor() // 10 + 25 + 6 + 1 + 1
    assert.deepEqual(h.problems, [])
  })
}
