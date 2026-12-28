// Measures the interface inside the real WebKitGTK window. Usage:
//   DBN_E2E_BIN=build/bin/dbnyawit-e2e node tests/perf/webkit.cjs
const { spawn } = require('node:child_process')
const fs = require('node:fs')
const http = require('node:http')
const os = require('node:os')
const path = require('node:path')
const root = path.resolve(__dirname, '../..')
const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'dbn-perf-'))
fs.cpSync(path.join(root, 'frontend/dist'), path.join(dir, 'dist'), { recursive: true })
const srv = http.createServer((q, r) => {
  let b = ''
  r.setHeader('Access-Control-Allow-Origin', '*')
  q.on('data', (d) => { b += d }).on('end', () => { r.end(); if (b) { console.log(JSON.stringify(JSON.parse(b), null, 1)); app.kill('SIGKILL'); process.exit(/"error"/.test(b) ? 1 : 0) } })
}).listen(0, '127.0.0.1')
let app
srv.on('listening', () => {
  const perf = {
    report: `http://127.0.0.1:${srv.address().port}/`, password: process.env.DBN_TEST_PASSWORD || 'Nyawit_Test1',
    profile: { id: '', name: 'Perf', group: '', engine: 'mysql', host: 'localhost', port: 13384, database: 'nyawit_shop', user: 'root', savePassword: false, environment: 'development', environmentName: '', color: '', readOnly: false, tlsMode: 'verify', tlsCompat: '', tlsCaFile: path.join(root, 'tests/fixtures/certs/ca.pem'), tlsServerName: '', connectTimeout: 10, queryTimeout: 0, maxConns: 5, lastUsed: '' },
  }
  const f = path.join(dir, 'dist/index.html')
  fs.writeFileSync(path.join(dir, 'dist/probe.js'), `window.PERF=${JSON.stringify(perf)};\n` + fs.readFileSync(path.join(__dirname, 'probe.js'), 'utf8'))
  fs.writeFileSync(f, fs.readFileSync(f, 'utf8').replace("connect-src 'self'", "connect-src 'self' http://127.0.0.1:*").replace('</body>', '<script defer src="/probe.js"></script></body>'))
  app = spawn(process.env.DBN_E2E_BIN, [], { env: { ...process.env, DBNYAWIT_DATA_DIR: path.join(dir, 'app'), assetdir: path.join(dir, 'dist'), devserver: '127.0.0.1:0' }, stdio: 'ignore' })
  setTimeout(() => { console.error('no report'); app.kill('SIGKILL'); process.exit(1) }, 80000).unref()
})
