import { api, copyText, toError, type AppError, type BrowseRequest, type Mark, type ObjectRef, type Profile, type Settings, type SqlFile, type Typed } from '../bindings/api'
import { activeTab, adoptJob, connected, get, isBusy, patchTab, set, type SqlTab, type Tab, type TableTab } from '../stores/app'
import { ask, CANCEL, dismiss, openTool, showError, toast } from '../stores/ui'
import { editorOf, markSaved } from './editors'

let seq = 0
const newId = () => `tab-${Date.now().toString(36)}-${++seq}`

const guard = <A extends unknown[]>(f: (...a: A) => Promise<unknown>) => (...a: A) => void f(...a).catch(showError)

// ---- connections ----

/** Shows an unknown SSH host key. True when the user trusts it and it is stored. */
export async function reviewHost(p: Profile, e: AppError): Promise<boolean> {
  const a = await ask({
    title: 'Percaya server SSH ini?', severity: 'warning', body: `${e.message}. Cocokkan fingerprint ini dengan yang dikasih admin servernya.`, detail: e.hint,
    choices: [CANCEL, { id: 'ok', label: 'Percaya, lanjut', kind: 'primary' }],
  })
  if (a.id !== 'ok') return false
  await api.trustHost(p.sshHost, p.sshPort, e.hint?.split(' ').pop() ?? '')
  return true
}

export async function connect(profileId: string): Promise<boolean> {
  const p = get().profiles.find((x) => x.id === profileId)
  if (!p) return false
  const typed: Typed = { password: null, ssh: null }
  for (;;) {
    try {
      const s = await api.connect(profileId, typed)
      set((a) => ({ conns: { ...a.conns, [profileId]: s } }))
      return true
    } catch (e) {
      const err = toError(e)
      const ssh = err.code === 'ssh-password-required' || (err.code === 'authentication' && err.message.includes('SSH'))
      let go: boolean
      if (err.code === 'ssh-host-unknown') go = await reviewHost(p, err)
      else if (ssh || err.code === 'password-required' || err.code === 'authentication') {
        const wrong = err.code === 'authentication'
        const a = await ask({
          title: `Sambungkan ke ${p.name}`, body: wrong || ssh ? err.message : `Password untuk ${p.user} di ${p.host}:${p.port}`, severity: wrong ? 'warning' : undefined,
          input: { label: ssh ? (p.sshAuth === 'key' ? 'Passphrase kunci SSH' : 'Password SSH') : 'Password', type: 'password' },
          choices: [CANCEL, { id: 'ok', label: 'Sambungkan', kind: 'primary' }],
        })
        go = a.id === 'ok'
        if (go) typed[ssh ? 'ssh' : 'password'] = a.text
      } else {
        showError(e)
        return false
      }
      if (!go) {
        set((x) => ({ conns: { ...x.conns, [profileId]: { profileId, status: 'disconnected', info: null, error: null, readOnly: p.readOnly, unlockedUntil: '' } } }))
        return false
      }
    }
  }
}

export async function disconnect(profileId: string): Promise<boolean> {
  const open = await api.openTransactions(profileId)
  if (open.length > 0) {
    const a = await ask({
      title: 'Masih ada transaksi terbuka', severity: 'danger',
      body: `${open.length} tab di koneksi ini masih punya transaksi terbuka. Kalau diputus, perubahan yang belum di-commit bakal di-rollback.`,
      choices: [CANCEL, { id: 'go', label: 'Rollback, lalu putuskan', kind: 'danger' }],
    })
    if (a.id !== 'go') return false
  }
  await api.disconnect(profileId)
  set((s) => ({ tabs: s.tabs.map((t) => (t.type === 'sql' && t.profileId === profileId ? { ...t, session: null } : t)) }))
  return true
}

export async function reloadProfiles() {
  set({ profiles: await api.listProfiles() })
}

export const deleteProfile = guard(async (p: Profile) => {
  const a = await ask({
    title: `Hapus ${p.name}?`, severity: 'warning',
    body: 'Profil koneksi dan password yang tersimpan bakal dihapus dari komputer ini. Databasenya aman, tidak disentuh.',
    choices: [CANCEL, { id: 'go', label: 'Hapus profil', kind: 'danger' }],
  })
  if (a.id !== 'go' || !(await disconnect(p.id))) return
  await api.deleteProfile(p.id)
  await reloadProfiles()
})

