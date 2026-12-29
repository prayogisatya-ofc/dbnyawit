// Creates a profile with a saved password through the interface.
const path = require('node:path')
const { launch, addConnection } = require('../e2e/harness.cjs')
;(async () => {
  const h = await launch({ dir: path.resolve(process.argv[2]) })
  const d = await addConnection(h, 'mysql', 'Shop')
  await d.getByRole('tab', { name: 'Umum' }).click()
  await d.getByLabel(/Simpan password/).check()
  await d.getByRole('button', { name: 'Simpan', exact: true }).click()
  await d.waitFor({ state: 'detached' })
  await h.stop()
})().catch((e) => { console.error(e); process.exit(1) })
