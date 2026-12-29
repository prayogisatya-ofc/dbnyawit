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
  if (!p.name.trim()) e.name = 'Isi namanya dulu'
  if (!p.host.trim()) e.host = 'Isi nama host atau alamatnya'
  else if (/[\s/?#@\\]/.test(p.host.trim())) e.host = 'Cukup nama host atau alamat, tanpa port atau nama instance'
  if (p.engine === 'sqlserver' && p.instance.trim()) {
    if (!/^[\w$#]{1,16}$/.test(p.instance.trim())) e.instance = 'Cukup nama instance-nya'
    else if (p.sshHost.trim()) e.instance = 'Tidak bisa lewat SSH. Pakai port instance-nya saja.'
  }
  if (!int(p.port, 1, 65535)) e.port = '1 sampai 65535'
  if (!p.user) e.user = 'Isi nama user'
  if (!int(p.connectTimeout, 1, 300)) e.connectTimeout = '1 sampai 300 detik'
  if (!int(p.queryTimeout, 0, 86400)) e.queryTimeout = '0 sampai 86400 detik'
  if (!int(p.maxConns, 2, 50)) e.maxConns = '2 sampai 50'
  if (p.sshHost.trim()) {
    if (/[\s/?#@\\]/.test(p.sshHost.trim())) e.sshHost = 'Cukup nama host atau alamat'
    if (!int(p.sshPort, 1, 65535)) e.sshPort = '1 sampai 65535'
    if (!p.sshUser) e.sshUser = 'Isi nama user'
    if (p.sshAuth === 'key' && !p.sshKeyFile) e.sshKeyFile = 'Pilih private key-nya'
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
    <Modal title={editing ? `Ubah ${initial.name}` : 'Koneksi baru'} onClose={close} width={600} footer={<>
      <button className="btn mr-auto" disabled={!!busy} onClick={() => void test()}>{busy === 'test' && <LoaderCircle size={14} className="animate-spin" />}Tes koneksi</button>
      <button className="btn" onClick={close}>Batal</button>
      <button className="btn" disabled={busy === 'save'} onClick={() => void save(false)}>Simpan</button>
      <button className="btn btn-primary" disabled={busy === 'save'} onClick={() => void save(true)}>Simpan dan sambungkan</button>
    </>}>
      <div role="tablist" aria-label="Pengaturan koneksi" className="flex border-b border-line -mt-2 mb-4">
        {(['general', 'ssl', 'ssh', 'advanced'] as const).map((t) => <button key={t} role="tab" aria-selected={tab === t} className="subtab" onClick={() => setTab(t)}>{{ general: 'Umum', ssl: 'SSL/TLS', ssh: 'SSH tunnel', advanced: 'Lanjutan' }[t]}</button>)}
      </div>
      <form className="min-h-80" onSubmit={(e) => { e.preventDefault(); void save(true) }}>
        <button type="submit" hidden />
        {tab === 'general' && <div className="grid grid-cols-6 gap-3">
          <Field label="Nama" error={errors.name} className="col-span-4"><input {...text('name')} data-autofocus /></Field>
          <Field label="Jenis database" className="col-span-2">
            <select className="field" value={p.engine} onChange={(e) => { const engine = e.target.value as Engine; edit({ engine, port: p.port === PORTS[p.engine] ? PORTS[engine] : p.port, user: p.user === 'root' && engine === 'sqlserver' ? 'sa' : p.user === 'sa' && engine !== 'sqlserver' ? 'root' : p.user }) }}>
              <option value="mysql">MySQL</option><option value="mariadb">MariaDB</option><option value="sqlserver">SQL Server</option></select></Field>
          <Field label="Host" error={errors.host} className="col-span-4"><input {...text('host')} /></Field>
          <Field label="Port" error={errors.port} className="col-span-2"><input {...num('port')} /></Field>
          {mssql && <Field label="Named instance" error={errors.instance} className="col-span-6" hint="Kosongkan kalau pakai port. Kalau diisi, portnya ditanyakan ke layanan SQL Server Browser di UDP 1434."><input {...text('instance')} placeholder="(opsional) SQLEXPRESS" /></Field>}
          <Field label="User" error={errors.user} className="col-span-3" hint={mssql ? 'Login SQL Server' : undefined}><input {...text('user')} /></Field>
          <Field label="Password" className="col-span-3"><input className="field" type="password" autoComplete="new-password" value={password ?? ''} placeholder={editing && initial.savePassword ? '(tersimpan)' : ''} onChange={(e) => { setPassword(e.target.value); setResult(null) }} /></Field>
          <div className="col-span-6 -mt-1">
            <label className="flex items-center gap-2"><input type="checkbox" disabled={!canSave} checked={p.savePassword && canSave} onChange={(e) => edit({ savePassword: e.target.checked })} />Simpan password di penyimpanan kredensial sistem</label>
            {!canSave && <p className="text-muted text-xs mt-1">Penyimpanan kredensial tidak ada di komputer ini, jadi password ditanyakan tiap menyambung. Password tidak pernah disimpan sebagai teks biasa.</p>}
          </div>
          <Field label="Database default" className="col-span-3"><input {...text('database')} placeholder="(opsional)" /></Field>
          <Field label="Grup" className="col-span-3"><input {...text('group')} list="groups" placeholder="(opsional)" /></Field>
          <datalist id="groups">{[...new Set(groups.split('\n'))].filter(Boolean).map((g) => <option key={g} value={g} />)}</datalist>
          <Field label="Lingkungan" className="col-span-3">
            <select className="field" value={p.environment} onChange={(e) => { const environment = e.target.value as Profile['environment']; edit({ environment, readOnly: environment === 'production' ? true : p.readOnly }) }}>
              <option value="development">Development</option><option value="staging">Staging</option><option value="production">Production</option><option value="custom">Bikin sendiri</option></select></Field>
          {p.environment === 'custom' ? <Field label="Nama lingkungan" className="col-span-3"><input {...text('environmentName')} maxLength={20} /></Field> : <span className="col-span-3" />}
          <label className="col-span-3 flex items-center gap-2"><input type="checkbox" checked={p.readOnly} onChange={(e) => edit({ readOnly: e.target.checked })} />Hanya baca sampai kuncinya dibuka</label>
          <fieldset className="col-span-3 flex items-center gap-1.5"><legend className="sr-only">Warna</legend>
            {COLORS.map((c) => <label key={c} className={`w-5 h-5 rounded border grid place-items-center text-xs ${p.color === c ? 'border-fg border-2' : 'border-line'}`} style={{ background: c || undefined }}>
              <input type="radio" name="color" className="sr-only" aria-label={c || 'Tanpa warna'} checked={p.color === c} onChange={() => edit({ color: c })} />{!c && '–'}</label>)}
          </fieldset>
          {p.environment === 'production' && !p.readOnly && <p className="col-span-6 text-warn">Production tanpa mode hanya baca: tiap perubahan tetap minta konfirmasi.</p>}
        </div>}
        {tab === 'ssl' && <div className="flex flex-col gap-3">
          <Field label="Enkripsi">
            <select className="field" value={p.tlsMode} onChange={(e) => edit({ tlsMode: e.target.value as Profile['tlsMode'] })}>
              <option value="verify">Terenkripsi, sertifikat dicek (disarankan)</option><option value="insecure">Terenkripsi, sertifikat tidak dicek</option><option value="disabled">Tidak terenkripsi</option></select></Field>
          {p.tlsMode === 'insecure' && <p className="text-warn">Orang yang menguasai jaringan di antara kamu dan server bisa menyamar jadi servernya. Lebih aman pilih sertifikat CA servernya.</p>}
          {p.tlsMode === 'disabled' && <p className="text-warn">Query dan hasilnya lewat jaringan tanpa perlindungan{mssql ? '' : ', dan sebagian server bakal menolak login'}. Pakai ini cuma di komputer sendiri atau jaringan yang kamu percaya.</p>}
          {p.tlsMode === 'verify' && <>
            <Field label="Sertifikat CA (PEM)" hint="Kosongkan kalau mau pakai sertifikat yang dipercaya sistem operasi.">
              <span className="flex gap-2"><input {...text('tlsCaFile')} /><button type="button" className="btn" onClick={() => void api.pickCAFile().then((f) => { if (f) edit({ tlsCaFile: f }) }, showError)}>Pilih…</button></span></Field>
            <Field label="Nama server di sertifikat" hint="Diisi cuma kalau nama di sertifikat beda dengan host."><input {...text('tlsServerName')} placeholder={p.host} /></Field>
          </>}
          {p.tlsMode !== 'disabled' && <Field label="Server lama" hint="Pilihan ini membolehkan enkripsi yang lebih lemah. Pakai cuma kalau servernya memang tidak bisa di-upgrade.">
            <select className="field" value={p.tlsCompat} onChange={(e) => edit({ tlsCompat: e.target.value as Profile['tlsCompat'] })}>
              <option value="">Enkripsi modern saja</option><option value="rsa">Izinkan RSA key exchange (MySQL 5.7)</option><option value="tls10">Izinkan TLS 1.0 dan 1.1 (server jadul)</option></select></Field>}
        </div>}
        {tab === 'ssh' && <div className="grid grid-cols-6 gap-3">
          <Field label="Host SSH" error={errors.sshHost} hint="Kosongkan kalau mau langsung. Kalau diisi, host database dicari dari server SSH." className="col-span-4"><input {...text('sshHost')} /></Field>
          <Field label="Port SSH" error={errors.sshPort} className="col-span-2"><input {...num('sshPort')} /></Field>
          {p.sshHost.trim() && <>
            <Field label="User SSH" error={errors.sshUser} className="col-span-3"><input {...text('sshUser')} /></Field>
            <Field label="Masuk pakai" className="col-span-3"><select className="field" value={p.sshAuth} onChange={(e) => edit({ sshAuth: e.target.value as Profile['sshAuth'] })}><option value="password">Password</option><option value="key">Private key</option></select></Field>
            {p.sshAuth === 'key' && <Field label="File private key" error={errors.sshKeyFile} className="col-span-6">
              <span className="flex gap-2"><input {...text('sshKeyFile')} /><button type="button" className="btn" onClick={() => void api.pickKeyFile().then((f) => { if (f) edit({ sshKeyFile: f }) }, showError)}>Pilih…</button></span></Field>}
            <Field label={p.sshAuth === 'key' ? 'Passphrase kunci' : 'Password SSH'} className="col-span-3" hint="Ikut disimpan bareng password database, kalau kamu pilih itu."><input className="field" type="password" autoComplete="new-password" value={ssh ?? ''} placeholder={editing && initial.savePassword && initial.sshHost ? '(tersimpan)' : ''} onChange={(e) => { setSsh(e.target.value); setResult(null) }} /></Field>
            <div className="col-span-6 flex items-center gap-3"><p className="text-muted flex-1">Kunci server dicek tiap menyambung. Kalau berubah, koneksi ditolak.</p>
              <button type="button" className="btn" onClick={() => void api.forgetHost(p.sshHost.trim(), p.sshPort).then(() => toast('info', `Kunci tersimpan untuk ${p.sshHost.trim()} sudah dihapus.`, 'Nanti waktu menyambung lagi, kamu diminta mengecek kuncinya.'), showError)}>Hapus kunci tersimpan</button></div>
          </>}
        </div>}
        {tab === 'advanced' && <div className="grid grid-cols-2 gap-3">
          <Field label="Batas waktu menyambung (detik)" error={errors.connectTimeout}><input {...num('connectTimeout')} /></Field>
          <Field label="Batas waktu query (detik)" error={errors.queryTimeout} hint="0 berarti tanpa batas"><input {...num('queryTimeout')} /></Field>
          <Field label="Maksimal koneksi" error={errors.maxConns} hint="Tiap tab SQL yang sesinya terbuka pakai satu"><input {...num('maxConns')} /></Field>
        </div>}
      </form>
      <div role="status" className="mt-3">
        {result?.ok && <div className="flex gap-2 p-2.5 border border-line rounded"><CheckCircle2 size={16} className="text-ok shrink-0 mt-0.5" />
          <div className="select-text"><p>Tersambung ke {result.ok.info.product} {result.ok.info.version}</p>
            <p className="text-muted">Masuk sebagai {result.ok.info.user}, {result.ok.info.encrypted ? `terenkripsi${result.ok.info.cipher ? ` (${result.ok.info.cipher})` : ''}` : 'tidak terenkripsi'}. Tersambung dalam {duration(result.ok.connectMs)}, bolak-balik {duration(result.ok.latencyMs)}.</p></div></div>}
        {result?.error && <div className="flex gap-2 p-2.5 border border-line rounded"><OctagonAlert size={16} className="text-danger shrink-0 mt-0.5" />
          <div className="select-text min-w-0 break-words"><p>{result.error.message}</p>{result.error.hint && <p className="text-muted">{result.error.hint}</p>}</div></div>}
      </div>
    </Modal>
  )
}