export const duplicateProfile = guard(async (id: string) => {
  const p = await api.duplicateProfile(id)
  await reloadProfiles()
  set({ editing: p })
})

export async function unlockWrites(profileId: string): Promise<boolean> {
  const p = get().profiles.find((x) => x.id === profileId)
  if (!p) return false
  const a = await ask({
    title: 'Izinkan perubahan?', severity: p.environment === 'production' ? 'danger' : 'warning',
    body: `${p.name} (${p.host}:${p.port}) lagi mode hanya baca. Kalau dibuka, semua tab di koneksi ini bisa mengubah data selama 15 menit, atau sampai kamu kunci lagi atau putuskan koneksinya.`,
    input: { label: `Ketik "${p.name}" buat lanjut`, mustEqual: p.name },
    choices: [CANCEL, { id: 'ok', label: 'Buka kunci', kind: 'danger' }],
  })
  if (a.id !== 'ok') return false
  try {
    const s = await api.unlockWrites(profileId, a.text)
    set((x) => ({ conns: { ...x.conns, [profileId]: s } }))
    return true
  } catch (e) {
    showError(e)
    return false
  }
}
export const lockWrites = guard(async (id: string) => {
  const s = await api.lockWrites(id)
  set((x) => ({ conns: { ...x.conns, [id]: s } }))
})

// ---- tabs ----

function addTab(t: Tab) {
  set((s) => ({ tabs: [...s.tabs, t], active: t.id }))
}

export function newSql(opts: { text?: string; profileId?: string; database?: string; title?: string; file?: SqlFile } = {}): string {
  const s = get()
  const cur = activeTab(s)
  const profileId = opts.profileId ?? cur?.profileId ?? s.profiles.find((p) => connected(s, p.id))?.id ?? (s.profiles.length === 1 ? s.profiles[0]!.id : '')
  const database = opts.database ?? (cur?.profileId === profileId ? (cur.type === 'sql' ? cur.database : cur.ref.database) : (s.conns[profileId]?.info?.database ?? ''))
  let n = 1
  while (s.tabs.some((t) => t.title === `Query ${n}`)) n++
  const id = newId()
  const f = opts.file
  addTab({
    id, type: 'sql', title: opts.title ?? f?.name ?? `Query ${n}`, profileId, database, initial: f?.text ?? opts.text ?? '',
    file: f ? { path: f.path, name: f.name, encoding: f.encoding, eol: f.eol, mixedEol: f.mixedEol, version: f.version } : null,
    dirty: false, job: null, session: null,
  })
  return id
}

export const sameMark = (a: Mark, b: Mark) => a.profileId === b.profileId && a.ref.kind === b.ref.kind && a.ref.database === b.ref.database && a.ref.schema === b.ref.schema && a.ref.name === b.ref.name
let storing: Promise<unknown> = Promise.resolve()
let changes = 0
/** Applies settings at once and stores them in order, so that quick changes never undo each other. */
export function changeSettings(p: Partial<Settings>): Promise<unknown> {
  // A drag on a scaled display gives fractions of a pixel, but the store takes whole ones and refuses everything otherwise.
  set((s) => { const settings = { ...s.settings, ...p }; return { settings: { ...settings, explorerWidth: Math.round(settings.explorerWidth) } } })
  const n = ++changes
  storing = storing.then(() => api.updateSettings(get().settings)).then((settings) => { if (n === changes) set({ settings }) }).catch(showError)
  return storing
}
export function toggleFavorite(m: Mark) {
  const f = get().settings.favorites
  void changeSettings({ favorites: f.some((x) => sameMark(x, m)) ? f.filter((x) => !sameMark(x, m)) : [...f, m] })
}

/** Opens an object from a favourite, a recent entry or a search; connects first when needed. */
export async function openMark(m: Mark) {
  if (!connected(get(), m.profileId) && !(await connect(m.profileId))) return
  openTable(m.profileId, m.ref, m.ref.kind === 'table' || m.ref.kind === 'view' ? 'data' : 'ddl')
}

