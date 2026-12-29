import { openSearchPanel } from '@codemirror/search'
import { activeTab, get } from '../stores/app'
import { openTool, useUi } from '../stores/ui'
import { cancelRun, cancelTable, closeTab, explain, format, newSql, nextTab, openFile, refreshActive, run, save } from './actions'
import { editorOf } from './editors'

const find = () => {
  const t = activeTab(get()), v = t && editorOf(t.id)
  if (!v) return
  openSearchPanel(v)
  v.dom.querySelector<HTMLInputElement>('.cm-search input[name=search]')?.focus()
}
const sql = (f: (id: string) => unknown) => () => { const t = activeTab(get()); if (t?.type === 'sql') void f(t.id) }
export const openPanel = (panel: 'settings' | 'history' | 'shortcuts') => useUi.setState({ panel })

/** Actions whose keys can be changed. The order is the order of the list. */
export const ACTIONS = {
  'new-tab': ['Tab SQL baru', 'Ctrl+N', () => void newSql()],
  open: ['Buka file SQL', 'Ctrl+O', () => openFile()],
  save: ['Simpan', 'Ctrl+S', sql((id) => save(id))],
  'save-as': ['Simpan sebagai', 'Ctrl+Shift+S', sql((id) => save(id, true))],
  run: ['Jalankan pilihan atau perintah di kursor', 'Ctrl+Enter', sql((id) => run(id, false))],
  'run-script': ['Jalankan seluruh skrip', 'Ctrl+Shift+Enter', sql((id) => run(id, true))],
  stop: ['Hentikan query yang jalan', 'Ctrl+Shift+Backspace', () => { const t = activeTab(get()); if (t) (t.type === 'sql' ? cancelRun : cancelTable)(t.id) }],
  plan: ['Lihat perkiraan plan', 'Ctrl+Shift+E', sql((id) => explain(id))],
  find: ['Cari dan ganti', 'Ctrl+F', find],
  format: ['Rapikan SQL', 'Ctrl+Shift+F', sql((id) => format(id))],
  commands: ['Semua perintah, tabel, dan query tersimpan', 'Ctrl+Shift+P', () => openTool({ kind: 'palette' })],
  'close-tab': ['Tutup tab', 'Ctrl+W', () => { const t = activeTab(get()); if (t) void closeTab(t.id) }],
  'next-tab': ['Tab berikutnya', 'Ctrl+Tab', () => nextTab(1)],
  'previous-tab': ['Tab sebelumnya', 'Ctrl+Shift+Tab', () => nextTab(-1)],
  refresh: ['Refresh tabel atau objek terpilih', 'F5', () => refreshActive()],
} as const satisfies Record<string, readonly [string, string, () => void]>
export type Action = keyof typeof ACTIONS

/** Keys that belong to the editor or the grid. */
export const FIXED: [string, string][] = [
  ['Ctrl+Space', 'Saran tabel, kolom, dan snippet'], ['Ctrl+C', 'Salin sel terpilih'], ['Ctrl+Shift+C', 'Salin sel dengan nama kolom'],
  ['Enter', 'Lihat isi sel terpilih'], ['Shift+Enter', 'Lihat baris terpilih'], ['F2', 'Ubah sel terpilih'], ['Delete', 'Tandai baris terpilih buat dihapus'],
]
const RESERVED = /^(Ctrl\+(A|C|V|X|Y|Z|R|P|Space|Shift\+(C|Z|R))|F2|F10|Shift\+F10|F12)$/

export const keysOf = (a: Action, custom = get().settings.shortcuts) => custom[a] ?? ACTIONS[a][1]

/** "Ctrl+Shift+F" for a key press, or an empty text for a lone modifier. */
export function combo(e: Pick<KeyboardEvent, 'key' | 'ctrlKey' | 'metaKey' | 'altKey' | 'shiftKey'>): string {
  if (['Control', 'Shift', 'Alt', 'Meta', 'AltGraph', 'Dead'].includes(e.key)) return ''
  const k = e.key === ' ' ? 'Space' : e.key === '+' ? 'Plus' : e.key.length === 1 ? e.key.toUpperCase() : e.key
  return [e.ctrlKey || e.metaKey ? 'Ctrl' : '', e.altKey ? 'Alt' : '', e.shiftKey ? 'Shift' : '', k].filter(Boolean).join('+')
}

/** Why the keys cannot be used for the action, or an empty text. */
export function conflict(a: Action, keys: string, custom: Record<string, string>): string {
  if (!/^(Ctrl|Alt)\+|^F\d+$/.test(keys)) return 'Pakai Ctrl, Alt, atau tombol F1 sampai F12'
  if (RESERVED.test(keys)) return `${keys} sudah dipakai buat hal lain`
  const other = (Object.keys(ACTIONS) as Action[]).find((x) => x !== a && keysOf(x, custom) === keys)
  return other ? `${keys} sudah dipakai buat: ${ACTIONS[other][0]}` : ''
}

/** Handles the global shortcuts. Returns true when the event was used. */
export function handleKey(e: KeyboardEvent): boolean {
  const keys = combo(e)
  // While a dialog is open only its own keys work. Reload and print stay blocked.
  const blocked = !!document.querySelector('[role=dialog],[role=menu]')
  const native = /^(Ctrl\+(R|Shift\+R|P)|F5)$/.test(keys)
  if (!keys || blocked) return native
  const { shortcuts } = get().settings
  const a = (Object.keys(ACTIONS) as Action[]).find((x) => keysOf(x, shortcuts) === keys)
  if (!a) return native
  ACTIONS[a][2]()
  return true
}
