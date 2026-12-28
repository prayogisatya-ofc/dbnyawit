import { openSearchPanel } from '@codemirror/search'
import { activeTab, get } from '../stores/app'
import { openTool, useUi } from '../stores/ui'
import { cancelRun, cancelTable, closeTab, format, newSql, nextTab, openFile, refreshActive, run, save } from './actions'
import { editorOf } from './editors'

export const SHORTCUTS: [string, string][] = [
  ['Ctrl+N', 'New SQL tab'], ['Ctrl+O', 'Open SQL file'], ['Ctrl+S', 'Save'], ['Ctrl+Shift+S', 'Save as'],
  ['Ctrl+Enter', 'Run selection or statement at the cursor'], ['Ctrl+Shift+Enter', 'Run whole script'], ['Ctrl+Shift+Backspace', 'Stop the running query'],
  ['Ctrl+F', 'Find'], ['Ctrl+H', 'Find and replace'], ['Ctrl+Shift+F', 'Format SQL'], ['Ctrl+Space', 'Suggest tables and columns'], ['Ctrl+Shift+P', 'All commands'], ['Ctrl+W', 'Close tab'], ['Ctrl+Tab', 'Next tab'], ['Ctrl+Shift+Tab', 'Previous tab'],
  ['F5', 'Refresh table or selected object'], ['Ctrl+C', 'Copy selected cells'], ['Ctrl+Shift+C', 'Copy cells with column names'], ['Enter', 'View the selected value'],
]

const find = () => {
  const t = activeTab(get()), v = t && editorOf(t.id)
  if (!v) return
  openSearchPanel(v)
  v.dom.querySelector<HTMLInputElement>('.cm-search input[name=search]')?.focus()
}

/** Handles the global shortcuts. Returns true when the event was used. */
export function handleKey(e: KeyboardEvent): boolean {
  const mod = e.ctrlKey || e.metaKey
  // While a dialog is open only its own keys work, and reload stays blocked.
  const blocked = !!document.querySelector('[role=dialog],[role=menu]')
  if (e.key === 'F5' || (mod && e.key.toLowerCase() === 'r')) {
    if (!blocked && e.key === 'F5') refreshActive()
    return true
  }
  if (!mod || e.altKey || blocked) return false
  const t = activeTab(get()), sql = t?.type === 'sql'
  switch (e.key.toLowerCase()) {
    case 'n': if (e.shiftKey) return false; newSql(); return true
    case 'o': openFile(); return true
    case 's': if (sql) void save(t.id, e.shiftKey); return true
    case 'w': if (t) void closeTab(t.id); return true
    case 'tab': nextTab(e.shiftKey ? -1 : 1); return true
    case 'enter': if (!sql) return false; void run(t.id, e.shiftKey); return true
    case 'backspace': if (!e.shiftKey || !t) return false; if (sql) cancelRun(t.id); else cancelTable(t.id); return true
    case 'f': if (!sql) return false; if (e.shiftKey) format(t.id); else find(); return true
    case 'h': if (sql) find(); return true
    case 'p': if (e.shiftKey) openTool({ kind: 'palette' }); return true // plain Ctrl+P would print the window
    default: return false
  }
}
export const openPanel = (panel: 'settings' | 'history' | 'shortcuts') => useUi.setState({ panel })