export function openTable(profileId: string, ref: ObjectRef, view: TableTab['view'] = 'data') {
  const same = get().tabs.find((t) => t.type === 'table' && t.profileId === profileId && t.ref.database === ref.database && t.ref.schema === ref.schema && t.ref.name === ref.name)
  if (same) {
    patchTab(same.id, { view })
    set({ active: same.id })
    return
  }
  const { settings } = get(), mine = { profileId, ref }
  void changeSettings({ recentObjects: [mine, ...settings.recentObjects.filter((m) => !sameMark(m, mine))].slice(0, 20) })
  addTab({
    id: newId(), type: 'table', title: ref.name, profileId, ref, view, job: null, unstable: false, count: null, pending: 0,
    request: { ref, filters: [], sorts: [], page: 0, size: get().settings.pageSize },
  })
}

export const generate = guard(async (profileId: string, ref: ObjectRef, verb: 'select' | 'insert' | 'update' | 'delete') => {
  newSql({ text: await api.template(profileId, ref, verb), profileId, database: ref.database })
})

/** Resolves false when the user keeps the tab. */
export async function closeTab(id: string): Promise<boolean> {
  const t = get().tabs.find((x) => x.id === id)
  if (!t) return true
  set({ active: id })
  if (t.type === 'table' && !(await mayDropEdits(id))) return false
  if (t.type === 'sql') {
    if (t.dirty) {
      const a = await ask({
        title: `Simpan perubahan di ${t.title}?`, body: 'Kalau tidak disimpan, perubahannya hilang.',
        choices: [CANCEL, { id: 'discard', label: 'Jangan simpan', kind: 'danger' }, { id: 'save', label: 'Simpan', kind: 'primary' }],
      })
      if (a.id === 'cancel' || (a.id === 'save' && !(await save(id)))) return false
    }
    if (isBusy(t.job)) {
      const a = await ask({
        title: 'Query masih jalan', body: 'Kalau tab ditutup, server bakal diminta menghentikannya.',
        choices: [CANCEL, { id: 'go', label: 'Stop, lalu tutup', kind: 'danger' }],
      })
      if (a.id !== 'go') return false
    }
    const tx = get().tabs.find((x): x is SqlTab => x.id === id && x.type === 'sql')?.session
    if (tx?.open && tx.tx !== 'none') {
      const a = await ask({
        title: 'Transaksi masih terbuka', severity: 'warning',
        body: tx.tx === 'unknown' ? 'Tab ini mungkin masih punya transaksi terbuka. Mau diapakan?' : 'Tab ini masih punya transaksi terbuka. Perubahannya mau diapakan?',
        choices: [CANCEL, { id: 'rollback', label: 'Rollback', kind: 'danger' }, { id: 'commit', label: 'Commit', kind: 'primary' }],
      })
      if (a.id === 'cancel') return false
      try {
        await api.transaction(id, a.id === 'commit' ? 'commit' : 'rollback')
      } catch (e) {
        showError(e)
        return false
      }
    }
  }
  try {
    await api.closeSession(id, true)
  } catch (e) {
    showError(e)
  }
  set((s) => {
    const i = s.tabs.findIndex((x) => x.id === id)
    const tabs = s.tabs.filter((x) => x.id !== id)
    return { tabs, active: s.active === id ? (tabs[Math.min(i, tabs.length - 1)]?.id ?? '') : s.active }
  })
  return true
}

export function nextTab(step: number) {
  const { tabs, active } = get()
  const i = tabs.findIndex((t) => t.id === active)
  const t = tabs[(i + step + tabs.length) % tabs.length]
  if (t) set({ active: t.id })
}

export const renameTab = guard(async (id: string) => {
  const t = get().tabs.find((x) => x.id === id)
  if (!t || t.type !== 'sql' || t.file) return
  const a = await ask({ title: 'Ganti nama tab', input: { label: 'Nama', initial: t.title }, choices: [CANCEL, { id: 'ok', label: 'Ganti nama', kind: 'primary' }] })
  if (a.id === 'ok' && a.text.trim()) patchTab(id, { title: a.text.trim() })
})

// ---- files ----

