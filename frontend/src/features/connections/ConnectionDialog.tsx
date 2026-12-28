import { CheckCircle2, LoaderCircle, OctagonAlert } from 'lucide-react'
import { useRef, useState, type ReactNode } from 'react'
import { api, toError, type AppError, type Engine, type Profile, type TestResult } from '../../bindings/api'
import { connect, disconnect, reloadProfiles, reviewHost } from '../../app/actions'
import { Modal } from '../../components/Overlay'
import { connected, get, set, useApp } from '../../stores/app'
import { showError, toast } from '../../stores/ui'
import { duration } from '../results/cells'

export const blank: Profile = {
  id: '', name: '', group: '', engine: 'mysql', host: 'localhost', port: 3306, database: '', user: 'root', savePassword: false, environment: 'development',
  environmentName: '', color: '', readOnly: false, tlsMode: 'verify', tlsCompat: '', tlsCaFile: '', tlsServerName: '', connectTimeout: 10, queryTimeout: 0, maxConns: 5, lastUsed: '',
  instance: '', sshHost: '', sshPort: 22, sshUser: '', sshAuth: 'password', sshKeyFile: '',
}
const PORTS: Record<Engine, number> = { mysql: 3306, mariadb: 3306, sqlserver: 1433 }
const COLORS = ['', '#2563eb', '#16794b', '#a85a0a', '#b42318', '#7c3aed', '#0e7490']

type Tab = 'general' | 'ssl' | 'ssh' | 'advanced'
export type Errors = Partial<Record<keyof Profile, string>>

