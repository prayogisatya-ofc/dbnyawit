// The only place that talks to the Go side. Types mirror internal/domain,
// internal/execution and friends; bindings_test.go checks the method list.

export type Engine = 'mysql' | 'mariadb' | 'sqlserver'
export type Dialect = 'mysql' | 'tsql'
export type Environment = 'development' | 'staging' | 'production' | 'custom'
export type Kind = 'integer' | 'decimal' | 'float' | 'bool' | 'text' | 'json' | 'binary' | 'datetime' | 'date' | 'time' | 'uuid' | 'unknown'
export type ObjectKind = 'table' | 'view' | 'procedure' | 'function'

export interface Profile {
  id: string; name: string; group: string; engine: Engine; host: string; instance: string; port: number; database: string; user: string
  savePassword: boolean; environment: Environment; environmentName: string; color: string; readOnly: boolean
  tlsMode: 'verify' | 'insecure' | 'disabled'; tlsCompat: '' | 'rsa' | 'tls10'; tlsCaFile: string; tlsServerName: string
  connectTimeout: number; queryTimeout: number; maxConns: number; lastUsed: string
  sshHost: string; sshPort: number; sshUser: string; sshAuth: 'password' | 'key'; sshKeyFile: string
}
/** Secrets typed by the user; null when a field was not touched. */
export interface Typed { password: string | null; ssh: string | null }
export interface AppError {
  code: string; message: string; engineCode?: number; sqlState?: string; line?: number; batch?: number; hint?: string
  help?: string // what a server error means, in plain words
}
export interface ServerInfo {
  engine: Engine; version: string; product: string; user: string; database: string; encrypted: boolean; cipher: string
  capabilities: { schemas: boolean; dialect: Dialect; serverReadOnly: boolean; transactionState: boolean; routines: boolean }
}
export interface ConnState {
  profileId: string; status: 'disconnected' | 'connecting' | 'connected' | 'error'; info: ServerInfo | null
  error: AppError | null; readOnly: boolean; unlockedUntil: string
}
export interface TestResult { info: ServerInfo; latencyMs: number; connectMs: number }
export interface Listing<T> { items: T[]; stale: boolean; error: AppError | null }
export interface DbObject { name: string; kind: ObjectKind; comment: string }
export interface ObjectRef { database: string; schema: string; name: string; kind: ObjectKind }
export interface Column {
  name: string; ordinal: number; type: string; baseType: string; kind: Kind; length: number; precision: number; scale: number
  nullable: boolean; default: string | null; identity: boolean; computed: boolean; comment: string; collation: string; locked: string; matchable: boolean
}
export interface Index { name: string; unique: boolean; primary: boolean; type: string; columns: string[]; included: string[]; partial: boolean }
export interface ForeignKey { name: string; columns: string[]; refSchema: string; refTable: string; refColumns: string[]; onUpdate: string; onDelete: string }
/** A check constraint (detail = condition) or a trigger (detail = when it fires). */
export interface Rule { name: string; detail: string; disabled: boolean }
export interface Structure { ref: ObjectRef; columns: Column[]; indexes: Index[]; foreignKeys: ForeignKey[]; checks: Rule[]; triggers: Rule[]; key: string[] }