const ENCODINGS = [['windows-1252', 'Windows-1252 (Eropa Barat)'], ['iso-8859-1', 'ISO-8859-1'], ['utf-16le', 'UTF-16 LE'], ['utf-16be', 'UTF-16 BE']] as const

export async function openPath(path: string) {
  const same = get().tabs.find((t) => t.type === 'sql' && t.file?.path === path)
  if (same) return set({ active: same.id })
  let f: SqlFile
  try {
    f = await api.openSqlFile(path, '')
  } catch (e) {
    const err = toError(e)
    if (err.code === 'file-too-large') return runFile(path)
    if (err.hint !== 'choose-encoding') throw e
    const a = await ask({ title: 'Pilih encoding filenya', body: err.message, choices: [CANCEL, ...ENCODINGS.map(([id, label]) => ({ id, label }))] })
    if (a.id === 'cancel') return
    f = await api.openSqlFile(path, a.id)
  }
  newSql({ file: f })
  set({ recent: await api.recentFiles() })
  if (f.mixedEol) toast('warning', `${f.name} pakai beberapa gaya akhir baris. Kalau disimpan, semuanya jadi ${f.eol.toUpperCase()}.`)
}

const target = () => {
  const s = get(), t = activeTab(s), profileId = t?.profileId || s.profiles.find((p) => connected(s, p.id))?.id || ''
  return { profileId, database: t?.profileId === profileId ? (t.type === 'sql' ? t.database : t.ref.database) : (s.conns[profileId]?.info?.database ?? '') }
}

/** Runs a SQL file without opening it; also offered for files too large for the editor. */
export const runFile = guard(async (path?: string) => {
  const p = path ?? (await api.pickSqlFile())
  if (p) openTool({ kind: 'script', path: p, ...target() })
})

export const importInto = guard(async (profileId: string, ref: ObjectRef) => {
  const path = await api.pickDataFile()
  if (path) openTool({ kind: 'import', profileId, ref, path })
})

export const explain = guard(async (id: string) => {
  const t = get().tabs.find((x) => x.id === id), view = editorOf(id)
  if (!t || t.type !== 'sql' || !view) return
  if (!connected(get(), t.profileId) && !(await connect(t.profileId))) return
  const sel = view.state.selection.main
  const text = sel.empty ? view.state.doc.toString() : view.state.sliceDoc(sel.from, sel.to)
  openTool({ kind: 'plan', table: await api.explain(t.profileId, t.database, text, sel.empty ? sel.head : 0) })
})

export const keepQuery = guard(async (id: string) => {
  const t = get().tabs.find((x) => x.id === id), view = editorOf(id)
  if (!t || t.type !== 'sql' || !view) return
  const sel = view.state.selection.main
  const sql = sel.empty ? view.state.doc.toString() : view.state.sliceDoc(sel.from, sel.to)
  if (!sql.trim()) return toast('info', 'Belum ada SQL yang bisa disimpan.')
  const a = await ask({ title: 'Simpan query', body: 'Teksnya disimpan di komputer ini tanpa enkripsi.', input: { label: 'Judul', initial: t.title }, choices: [CANCEL, { id: 'ok', label: 'Simpan query', kind: 'primary' }] })
  if (a.id !== 'ok') return
  if ((await api.savedQueries()).some((q) => q.title === a.text.trim())) {
    const b = await ask({ title: 'Timpa query yang tersimpan?', body: `Query bernama ${a.text.trim()} sudah ada.`, choices: [CANCEL, { id: 'ok', label: 'Timpa', kind: 'danger' }] })
    if (b.id !== 'ok') return
  }
  const q = await api.saveQuery({ id: '', title: a.text, sql, dialect: get().profiles.find((p) => p.id === t.profileId)?.engine ?? '', updated: '' })
  toast('info', `Tersimpan sebagai ${q.title}.`)
})

export const exportProfiles = guard(async () => {
  const p = await api.exportProfiles()
  if (p) toast('info', `Koneksi diekspor ke ${p}`, 'Password tidak ikut diekspor.')
})
export const importProfiles = guard(async () => {
  const n = await api.importProfiles()
  if (n) { await reloadProfiles(); toast('info', `${n} koneksi berhasil diimpor.`, 'Isi passwordnya nanti waktu menyambungkan.') }
})

