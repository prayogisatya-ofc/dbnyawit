import { defaultRangeExtractor, useVirtualizer, type Range as VirtualRange } from '@tanstack/react-virtual'
import { ArrowDown, ArrowUp } from 'lucide-react'
import { useCallback, useEffect, useMemo, useRef, useState, type KeyboardEvent, type MouseEvent } from 'react'
import { api, type Cell, type ObjectRef, type ResultColumn, type Sort } from '../../bindings/api'
import { showMenu } from '../../components/Menu'
import { copy } from '../../app/actions'
import { showError, toast } from '../../stores/ui'
import { cellText, inRange, rangeOf, tsv, type Range } from './cells'
import { CellViewer } from './CellViewer'
import { MAX_COLS, MAX_ROWS } from './picture'
import { PictureDialog } from './PictureDialog'
import { RowViewer } from './RowViewer'

const ROW = 26
const CHUNK = 200
const NUM = 56
const MAX_COPY = 100_000

/** Lets a caller overlay unsaved changes on the loaded rows. */
export interface GridEdit {
  added: number // new rows shown after the loaded ones
  value: (row: number, col: number, loaded: Cell | undefined) => Cell | undefined
  state: (row: number) => '' | 'changed' | 'added' | 'deleted'
  locked: (col: number) => string
  /** False when the row cannot be told apart yet; then runs once that is settled. */
  ready: (row: number, then: () => void) => boolean
  set: (row: number, col: number, text: string | null, loaded: Cell[] | undefined) => void
  remove: (rows: number[], loaded: (r: number) => Cell[] | undefined) => void
  duplicate: (row: number, loaded: Cell[] | undefined) => void
  revert: (rows: number[]) => void
}

interface Props {
  edit?: GridEdit
  jobId: string; result: number; columns: ResultColumn[]; rowCount: number; firstRow?: number
  layout?: string // remembers widths and visible columns under this name
  source?: { profileId: string; ref: ObjectRef | null }
  sorts?: Sort[]; onSort?: (column: string, add: boolean) => void
  onSelection?: (rows: number[] | null) => void
}

const TYPICAL = { integer: 80, decimal: 110, float: 110, bool: 50, text: 190, json: 240, binary: 160, datetime: 185, date: 96, time: 110, uuid: 270, unknown: 160 }
const guess = (c: ResultColumn) => Math.min(320, Math.max(c.name.length * 7.5 + c.type.length * 7 + 44, /bigint/i.test(c.type) ? 165 : TYPICAL[c.kind]))

const remembered = new Map<string, { names: string; widths: number[]; view: number[] }>()

const ROW_TONE = { '': '', changed: 'bg-warn/10', added: 'bg-ok/10', deleted: 'bg-danger/15 line-through' }