/** null is SQL NULL, a string is the whole value, an object is a shortened value. */
export type Cell = null | string | { p: string; n: number }
export interface ResultColumn { name: string; type: string; kind: Kind }
export interface ResultInfo { columns: ResultColumn[]; rowCount: number; truncated: string; unit: number; rerun: boolean }
export interface Message { severity: 'info' | 'warning' | 'error'; text: string; code?: number; line?: number; unit: number; help?: string }
export type JobState = 'queued' | 'running' | 'streaming' | 'cancel-requested' | 'completed' | 'failed' | 'cancelled' | 'unknown-outcome'
export interface SessionInfo {
  tabId: string; profileId: string; database: string; sessionId: string; tx: 'none' | 'active' | 'unknown'; autoCommit: boolean; open: boolean
}
export interface Job {
  id: string; kind: 'sql' | 'browse' | 'count'; tabId: string; profileId: string; database: string; state: JobState; startedAt: string
  elapsedMs: number; units: number; unitsDone: number; results: ResultInfo[]; messages: Message[]; error: AppError | null
  session: SessionInfo | null; ddl: boolean
}
export interface QueryRequest {
  tabId: string; profileId: string; database: string; sql: string; mode: 'selection' | 'statement' | 'script'; cursor: number
  firstLine: number; maxRows: number; continue: boolean; confirm: string
}
export interface Confirmation { token: string; reasons: string[]; target: string; sql: string; severity: 'warning' | 'danger' }
export interface FullCell { null: boolean; text: string; size: number; complete: boolean }
export type FilterOp = 'eq' | 'ne' | 'lt' | 'le' | 'gt' | 'ge' | 'contains' | 'between' | 'null' | 'notnull'
export interface Filter { column: string; op: FilterOp; value: string; value2: string }
export interface Sort { column: string; desc: boolean }
export interface BrowseRequest { ref: ObjectRef; filters: Filter[]; sorts: Sort[]; page: number; size: number }
export interface DesignColumn { name: string; type: string; nullable: boolean; default: string; auto: boolean; key: boolean }
export type DesignKind = 'create-table' | 'rename-table' | 'drop-table' | 'truncate-table' | 'add-column' | 'change-column' | 'rename-column' | 'drop-column' | 'add-index' | 'drop-index'
  | 'add-primary-key' | 'add-foreign-key' | 'drop-foreign-key' | 'add-check' | 'create-database' | 'drop-database' | 'create-schema' | 'drop-schema'
export interface DesignOp {
  kind: DesignKind; name: string; newName: string; columns: DesignColumn[]; keys: string[]; unique: boolean
  refSchema: string; refTable: string; refColumns: string[]; onDelete: string; onUpdate: string; expression: string
}
export interface EditValue { column: string; text: string | null }
export interface Change { kind: 'insert' | 'update' | 'delete'; original: EditValue[]; set: EditValue[] }
export interface EditRequest { ref: ObjectRef; changes: Change[]; key: string[] } // key: chosen by the user for a table without its own
export interface EditPreview { token: string; target: string; sql: string[]; warnings: string[] }
/** Outcome of a save. undo is empty when it cannot be taken back; why says the reason. */
export interface Applied { count: number; undo: string; why: string }
/** A foreign key: from.columns point to to.refColumns. */
export interface Relation { name: string; from: ObjectRef; columns: string[]; to: ObjectRef; refColumns: string[]; onDelete: string }
export interface Pair { left: string; right: string }
export type Agg = '' | 'count' | 'sum' | 'avg' | 'min' | 'max'
export interface SpecTable { ref: ObjectRef; left: number; on: Pair[]; keep: boolean }
export interface Pick { table: number; column: string; agg: Agg }
/** What the query builder writes a SELECT from; positions refer to tables and picks. */
export interface Spec {
  database: string; tables: SpecTable[]; picks: Pick[]; filters: (Filter & { table: number })[]; sort: number; desc: boolean; limit: number
}
export interface Day { start: string; count: number; failed: number }
export interface ExportOptions { format: 'csv' | 'json' | 'xlsx' | 'sql'; delimiter: string; header: boolean; null: string; bom: boolean; raw: boolean; structure: boolean; data: boolean }
export interface Problem { line: number; text: string }
export interface Scan { token: string; units: number; writes: number; unknown: number; reasons: Problem[]; danger: number; encoding: string }
export interface ImportSource { format: string; delimiter: string; encoding: string; header: boolean; null: string; unguard: boolean; sheet: string }
export interface ImportPreview { format: string; columns: string[]; rows: Cell[][]; sheets: string[]; problem: string }
export interface ImportOptions { source: ImportSource; mapping: { source: number; column: string }[]; batch: number; skip: boolean; atomic: boolean; check: boolean }
export interface Script { path: string; encoding: string; database: string; continue: boolean }
export interface InfoTable { columns: ResultColumn[]; rows: Cell[][]; note: string }
export interface SavedQuery { id: string; title: string; sql: string; dialect: string; updated: string }
export interface Transfer {
  id: string; kind: 'export' | 'import' | 'check' | 'scan' | 'script'; profileId: string; failed: number; total: number; notes: string[]; problems: Problem[]; scan: Scan | null
  state: 'running' | 'completed' | 'failed' | 'cancelled'; path: string; source: string; rows: number; bytes: number
  guarded: number; shortened: number; elapsedMs: number; error: AppError | null
}
export interface SqlFile { path: string; name: string; text: string; encoding: string; eol: string; mixedEol: boolean; version: string }
export interface Settings {
  theme: 'system' | 'light' | 'dark'; fontSize: number; editorFontSize: number; tabSize: number; pageSize: number; rowCap: number
  historySql: boolean; historyDays: number; restoreTabs: boolean; explorerWidth: number; editorRatio: number
  windowWidth: number; windowHeight: number; maximised: boolean
  favorites: Mark[]; recentObjects: Mark[]; shortcuts: Record<string, string>
}
export interface Mark { profileId: string; ref: ObjectRef }
export interface HistoryEntry {
  id: number; profileId: string; profileName: string; database: string; startedAt: string; durationMs: number; status: string; sql: string | null
}
export interface RecentFile { path: string; openedAt: string }
export interface UpdateInfo { current: string; latest: string; newer: boolean; notes: string; file: string; command: string }
export interface Boot {
  name: string; version: string; os: string; settings: Settings; profiles: Profile[]; states: ConnState[]; recent: RecentFile[]
  tabs: string[]; canSavePassword: boolean
}

