import { create } from 'zustand'
import type { AppError, BrowseRequest, Column, ConnState, DesignKind, Job, ObjectRef, Profile, RecentFile, SessionInfo, Settings, SqlFile, Transfer } from '../bindings/api'

export interface SqlTab {
  id: string; type: 'sql'; title: string; profileId: string; database: string
  initial: string // text the editor starts with
  file: Omit<SqlFile, 'text'> | null
  dirty: boolean; job: Job | null; session: SessionInfo | null
}
export interface TableTab {
  id: string; type: 'table'; title: string; profileId: string; ref: ObjectRef; view: 'data' | 'structure' | 'ddl'
  request: BrowseRequest; job: Job | null; unstable: boolean; count: Job | null; pending: number // unsaved grid changes
}
export type Tab = SqlTab | TableTab

/** One table designer operation; name is the column, index or key it is about. */
export interface Design { profileId: string; ref: ObjectRef; kind: DesignKind; name?: string; column?: Column; columns?: Column[] }

export interface AppState {
  ready: boolean; version: string; os: string; canSavePassword: boolean
  settings: Settings; profiles: Profile[]; conns: Record<string, ConnState>; recent: RecentFile[]
  tabs: Tab[]; active: string; transfers: Transfer[]
  editing: Partial<Profile> | null // connection dialog
  designing: Design | null
  metadataVersion: Record<string, number>
  rowKeys: Record<string, string[]> // columns chosen to tell rows apart, by tableKey; never saved
  undos: Record<string, string[]> // saves that can be taken back, by tableKey, latest last
}

export const defaults: Settings = {
  theme: 'system', fontSize: 13, editorFontSize: 13, tabSize: 4, pageSize: 200, rowCap: 1000, historySql: false, historyDays: 30,
  restoreTabs: false, explorerWidth: 270, editorRatio: 0.45, windowWidth: 1280, windowHeight: 800, maximised: false, favorites: [], recentObjects: [], shortcuts: {},
}

export const useApp = create<AppState>(() => ({
  ready: false, version: '', os: '', canSavePassword: false, settings: defaults, profiles: [], conns: {}, recent: [],
  tabs: [], active: '', transfers: [], editing: null, designing: null, metadataVersion: {}, rowKeys: {}, undos: {},
}))

export const get = useApp.getState
export const set = useApp.setState

export function patchTab(id: string, patch: Partial<SqlTab> | Partial<TableTab>) {
  set((s) => ({ tabs: s.tabs.map((t) => (t.id === id ? ({ ...t, ...patch } as Tab) : t)) }))
}
export const tableKey = (profileId: string, r: ObjectRef) => JSON.stringify([profileId, r.database, r.schema, r.name])
export const activeTab = (s: AppState): Tab | undefined => s.tabs.find((t) => t.id === s.active)
export const connected = (s: AppState, profileId: string) => s.conns[profileId]?.status === 'connected'

export const isFinal = (j: Job | null) =>
  !!j && (j.state === 'completed' || j.state === 'failed' || j.state === 'cancelled' || j.state === 'unknown-outcome')
export const isBusy = (j: Job | null) => !!j && !isFinal(j)

/** Events can arrive before the reply of the call that created the job. */
const early = new Map<string, Job>()
export function applyJob(j: Job) {
  let found = false
  for (const t of get().tabs) {
    if (t.id !== j.tabId) continue
    if (j.kind === 'count' && t.type === 'table' && t.count?.id === j.id) {
      found = true
      if (!isFinal(t.count) || isFinal(j)) patchTab(t.id, { count: j })
    } else if (j.kind !== 'count' && t.job?.id === j.id) {
      found = true
      if (isFinal(t.job) && !isFinal(j)) return
      patchTab(t.id, j.session && t.type === 'sql' ? { job: j, session: j.session, database: j.session.open ? j.session.database : t.database } : { job: j })
    }
  }
  // Messages can overtake each other, and nothing follows a final state.
  if (!found && !(isFinal(early.get(j.id) ?? null) && !isFinal(j))) {
    early.set(j.id, j)
    if (early.size > 50) early.delete(early.keys().next().value!)
  }
}
export function adoptJob(tabId: string, field: 'job' | 'count', j: Job) {
  patchTab(tabId, { [field]: j })
  const e = early.get(j.id)
  if (e) {
    early.delete(j.id)
    applyJob(e)
  }
}

export const envLabel = (p: Profile) =>
  p.environment === 'custom' ? p.environmentName || 'CUSTOM' : { development: 'DEV', staging: 'STAGING', production: 'PRODUCTION' }[p.environment]

export function errorText(e: AppError): string {
  return [e.message, e.engineCode ? `Error ${e.engineCode}${e.sqlState ? `, SQLSTATE ${e.sqlState}` : ''}` : '', e.hint ?? '', e.help ? `Artinya: ${e.help}` : ''].filter(Boolean).join('\n')
}
