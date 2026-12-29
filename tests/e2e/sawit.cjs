// Start screen, query builder, taking a save back, pictures for a chat and explained errors.
const assert = require('node:assert/strict')
const fs = require('node:fs')
const path = require('node:path')
const { test } = require('node:test')
const { launch, connect, openTables, item, cell, type } = require('./harness.cjs')

module.exports = (engine) => {
  test(`${engine}: start screen, query builder, undo, picture and explained errors`, { timeout: 120000 }, async (t) => {
    const h = await launch({ size: { width: 1360, height: 860 } })
    t.after(() => h.stop())
    const { page } = h, ms = engine === 'sqlserver'
    await page.context().grantPermissions(['clipboard-read', 'clipboard-write'])

    // ---- start screen ----
    const grove = page.getByRole('group', { name: 'Kebun koneksi' })
    await grove.getByRole('button', { name: 'Tanam koneksi baru' }).waitFor()
    await page.getByRole('heading', { level: 1, name: /Juragan!$/ }).waitFor()
    await h.shot(`${engine}-kebun-kosong`)
    await connect(h, engine, 'Toko')
    await grove.getByRole('button', { name: 'Toko, tersambung' }).waitFor()

    // ---- query builder ----
    await page.getByRole('button', { name: 'Rakit query' }).first().click()
    const d = page.getByRole('dialog', { name: 'Rakit query' })
    const sql = d.getByLabel('SQL rakitan')
    const has = (re) => page.waitForFunction(([s, f]) => new RegExp(s, f).test(document.querySelector('[aria-label="SQL rakitan"]')?.textContent ?? ''), [re.source, re.flags]).catch(async () => assert.match(await sql.innerText(), re))
    await d.getByLabel('Cari tabel').fill('ord')
    await d.getByRole('button', { name: 'orders', exact: true }).click()
    await has(/FROM (dbo\.)?orders AS o/)
    await d.getByRole('group', { name: 'Tabel yang nyambung' }).getByRole('button', { name: /^customers/ }).click()
    await has(/LEFT JOIN (dbo\.)?customers AS c\s+ON c\.id = o\.customer_id/)
    await d.getByRole('radio', { name: /^Cuma orders yang punya customers/ }).check()
    await has(/INNER JOIN/)
    await d.getByRole('region', { name: 'Artinya' }).getByText(/Tempelkan customers ke orders/).waitFor()
    // Total per customer, dearest first.
    const orders = d.getByRole('region', { name: 'orders', exact: true })
    for (const c of [/^id/, /^customer_id/]) await orders.getByRole('checkbox', { name: c }).uncheck()
    await d.getByLabel('Ringkasan orders.total').selectOption('sum')
    await orders.getByRole('checkbox', { name: 'status', exact: true }).uncheck()
    await has(/SUM\(o\.total\)[\s\S]*GROUP BY/)
    await d.getByRole('button', { name: 'Tambah saringan' }).click()
    await d.getByLabel('Kolom saringan').selectOption({ label: 'orders.status' })
    await d.getByLabel('Nilai', { exact: true }).fill("open'; --")
    await has(/WHERE o\.status = N?'open''; --'/)
    await d.getByLabel('Nilai', { exact: true }).fill('open')
    await d.getByLabel('Urutkan menurut').selectOption({ label: 'sum orders.total' })
    await d.getByLabel('Arah urutan').selectOption('d')
    await has(/ORDER BY[\s\S]*DESC/)
    await h.shot(`${engine}-rakit`)
    // Closing keeps the work; the result runs in its own tab.
    await page.keyboard.press('Escape')
    await d.waitFor({ state: 'detached' })
    await page.getByRole('button', { name: 'Rakit query' }).first().click()
    await has(/SUM\(o\.total\)/)
    await d.getByRole('button', { name: 'Panen hasilnya' }).click()
    await page.getByRole('gridcell').first().waitFor()
    const first = await page.getByRole('gridcell').allInnerTexts()
    assert.ok(first.some((x) => /\.\d\d$/.test(x)), String(first.slice(0, 8)))

    // Tables without a foreign key: the pair is a guess, or the user's to pick.
    await page.getByRole('button', { name: 'Rakit query' }).first().click()
    await d.getByRole('button', { name: 'Cabut orders' }).click()
    await d.getByRole('button', { name: 'stock', exact: true }).click()
    await d.getByRole('button', { name: 'Tabel lain…' }).click()
    await d.getByLabel('Tabel lain').selectOption('log_lines')
    await d.getByRole('alert').getByText(/Pilih dulu kolom/).waitFor()
    assert.equal(await d.getByRole('button', { name: 'Panen hasilnya' }).isDisabled(), true)
    await d.getByLabel('Kolom stock').selectOption('item')
    await d.getByLabel('Kolom log_lines').selectOption('line')
    await has(/ON \w+\.line = \w+\.item/)
    await d.getByRole('button', { name: 'Taruh di editor' }).click()
    assert.match(await page.locator('.cm-content:visible').innerText(), /LEFT JOIN/)

    // ---- JOIN completion ----
    await type(h, 'SELECT * FROM orders o JOIN')
    await page.keyboard.type(' ')
    const pop = page.locator('.cm-tooltip-autocomplete li').first()
    await pop.waitFor()
    assert.match(await pop.innerText(), /customers/)
    await h.shot(`${engine}-join`)
    await page.waitForTimeout(150) // the editor ignores a key right after the list opens
    await page.keyboard.press('Enter')
    assert.match(await page.locator('.cm-content:visible').innerText(), /JOIN (dbo\.)?customers c ON c\.id = o\.customer_id/)

    // ---- explained error ----
    await type(h, 'SELECT nama FROM customers')
    await page.keyboard.press('Control+Enter')
    const plain = page.getByRole('note', { name: 'Artinya' })
    await plain.getByText(/nama kolom/i).waitFor()
    await h.shot(`${engine}-artinya`)

    // ---- picture for a chat ----
    await type(h, `SELECT ${ms ? 'TOP (60)' : ''} id, name, balance, email FROM customers ORDER BY id ${ms ? '' : 'LIMIT 60'}`)
    await page.keyboard.press('Control+Enter')
    await cell(h, 'Customer 0005').click({ button: 'right' })
    await page.getByRole('menuitem', { name: 'Salin buat WhatsApp…' }).click()
    const w = page.getByRole('dialog', { name: 'Salin buat WhatsApp' })
    await w.getByText(/Cuma 50 dari 60 baris/).waitFor()
    await w.getByLabel(/^Judul/).fill('Saldo pelanggan')
    await h.shot(`${engine}-whatsapp`)
    const file = path.join(h.data, 'saldo')
    h.answer(file)
    await w.getByRole('button', { name: 'Simpan PNG…' }).click()
    await w.waitFor({ state: 'detached', timeout: 1500 }) // toBlob took up to 6 seconds here
    const png = fs.readFileSync(file + '.png')
    assert.equal(png.subarray(1, 4).toString(), 'PNG')
    fs.copyFileSync(file + '.png', path.join(__dirname, 'out', `${engine}-whatsapp-gambar.png`))
    await cell(h, 'Customer 0005').click({ button: 'right' })
    await page.getByRole('menuitem', { name: 'Salin buat WhatsApp…' }).click()
    await w.getByRole('button', { name: 'Salin gambar' }).click()
    await page.getByText(/Gambarnya disalin/).waitFor({ timeout: 1500 })
    assert.deepEqual(await page.evaluate(async () => (await navigator.clipboard.read()).flatMap((i) => i.types)), ['image/png'])

    // ---- taking a save back ----
    await type(h, `DROP TABLE IF EXISTS e2e_undo_anak;\nDROP TABLE IF EXISTS e2e_undo;\nCREATE TABLE e2e_undo (id INT PRIMARY KEY, name VARCHAR(20) NULL);\nINSERT INTO e2e_undo VALUES (1, 'Ani'), (2, 'Budi'), (3, NULL);\nCREATE TABLE e2e_undo_anak (id INT PRIMARY KEY, induk INT, FOREIGN KEY (induk) REFERENCES e2e_undo (id) ON DELETE CASCADE);`)
    await page.keyboard.press('Control+Shift+Enter')
    await page.getByRole('button', { name: 'Ya, jalankan' }).click()
    await page.getByRole('button', { name: 'Ya, jalankan' }).waitFor({ state: 'detached' })
    await page.getByText(/Selesai/).first().waitFor()
    await openTables(h, engine, 'Toko')
    await item(h, 'e2e_undo').first().dblclick()
    const undo = page.getByRole('button', { name: 'Urungkan', exact: true })
    const save = async (n) => {
      await page.getByRole('button', { name: /^Cek dan simpan/ }).click()
      await page.getByRole('dialog', { name: `Simpan ${n} perubahan?` }).getByRole('button', { name: 'Simpan ke database' }).click()
      await page.getByRole('button', { name: /^Cek dan simpan/ }).waitFor({ state: 'detached' })
      await undo.waitFor()
      await page.locator('[aria-busy=true]').waitFor({ state: 'detached' })
    }
    const edit = async (from, to) => { await cell(h, from).dblclick(); await page.getByLabel('Ubah name').fill(to); await page.keyboard.press('Enter') }
    await edit('Ani', 'Ani 2')
    await cell(h, 'Budi').click()
    await page.keyboard.press('Delete')
    await save(2)
    await cell(h, 'Ani 2').waitFor()
    assert.equal(await cell(h, 'Budi').count(), 0)
    await edit('Ani 2', 'Ani 3')
    assert.equal(await undo.count(), 0) // not while there are unsaved edits
    await save(1)
    for (const name of ['Ani 2', 'Ani']) {
      await undo.click()
      const a = page.getByRole('dialog', { name: 'Urungkan simpanan terakhir?' })
      await a.waitFor()
      // Rows that a foreign key deleted elsewhere do not come back, and that is said.
      assert.equal(await a.getByText(/data di e2e_undo_anak\. Data itu tidak ikut kembali/).count(), name === 'Ani' ? 1 : 0)
      if (name === 'Ani') await h.shot(`${engine}-urungkan`)
      await a.getByRole('button', { name: 'Urungkan' }).click()
      await cell(h, name).waitFor()
    }
    await cell(h, 'Budi').waitFor()
    await undo.waitFor({ state: 'detached' })
    // Somebody else changed the row meanwhile: nothing is touched.
    await edit('Ani', 'Ani 9')
    await save(1)
    await page.keyboard.press('Control+n')
    await type(h, `UPDATE e2e_undo SET name = 'orang lain' WHERE id = 1`)
    await page.keyboard.press('Control+Enter')
    await page.getByText(/1 baris/).first().waitFor()
    await page.getByRole('tab', { name: /e2e_undo/ }).click()
    await undo.click()
    await page.getByRole('dialog', { name: 'Urungkan simpanan terakhir?' }).getByRole('button', { name: 'Urungkan' }).click()
    await page.getByText(/sudah diubah atau dihapus orang lain/).waitFor()
    await page.keyboard.press('F5')
    await cell(h, 'orang lain').waitFor()

    // ---- start screen again, with something to show ----
    for (let n = await page.getByRole('tab').count(); n > 0; n--) {
      await page.keyboard.press('Control+w')
      const drop = page.getByRole('button', { name: 'Jangan simpan' })
      await page.waitForTimeout(150)
      if (await drop.count()) await drop.click()
    }
    await page.getByText(/Hari ini sudah panen/).waitFor()
    assert.equal(await page.getByRole('list', { name: 'Query per hari' }).getByRole('listitem').count(), 7)
    await page.getByRole('region', { name: 'Pohon langganan' }).getByRole('button', { name: /e2e_undo/ }).waitFor()
    await h.shot(`${engine}-kebun`)
    await grove.getByRole('button', { name: 'Toko, tersambung' }).press('Enter')
    await page.locator('.cm-content:visible').waitFor()
    assert.deepEqual(h.problems, [])
  })
}
