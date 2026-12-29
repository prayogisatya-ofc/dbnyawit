// Runs inside the application's own WebKitGTK window (see webkit.cjs) and
// measures what a user would see. Input is synthetic; timings end after the
// next frame has been handed to the compositor.
(async () => {
  const P = window.PERF, App = () => window.go.app.App
  const wait = (ms) => new Promise((r) => setTimeout(r, ms))
  const painted = () => new Promise((r) => requestAnimationFrame(() => { const c = new MessageChannel(); c.port1.onmessage = () => r(performance.now()); c.port2.postMessage(0) }))
  const until = async (f, ms = 20000) => { const t = performance.now(); for (;;) { const v = f(); if (v) return v; if (performance.now() - t > ms) throw new Error('timeout: ' + f); await new Promise(requestAnimationFrame) } }
  const key = (k, o = {}) => (document.activeElement || document.body).dispatchEvent(new KeyboardEvent('keydown', { key: k, bubbles: true, cancelable: true, ctrlKey: true, ...o }))
  const q = (a, p) => { const s = [...a].sort((x, y) => x - y); return Math.round(s[Math.min(s.length - 1, Math.floor(s.length * p))] * 10) / 10 }
  const sum = (a) => ({ median: q(a, 0.5), p95: q(a, 0.95), max: q(a, 1), n: a.length })
  const send = (o) => fetch(P.report, { method: 'POST', body: JSON.stringify(o) })
  const paste = (t) => { const d = new DataTransfer(); d.setData('text/plain', t); document.activeElement.dispatchEvent(new ClipboardEvent('paste', { clipboardData: d, bubbles: true, cancelable: true })) }
  const status = () => document.querySelector('footer [role=status]')?.textContent || ''
  try {
    await until(() => window.go && document.querySelector('[role=tree]'))
    if (!sessionStorage.seeded) {
      const b = await App().Boot()
      await App().UpdateSettings({ ...b.settings, rowCap: 10000 })
      const s = await App().SaveProfile(P.profile, null)
      await App().Connect(s.profile.id, { password: P.password, ssh: null })
      sessionStorage.seeded = 1
      location.reload()
      return
    }
    const out = {}
    const cells = () => document.querySelectorAll('[role=gridcell]').length
    const run = async (sql) => {
      document.querySelector('.cm-content').focus()
      getSelection().selectAllChildren(document.querySelector('.cm-content')); await wait(30)
      paste(sql); await wait(50)
    }
    key('n'); await until(() => document.querySelector('.cm-content')); await wait(200)

    const first = []
    for (let i = 0; i < 15; i++) {
      await run('SELECT ' + i + ' AS n, id, kind FROM nyawit_big.events LIMIT 200')
      const t = performance.now(); key('Enter')
      await until(() => /Selesai/.test(status()) && [...document.querySelectorAll('[role=gridcell]')].some((c) => c.textContent === String(i) && c.id.endsWith('-0-0')))
      const total = (await painted()) - t, m = /([\d.]+) ms/.exec(status())
      first.push(total - (m ? +m[1] : 0)); await wait(40)
    }
    out.firstResultOverheadMs = sum(first)

    const cols = Array.from({ length: 5 }, (_, i) => `id AS id${i}, kind AS kind${i}, amount AS amount${i}, at AS at${i}`).join(', ')
    await run(`SELECT ${cols} FROM nyawit_big.events LIMIT 10000`); key('Enter')
    await until(() => /10[.,]000 rows/.test(status()) && cells() > 50); await wait(300)
    out.gridCellsInDom = cells()
    const g = document.querySelector('[role=grid]'), gaps = []; let last = performance.now(); const end = last + 5000
    while (performance.now() < end) { await new Promise(requestAnimationFrame); const n = performance.now(); gaps.push(n - last); last = n; g.scrollTop += 60; if (g.scrollTop + g.clientHeight >= g.scrollHeight - 5) g.scrollTop = 0 }
    out.gridScroll = { medianFps: Math.round(1000 / q(gaps, 0.5)), frameMs: sum(gaps) }

    for (const [name, size] of [['100KiB', 102400], ['1MiB', 1048576]]) {
      await run('SELECT id, name FROM customers WHERE status = \'active\'; -- a line of text\n'.repeat(Math.ceil(size / 76))); await wait(800)
      const t = []
      for (let i = 0; i < 60; i++) { const a = performance.now(); document.execCommand('insertText', false, 'x'); t.push((await painted()) - a); await wait(15) }
      out['typing' + name + 'Ms'] = sum(t)
    }
    await run('SELECT SUM(SQRT(a.id * b.id)) FROM nyawit_big.events a, nyawit_big.events b'); key('Enter')
    await until(() => /Running/.test(status())); await wait(400)
    let t = performance.now(); key('Backspace', { shiftKey: true })
    await until(() => document.body.innerText.includes('Sudah diminta stop') || /Dibatalkan/.test(status())); out.cancelAcknowledgedMs = Math.round(await painted() - t)
    await until(() => /Dibatalkan/.test(status())); out.cancelFinishedMs = Math.round(await painted() - t)

    const node = (n) => [...document.querySelectorAll('[role=treeitem]')].find((x) => x.textContent === n || x.textContent.startsWith(n))
    const flip = (n) => node(n).querySelector('button').click()
    flip('Perf'); await until(() => node('nyawit_big')); flip('nyawit_big'); await until(() => node('Tabel'))
    t = performance.now(); flip('Tabel'); await until(() => node('t00000')); out.expand1000TablesUncachedMs = Math.round(await painted() - t)
    const cached = []
    for (let i = 0; i < 20; i++) { flip('Tabel'); await until(() => !node('t00000')); await wait(20); const a = performance.now(); flip('Tabel'); await until(() => node('t00000')); cached.push(await painted() - a) }
    out.expand1000TablesCachedMs = sum(cached)
    await send(out)
  } catch (e) { await send({ error: String(e), status: status() }) }
})()