export function validate(p: Profile): Errors {
  const e: Errors = {}
  const int = (v: number, lo: number, hi: number) => Number.isInteger(v) && v >= lo && v <= hi
  if (!p.name.trim()) e.name = 'Enter a name'
  if (!p.host.trim()) e.host = 'Enter a host name or address'
  else if (/[\s/?#@\\]/.test(p.host.trim())) e.host = 'Only a host name or address, without port or instance name'
  if (p.engine === 'sqlserver' && p.instance.trim()) {
    if (!/^[\w$#]{1,16}$/.test(p.instance.trim())) e.instance = 'Only the instance name'
    else if (p.sshHost.trim()) e.instance = 'Not available through SSH. Use the port of the instance.'
  }
  if (!int(p.port, 1, 65535)) e.port = '1 to 65535'
  if (!p.user) e.user = 'Enter a user name'
  if (!int(p.connectTimeout, 1, 300)) e.connectTimeout = '1 to 300 seconds'
  if (!int(p.queryTimeout, 0, 86400)) e.queryTimeout = '0 to 86400 seconds'
  if (!int(p.maxConns, 2, 50)) e.maxConns = '2 to 50'
  if (p.sshHost.trim()) {
    if (/[\s/?#@\\]/.test(p.sshHost.trim())) e.sshHost = 'Only a host name or address'
    if (!int(p.sshPort, 1, 65535)) e.sshPort = '1 to 65535'
    if (!p.sshUser) e.sshUser = 'Enter a user name'
    if (p.sshAuth === 'key' && !p.sshKeyFile) e.sshKeyFile = 'Choose the private key'
  }
  return e
}
const TAB_OF: Partial<Record<keyof Profile, Tab>> = { sshHost: 'ssh', sshPort: 'ssh', sshUser: 'ssh', sshKeyFile: 'ssh', connectTimeout: 'advanced', queryTimeout: 'advanced', maxConns: 'advanced' }

function Field({ label, error, hint, children, className = '' }: { label: string; error?: string; hint?: string; children: ReactNode; className?: string }) {
  return (
    <div className={`flex flex-col gap-1 min-w-0 ${className}`}><label className="flex flex-col gap-1"><span className="label">{label}</span>{children}</label>
      {error ? <span className="text-danger text-xs" role="alert">{error}</span> : hint && <span className="text-muted text-xs">{hint}</span>}</div>
  )
}

export function ConnectionDialog({ initial }: { initial: Partial<Profile> }) {
  const editing = !!initial.id
  const [p, setP] = useState<Profile>({ ...blank, ...initial })
  const [password, setPassword] = useState<string | null>(null) // null = not touched
  const [ssh, setSsh] = useState<string | null>(null)
  const [tab, setTab] = useState<Tab>('general')
  const [tried, setTried] = useState(false)
  const [busy, setBusy] = useState<'' | 'test' | 'save'>('')
  const [result, setResult] = useState<{ ok?: TestResult; error?: AppError } | null>(null)
  const canSave = useApp((s) => s.canSavePassword)
  const groups = useApp((s) => s.profiles.map((x) => x.group).filter(Boolean).join('\n'))
  const run = useRef(0)
  const errors = tried ? validate(p) : {}
  const edit = (x: Partial<Profile>) => { setP((o) => ({ ...o, ...x })); setResult(null); run.current++; setBusy((b) => (b === 'test' ? '' : b)) }
  const close = () => { run.current++; set({ editing: null }) }

  const valid = () => {
    setTried(true)
    const bad = Object.keys(validate(p))[0] as keyof Profile | undefined
    if (bad) setTab(TAB_OF[bad] ?? 'general')
    return !bad
  }
  const test = async () => {
    if (!valid()) return
    const id = ++run.current
    setBusy('test')
    setResult(null)
    const once = () => api.testConnection(p, { password, ssh }).then((ok) => ({ ok, error: undefined }), (e) => ({ ok: undefined, error: toError(e) }))
    let r = await once()
    if (id !== run.current) return // the form changed meanwhile
    if (r.error?.code === 'ssh-host-unknown' && (await reviewHost(p, r.error).catch(() => false))) r = await once()
    if (id !== run.current) return
    setBusy('')
    setResult(r)
  }
  const save = async (thenConnect: boolean) => {
    if (!valid()) return
    const live = editing && connected(get(), p.id)
    setBusy('save')
    try {
      if (live && !(await disconnect(p.id))) return
      const r = await api.saveProfile(p, { password, ssh })
      if (r.warning) toast('warning', r.warning)
      await reloadProfiles()
      close()
      if (thenConnect || live) void connect(r.profile.id)
    } catch (e) {
      showError(e)
    } finally {
      setBusy('')
    }
  }
  const text = (k: 'name' | 'host' | 'instance' | 'user' | 'database' | 'group' | 'tlsServerName' | 'tlsCaFile' | 'environmentName' | 'sshHost' | 'sshUser' | 'sshKeyFile') =>
    ({ className: 'field', value: p[k], 'aria-invalid': !!errors[k], spellCheck: false, autoComplete: 'off', onChange: (e: { target: { value: string } }) => edit({ [k]: e.target.value }) })
  const num = (k: 'port' | 'sshPort' | 'connectTimeout' | 'queryTimeout' | 'maxConns') =>
    ({ className: 'field', inputMode: 'numeric' as const, value: Number.isNaN(p[k]) ? '' : p[k], 'aria-invalid': !!errors[k], onChange: (e: { target: { value: string } }) => edit({ [k]: /^\d+$/.test(e.target.value) ? Number(e.target.value) : NaN }) })
  const mssql = p.engine === 'sqlserver'

  return (
    <Modal title={editing ? `Edit ${initial.name}` : 'New connection'} onClose={close} width={600} footer={<>
      <button className="btn mr-auto" disabled={!!busy} onClick={() => void test()}>{busy === 'test' && <LoaderCircle size={14} className="animate-spin" />}Test connection</button>
      <button className="btn" onClick={close}>Cancel</button>
      <button className="btn" disabled={busy === 'save'} onClick={() => void save(false)}>Save</button>
      <button className="btn btn-primary" disabled={busy === 'save'} onClick={() => void save(true)}>Save and connect</button>
    </>}>
      <div role="tablist" aria-label="Connection settings" className="flex border-b border-line -mt-2 mb-4">
        {(['general', 'ssl', 'ssh', 'advanced'] as const).map((t) => <button key={t} role="tab" aria-selected={tab === t} className="subtab" onClick={() => setTab(t)}>{{ general: 'General', ssl: 'SSL/TLS', ssh: 'SSH tunnel', advanced: 'Advanced' }[t]}</button>)}
      </div>
      <form className="min-h-80" onSubmit={(e) => { e.preventDefault(); void save(true) }}>
        <button type="submit" hidden />
        {tab === 'general' && <div className="grid grid-cols-6 gap-3">
          <Field label="Name" error={errors.name} className="col-span-4"><input {...text('name')} data-autofocus /></Field>
          <Field label="Database engine" className="col-span-2">
            <select className="field" value={p.engine} onChange={(e) => { const engine = e.target.value as Engine; edit({ engine, port: p.port === PORTS[p.engine] ? PORTS[engine] : p.port, user: p.user === 'root' && engine === 'sqlserver' ? 'sa' : p.user === 'sa' && engine !== 'sqlserver' ? 'root' : p.user }) }}>
              <option value="mysql">MySQL</option><option value="mariadb">MariaDB</option><option value="sqlserver">SQL Server</option></select></Field>
          <Field label="Host" error={errors.host} className="col-span-4"><input {...text('host')} /></Field>
          <Field label="Port" error={errors.port} className="col-span-2"><input {...num('port')} /></Field>
          {mssql && <Field label="Named instance" error={errors.instance} className="col-span-6" hint="Leave empty to use the port. With a name, the SQL Server Browser service on UDP port 1434 is asked for the port."><input {...text('instance')} placeholder="(optional) SQLEXPRESS" /></Field>}
          <Field label="User" error={errors.user} className="col-span-3" hint={mssql ? 'SQL Server authentication' : undefined}><input {...text('user')} /></Field>
          <Field label="Password" className="col-span-3"><input className="field" type="password" autoComplete="new-password" value={password ?? ''} placeholder={editing && initial.savePassword ? '(saved)' : ''} onChange={(e) => { setPassword(e.target.value); setResult(null) }} /></Field>
          <div className="col-span-6 -mt-1">
            <label className="flex items-center gap-2"><input type="checkbox" disabled={!canSave} checked={p.savePassword && canSave} onChange={(e) => edit({ savePassword: e.target.checked })} />Save password in the system credential store</label>
            {!canSave && <p className="text-muted text-xs mt-1">No credential store is available, so DBNyawit asks for the password on each connect. It is never stored in plain text.</p>}
          </div>
          <Field label="Default database" className="col-span-3"><input {...text('database')} placeholder="(optional)" /></Field>
          <Field label="Group" className="col-span-3"><input {...text('group')} list="groups" placeholder="(optional)" /></Field>
          <datalist id="groups">{[...new Set(groups.split('\n'))].filter(Boolean).map((g) => <option key={g} value={g} />)}</datalist>
          <Field label="Environment" className="col-span-3">
            <select className="field" value={p.environment} onChange={(e) => { const environment = e.target.value as Profile['environment']; edit({ environment, readOnly: environment === 'production' ? true : p.readOnly }) }}>
              <option value="development">Development</option><option value="staging">Staging</option><option value="production">Production</option><option value="custom">Custom</option></select></Field>
          {p.environment === 'custom' ? <Field label="Environment name" className="col-span-3"><input {...text('environmentName')} maxLength={20} /></Field> : <span className="col-span-3" />}
          <label className="col-span-3 flex items-center gap-2"><input type="checkbox" checked={p.readOnly} onChange={(e) => edit({ readOnly: e.target.checked })} />Read-only until unlocked</label>
          <fieldset className="col-span-3 flex items-center gap-1.5"><legend className="sr-only">Colour</legend>
            {COLORS.map((c) => <label key={c} className={`w-5 h-5 rounded border grid place-items-center text-xs ${p.color === c ? 'border-fg border-2' : 'border-line'}`} style={{ background: c || undefined }}>
              <input type="radio" name="color" className="sr-only" aria-label={c || 'No colour'} checked={p.color === c} onChange={() => edit({ color: c })} />{!c && '–'}</label>)}
          </fieldset>
          {p.environment === 'production' && !p.readOnly && <p className="col-span-6 text-warn">Production without read-only: every change still needs a confirmation.</p>}
        </div>}
        {tab === 'ssl' && <div className="flex flex-col gap-3">
          <Field label="Encryption">
            <select className="field" value={p.tlsMode} onChange={(e) => edit({ tlsMode: e.target.value as Profile['tlsMode'] })}>
              <option value="verify">Encrypted, certificate checked (recommended)</option><option value="insecure">Encrypted, certificate not checked</option><option value="disabled">Not encrypted</option></select></Field>
          {p.tlsMode === 'insecure' && <p className="text-warn">Anyone who controls the network between you and the server can impersonate it. Prefer choosing the server's CA certificate instead.</p>}
          {p.tlsMode === 'disabled' && <p className="text-warn">Queries and results travel unprotected{mssql ? '' : ', and some servers refuse the login'}. Use this only on this computer or a trusted network.</p>}
          {p.tlsMode === 'verify' && <>
            <Field label="CA certificate (PEM)" hint="Leave empty to use the certificates the operating system trusts.">
              <span className="flex gap-2"><input {...text('tlsCaFile')} /><button type="button" className="btn" onClick={() => void api.pickCAFile().then((f) => { if (f) edit({ tlsCaFile: f }) }, showError)}>Browse…</button></span></Field>
            <Field label="Expected server name" hint="Only needed when the certificate was issued for a different name than the host."><input {...text('tlsServerName')} placeholder={p.host} /></Field>
          </>}
          {p.tlsMode !== 'disabled' && <Field label="Old servers" hint="These settings allow weaker encryption. Use them only when the server cannot be upgraded.">
            <select className="field" value={p.tlsCompat} onChange={(e) => edit({ tlsCompat: e.target.value as Profile['tlsCompat'] })}>
              <option value="">Modern encryption only</option><option value="rsa">Allow RSA key exchange (MySQL 5.7)</option><option value="tls10">Allow TLS 1.0 and 1.1 (very old servers)</option></select></Field>}
        </div>}
        {tab === 'ssh' && <div className="grid grid-cols-6 gap-3">
          <Field label="SSH host" error={errors.sshHost} hint="Leave empty to connect directly. The database host is then looked up from the SSH server." className="col-span-4"><input {...text('sshHost')} /></Field>
          <Field label="SSH port" error={errors.sshPort} className="col-span-2"><input {...num('sshPort')} /></Field>
          {p.sshHost.trim() && <>
            <Field label="SSH user" error={errors.sshUser} className="col-span-3"><input {...text('sshUser')} /></Field>
            <Field label="Log in with" className="col-span-3"><select className="field" value={p.sshAuth} onChange={(e) => edit({ sshAuth: e.target.value as Profile['sshAuth'] })}><option value="password">Password</option><option value="key">Private key</option></select></Field>
            {p.sshAuth === 'key' && <Field label="Private key file" error={errors.sshKeyFile} className="col-span-6">
              <span className="flex gap-2"><input {...text('sshKeyFile')} /><button type="button" className="btn" onClick={() => void api.pickKeyFile().then((f) => { if (f) edit({ sshKeyFile: f }) }, showError)}>Browse…</button></span></Field>}
            <Field label={p.sshAuth === 'key' ? 'Key passphrase' : 'SSH password'} className="col-span-3" hint="Saved together with the database password, if you chose that."><input className="field" type="password" autoComplete="new-password" value={ssh ?? ''} placeholder={editing && initial.savePassword && initial.sshHost ? '(saved)' : ''} onChange={(e) => { setSsh(e.target.value); setResult(null) }} /></Field>
            <div className="col-span-6 flex items-center gap-3"><p className="text-muted flex-1">The server's key is checked on every connection. A changed key is refused.</p>
              <button type="button" className="btn" onClick={() => void api.forgetHost(p.sshHost.trim(), p.sshPort).then(() => toast('info', `The stored key of ${p.sshHost.trim()} was removed.`, 'You will be asked to review its key on the next connection.'), showError)}>Remove stored key</button></div>
          </>}
        </div>}
        {tab === 'advanced' && <div className="grid grid-cols-2 gap-3">
          <Field label="Connect timeout (seconds)" error={errors.connectTimeout}><input {...num('connectTimeout')} /></Field>
          <Field label="Query timeout (seconds)" error={errors.queryTimeout} hint="0 means no limit"><input {...num('queryTimeout')} /></Field>
          <Field label="Maximum connections" error={errors.maxConns} hint="Each SQL tab with an open session uses one"><input {...num('maxConns')} /></Field>
        </div>}
      </form>
      <div role="status" className="mt-3">
        {result?.ok && <div className="flex gap-2 p-2.5 border border-line rounded"><CheckCircle2 size={16} className="text-ok shrink-0 mt-0.5" />
          <div className="select-text"><p>Connected to {result.ok.info.product} {result.ok.info.version}</p>
            <p className="text-muted">As {result.ok.info.user}, {result.ok.info.encrypted ? `encrypted${result.ok.info.cipher ? ` (${result.ok.info.cipher})` : ''}` : 'not encrypted'}. Connected in {duration(result.ok.connectMs)}, round trip {duration(result.ok.latencyMs)}.</p></div></div>}
        {result?.error && <div className="flex gap-2 p-2.5 border border-line rounded"><OctagonAlert size={16} className="text-danger shrink-0 mt-0.5" />
          <div className="select-text min-w-0 break-words"><p>{result.error.message}</p>{result.error.hint && <p className="text-muted">{result.error.hint}</p>}</div></div>}
      </div>
    </Modal>
  )
}