declare global {
  interface Window {
    go?: { app: { App: Record<string, (...args: unknown[]) => Promise<unknown>> } }
    runtime?: { EventsOn(name: string, cb: (data: unknown) => void): () => void; ClipboardSetText(text: string): Promise<boolean> }
  }
}

export function toError(e: unknown): AppError {
  if (e && typeof e === 'object' && 'message' in e && 'code' in e) return e as AppError
  const text = e instanceof Error ? e.message : String(e)
  try {
    const x = JSON.parse(text) as AppError // see formatError in main.go
    if (x && typeof x.code === 'string' && typeof x.message === 'string') return x
  } catch { /* a plain message */ }
  return { code: 'internal', message: text }
}

async function call<T>(method: string, ...args: unknown[]): Promise<T> {
  const f = window.go?.app.App[method]
  if (!f) throw { code: 'internal', message: `Bagian inti aplikasi tidak bisa dihubungi (${method}). Coba tutup lalu buka lagi DBNyawit.` } satisfies AppError
  try {
    return (await f(...args)) as T
  } catch (e) {
    throw toError(e)
  }
}

export const api = {
  boot: () => call<Boot>('Boot'),
  listProfiles: () => call<Profile[]>('ListProfiles'),
  saveProfile: (p: Profile, typed: Typed) => call<{ profile: Profile; warning: string }>('SaveProfile', p, typed),
  duplicateProfile: (id: string) => call<Profile>('DuplicateProfile', id),
  deleteProfile: (id: string) => call<void>('DeleteProfile', id),
  testConnection: (p: Profile, typed: Typed) => call<TestResult>('TestConnection', p, typed),
  connect: (id: string, typed: Typed) => call<ConnState>('Connect', id, typed),
  disconnect: (id: string) => call<void>('Disconnect', id),
  unlockWrites: (id: string, name: string) => call<ConnState>('UnlockWrites', id, name),
  lockWrites: (id: string) => call<ConnState>('LockWrites', id),
  trustHost: (host: string, port: number, fingerprint: string) => call<void>('TrustHost', host, port, fingerprint),
  forgetHost: (host: string, port: number) => call<void>('ForgetHost', host, port),
  pickKeyFile: () => call<string>('PickKeyFile'),
  exportProfiles: () => call<string>('ExportProfiles'),
  importProfiles: () => call<number>('ImportProfiles'),
  checkUpdate: () => call<UpdateInfo>('CheckUpdate'),
  openDownload: () => call<void>('OpenDownload'),
  diagnostics: () => call<string>('Diagnostics'),
  serverSessions: (id: string) => call<InfoTable>('ServerSessions', id),
  explain: (id: string, db: string, sql: string, cursor: number) => call<InfoTable>('Explain', id, db, sql, cursor),
  diagram: (id: string, db: string, schema: string, tables: string[]) => call<Structure[]>('Diagram', id, db, schema, tables),
  saveDiagram: (name: string, svg: string) => call<string>('SaveDiagram', name, svg),
  savePicture: (name: string, png: string) => call<string>('SavePicture', name, png),
  savedQueries: () => call<SavedQuery[]>('SavedQueries'),
  saveQuery: (q: SavedQuery) => call<SavedQuery>('SaveQuery', q),
  deleteQuery: (id: string) => call<void>('DeleteQuery', id),
  pickCAFile: () => call<string>('PickCAFile'),
  databases: (id: string, refresh: boolean) => call<Listing<string>>('Databases', id, refresh),
  schemas: (id: string, db: string, refresh: boolean) => call<Listing<string>>('Schemas', id, db, refresh),
  objects: (id: string, db: string, schema: string, kind: ObjectKind, refresh: boolean) =>
    call<Listing<DbObject>>('Objects', id, db, schema, kind, refresh),
  structure: (id: string, ref: ObjectRef, refresh: boolean) => call<Structure>('Structure', id, ref, refresh),
  definition: (id: string, ref: ObjectRef) => call<{ ddl: string; note: string }>('Definition', id, ref),
  template: (id: string, ref: ObjectRef, verb: 'select' | 'insert' | 'update' | 'delete') => call<string>('Template', id, ref, verb),
  findObjects: (id: string, db: string, text: string) => call<ObjectRef[]>('FindObjects', id, db, text),
  copyRows: (r: { jobId: string; result: number; from: number; to: number; columns: number[]; format: string; profileId: string; ref: ObjectRef | null }) => call<string>('CopyRows', r),
  saveCell: (job: string, result: number, row: number, col: number) => call<string>('SaveCell', job, result, row, col),
  loadValue: (binary: boolean) => call<string | null>('LoadValue', binary),
  startQuery: (r: QueryRequest) => call<{ job: Job | null; confirm: Confirmation | null }>('StartQuery', r),
  cancelJob: (id: string) => call<void>('CancelJob', id),
  releaseJob: (id: string) => call<void>('ReleaseJob', id),
  readResultPage: (job: string, result: number, offset: number, limit: number) =>
    call<{ offset: number; rows: Cell[][] }>('ReadResultPage', job, result, offset, limit),
  readCell: (job: string, result: number, row: number, col: number) => call<FullCell>('ReadCell', job, result, row, col),
  setDatabase: (tab: string, db: string) => call<SessionInfo>('SetDatabase', tab, db),
  transaction: (tab: string, action: 'begin' | 'commit' | 'rollback' | 'autocommit-on' | 'autocommit-off') =>
    call<SessionInfo>('Transaction', tab, action),
  openTransactions: (profileId: string) => call<SessionInfo[]>('OpenTransactions', profileId),
  closeSession: (tab: string, force: boolean) => call<void>('CloseSession', tab, force),
  browseTable: (tab: string, profileId: string, r: BrowseRequest) =>
    call<{ job: Job; unstable: boolean; sql: string }>('BrowseTable', tab, profileId, r),
  countRows: (tab: string, profileId: string, r: BrowseRequest) => call<Job>('CountRows', tab, profileId, r),
  generateDdl: (profileId: string, ref: ObjectRef, op: DesignOp) => call<string[]>('GenerateDDL', profileId, ref, op),
  reviewChanges: (profileId: string, r: EditRequest) => call<EditPreview>('ReviewChanges', profileId, r),
  applyChanges: (profileId: string, r: EditRequest, token: string) => call<Applied>('ApplyChanges', profileId, r, token),
  reviewUndo: (profileId: string, id: string) => call<EditPreview>('ReviewUndo', profileId, id),
  applyUndo: (profileId: string, id: string, token: string) => call<number>('ApplyUndo', profileId, id, token),
  relations: (id: string, db: string, refresh: boolean) => call<Listing<Relation>>('Relations', id, db, refresh),
  compose: (id: string, s: Spec) => call<{ sql: string; notes: string[] }>('Compose', id, s),
  guessJoin: (id: string, left: ObjectRef, right: ObjectRef) => call<Pair[]>('GuessJoin', id, left, right),
  joinOptions: (id: string, db: string, used: { schema: string; name: string; alias: string }[]) => call<{ label: string; text: string; detail: string }[]>('JoinOptions', id, db, used),
  exportResult: (r: { jobId: string; result: number; rows: number[] | null; name: string; csv: ExportOptions }) =>
    call<Transfer | null>('ExportResult', r),
  exportQuery: (id: string, db: string, r: { jobId: string; result: number; rows: null; name: string; csv: ExportOptions }) => call<Transfer | null>('ExportQuery', id, db, r),
  exportTable: (profileId: string, r: BrowseRequest, o: ExportOptions) => call<Transfer | null>('ExportTable', profileId, r, o),
  cancelTransfer: (id: string) => call<void>('CancelTransfer', id),
  pickDataFile: () => call<string>('PickDataFile'),
  previewImport: (path: string, s: ImportSource) => call<ImportPreview>('PreviewImport', path, s),
  importData: (id: string, ref: ObjectRef, path: string, o: ImportOptions) => call<Transfer>('ImportData', id, ref, path, o),
  previewSqlFile: (path: string, encoding: string) => call<{ name: string; size: number; encoding: string; text: string }>('PreviewSQLFile', path, encoding),
  scanScript: (id: string, x: Script) => call<Transfer>('ScanScript', id, x),
  runScript: (id: string, x: Script, token: string) => call<Transfer>('RunScript', id, x, token),
  pickSqlFile: () => call<string>('PickSQLFile'),
  openSqlFile: (path: string, encoding: string) => call<SqlFile>('OpenSQLFile', path, encoding),
  saveSqlFile: (f: SqlFile, overwrite: boolean) => call<SqlFile | null>('SaveSQLFile', f, overwrite),
  fileChanged: (path: string, version: string) => call<boolean>('FileChanged', path, version),
  recentFiles: () => call<RecentFile[]>('RecentFiles'),
  updateSettings: (s: Settings) => call<Settings>('UpdateSettings', s),
  resetSettings: () => call<Settings>('ResetSettings'),
  history: (limit: number) => call<HistoryEntry[]>('History', limit),
  activity: (days: string[]) => call<Day[]>('Activity', days),
  clearHistory: () => call<void>('ClearHistory'),
  saveTabs: (tabs: string[]) => call<void>('SaveTabs', tabs),
  quit: () => call<void>('Quit'),
}

export function on<T>(event: 'connection' | 'job' | 'metadata' | 'transfer' | 'history' | 'close-request', cb: (data: T) => void): () => void {
  return window.runtime?.EventsOn(event, cb as (d: unknown) => void) ?? (() => {})
}

export async function copyText(text: string): Promise<void> {
  if (window.runtime) await window.runtime.ClipboardSetText(text)
  else await navigator.clipboard.writeText(text)
}

/** Puts a picture on the clipboard. Call it straight from a click: the webview allows it only then. */
export async function copyPicture(png: Blob): Promise<void> {
  await navigator.clipboard.write([new ClipboardItem({ 'image/png': png })])
}
