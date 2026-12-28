import { useVirtualizer } from '@tanstack/react-virtual'
import { ArrowDown, ArrowUp } from 'lucide-react'
import { useCallback, useEffect, useMemo, useRef, useState, type KeyboardEvent, type MouseEvent } from 'react'
import { api, type Cell, type ResultColumn, type Sort } from '../../bindings/api'
import { showMenu } from '../../components/Menu'
import { copy } from '../../app/actions'
import { showError, toast } from '../../stores/ui'
import { cellText, inRange, rangeOf, tsv, type Range } from './cells'
import { CellViewer } from './CellViewer'

const ROW = 26
const CHUNK = 200
const NUM = 56
const MAX_COPY = 100_000

interface Props {
  jobId: string; result: number; columns: ResultColumn[]; rowCount: number; firstRow?: number
  sorts?: Sort[]; onSort?: (column: string, add: boolean) => void
  onSelection?: (rows: number[] | null) => void
}

const TYPICAL = { integer: 80, decimal: 110, float: 110, bool: 50, text: 190, json: 240, binary: 160, datetime: 185, date: 96, time: 110, uuid: 270, unknown: 160 }
const guess = (c: ResultColumn) => Math.min(320, Math.max(c.name.length * 7.5 + c.type.length * 7 + 44, /bigint/i.test(c.type) ? 165 : TYPICAL[c.kind]))

