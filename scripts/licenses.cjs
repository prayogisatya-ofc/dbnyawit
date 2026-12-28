// Lists every shipped third-party component with its licence text.
const { execFileSync } = require('node:child_process')
const fs = require('node:fs')
const path = require('node:path')
const root = path.resolve(__dirname, '..')
const go = (goos) => execFileSync('go', ['list', '-deps', '-tags', 'production desktop webkit2_41', '-f', '{{with .Module}}{{if not .Main}}{{.Path}}\t{{.Version}}\t{{.Dir}}{{end}}{{end}}', '.'], { cwd: root, encoding: 'utf8', env: { ...process.env, GOOS: goos, CGO_ENABLED: goos === 'linux' ? '1' : '0' } })
const all = new Map()
for (const l of (go('linux') + go('windows')).split('\n').filter(Boolean)) { const [n, v, d] = l.split('\t'); all.set(`${n} ${v}`, d) }
const nm = path.join(root, 'frontend/node_modules')
const walk = (name, from) => {
  let d
  for (let at = from; ; at = path.dirname(at)) { d = path.join(at, 'node_modules', name); if (fs.existsSync(path.join(d, 'package.json'))) break; if (at === path.dirname(at)) return }
  const p = JSON.parse(fs.readFileSync(path.join(d, 'package.json')))
  const k = `${p.name} ${p.version} (npm)`
  if (all.has(k)) return
  all.set(k, d)
  Object.keys(p.dependencies ?? {}).forEach((x) => walk(x, d))
}
Object.keys(JSON.parse(fs.readFileSync(path.join(root, 'frontend/package.json'))).dependencies).forEach((x) => walk(x, path.dirname(nm)))
all.set(`Go ${execFileSync('go', ['env', 'GOVERSION'], { encoding: 'utf8' }).trim().slice(2)} standard library`, execFileSync('go', ['env', 'GOROOT'], { encoding: 'utf8' }).trim())
const missing = []
const out = [...all].sort(([a], [b]) => a.localeCompare(b)).map(([k, d]) => {
  const f = fs.readdirSync(d).filter((x) => /^(licen[cs]e|copying|notice|ofl)/i.test(x) && fs.statSync(path.join(d, x)).isFile())
  let text = f.map((x) => fs.readFileSync(path.join(d, x), 'utf8').trim()).join('\n\n')
  if (!text) { const p = path.join(d, 'package.json'); const l = fs.existsSync(p) && JSON.parse(fs.readFileSync(p)).license; missing.push(`${k}: ${l || 'unknown'}`); text = `Declared licence: ${l || 'unknown'}` }
  return `${'='.repeat(78)}\n${k}\n${'='.repeat(78)}\n${text}\n`
})
fs.writeFileSync(process.argv[2], `DBNyawit contains the following ${out.length} third-party components.\n\n${out.join('\n')}`)
console.log(`${out.length} components; without a licence file: ${missing.join('; ') || 'none'}`)