export const openFile = guard(async () => {
  const p = await api.pickSqlFile()
  if (p) await openPath(p)
})
export const openRecent = guard(async (path: string) => {
  try {
    await openPath(path)
  } finally {
    set({ recent: await api.recentFiles() })
  }
})

export async function save(id: string, as = false): Promise<boolean> {
  const t = get().tabs.find((x) => x.id === id)
  const view = editorOf(id)
  if (!t || t.type !== 'sql' || !view) return false
  const doc = view.state.doc
  const f: SqlFile = {
    path: as ? '' : (t.file?.path ?? ''), name: t.file?.name ?? t.title, text: doc.toString(), encoding: t.file?.encoding ?? 'utf-8',
    eol: t.file?.eol ?? (get().os === 'windows' ? 'crlf' : 'lf'), mixedEol: false, version: as ? '' : (t.file?.version ?? ''),
  }
  try {
    let r: SqlFile | null
    try {
      r = await api.saveSqlFile(f, false)
    } catch (e) {
      if (toError(e).code !== 'conflict') throw e
      const a = await ask({
        title: 'File ini berubah di disk', severity: 'warning', body: `${f.name} diubah program lain sejak kamu buka.`,
        choices: [CANCEL, { id: 'as', label: 'Simpan sebagai…' }, { id: 'over', label: 'Timpa', kind: 'danger' }],
      })
      if (a.id === 'as') return save(id, true)
      if (a.id !== 'over') return false
      r = await api.saveSqlFile(f, true)
    }
    if (!r) return false
    if (view.state.doc.eq(doc)) markSaved(id)
    patchTab(id, { title: r.name, dirty: !view.state.doc.eq(doc), file: { path: r.path, name: r.name, encoding: r.encoding, eol: r.eol, mixedEol: false, version: r.version } })
    set({ recent: await api.recentFiles() })
    return true
  } catch (e) {
    showError(e)
    return false
  }
}

/** Offers to reload when another program changed the file of a tab. */
export async function checkExternalChange(id: string) {
  const t = get().tabs.find((x) => x.id === id)
  if (!t || t.type !== 'sql' || !t.file) return
  const file = t.file
  let changed: boolean
  try {
    changed = await api.fileChanged(file.path, file.version)
  } catch {
    return // deleted or unreadable: saving will report it
  }
  if (!changed) return
  const a = await ask({
    title: `${file.name} berubah di disk`, severity: t.dirty ? 'warning' : undefined,
    body: t.dirty ? 'Kalau dimuat ulang, perubahanmu yang belum disimpan hilang.' : 'File ini diubah program lain.',
    choices: [{ id: 'cancel', label: 'Pakai punyaku' }, { id: 'reload', label: 'Muat ulang', kind: t.dirty ? 'danger' : 'primary' }],
  })
  if (a.id !== 'reload') {
    // Do not ask again for this version; saving still detects the conflict.
    acknowledged.add(id)
    return
  }
  try {
    const f = await api.openSqlFile(file.path, file.encoding.startsWith('utf-8') ? '' : file.encoding)
    const view = editorOf(id)
    if (!view) return
    view.dispatch({ changes: { from: 0, to: view.state.doc.length, insert: f.text } })
    markSaved(id)
    patchTab(id, { dirty: false, file: { ...file, version: f.version, eol: f.eol, encoding: f.encoding } })
  } catch (e) {
    showError(e)
  }
}
const acknowledged = new Set<string>()
export const mayCheck = (id: string) => !acknowledged.has(id)

// ---- running SQL ----

