import { autocompletion, closeBrackets, closeBracketsKeymap, completionKeymap } from '@codemirror/autocomplete'
import { defaultKeymap, history, historyKeymap, indentWithTab } from '@codemirror/commands'
import { MariaSQL, MSSQL, MySQL, StandardSQL, sql } from '@codemirror/lang-sql'
import { bracketMatching, HighlightStyle, indentOnInput, indentUnit, syntaxHighlighting } from '@codemirror/language'
import { highlightSelectionMatches, search, searchKeymap } from '@codemirror/search'
import { Compartment, EditorState, RangeSet, StateEffect, StateField } from '@codemirror/state'
import { Decoration, EditorView, highlightActiveLine, highlightActiveLineGutter, keymap, lineNumbers, type DecorationSet } from '@codemirror/view'
import { tags } from '@lezer/highlight'
import { useEffect, useRef } from 'react'
import type { Engine } from '../../bindings/api'
import { forgetEditor, isClean, registerEditor } from '../../app/editors'
import { connected, get, patchTab, useApp } from '../../stores/app'
import { completer } from './complete'

const colors = HighlightStyle.define([
  { tag: [tags.keyword, tags.operatorKeyword], color: 'var(--syn-kw)', fontWeight: '600' },
  { tag: [tags.string, tags.special(tags.string)], color: 'var(--syn-str)' },
  { tag: [tags.number, tags.bool, tags.null], color: 'var(--syn-num)' },
  { tag: [tags.lineComment, tags.blockComment], color: 'var(--syn-com)', fontStyle: 'italic' },
  { tag: [tags.typeName, tags.standard(tags.name)], color: 'var(--syn-type)' },
])
const flavour = (e?: Engine) => (e === 'mysql' ? MySQL : e === 'mariadb' ? MariaSQL : e === 'sqlserver' ? MSSQL : StandardSQL)
/** The language with completion from the tab's own connection and database. */
const dialect = (id: string, e?: Engine) => {
  const lang = sql({ dialect: flavour(e), upperCaseKeywords: true })
  return [lang, flavour(e).language.data.of({
    autocomplete: completer(() => {
      const s = get(), t = s.tabs.find((x) => x.id === id)
      return t?.type === 'sql' && e ? { profileId: t.profileId, database: t.database, engine: e, live: connected(s, t.profileId) } : { profileId: '', database: '', engine: 'mysql', live: false }
    }),
  })]
}

const errorLine = StateEffect.define<number>()
export const markErrorLine = (view: EditorView, line: number) => view.dispatch({ effects: errorLine.of(line) })
const errorField = StateField.define<DecorationSet>({
  create: () => Decoration.none,
  update(d, tr) {
    for (const e of tr.effects) {
      if (e.is(errorLine)) return e.value > 0 && e.value <= tr.state.doc.lines
        ? RangeSet.of([Decoration.line({ class: 'cm-errorLine' }).range(tr.state.doc.line(e.value).from)]) : Decoration.none
    }
    return tr.docChanged ? Decoration.none : d
  },
  provide: (f) => EditorView.decorations.from(f),
})

export function Editor({ id, initial, engine, active }: { id: string; initial: string; engine?: Engine; active: boolean }) {
  const host = useRef<HTMLDivElement>(null)
  const view = useRef<EditorView>(null)
  const lang = useRef(new Compartment()), tabs = useRef(new Compartment())
  const tabSize = useApp((s) => s.settings.tabSize)
  const first = useRef({ initial, engine, tabSize })

  useEffect(() => {
    const { initial, engine, tabSize } = first.current
    const v = new EditorView({
      parent: host.current!,
      state: EditorState.create({
        doc: initial,
        extensions: [
          lineNumbers(), highlightActiveLineGutter(), highlightActiveLine(), history(), indentOnInput(), bracketMatching(), closeBrackets(),
          highlightSelectionMatches(), search({ top: true }), autocompletion({ maxRenderedOptions: 60 }), syntaxHighlighting(colors), errorField,
          EditorView.contentAttributes.of({ 'aria-label': 'Editor SQL', spellcheck: 'false' }),
          // Mod-Enter belongs to "run", which the application handles.
          keymap.of([{ key: 'Mod-Enter', run: () => true }, { key: 'Shift-Mod-Enter', run: () => true }, ...closeBracketsKeymap, ...completionKeymap, ...defaultKeymap, ...searchKeymap, ...historyKeymap, indentWithTab]),
          lang.current.of(dialect(id, engine)), tabs.current.of([EditorState.tabSize.of(tabSize), indentUnit.of(' '.repeat(tabSize))]),
          EditorView.updateListener.of((u) => { if (u.docChanged) patchTab(id, { dirty: !isClean(id, u.state.doc) }) }),
        ],
      }),
    })
    view.current = v
    registerEditor(id, v)
    return () => { forgetEditor(id); v.destroy() }
  }, [id])

  useEffect(() => { view.current?.dispatch({ effects: lang.current.reconfigure(dialect(id, engine)) }) }, [id, engine])
  useEffect(() => { view.current?.dispatch({ effects: tabs.current.reconfigure([EditorState.tabSize.of(tabSize), indentUnit.of(' '.repeat(tabSize))]) }) }, [tabSize])
  useEffect(() => {
    if (!active) return
    view.current?.requestMeasure()
    // A tab can become active because another one finished closing; an open dialog keeps the keyboard.
    if (!document.querySelector('[aria-modal=true]')) view.current?.focus()
  }, [active])
  return <div ref={host} className="h-full overflow-hidden select-text" />
}
