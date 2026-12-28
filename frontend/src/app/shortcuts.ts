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
  'new-tab': ['New SQL tab', 'Ctrl+N', () => void newSql()],
  open: ['Open SQL file', 'Ctrl+O', () => openFile()],
  save: ['Save', 'Ctrl+S', sql((id) => save(id))],
  'save-as': ['Save as', 'Ctrl+Shift+S', sql((id) => save(id, true))],
  run: ['Run selection or statement at the cursor', 'Ctrl+Enter', sql((id) => run(id, false))],
  'run-script': ['Run whole script', 'Ctrl+Shift+Enter', sql((id) => run(id, true))],
  stop: ['Stop the running query', 'Ctrl+Shift+Backspace', () => { const t = activeTab(get()); if (t) (t.type === 'sql' ? cancelRun : cancelTable)(t.id) }],
  plan: ['Show estimated plan', 'Ctrl+Shift+E', sql((id) => explain(id))],
  find: ['Find and replace', 'Ctrl+F', find],
  format: ['Format SQL', 'Ctrl+Shift+F', sql((id) => format(id))],
  commands: ['All commands, tables and saved queries', 'Ctrl+Shift+P', () => openTool({ kind: 'palette' })],
  'close-tab': ['Close tab', 'Ctrl+W', () => { const t = activeTab(get()); if (t) void closeTab(t.id) }],
  'next-tab': ['Next tab', 'Ctrl+Tab', () => nextTab(1)],
  'previous-tab': ['Previous tab', 'Ctrl+Shift+Tab', () => nextTab(-1)],
  refresh: ['Refresh table or selected object', 'F5', () => refreshActive()],
} as const satisfies Record<string, readonly [string, string, () => void]>
export type Action = keyof typeof ACTIONS

/** Keys that belong to the editor or the grid. */
export const FIXED: [string, string][] = [
  ['Ctrl+Space', 'Suggest tables, columns and snippets'], ['Ctrl+C', 'Copy selected cells'], ['Ctrl+Shift+C', 'Copy cells with column names'],
  ['Enter', 'View the selected value'], ['Shift+Enter', 'View the selected row'], ['F2', 'Edit the selected cell'], ['Delete', 'Mark the selected rows for deletion'],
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
  if (!/^(Ctrl|Alt)\+|^F\d+$/.test(keys)) return 'Use Ctrl, Alt or a function key'
  if (RESERVED.test(keys)) return `${keys} is needed elsewhere`
  const other = (Object.keys(ACTIONS) as Action[]).find((x) => x !== a && keysOf(x, custom) === keys)
  return other ? `${keys} already means: ${ACTIONS[other][0]}` : ''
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
