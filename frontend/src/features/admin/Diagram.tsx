import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { api, type Structure } from '../../bindings/api'
import { openTable } from '../../app/actions'
import { Modal } from '../../components/Overlay'
import { errorText } from '../../stores/app'
import { openTool, showError, toast } from '../../stores/ui'
import { HEAD, layout, ROW, toSvg, W } from './diagram'

const MAX = 80

export function Diagram({ profileId, database, schema }: { profileId: string; database: string; schema: string }) {
  const [all, setAll] = useState<string[] | null>(null)
  const [picked, setPicked] = useState<string[]>([])
  const [filter, setFilter] = useState('')
  const [data, setData] = useState<Structure[] | null>(null)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const [view, setView] = useState({ x: 0, y: 0, k: 1 })
  const drag = useRef<{ x: number; y: number } | null>(null)
  const box = useRef<HTMLDivElement>(null)
  const draw = useCallback((tables: string[]) => {
    setBusy(true)
    api.diagram(profileId, database, schema, tables).then((d) => { setData(d); setError('') }, (e) => setError(errorText(e))).finally(() => setBusy(false))
  }, [profileId, database, schema])
  useEffect(() => {
    api.objects(profileId, database, schema, 'table', false).then((l) => {
      const names = l.items.map((o) => o.name)
      setAll(names)
      if (names.length > 0 && names.length <= 30) { setPicked(names); draw(names) }
    }, (e) => setError(errorText(e)))
  }, [profileId, database, schema, draw])
  const l = useMemo(() => (data ? layout(data) : null), [data])
  const fit = () => {
    const b = box.current
    if (!l || !b) return
    const k = Math.min(1, (b.clientWidth - 40) / l.width, (b.clientHeight - 40) / Math.max(1, l.height))
    setView({ k, x: 20, y: 20 })
  }
  useEffect(fit, [l])
  const zoom = (f: number, cx = 200, cy = 200) => setView((v) => { const k = Math.min(3, Math.max(0.1, v.k * f)); return { k, x: cx - ((cx - v.x) * k) / v.k, y: cy - ((cy - v.y) * k) / v.k } })
  const shown = all?.filter((t) => t.toLowerCase().includes(filter.toLowerCase())) ?? []
  const save = () => void api.saveDiagram(`${database}${schema && '.' + schema}`, toSvg(l!)).then((p) => { if (p) toast('info', `Diagram disimpan ke ${p}`) }, showError)
  return (
    <Modal title={`Diagram ${[database, schema].filter(Boolean).join('.')}`} width={1240} onClose={() => openTool(null)} footer={<>
      <span className="text-muted mr-auto self-center">{l && `Tabel: ${l.boxes.length}, foreign key: ${l.edges.length}. Yang digambar cuma foreign key yang memang dideklarasikan.`}</span>
      <button className="btn" disabled={!l} onClick={save}>Export SVG…</button><button className="btn btn-primary" onClick={() => openTool(null)}>Tutup</button></>}>
      <div className="flex gap-3" style={{ height: '64vh' }}>
        <div className="w-60 flex flex-col gap-2 shrink-0"><input className="field" data-autofocus aria-label="Saring tabel" placeholder="Saring tabel" value={filter} onChange={(e) => setFilter(e.target.value)} />
          <div className="flex-1 overflow-auto border border-line rounded p-1.5">{all?.length === 0 && <p className="text-muted">Tidak ada tabel</p>}
            {shown.slice(0, 500).map((t) => <label key={t} className="flex items-center gap-2 h-6"><input type="checkbox" checked={picked.includes(t)} onChange={() => setPicked((p) => (p.includes(t) ? p.filter((x) => x !== t) : [...p, t]))} /><span className="truncate">{t}</span></label>)}
            {shown.length > 500 && <p className="text-muted">Pakai saringan buat lihat yang lain.</p>}</div>
          <button className="btn" disabled={busy || !picked.length || picked.length > MAX} onClick={() => draw(picked)}>{busy ? 'Memuat…' : `Gambar (${picked.length})`}</button>{picked.length > MAX && <p className="text-danger">Maksimal {MAX} tabel</p>}</div>
        <div ref={box} className="flex-1 relative overflow-hidden border border-line rounded bg-bg" style={{ cursor: 'grab' }}
          onWheel={(e) => { const r = e.currentTarget.getBoundingClientRect(); zoom(e.deltaY < 0 ? 1.15 : 1 / 1.15, e.clientX - r.left, e.clientY - r.top) }}
          onPointerDown={(e) => { if (e.button === 0) { drag.current = { x: e.clientX - view.x, y: e.clientY - view.y }; e.currentTarget.setPointerCapture(e.pointerId) } }}
          onPointerMove={(e) => { const d = drag.current; if (d) setView((v) => ({ ...v, x: e.clientX - d.x, y: e.clientY - d.y })) }} onPointerUp={() => { drag.current = null }}>
          {error && <p className="p-4 text-danger select-text">{error}</p>}
          {l && <svg className="w-full h-full" role="img" aria-label="Diagram tabel" fontSize={12}><g transform={`translate(${view.x},${view.y}) scale(${view.k})`}>
            {l.edges.map((e, i) => <path key={i} d={e.path} fill="none" stroke="var(--accent)" strokeWidth={1.3}><title>{e.label}</title></path>)}
            {l.boxes.map((b) => (
              <g key={b.name} transform={`translate(${b.x},${b.y})`} data-table={b.name}><rect width={W} height={b.h} rx={4} fill="var(--panel)" stroke="var(--line)" /><path d={`M0,${HEAD}H${W}`} stroke="var(--line)" />
                <text x={10} y={17} fontWeight={600} fill="var(--fg)" style={{ cursor: 'pointer' }} onDoubleClick={() => { openTool(null); openTable(profileId, { database, schema, name: b.name, kind: 'table' }, 'structure') }}>{b.name.length > 30 ? b.name.slice(0, 29) + '…' : b.name}</text>
                {b.lines.map((k, i) => <g key={k.name}><text x={10} y={HEAD + i * ROW + 14} fill="var(--fg)">{k.name.length > 20 ? k.name.slice(0, 19) + '…' : k.name}</text><text x={W - 10} y={HEAD + i * ROW + 14} textAnchor="end" fill={k.mark ? 'var(--accent)' : 'var(--muted)'}>{k.mark || (k.type.length > 14 ? k.type.slice(0, 13) + '…' : k.type)}</text></g>)}
                {b.more > 0 && <text x={10} y={HEAD + b.lines.length * ROW + 14} fill="var(--muted)">{b.more} kolom lagi</text>}</g>))}
          </g></svg>}
          <div className="absolute right-2 bottom-2 flex gap-1" onPointerDown={(e) => e.stopPropagation()}><button className="btn" aria-label="Perkecil" onClick={() => zoom(1 / 1.25)}>−</button><button className="btn" onClick={fit}>Paskan</button><button className="btn" aria-label="Perbesar" onClick={() => zoom(1.25)}>+</button></div>
        </div>
      </div>
    </Modal>
  )
}