export async function run(id: string, whole: boolean) {
  const t = get().tabs.find((x) => x.id === id)
  const view = editorOf(id)
  if (!t || t.type !== 'sql' || !view || isBusy(t.job)) return
  if (!t.profileId) return toast('warning', 'Pilih dulu koneksi untuk tab ini.')
  if (!connected(get(), t.profileId) && !(await connect(t.profileId))) return
  const sel = view.state.selection.main
  const mode = whole ? 'script' : sel.empty ? 'statement' : 'selection'
  const tab = get().tabs.find((x): x is SqlTab => x.id === id && x.type === 'sql')
  if (!tab) return
  const req = {
    tabId: id, profileId: tab.profileId, database: tab.database || get().conns[tab.profileId]?.info?.database || '',
    sql: mode === 'selection' ? view.state.sliceDoc(sel.from, sel.to) : view.state.doc.toString(),
    mode, cursor: sel.head, firstLine: mode === 'selection' ? view.state.doc.lineAt(sel.from).number : 1,
    maxRows: get().settings.rowCap, continue: false, confirm: '',
  } as const
  try {
    let r = await api.startQuery(req)
    if (r.confirm) {
      const a = await ask({
        title: r.confirm.severity === 'danger' ? 'Ubah data production?' : 'Cek dulu sebelum dijalankan', severity: r.confirm.severity,
        body: `Tujuan: ${r.confirm.target}`, list: r.confirm.reasons, detail: r.confirm.sql,
        choices: [CANCEL, { id: 'go', label: 'Ya, jalankan', kind: 'danger' }],
      })
      if (a.id !== 'go') return
      r = await api.startQuery({ ...req, confirm: r.confirm.token })
    }
    if (r.job) {
      if (req.database !== tab.database) patchTab(id, { database: req.database })
      adoptJob(id, 'job', r.job)
    }
  } catch (e) {
    const err = toError(e)
    if (err.code === 'read-only') {
      const a = await ask({
        title: 'Koneksi ini hanya baca', severity: 'warning', body: err.message,
        choices: [CANCEL, { id: 'unlock', label: 'Buka kunci…', kind: 'danger' }],
      })
      if (a.id === 'unlock' && (await unlockWrites(t.profileId))) toast('info', 'Kunci dibuka selama 15 menit. Silakan jalankan lagi perintahnya.')
      return
    }
    showError(e)
    if (err.line) goToLine(id, err.line)
  }
}

/** Opens the text in a new tab and runs all of it, with the usual checks. */
export async function runInNewTab(profileId: string, database: string, text: string, title: string) {
  const id = newSql({ profileId, database, text, title })
  for (let i = 0; i < 100 && !editorOf(id); i++) await new Promise((r) => setTimeout(r, 20))
  await run(id, true)
}

export const format = guard(async (id: string) => {
  const t = get().tabs.find((x) => x.id === id), view = editorOf(id)
  if (!t || t.type !== 'sql' || !view) return
  const engine = get().profiles.find((p) => p.id === t.profileId)?.engine
  if (!engine) return toast('info', 'Pilih koneksi dulu, biar dialek SQL-nya pas.')
  const sel = view.state.selection.main
  const { from, to } = sel.empty ? { from: 0, to: view.state.doc.length } : sel
  const { formatSql } = await import('../features/sql-editor/format')
  let text: string
  try {
    text = await formatSql(view.state.sliceDoc(from, to), engine, get().settings.tabSize)
  } catch (e) {
    return toast('warning', 'SQL-nya dibiarkan apa adanya.', (e as Error).message.split('\n')[0])
  }
  view.dispatch({ changes: { from, to, insert: text }, selection: sel.empty ? undefined : { anchor: from, head: from + text.length } })
  view.focus()
})

export function goToLine(id: string, line: number) {
  const view = editorOf(id)
  if (!view || line < 1 || line > view.state.doc.lines) return
  view.dispatch({ selection: { anchor: view.state.doc.line(line).from }, scrollIntoView: true })
  view.focus()
}

export const cancelRun = guard(async (id: string) => {
  const t = get().tabs.find((x) => x.id === id)
  if (t?.job && isBusy(t.job)) await api.cancelJob(t.job.id)
})

export const transaction = guard(async (id: string, action: Parameters<typeof api.transaction>[1]) => {
  patchTab(id, { session: await api.transaction(id, action) })
})

export async function setTarget(id: string, profileId: string, database: string) {
  const t = get().tabs.find((x) => x.id === id)
  if (!t || t.type !== 'sql') return
  try {
    if (t.profileId !== profileId) {
      if (t.session?.open && t.session.tx !== 'none') return toast('warning', 'Commit atau rollback dulu transaksi yang terbuka sebelum ganti koneksi.')
      await api.closeSession(id, false)
      patchTab(id, { profileId, database, session: null, job: null })
      if (profileId && !connected(get(), profileId) && (await connect(profileId)) && !database) {
        patchTab(id, { database: get().conns[profileId]?.info?.database ?? '' })
      }
      return
    }
    const s = await api.setDatabase(id, database)
    patchTab(id, { database: s.database || database, session: s.open ? s : t.session })
  } catch (e) {
    showError(e)
  }
}