/** Pull-based grid: only visible rows and columns exist in the DOM, and only visible chunks are fetched. */
export function Grid({ jobId, result, columns, rowCount, firstRow = 0, sorts, onSort, onSelection }: Props) {
  const box = useRef<HTMLDivElement>(null)
  const chunks = useRef(new Map<number, Cell[][] | 'loading'>())
  const [, redraw] = useState(0)
  const [widths, setWidths] = useState(() => columns.map(guess))
  const [sel, setSel] = useState<Range | null>(null)
  const [viewing, setViewing] = useState<{ row: number; col: number } | null>(null)
  const dragging = useRef(false)

  const rows = useVirtualizer({ count: rowCount, getScrollElement: () => box.current, estimateSize: () => ROW, overscan: 12 })
  const cols = useVirtualizer({ count: columns.length, getScrollElement: () => box.current, estimateSize: (i) => widths[i] ?? 120, horizontal: true, overscan: 3, scrollPaddingStart: NUM })
  useEffect(() => { cols.measure() }, [widths, cols])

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
  const from = Math.floor((items[0]?.index ?? 0) / CHUNK), to = Math.floor((items[items.length - 1]?.index ?? 0) / CHUNK)
  useEffect(() => {
    // While rows are still streaming in, an incomplete last chunk must be read again.
    for (const [k, v] of chunks.current) if (v !== 'loading' && v.length < Math.min(CHUNK, rowCount - k * CHUNK)) chunks.current.delete(k)
    if (rowCount > 0) for (let c = from; c <= to; c++) void load(c, rowCount)
  }, [from, to, rowCount, load])

  const cell = (r: number, c: number): Cell | undefined => {
    const k = chunks.current.get(Math.floor(r / CHUNK))
    return k && k !== 'loading' ? k[r % CHUNK]?.[c] : undefined
  }

  useEffect(() => {
    if (!onSelection) return
    onSelection(sel ? Array.from({ length: Math.abs(sel.r1 - sel.r0) + 1 }, (_, i) => Math.min(sel.r0, sel.r1) + i) : null)
  }, [sel, onSelection])

  const move = (r: number, c: number, extend: boolean) => {
    const r1 = Math.max(0, Math.min(rowCount - 1, r)), c1 = Math.max(0, Math.min(columns.length - 1, c))
    setSel((s) => (extend && s ? { ...s, r1, c1 } : { r0: r1, c0: c1, r1, c1 }))
    rows.scrollToIndex(r1)
    cols.scrollToIndex(c1)
  }

  const copySelection = async (header: boolean) => {
    if (!sel) return
    const { top, bottom, left, right } = rangeOf(sel)
    if ((bottom - top + 1) * (right - left + 1) > MAX_COPY) return toast('warning', `Select at most ${MAX_COPY.toLocaleString()} cells to copy, or export to CSV.`)
    try {
      const out: (string | null)[][] = []
      while (out.length <= bottom - top) {
        const p = await api.readResultPage(jobId, result, top + out.length, bottom - top + 1 - out.length)
        if (p.rows.length === 0) break
        for (const row of p.rows) {
          const line: (string | null)[] = []
          for (let c = left; c <= right; c++) {
            const v = row[c] ?? null
            // Never copy a shortened value.
            line.push(v !== null && typeof v === 'object' ? (await api.readCell(jobId, result, top + out.length, c)).text : v)
          }
          out.push(line)
        }
      }
      copy(tsv(out, header ? columns.slice(left, right + 1).map((c) => c.name) : null), out.length === 1 && left === right ? 'Value' : 'Selection')
    } catch (e) {
      showError(e)
    }
  }

  const onKey = (e: KeyboardEvent) => {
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
    else if (e.key === 'Enter' && !mod && sel) setViewing({ row: r, col: c })
    else if ((e.key === 'F10' && x) || e.key === 'ContextMenu') menu(200, 200)
    else return
    e.preventDefault()
  }

  const menu = (x: number, y: number) => showMenu(x, y, [
    { label: 'Copy', hint: 'Ctrl+C', run: () => void copySelection(false) },
    { label: 'Copy with column names', hint: 'Ctrl+Shift+C', run: () => void copySelection(true) },
    { label: 'Copy rows', run: () => { if (sel) { setSel({ ...sel, c0: 0, c1: columns.length - 1 }); setTimeout(() => box.current?.focus()) } toast('info', 'Whole rows selected. Press Ctrl+C to copy them.') } },
    null,
    { label: 'View value', hint: 'Enter', run: () => sel && setViewing({ row: sel.r1, col: sel.c1 }) },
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

  const resize = (i: number, startX: number) => {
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
      <div ref={box} role="grid" tabIndex={0} aria-label="Results" aria-rowcount={rowCount} aria-colcount={columns.length} onKeyDown={onKey}
        aria-activedescendant={sel ? `${jobId}-${result}-${sel.r1}-${sel.c1}` : undefined}
        className="h-full overflow-auto bg-panel font-mono text-[12px] relative outline-none"
        onContextMenu={(e) => { e.preventDefault(); if (rowCount) menu(e.clientX, e.clientY) }}>
        <div className="sticky top-0 z-20 bg-bg border-b border-line" style={{ width, height: ROW }} role="row">
          <div className="sticky left-0 z-10 bg-bg border-r border-line h-full text-muted text-right pr-2 leading-[26px]" style={{ width: NUM }}>#</div>
          {vcols.map((v) => {
            const c = columns[v.index]!, s = sortOf.get(c.name)
            return (
              <div key={v.key} role="columnheader" aria-sort={s ? (s.desc ? 'descending' : 'ascending') : undefined} title={`${c.name}\n${c.type}`}
                className="absolute top-0 h-full border-r border-line flex items-center font-semibold" style={{ left: v.start + NUM, width: v.size }}>
                <button className="flex-1 min-w-0 h-full px-2 text-left flex items-center gap-1" tabIndex={-1} disabled={!onSort} onClick={(e) => onSort?.(c.name, e.shiftKey)}>
                  <span className="truncate">{c.name || '(no name)'}</span><span className="text-muted font-normal truncate text-[11px]">{c.type}</span>
                  {s && (s.desc ? <ArrowDown size={12} className="shrink-0 text-accent" /> : <ArrowUp size={12} className="shrink-0 text-accent" />)}
                </button>
                <div className="w-1.5 h-full cursor-col-resize hover:bg-accent shrink-0" aria-hidden onPointerDown={(e) => { e.preventDefault(); resize(v.index, e.clientX) }}
                  onDoubleClick={() => setWidths((ws) => ws.map((x, k) => (k === v.index ? guess(c) : x)))} />
              </div>
            )
          })}
        </div>
        <div className="relative" style={{ width, height: rows.getTotalSize() }}>
          {items.map((r) => (
            <div key={r.key} role="row" aria-rowindex={r.index + 1} className="absolute left-0 border-b border-line/60" style={{ top: r.start, height: ROW, width }}>
              <div className="sticky left-0 z-10 bg-bg border-r border-line h-full text-muted text-right pr-2 leading-[25px]" style={{ width: NUM }}
                onMouseDown={(e) => setSel((s) => (e.shiftKey && s ? { ...s, r1: r.index, c0: 0, c1: columns.length - 1 } : { r0: r.index, r1: r.index, c0: 0, c1: columns.length - 1 }))}>
                {firstRow + r.index + 1}
              </div>
              {vcols.map((v) => {
                const val = cell(r.index, v.index), k = columns[v.index]!.kind
                const picked = sel && inRange(sel, r.index, v.index)
                return (
                  <div key={v.key} id={`${jobId}-${result}-${r.index}-${v.index}`} role="gridcell" aria-selected={!!picked}
                    className={`absolute top-0 h-full px-2 border-r border-line/60 truncate whitespace-pre leading-[25px] ${picked ? 'bg-selected' : ''} ${k === 'integer' || k === 'decimal' || k === 'float' ? 'text-right' : ''} ${val === null ? 'text-muted italic' : ''}`}
                    style={{ left: v.start + NUM, width: v.size }}
                    onMouseDown={(e) => point(e, r.index, v.index)} onMouseEnter={() => { if (dragging.current) setSel((s) => s && { ...s, r1: r.index, c1: v.index }) }}
                    onDoubleClick={() => setViewing({ row: r.index, col: v.index })}>
                    {val === undefined ? '' : cellText(val)}
                  </div>
                )
              })}
            </div>
          ))}
        </div>
      </div>
      {viewing && <CellViewer jobId={jobId} result={result} row={viewing.row} col={viewing.col} column={columns[viewing.col]!} onClose={() => { setViewing(null); box.current?.focus() }} />}
    </>
  )
}
