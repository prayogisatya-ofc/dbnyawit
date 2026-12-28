// Connects through a private OpenSSH server on this computer.
const assert = require('node:assert/strict')
const { execFileSync, spawn } = require('node:child_process')
const fs = require('node:fs')
const os = require('node:os')
const path = require('node:path')
const { test } = require('node:test')
const { launch, addConnection, item, PASSWORD } = require('./harness.cjs')

test('SSH tunnel: fingerprint review, passphrase, changed key', { timeout: 60000, skip: !fs.existsSync('/usr/sbin/sshd') && 'sshd is not installed' }, async (t) => {
  const h = await launch(), { page } = h, port = 22831
  let sshd
  const serve = (key) => {
    const conf = path.join(h.data, 'sshd.conf')
    fs.writeFileSync(conf, `Port ${port}\nListenAddress 127.0.0.1\nHostKey ${key}\nAuthorizedKeysFile ${h.data}/client.pub\nPasswordAuthentication no\nUsePAM no\nStrictModes no\nPermitRootLogin yes\nPidFile none\n`)
    fs.mkdirSync('/run/sshd', { recursive: true })
    sshd = spawn('/usr/sbin/sshd', ['-D', '-f', conf], { stdio: 'ignore' })
    return new Promise((ok) => setTimeout(ok, 400))
  }
  t.after(async () => { sshd?.kill('SIGKILL'); await h.stop() })
  const keygen = (name, pass) => { const f = path.join(h.data, name); execFileSync('ssh-keygen', ['-q', '-t', 'ed25519', '-N', pass, '-f', f]); return f }
  const client = keygen('client', 'phrase-1'), first = keygen('host1', ''), second = keygen('host2', '')
  await serve(first)
  const d = await addConnection(h, 'mysql', 'Tunnel')
  await d.getByRole('tab', { name: 'SSH tunnel' }).click()
  await d.getByLabel('SSH host').fill('127.0.0.1')
  await d.getByLabel('SSH port').fill(String(port))
  await d.getByLabel('SSH user').fill(os.userInfo().username)
  await d.getByLabel('Log in with').selectOption('key')
  h.answer(client)
  await d.getByRole('button', { name: 'Browse…' }).click()
  await page.waitForFunction((v) => [...document.querySelectorAll('input')].some((i) => i.value === v), client)
  await d.getByRole('button', { name: 'Save and connect' }).click()
  const ask = page.getByRole('dialog', { name: 'Connect to Tunnel' })
  await ask.getByLabel('Password', { exact: true }).or(ask.getByLabel('SSH key passphrase')).first().waitFor()
  const trust = page.getByRole('dialog', { name: 'Trust this SSH server?' })
  const print = execFileSync('ssh-keygen', ['-lf', first + '.pub'], { encoding: 'utf8' }).split(' ')[1]
  // The questions come in any order; answer each as it appears.
  const done = item(h, 'Tunnel').getByLabel('connected', { exact: true })
  let reviewed = false
  for (let i = 0; i < 100 && !(await done.isVisible()); i++) {
    if (await ask.getByLabel('SSH key passphrase').isVisible()) { await ask.getByLabel('SSH key passphrase').fill('phrase-1'); await ask.getByRole('button', { name: 'Connect' }).click() }
    else if (await ask.getByLabel('Password', { exact: true }).isVisible()) { await ask.getByLabel('Password', { exact: true }).fill(PASSWORD); await ask.getByRole('button', { name: 'Connect' }).click() }
    else if (await trust.isVisible()) { await trust.getByText(print).waitFor(); await h.shot('ssh-trust'); reviewed = true; await trust.getByRole('button', { name: 'Trust and continue' }).click() }
    await page.waitForTimeout(100)
  }
  assert.equal(await done.isVisible(), true)
  assert.equal(reviewed, true)
  await item(h, 'Tunnel').first().click({ button: 'right' })
  await page.getByRole('menuitem', { name: 'Disconnect' }).click()
  await item(h, 'Tunnel').getByLabel('disconnected').waitFor()
  sshd.kill('SIGKILL')
  await new Promise((ok) => sshd.once('exit', ok))
  await serve(second)
  await item(h, 'Tunnel').first().click({ button: 'right' })
  await page.getByRole('menuitem', { name: 'Connect' }).click()
  for (let i = 0; i < 60 && !(await page.getByText(/identity of the SSH server .*changed/i).first().isVisible()); i++) {
    for (const [label, value] of [['SSH key passphrase', 'phrase-1'], ['Password', PASSWORD]]) if (await ask.getByLabel(label, { exact: true }).isVisible()) { await ask.getByLabel(label, { exact: true }).fill(value); await ask.getByRole('button', { name: 'Connect' }).click() }
    await page.waitForTimeout(100)
  }
  assert.equal(await page.getByText(/identity of the SSH server .*changed/i).first().isVisible(), true)
  assert.equal(await done.isVisible(), false)
  assert.deepEqual(h.problems, [])
})