// ---- table data ----

/** Asks before unsaved grid changes are thrown away. */
export async function mayDropEdits(id: string): Promise<boolean> {
  const t = get().tabs.find((x) => x.id === id)
  if (t?.type !== 'table' || t.pending === 0) return true
  const a = await ask({
    title: 'Buang perubahan yang belum disimpan?', severity: 'warning', body: `${t.pending} baris di ${t.title} punya perubahan yang belum disimpan ke database.`,
    choices: [CANCEL, { id: 'go', label: 'Buang perubahan', kind: 'danger' }],
  })
  return a.id === 'go'
}

export const browse = guard(async (id: string, patch: Partial<BrowseRequest> = {}) => {
  const t = get().tabs.find((x) => x.id === id)
  if (!t || t.type !== 'table' || !(await mayDropEdits(id))) return
  const request = { ...t.request, ...patch }
  const filtersChanged = patch.filters !== undefined
  patchTab(id, filtersChanged ? { request, count: null } : { request })
  if (!connected(get(), t.profileId) && !(await connect(t.profileId))) return
  const r = await api.browseTable(id, t.profileId, request)
  patchTab(id, { unstable: r.unstable })
  adoptJob(id, 'job', r.job)
})

export const countRows = guard(async (id: string) => {
  const t = get().tabs.find((x) => x.id === id)
  if (t?.type === 'table') adoptJob(id, 'count', await api.countRows(id, t.profileId, t.request))
})

export function refreshActive() {
  const t = activeTab(get())
  if (t?.type === 'table') set((s) => ({ metadataVersion: { ...s.metadataVersion, [t.profileId]: (s.metadataVersion[t.profileId] ?? 0) + 1 } }))
  if (t?.type === 'table' && t.view === 'data' && !isBusy(t.job)) browse(t.id)
}

export const copy = guard(async (text: string, what = '') => {
  await copyText(text)
  if (what) toast('info', `${what} disalin`)
})

// ---- taking a save back ----

/** Puts the values from before the last save of a table back. True when it happened. */
export async function undoSave(profileId: string, key: string): Promise<boolean> {
  const id = get().undos[key]?.at(-1)
  if (!id) return false
  const forget = () => set((s) => ({ undos: { ...s.undos, [key]: (s.undos[key] ?? []).filter((x) => x !== id) } }))
  try {
    if (!connected(get(), profileId) && !(await connect(profileId))) return false
    const p = await api.reviewUndo(profileId, id)
    const prod = get().profiles.find((x) => x.id === profileId)?.environment === 'production'
    const a = await ask({
      title: 'Urungkan simpanan terakhir?', severity: prod ? 'danger' : p.warnings.length ? 'warning' : undefined, list: p.warnings.length ? p.warnings : undefined,
      body: `Isi sebelum simpanan terakhir dikembalikan. Kalau barisnya sudah diubah orang lain, tidak ada yang disentuh.\nTujuan: ${p.target}`, detail: p.sql.join(';\n') + ';',
      choices: [CANCEL, { id: 'go', label: 'Urungkan', kind: prod ? 'danger' : 'primary' }],
    })
    if (a.id !== 'go') return false
    const n = await api.applyUndo(profileId, id, p.token)
    forget()
    toast('info', `${n} perubahan diurungkan.`)
    return true
  } catch (e) {
    const code = toError(e).code
    if (code === 'gone' || code === 'unknown-outcome') forget()
    if (code === 'read-only') { if (await unlockWrites(profileId)) toast('info', 'Kunci dibuka selama 15 menit. Silakan klik Urungkan lagi.') } else showError(e)
    return code === 'unknown-outcome' // read the table again to see what is there
  }
}

// ---- query builder ----