/** Pull-based grid: only visible rows and columns exist in the DOM, and only visible chunks are fetched. */
export function Grid({ jobId, result, columns: all, rowCount: loadedRows, firstRow = 0, sorts, onSort, onSelection, edit, layout = '', source }: Props) {
  const rowCount = loadedRows + (edit?.added ?? 0)
  const box = useRef<HTMLDivElement>(null)
  const chunks = useRef(new Map<number, Cell[][] | 'loading'>())
  const [, redraw] = useState(0)
  const names = all.map((c) => c.name).join('\n')
  const kept = remembered.get(layout)?.names === names ? remembered.get(layout) : undefined
  const [widths, setWidths] = useState(() => kept?.widths ?? all.map(guess))
  // The grid counts visible columns; view gives their position in the result.
  const [view, setView] = useState(() => kept?.view ?? all.map((_, i) => i))
  const columns = useMemo(() => view.map((i) => all[i]!), [view, all])
  useEffect(() => { if (layout) remembered.set(layout, { names, widths, view }) }, [layout, names, widths, view])
  const [record, setRecord] = useState<number | null>(null)
  const [sel, setSel] = useState<Range | null>(null)
  const [editing, setEditing] = useState<{ row: number; col: number; text: string } | null>(null)
  const [viewing, setViewing] = useState<{ row: number; col: number } | null>(null)
  const [picture, setPicture] = useState<{ columns: { name: string; right: boolean }[]; rows: (string | null)[][]; picked: { rows: number; cols: number } } | null>(null)
  const dragging = useRef(false)

  // The edited cell is always drawn. Otherwise, after a jump, letters typed before the grid has scrolled would be lost.
  const withEdited = (at?: number) => (range: VirtualRange) => {
    const out = defaultRangeExtractor(range)
    return at === undefined || at >= range.count || out.includes(at) ? out : [...out, at].sort((a, b) => a - b)
  }
  const rows = useVirtualizer({ count: rowCount, getScrollElement: () => box.current, estimateSize: () => ROW, overscan: 12, rangeExtractor: withEdited(editing?.row) })
  const cols = useVirtualizer({ count: columns.length, getScrollElement: () => box.current, estimateSize: (i) => widths[view[i]!] ?? 120, horizontal: true, overscan: 3, scrollPaddingStart: NUM, rangeExtractor: withEdited(editing?.col) })
  useEffect(() => { cols.measure() }, [widths, view, cols])

  const load = useCallback(async (chunk: number, total: number) => {
    if (chunks.current.has(chunk)) return
    chunks.current.set(chunk, 'loading')
    const want = Math.min(CHUNK, total - chunk * CHUNK)
    const out: Cell[][] = []
    try {
      // A page may be cut short by its size limit, so ask until the chunk is full.
      while (out.length < want) {
        const p = await api.readResultPage(jobId, result, chunk * CHUNK + out.length, want - out.length)
        if (p.rows.length === 0) break
        out.push(...p.rows)
      }
      if (out.length < CHUNK && (chunk * CHUNK + out.length) < total) chunks.current.delete(chunk)
      else chunks.current.set(chunk, out)
    } catch {
      chunks.current.delete(chunk) // the result was released
      return
    }
    redraw((n) => n + 1)
  }, [jobId, result])

  const items = rows.getVirtualItems()
  const shown = [...new Set(items.map((i) => Math.floor(i.index / CHUNK)))].join()
  useEffect(() => {
    // While rows are still streaming in, an incomplete last chunk must be read again.
    for (const [k, v] of chunks.current) if (v !== 'loading' && v.length < Math.min(CHUNK, loadedRows - k * CHUNK)) chunks.current.delete(k)
    for (const c of shown ? shown.split(',').map(Number) : []) if (c * CHUNK < loadedRows) void load(c, loadedRows)
  }, [shown, loadedRows, load])

  const rowOf = (r: number): Cell[] | undefined => {
    const k = chunks.current.get(Math.floor(r / CHUNK))
    return k && k !== 'loading' ? k[r % CHUNK] : undefined
  }
  const cell = (r: number, c: number): Cell | undefined => {
    const v = rowOf(r)?.[view[c]!]
    return edit ? edit.value(r, view[c]!, v) : v
  }

  const startEdit = (r: number, c: number, typed?: string, settled = false) => {
    if (!edit) return
    const why = edit.state(r) === 'deleted' ? 'ada di baris yang bakal dihapus' : edit.locked(view[c]!)
    if (why) return toast('info', `${columns[c]!.name} ${why}.`)
    const v = cell(r, c)
    if (v === undefined || (!settled && !edit.ready(r, () => startEdit(r, c, typed, true)))) return
    // Long and multi-line text is edited in the larger window.
    const blank = v === null || (typeof v === 'object' && v.n === 0)
    if (typed === undefined && !blank && (typeof v === 'object' || /[\r\n]/.test(v))) return setViewing({ row: r, col: c })
    setEditing({ row: r, col: c, text: typed ?? (blank ? '' : (v as string)) })
  }
  const endEdit = (keep: boolean, dr = 0, dc = 0) => {
    if (!editing) return
    const { row, col, text } = editing
    const before = cell(row, col)
    setEditing(null)
    // Opening and leaving a NULL or default cell untouched keeps it.
    if (keep && !((before === null || typeof before === 'object') && text === '') && before !== text) edit?.set(row, view[col]!, text, rowOf(row))
    box.current?.focus()
    if (dr || dc) move(row + dr, col + dc, false)
  }
  const picked = () => (sel ? Array.from({ length: Math.abs(sel.r1 - sel.r0) + 1 }, (_, i) => Math.min(sel.r0, sel.r1) + i) : [])

  useEffect(() => {
    if (!onSelection) return
    onSelection(sel ? Array.from({ length: Math.abs(sel.r1 - sel.r0) + 1 }, (_, i) => Math.min(sel.r0, sel.r1) + i).filter((r) => r < loadedRows) : null)
  }, [sel, onSelection, loadedRows])

  const move = (r: number, c: number, extend: boolean) => {
    const r1 = Math.max(0, Math.min(rowCount - 1, r)), c1 = Math.max(0, Math.min(columns.length - 1, c))
    setSel((s) => (extend && s ? { ...s, r1, c1 } : { r0: r1, c0: c1, r1, c1 }))
    rows.scrollToIndex(r1)
    cols.scrollToIndex(c1)
  }

  /** Texts of a range, unsaved changes included. whole reads shortened values in full. */
  const texts = async ({ top, bottom, left, right }: ReturnType<typeof rangeOf>, whole: boolean) => {
    const out: (string | null)[][] = []
    while (out.length <= bottom - top) {
      const at = top + out.length
      if (at >= loadedRows) {
        out.push(columns.slice(left, right + 1).map((_, i) => { const v = cell(at, left + i) ?? null; return v !== null && typeof v === 'object' ? v.p : v }))
        continue
      }
      const p = await api.readResultPage(jobId, result, at, Math.min(bottom + 1, loadedRows) - at)
      if (p.rows.length === 0) break
      for (const loaded of p.rows) {
        const r = top + out.length, row = edit ? loaded.map((v, c) => edit.value(r, c, v) ?? null) : loaded
        const line: (string | null)[] = []
        for (let c = left; c <= right; c++) {
          const v = row[view[c]!] ?? null
          line.push(v !== null && typeof v === 'object' ? (whole ? (await api.readCell(jobId, result, r, view[c]!)).text : v.p + '…') : v)
        }
        out.push(line)
      }
    }
    return out
  }

  const copySelection = async (header: boolean) => {
    if (!sel) return
    const range = rangeOf(sel), { top, bottom, left, right } = range
    if ((bottom - top + 1) * (right - left + 1) > MAX_COPY) return toast('warning', `Pilih maksimal ${MAX_COPY.toLocaleString('id-ID')} sel buat disalin, atau export ke CSV.`)
    try {
      const out = await texts(range, true) // never copy a shortened value
      copy(tsv(out, header ? columns.slice(left, right + 1).map((c) => c.name) : null), out.length === 1 && left === right ? 'Isi sel' : 'Pilihan')
    } catch (e) {
      showError(e)
    }
  }

  /** A single cell stands for the whole result: nobody sends one cell as a picture. */
  const drawPicture = async () => {
    const one = !sel || (sel.r0 === sel.r1 && sel.c0 === sel.c1)
    const all = one ? { top: 0, bottom: rowCount - 1, left: 0, right: columns.length - 1 } : rangeOf(sel)
    const { top, left } = all, bottom = Math.min(all.bottom, top + MAX_ROWS - 1), right = Math.min(all.right, left + MAX_COLS - 1)
    try {
      setPicture({
        rows: await texts({ top, bottom, left, right }, false), picked: { rows: all.bottom - top + 1, cols: all.right - left + 1 },
        columns: columns.slice(left, right + 1).map((c) => ({ name: c.name, right: c.kind === 'integer' || c.kind === 'decimal' || c.kind === 'float' })),
      })
    } catch (e) {
      showError(e)
    }
  }

  const copyAs = async (format: 'csv' | 'json' | 'insert') => {
    if (!sel) return
    const { top, bottom, left, right } = rangeOf(sel)
    if (bottom >= loadedRows || picked().some((r) => edit?.state(r))) return toast('info', 'Simpan atau buang dulu perubahan di baris ini.')
    try {
      copy(await api.copyRows({ jobId, result, from: top, to: bottom, columns: view.slice(left, right + 1), format, profileId: source?.profileId ?? '', ref: source?.ref ?? null }), 'Pilihan')
    } catch (e) {
      showError(e)
    }
  }
  const columnMenu = (e: MouseEvent, c: number) => {
    e.preventDefault()
    e.stopPropagation()
    const change = (v: number[]) => { setSel(null); setEditing(null); setView(v) }
    const swap = (d: number) => { const v = [...view]; [v[c], v[c + d]] = [v[c + d]!, v[c]!]; change(v) }
    const hidden = all.map((_, i) => i).filter((i) => !view.includes(i))
    showMenu(e.clientX, e.clientY, [
      { label: 'Salin nama', run: () => copy(columns[c]!.name, 'Nama') }, null,
      { label: 'Sembunyikan kolom', disabled: view.length === 1, run: () => change(view.filter((_, i) => i !== c)) },
      { label: 'Geser ke kiri', disabled: c === 0, run: () => swap(-1) }, { label: 'Geser ke kanan', disabled: c === view.length - 1, run: () => swap(1) },
      { label: 'Kembalikan kolom', run: () => { change(all.map((_, i) => i)); setWidths(all.map(guess)) } },
      ...(hidden.length ? [null, ...hidden.slice(0, 20).map((i) => ({ label: `Tampilkan ${all[i]!.name || '(tanpa nama)'}`, run: () => change([...view, i]) }))] : []),
    ])
  }

  const onKey = (e: KeyboardEvent) => {
    if (editing) return
    const r = sel?.r1 ?? 0, c = sel?.c1 ?? 0, page = Math.floor((box.current?.clientHeight ?? 400) / ROW) - 2, x = e.shiftKey, mod = e.ctrlKey || e.metaKey
    if (mod && e.key.toLowerCase() === 'c') void copySelection(x)
    else if (mod && e.key.toLowerCase() === 'a') setSel({ r0: 0, c0: 0, r1: rowCount - 1, c1: columns.length - 1 })
    else if (e.key === 'ArrowDown') move(mod ? rowCount : r + 1, c, x)
    else if (e.key === 'ArrowUp') move(mod ? 0 : r - 1, c, x)
    else if (e.key === 'ArrowRight') move(r, mod ? columns.length : c + 1, x)
    else if (e.key === 'ArrowLeft') move(r, mod ? 0 : c - 1, x)
    else if (e.key === 'PageDown') move(r + page, c, x)
    else if (e.key === 'PageUp') move(r - page, c, x)
    else if (e.key === 'Home') move(mod ? 0 : r, 0, x)
    else if (e.key === 'End') move(mod ? rowCount : r, columns.length, x)
    else if (e.key === 'Enter' && x && sel && r < loadedRows) setRecord(r)
    else if (e.key === 'Enter' && !mod && sel) setViewing({ row: r, col: c })
    else if (e.key === 'F2' && sel) startEdit(r, c)
    else if (e.key === 'Delete' && edit && sel) edit.remove(picked(), rowOf)
    else if (edit && sel && e.key.length === 1 && !mod && !e.altKey) startEdit(r, c, e.key)
    else if ((e.key === 'F10' && x) || e.key === 'ContextMenu') menu(200, 200)
    else return
    e.preventDefault()
  }

  const menu = (x: number, y: number) => showMenu(x, y, [
    { label: 'Salin', hint: 'Ctrl+C', run: () => void copySelection(false) },
    { label: 'Salin dengan nama kolom', hint: 'Ctrl+Shift+C', run: () => void copySelection(true) },
    { label: 'Salin baris', run: () => { if (sel) { setSel({ ...sel, c0: 0, c1: columns.length - 1 }); setTimeout(() => box.current?.focus()) } toast('info', 'Seluruh baris terpilih. Tekan Ctrl+C buat menyalinnya.') } },
    ...(['csv', 'json', 'insert'] as const).map((f) => ({ label: `Salin sebagai ${{ csv: 'CSV', json: 'JSON', insert: 'perintah INSERT' }[f]}`, disabled: !sel || (f === 'insert' && !source), run: () => void copyAs(f) })),
    { label: 'Salin buat WhatsApp…', run: () => void drawPicture() },
    null,
    { label: 'Lihat isi', hint: 'Enter', run: () => sel && setViewing({ row: sel.r1, col: sel.c1 }) },
    { label: 'Lihat baris', hint: 'Shift+Enter', disabled: !sel || sel.r1 >= loadedRows, run: () => sel && setRecord(sel.r1) },
    ...(edit && sel ? [null,
      { label: 'Ubah', hint: 'F2', disabled: !!edit.locked(view[sel.c1]!), why: `${columns[sel.c1]!.name} ${edit.locked(view[sel.c1]!)}`, run: () => startEdit(sel.r1, sel.c1) },
      { label: 'Jadikan NULL', disabled: !!edit.locked(view[sel.c1]!), run: () => picked().forEach((r) => edit.set(r, view[sel.c1]!, null, rowOf(r))) },
      { label: 'Gandakan baris', run: () => edit.duplicate(sel.r1, rowOf(sel.r1)) },
      { label: sel.r0 === sel.r1 ? 'Hapus baris' : 'Hapus baris', hint: 'Del', danger: true, run: () => edit.remove(picked(), rowOf) },
      { label: 'Batalkan perubahan di baris', disabled: picked().every((r) => !edit.state(r)), run: () => edit.revert(picked()) }] : []),
  ])

  const point = (e: MouseEvent, r: number, c: number) => {
    if (e.button === 2 && sel && inRange(sel, r, c)) return
    dragging.current = e.button === 0
    setSel((s) => (e.shiftKey && s ? { ...s, r1: r, c1: c } : { r0: r, c0: c, r1: r, c1: c }))
  }
  useEffect(() => {
    const up = () => { dragging.current = false }
    addEventListener('mouseup', up)
    return () => removeEventListener('mouseup', up)
  }, [])

  const resize = (at: number, startX: number) => {
    const i = view[at]!
    const w = widths[i]!
    const mv = (e: PointerEvent) => setWidths((ws) => ws.map((v, k) => (k === i ? Math.max(40, Math.min(1200, w + e.clientX - startX)) : v)))
    const up = () => { removeEventListener('pointermove', mv); removeEventListener('pointerup', up) }
    addEventListener('pointermove', mv)
    addEventListener('pointerup', up)
  }

  const vcols = cols.getVirtualItems()
  const width = cols.getTotalSize() + NUM
  const sortOf = useMemo(() => new Map(sorts?.map((s, i) => [s.column, { ...s, i }])), [sorts])

  return (
    <>
      <div ref={box} role="grid" tabIndex={0} aria-label="Hasil" aria-rowcount={rowCount} aria-colcount={columns.length} onKeyDown={onKey}
        aria-activedescendant={sel ? `${jobId}-${result}-${sel.r1}-${sel.c1}` : undefined}
        className="h-full overflow-auto bg-panel font-mono text-[12px] relative outline-none"
        onContextMenu={(e) => { e.preventDefault(); if (rowCount) menu(e.clientX, e.clientY) }}>
        <div className="sticky top-0 z-20 bg-bg border-b border-line" style={{ width, height: ROW }} role="row">
          <div className="sticky left-0 z-10 bg-bg border-r border-line h-full text-muted text-right pr-2 leading-[26px]" style={{ width: NUM }}>#</div>
          {vcols.map((v) => {
            const c = columns[v.index]!, s = sortOf.get(c.name)
            return (
              <div key={v.key} role="columnheader" aria-sort={s ? (s.desc ? 'descending' : 'ascending') : undefined} title={`${c.name}\n${c.type}`}
                onContextMenu={(e) => columnMenu(e, v.index)} className="absolute top-0 h-full border-r border-line flex items-center font-semibold" style={{ left: v.start + NUM, width: v.size }}>
                <button className="flex-1 min-w-0 h-full px-2 text-left flex items-center gap-1" tabIndex={-1} disabled={!onSort} onClick={(e) => onSort?.(c.name, e.shiftKey)}>
                  <span className="truncate">{c.name || '(tanpa nama)'}</span><span className="text-muted font-normal truncate text-[11px]">{c.type}</span>
                  {s && (s.desc ? <ArrowDown size={12} className="shrink-0 text-accent" /> : <ArrowUp size={12} className="shrink-0 text-accent" />)}
                </button>
                <div className="w-1.5 h-full cursor-col-resize hover:bg-accent shrink-0" aria-hidden onPointerDown={(e) => { e.preventDefault(); resize(v.index, e.clientX) }}
                  onDoubleClick={() => setWidths((ws) => ws.map((x, k) => (k === view[v.index] ? guess(c) : x)))} />
              </div>
            )
          })}
        </div>
        <div className="relative" style={{ width, height: rows.getTotalSize() }}>
          {items.map((r) => (
            <div key={r.key} role="row" aria-rowindex={r.index + 1} data-state={edit?.state(r.index) || undefined} className={`absolute left-0 border-b border-line/60 ${ROW_TONE[edit?.state(r.index) ?? '']}`} style={{ top: r.start, height: ROW, width }}>
              <div className="sticky left-0 z-10 bg-bg border-r border-line h-full text-muted text-right pr-2 leading-[25px]" style={{ width: NUM }}
                onMouseDown={(e) => setSel((s) => (e.shiftKey && s ? { ...s, r1: r.index, c0: 0, c1: columns.length - 1 } : { r0: r.index, r1: r.index, c0: 0, c1: columns.length - 1 }))}>
                {edit?.state(r.index) === 'added' ? '+' : firstRow + r.index + 1}
              </div>
              {vcols.map((v) => {
                const val = cell(r.index, v.index), k = columns[v.index]!.kind
                const picked = sel && inRange(sel, r.index, v.index)
                if (editing?.row === r.index && editing.col === v.index) return (
                  <input key="edit" autoFocus aria-label={`Ubah ${columns[v.index]!.name}`} spellCheck={false} className="absolute top-0 h-full px-2 bg-panel z-[5] select-text" style={{ left: v.start + NUM, width: Math.max(v.size, 140), outline: '2px solid var(--accent)' }}
                    value={editing.text} onChange={(e) => setEditing({ ...editing, text: e.target.value })} onBlur={() => endEdit(true)}
                    onKeyDown={(e) => { if (e.key === 'Enter') endEdit(true, 1) ; else if (e.key === 'Escape') endEdit(false); else if (e.key === 'Tab') endEdit(true, 0, e.shiftKey ? -1 : 1); else { e.stopPropagation(); return } e.preventDefault(); e.stopPropagation() }} />
                )
                return (
                  <div key={v.key} id={`${jobId}-${result}-${r.index}-${v.index}`} role="gridcell" aria-selected={!!picked}
                    className={`absolute top-0 h-full px-2 border-r border-line/60 truncate whitespace-pre leading-[25px] ${picked ? 'bg-selected' : ''} ${k === 'integer' || k === 'decimal' || k === 'float' ? 'text-right' : ''} ${val === null || (typeof val === 'object' && val.n === 0) ? 'text-muted italic' : ''}`}
                    style={{ left: v.start + NUM, width: v.size }}
                    onMouseDown={(e) => point(e, r.index, v.index)} onMouseEnter={() => { if (dragging.current) setSel((s) => s && { ...s, r1: r.index, c1: v.index }) }}
                    onDoubleClick={() => (edit ? startEdit(r.index, v.index) : setViewing({ row: r.index, col: v.index }))}>
                    {val === undefined ? '' : cellText(val)}
                  </div>
                )
              })}
            </div>
          ))}
        </div>
      </div>
      {viewing && <CellViewer jobId={jobId} result={result} row={viewing.row} col={view[viewing.col]!} column={columns[viewing.col]!} known={viewing.row >= loadedRows || (edit && cell(viewing.row, viewing.col) !== rowOf(viewing.row)?.[view[viewing.col]!]) ? cell(viewing.row, viewing.col) : undefined}
        onSave={edit && !edit.locked(view[viewing.col]!) && edit.state(viewing.row) !== 'deleted' ? (t) => edit.set(viewing.row, view[viewing.col]!, t, rowOf(viewing.row)) : undefined} onClose={() => { setViewing(null); box.current?.focus() }} />}
      {picture && <PictureDialog {...picture} name={source?.ref?.name ?? ''} onClose={() => { setPicture(null); box.current?.focus() }} />}
      {record !== null && <RowViewer jobId={jobId} result={result} columns={all} first={record} count={loadedRows} base={firstRow} onClose={() => { setRecord(null); box.current?.focus() }} />}
    </>
  )
}