/** Opens the query builder for the server and database in use. */
export const composeQuery = guard(async () => {
  const s = get(), t = activeTab(s)
  const profileId = t?.profileId || (s.profiles.find((p) => connected(s, p.id)) ?? (s.profiles.length === 1 ? s.profiles[0] : undefined))?.id
  if (!profileId) return toast('info', s.profiles.length ? 'Sambungkan dulu ke salah satu koneksi, baru rakit query.' : 'Tambah koneksi dulu, baru rakit query.')
  if (!connected(get(), profileId) && !(await connect(profileId))) return
  const info = get().conns[profileId]?.info
  const at = t?.profileId !== profileId ? { database: '', schema: '' } : t.type === 'sql' ? { database: t.database, schema: '' } : t.ref
  openTool({ kind: 'compose', profileId, database: at.database || info?.database || '', schema: at.schema || (info?.capabilities.schemas ? 'dbo' : '') })
})

// ---- quitting ----

export async function requestQuit() {
  await persistTabs().catch(() => {})
  for (const t of get().tabs) {
    const busyOrDirty = t.type === 'table' ? t.pending > 0 : (t.dirty || isBusy(t.job) || (t.session?.open && t.session.tx !== 'none'))
    if (busyOrDirty && !(await closeTab(t.id))) return
  }
  if (get().transfers.some((x) => x.state === 'running')) {
    const a = await ask({ title: 'Export masih jalan', body: 'Kalau keluar sekarang, export dibatalkan dan file yang belum jadi dihapus.', choices: [CANCEL, { id: 'go', label: 'Batalkan export, lalu keluar', kind: 'danger' }] })
    if (a.id !== 'go') return
  }
  await api.quit()
}

/** Keeps SQL tabs for the next start, only while the user has opted in. */
export async function persistTabs() {
  if (!get().settings.restoreTabs) return
  const tabs = get().tabs.filter((t) => t.type === 'sql').map((t) => {
    const text = editorOf(t.id)?.state.doc.toString() ?? t.initial
    return JSON.stringify({ title: t.title, profileId: t.profileId, database: t.database, path: t.file && !t.dirty ? t.file.path : '', text: t.file && !t.dirty ? '' : text.slice(0, 2_000_000) })
  })
  await api.saveTabs(tabs)
}

/** Reopens tabs. Nothing connects and nothing runs. */
export async function restoreTabs(saved: string[]) {
  for (const s of saved) {
    try {
      const t = JSON.parse(s) as { title: string; profileId: string; database: string; path: string; text: string }
      const known = get().profiles.some((p) => p.id === t.profileId)
      if (t.path) await openPath(t.path)
      else newSql({ title: t.title, text: t.text, profileId: known ? t.profileId : '', database: known ? t.database : '' })
      const id = get().active
      if (t.path && known) patchTab(id, { profileId: t.profileId, database: t.database })
    } catch (e) {
      showError(e)
    }
  }
}

export const cancelTable = guard(async (id: string) => {
  const t = get().tabs.find((x) => x.id === id)
  if (t?.job && isBusy(t.job)) await api.cancelJob(t.job.id)
})

export const cancelTransfer = guard((id: string) => api.cancelTransfer(id))

// ---- updates ----

/** Asks GitHub for a newer release. Runs only when the user asks. */
export const checkUpdate = guard(async () => {
  const busy = toast('info', 'Mengecek pembaruan…')
  const u = await api.checkUpdate().finally(() => dismiss(busy))
  if (!u.newer) return toast('info', `DBNyawit ${u.current} sudah versi terbaru.`)
  const a = await ask({
    title: `DBNyawit ${u.latest} sudah tersedia`,
    body: `Versi kamu sekarang ${u.current}. ` + (!u.file ? 'Unduh paket yang cocok dari halaman rilisnya, lalu pasang seperti biasa.'
      : u.command ? `Unduh, tutup DBNyawit, lalu jalankan ini dari folder unduhanmu:\n${u.command}`
        : 'Unduh, tutup DBNyawit, lalu jalankan installernya.') + ' Koneksi dan pengaturanmu tetap ada.',
    detail: u.notes.trim() || undefined,
    choices: [{ id: 'cancel', label: 'Nanti' }, { id: 'go', label: u.file ? 'Unduh' : 'Buka halaman rilis', kind: 'primary' }],
  })
  if (a.id !== 'go') return
  await api.openDownload()
  if (u.command) copy(u.command, 'Perintah pemasangan')
})
