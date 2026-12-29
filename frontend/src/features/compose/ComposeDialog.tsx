import { AlertTriangle, KeyRound, Link2, Plus, X } from 'lucide-react'
import { useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { api, type Agg, type FilterOp, type ObjectRef, type Pair, type Relation, type Spec, type Structure } from '../../bindings/api'
import { copy, newSql, runInNewTab } from '../../app/actions'
import { Modal } from '../../components/Overlay'
import { Palm } from '../../components/Palm'
import { errorText, useApp } from '../../stores/app'
import { openTool, showError } from '../../stores/ui'
import { opsFor } from '../table-viewer/ops'
import { addTable, aggsFor, empty, firstPicks, offers, removeTable, story, titles, toggle, tokens, type Offer } from './spec'

// Closing the window must not cost the work of building the query.
const kept = new Map<string, Spec>()
const keyOf = (r: ObjectRef) => JSON.stringify([r.database, r.schema, r.name])

/** Two palm fruits: the filled part is what stays in the result. */
function Fruits({ keep }: { keep: boolean }) {
  return (
    <svg viewBox="0 0 44 28" width={44} height={28} aria-hidden className="shrink-0">
      <circle cx={16} cy={14} r={11} fill={keep ? 'var(--fruit)' : 'none'} stroke="var(--fruit)" strokeWidth={1.6} />
      <circle cx={28} cy={14} r={11} fill="none" stroke="var(--accent)" strokeWidth={1.6} />
      <path d="M22,4.8a11,11 0 0 1 0,18.4a11,11 0 0 1 0,-18.4z" fill="var(--accent)" />
    </svg>
  )
}

interface Place { database: string; schema: string }
/** Lists the tables of one database, or null while loading. */
function useTables(profileId: string, { database, schema }: Place, hasSchemas: boolean): string[] | null {
  const [tables, setTables] = useState<string[] | null>(null)
  useEffect(() => {
    let live = true
    setTables(null)
    if (!database || (hasSchemas && !schema)) return
    api.objects(profileId, database, schema, 'table', false).then((l) => { if (live) setTables(l.items.map((o) => o.name)) }, (e) => { if (live) { setTables([]); showError(e) } })
    return () => { live = false }
  }, [profileId, database, schema, hasSchemas])
  return tables
}

/** Database and, on SQL Server, schema. */
function PlaceSelect({ profileId, place, dbs, hasSchemas, onChange }: { profileId: string; place: Place; dbs: string[]; hasSchemas: boolean; onChange: (p: Place) => void }) {
  const { database, schema } = place
  const [schemas, setSchemas] = useState<string[]>([])
  useEffect(() => { if (hasSchemas && database) api.schemas(profileId, database, false).then((l) => setSchemas(l.items), showError) }, [profileId, database, hasSchemas])
  return <>
    <select className="field w-44" aria-label="Database" value={database} onChange={(e) => onChange({ database: e.target.value, schema: hasSchemas ? 'dbo' : '' })}>{!database && <option value="">Pilih database</option>}{(dbs.includes(database) || !database ? dbs : [database, ...dbs]).map((d) => <option key={d}>{d}</option>)}</select>
    {hasSchemas && <select className="field w-32" aria-label="Schema" value={schema} onChange={(e) => onChange({ database, schema: e.target.value })}>{(schemas.includes(schema) ? schemas : [schema, ...schemas]).map((d) => <option key={d}>{d}</option>)}</select>}</>
}

function First({ tables, onPick, children }: { tables: string[] | null; onPick: (name: string) => void; children: ReactNode }) {
  const [q, setQ] = useState('')
  const shown = tables?.filter((t) => t.toLowerCase().includes(q.trim().toLowerCase())) ?? []
  return (
    <div className="flex gap-6 h-full">
      <svg viewBox="0 0 180 210" className="w-44 shrink-0 self-center" aria-hidden><Palm x={90} y={196} size={1.35} discs={6} fruits={7} /></svg>
      <div className="flex-1 flex flex-col gap-2 min-w-0">
        <h3 className="font-semibold text-base">Tanam tabel pertama</h3>
        <p className="text-muted">Pilih tabel yang jadi pokok pertanyaanmu. Mau lihat pesanan beserta pelanggannya? Mulai dari tabel pesanan.</p>
        <div className="flex gap-1.5">{children}</div>
        <input className="field" data-autofocus aria-label="Cari tabel" placeholder="Cari tabel" value={q} onChange={(e) => setQ(e.target.value)} onKeyDown={(e) => { if (e.key === 'Enter' && shown[0]) onPick(shown[0]) }} />
        <div className="flex-1 overflow-auto border border-line rounded p-1" role="list" aria-label="Tabel">
          {!tables && <p className="p-2 text-muted">Memuat…</p>}
          {tables?.length === 0 && <p className="p-2 text-muted">Tidak ada tabel di sini.</p>}
          {shown.slice(0, 300).map((t) => <div key={t} role="listitem"><button className="menu-item rounded" onClick={() => onPick(t)}><Plus size={13} className="text-accent" />{t}</button></div>)}
          {shown.length > 300 && <p className="p-2 text-muted">Ketik namanya buat lihat yang lain.</p>}
        </div>
      </div>
    </div>
  )
}

export function ComposeDialog({ profileId, database: db0, schema: schema0, table }: { profileId: string; database: string; schema: string; table?: string }) {
  const [{ database, schema }, setHome] = useState<Place>({ database: db0, schema: schema0 })
  const [other, setOther] = useState<Place>({ database: db0, schema: schema0 }) // where "Tabel lain" looks
  const place = JSON.stringify([profileId, database, schema])
  const [spec, setSpec] = useState<Spec>(() => (table ? empty(db0) : kept.get(place) ?? empty(db0)))
  const [dbs, setDbs] = useState<string[]>([])
  const [relations, setRelations] = useState<Relation[]>([])
  const [structures, setStructures] = useState<Record<string, Structure>>({})
  const [out, setOut] = useState<{ sql: string; notes: string[]; error: string }>({ sql: '', notes: [], error: '' })
  const [guessed, setGuessed] = useState<ReadonlySet<string>>(new Set())
  const [adding, setAdding] = useState(false)
  const [hang, setHang] = useState(0) // the table that "Tabel lain" is joined to
  const hasSchemas = useApp((s) => !!s.conns[profileId]?.info?.capabilities.schemas)
  const names = titles(spec)
  const tables = useTables(profileId, { database, schema }, hasSchemas), others = useTables(profileId, other, hasSchemas)
  const st = (i: number) => { const t = spec.tables[i]; return t && structures[keyOf(t.ref)] }

  useEffect(() => { kept.set(place, spec) }, [place, spec])
  useEffect(() => { api.databases(profileId, false).then((l) => setDbs(l.items), showError) }, [profileId])
  // Keys of every database in use: MySQL allows them to point into another one.
  const inUse = JSON.stringify([...new Set([database, ...spec.tables.map((t) => t.ref.database)])].filter(Boolean).sort())
  useEffect(() => {
    let live = true
    // Without the right to see keys everything still works, only without offers.
    Promise.all((JSON.parse(inUse) as string[]).map((d) => api.relations(profileId, d, false).then((l) => l.items, (e) => { showError(e); return [] })))
      .then((all) => { if (live) setRelations([...new Map(all.flat().map((r) => [JSON.stringify([r.name, r.from, r.to]), r])).values()]) })
    return () => { live = false }
  }, [profileId, inUse])

  const load = async (ref: ObjectRef) => {
    const have = structures[keyOf(ref)]
    if (have) return have
    const s = await api.structure(profileId, ref, false)
    setStructures((x) => ({ ...x, [keyOf(ref)]: s }))
    return s
  }
  const plant = async (name: string) => {
    const ref: ObjectRef = { database, schema, name, kind: 'table' }
    const s = await load(ref)
    setSpec((x) => (x.tables.length ? x : addTable(x, { ref, left: 0, on: [], keep: false }, firstPicks(s, false))))
  }
  const start = useRef(false)
  useEffect(() => {
    if (start.current) return
    start.current = true
    if (table) void plant(table).catch(showError)
    else Promise.all(spec.tables.map((t) => load(t.ref))).catch((e) => { setSpec(empty(database)); showError(e) }) // a table is gone since
  })
  const go = (p: Place) => { setHome(p); setOther(p); const next = kept.get(JSON.stringify([profileId, p.database, p.schema])) ?? empty(p.database); setSpec(next); setHang(0); next.tables.forEach((t) => void load(t.ref).catch(showError)) }

  const join = async (left: number, ref: ObjectRef, on: Pair[]) => {
    const s = await load(ref)
    setSpec((x) => addTable(x, { ref, left, on, keep: true }, firstPicks(s, true)))
  }
  const addOther = async (name: string) => {
    setAdding(false)
    const ref: ObjectRef = { ...other, name, kind: 'table' }, left = Math.min(hang, spec.tables.length - 1), from = spec.tables[left]!.ref
    const known = offers({ ...spec, tables: spec.tables.map((t) => ({ ...t, on: [] })) }, relations).find((o) => o.left === left && keyOf(o.ref) === keyOf(ref))
    const pairs = known?.on ?? await api.guessJoin(profileId, from, ref)
    if (!known && pairs.length) setGuessed((g) => new Set(g).add(JSON.stringify([keyOf(from), keyOf(ref), pairs])))
    await join(left, ref, pairs.length ? pairs : [{ left: '', right: '' }])
  }

  // The text is written by the server side, a moment after the last change.
  useEffect(() => {
    if (!spec.tables.length) return setOut({ sql: '', notes: [], error: '' })
    let live = true
    const half = spec.tables.findIndex((t, i) => i > 0 && t.on.some((p) => !p.left || !p.right))
    if (half > 0) return setOut({ sql: '', notes: [], error: `Pilih dulu kolom yang menyambungkan ${names[half]}.` })
    const timer = setTimeout(() => {
      api.compose(profileId, spec).then((r) => { if (live) setOut({ ...r, error: '' }) }, (e) => { if (live) setOut((o) => ({ ...o, notes: [], error: errorText(e) })) })
    }, 120)
    return () => { live = false; clearTimeout(timer) }
    // eslint-disable-next-line react-hooks/exhaustive-deps -- names follow from spec
  }, [profileId, spec])

  const suggestions = useMemo(() => offers(spec, relations), [spec, relations])
  const patch = (i: number, p: Partial<Spec['tables'][number]>) => setSpec((s) => ({ ...s, tables: s.tables.map((t, k) => (k === i ? { ...t, ...p } : t)) }))
  const ready = !!out.sql && !out.error
  const leave = (f: () => void) => { openTool(null); f() }
  const offerText = (o: Offer) => [o.ref.database !== database && o.ref.database, o.ref.schema !== schema && o.ref.schema, o.ref.name].filter(Boolean).join('.')

  const card = (i: number) => {
    const s = st(i), t = spec.tables[i]!
    const keys = new Set(s?.key), links = new Set(s?.foreignKeys.flatMap((f) => f.columns))
    const order = s?.columns.map((c) => c.name) ?? []
    const mine = spec.picks.filter((p) => p.table === i)
    return (
      <section className="rounded-lg border border-line bg-panel" aria-label={names[i]}>
        <header className="flex items-center gap-2 h-9 px-3 border-b border-line">
          <svg viewBox="-38 -72 76 80" width={22} height={24} aria-hidden><Palm x={0} y={0} discs={i ? 2 : 3} size={0.82} /></svg>
          <h3 className="font-semibold truncate">{names[i]}</h3><span className="text-muted text-xs">{i ? '' : 'tabel pokok'}</span><span className="flex-1" />
          <button className="tool h-6 text-xs" disabled={!s} onClick={() => setSpec((x) => { const all = mine.length < order.length; const picks = [...x.picks.filter((p) => p.table !== i), ...(all ? order.map((column) => mine.find((p) => p.column === column) ?? { table: i, column, agg: '' as Agg }) : [])].sort((a, b) => a.table - b.table); const by = x.picks[x.sort]; return { ...x, picks, sort: by ? picks.indexOf(by) : -1 } })}>{mine.length < order.length ? 'Petik semua' : 'Lepas semua'}</button>
          <button className="tool h-6 px-1" aria-label={`Cabut ${names[i]}`} title={i ? 'Cabut tabel ini, dan yang menempel padanya' : 'Mulai dari awal'} onClick={() => { setSpec((x) => removeTable(x, i)); setHang(0) }}><X size={14} /></button>
        </header>
        <div className="p-1.5 grid gap-x-3 max-h-44 overflow-auto" style={{ gridTemplateColumns: 'repeat(auto-fill, minmax(210px, 1fr))' }}>
          {!s && <p className="p-1 text-muted">Memuat…</p>}
          {s?.columns.map((c) => {
            const p = mine.find((x) => x.column === c.name)
            return (
              <div key={c.name} className="flex items-center gap-1.5 h-7 px-1.5 rounded hover:bg-hover min-w-0">
                <label className="flex items-center gap-2 min-w-0 flex-1" title={`${c.name}, ${c.type}`}><input type="checkbox" checked={!!p} onChange={() => setSpec((x) => toggle(x, i, c.name, order))} /><span className="truncate">{c.name}</span>
                  {keys.has(c.name) ? <KeyRound size={11} className="text-accent shrink-0" aria-label="key" /> : links.has(c.name) ? <Link2 size={11} className="text-accent shrink-0" aria-label="nyambung ke tabel lain" /> : null}</label>
                {p && <select className={`h-6 max-w-28 rounded text-xs bg-transparent ${p.agg ? 'text-accent font-semibold' : 'text-muted'}`} aria-label={`Ringkasan ${names[i]}.${c.name}`} value={p.agg} onChange={(e) => setSpec((x) => ({ ...x, picks: x.picks.map((q) => (q.table === i && q.column === c.name ? { ...q, agg: e.target.value as Agg } : q)) }))}>
                  {aggsFor(c).map(([a, l]) => <option key={a} value={a}>{l}</option>)}</select>}
              </div>
            )
          })}
        </div>
        {t.on.length === 0 && i > 0 && <p className="p-2 text-danger">Belum tersambung</p>}
      </section>
    )
  }

  const joint = (i: number) => {
    const t = spec.tables[i]!, left = names[t.left]!, me = names[i]!
    const guess = guessed.has(JSON.stringify([keyOf(spec.tables[t.left]!.ref), keyOf(t.ref), t.on]))
    const sel = (k: number, side: 'left' | 'right') => (
      <select className="field w-36" aria-label={`Kolom ${side === 'left' ? left : me}`} aria-invalid={!t.on[k]![side]} value={t.on[k]![side]} onChange={(e) => patch(i, { on: t.on.map((p, n) => (n === k ? { ...p, [side]: e.target.value } : p)) })}>
        {!t.on[k]![side] && <option value="">Pilih kolom</option>}{st(side === 'left' ? t.left : i)?.columns.map((c) => <option key={c.name}>{c.name}</option>)}</select>)
    return (
      <div className="flex flex-col gap-1.5 pl-3 ml-5 py-2.5 border-l-4" style={{ borderColor: 'var(--fruit)' }}>
        <div className="flex items-center gap-2 flex-wrap" role="radiogroup" aria-label={`Sambungan ${me}`}><Fruits keep={t.keep} />
          <label className="flex items-center gap-1.5"><input type="radio" name={`keep-${i}`} checked={t.keep} onChange={() => patch(i, { keep: true })} />Semua {left}, walau tidak punya {me}</label>
          <label className="flex items-center gap-1.5"><input type="radio" name={`keep-${i}`} checked={!t.keep} onChange={() => patch(i, { keep: false })} />Cuma {left} yang punya {me}</label></div>
        {t.on.map((_, k) => <div key={k} className="flex items-center gap-1.5 text-muted flex-wrap">{k ? 'dan' : 'nyambung lewat'} <span>{left}.</span>{sel(k, 'left')} = <span>{me}.</span>{sel(k, 'right')}
          {k === 0 && guess && <span className="badge border-warn text-warn" title="Tabelnya tidak punya foreign key, jadi DBNyawit menebak dari nama kolomnya.">tebakan, cek dulu</span>}</div>)}
      </div>
    )
  }

  return (
    <Modal title="Rakit query" width={1240} onClose={() => openTool(null)} footer={<>
      <span className="mr-auto self-center text-muted">{spec.tables.length > 0 && <>Dijalankan di database <strong className="text-fg">{database}</strong>. Mau mulai dari database lain? Cabut dulu tabel pokoknya.</>}</span>
      <button className="btn" disabled={!ready} onClick={() => copy(out.sql, 'SQL')}>Salin SQL</button>
      <button className="btn" disabled={!ready} onClick={() => leave(() => void newSql({ profileId, database, text: out.sql, title: `Rakitan ${names[0]}` }))}>Taruh di editor</button>
      <button className="btn btn-primary" disabled={!ready} title="Jalankan di tab baru" onClick={() => leave(() => void runInNewTab(profileId, database, out.sql, `Rakitan ${names[0]}`).catch(showError))}>Panen hasilnya</button></>}>
      <div className="flex gap-4" style={{ height: '66vh' }}>
        <div className="flex-1 min-w-0 overflow-auto pr-1">
          {!spec.tables.length ? <First key={place} tables={database ? tables : []} onPick={(n) => void plant(n).catch(showError)}><PlaceSelect profileId={profileId} place={{ database, schema }} dbs={dbs} hasSchemas={hasSchemas} onChange={go} /></First> : <>
            {names.map((_, i) => <div key={i}>{i > 0 && joint(i)}{card(i)}</div>)}
            <div className="flex items-center gap-1.5 flex-wrap mt-3" role="group" aria-label="Tabel yang nyambung">
              <span className="text-muted">{suggestions.length ? 'Tabel yang nyambung:' : 'Tidak ada relasi lain.'}</span>
              {suggestions.slice(0, 12).map((o, k) => <button key={k} className="btn" title={`Tempelkan ke ${names[o.left]}`} onClick={() => void join(o.left, o.ref, o.on).catch(showError)}><Plus size={13} className="text-accent" />{offerText(o)}<span className="text-muted text-xs">{names[o.left]}.{o.on.map((p) => p.left).join(', ')}</span></button>)}
              {adding ? <span className="flex items-center gap-1.5 flex-wrap"><PlaceSelect profileId={profileId} place={other} dbs={dbs} hasSchemas={hasSchemas} onChange={setOther} /><select className="field w-44" autoFocus aria-label="Tabel lain" value="" disabled={!others} onChange={(e) => void addOther(e.target.value).catch(showError)}><option value="">{others ? 'Pilih tabel' : 'Memuat…'}</option>{others?.map((t) => <option key={t}>{t}</option>)}</select>
                {spec.tables.length > 1 && <>ditempel ke<select className="field w-36" aria-label="Ditempel ke" value={hang} onChange={(e) => setHang(Number(e.target.value))}>{names.map((n, i) => <option key={i} value={i}>{n}</option>)}</select></>}
                <button className="tool px-1" aria-label="Batal menambah" onClick={() => setAdding(false)}><X size={14} /></button></span>
                : <button className="tool" onClick={() => setAdding(true)}><Plus size={13} />Tabel lain…</button>}
            </div>
            <section className="mt-4 rounded-lg border border-line p-3 flex flex-col gap-1.5" aria-label="Saring dan urutkan">
              <h3 className="font-semibold">Saring dan urutkan</h3>
              {spec.filters.map((f, i) => {
                const c = st(f.table)?.columns.find((x) => x.name === f.column)
                const edit = (p: Partial<typeof f>) => setSpec((s) => ({ ...s, filters: s.filters.map((x, k) => (k === i ? { ...x, ...p } : x)) }))
                return (
                  <div key={i} className="flex items-center gap-1.5 flex-wrap"><span className="w-8 text-right text-muted">{i ? 'dan' : 'jika'}</span>
                    <select className="field w-48" aria-label="Kolom saringan" value={JSON.stringify([f.table, f.column])} onChange={(e) => { const [table, column] = JSON.parse(e.target.value) as [number, string]; edit({ table, column, op: 'eq' }) }}>
                      {names.map((_, k) => <optgroup key={k} label={names[k]}>{st(k)?.columns.map((x) => <option key={x.name} value={JSON.stringify([k, x.name])}>{names[k]}.{x.name}</option>)}</optgroup>)}</select>
                    <select className="field w-32" aria-label="Kondisi" value={f.op} onChange={(e) => edit({ op: e.target.value as FilterOp })}>{opsFor(c).map(([o, l]) => <option key={o} value={o}>{l}</option>)}</select>
                    {f.op !== 'null' && f.op !== 'notnull' && <input className="field w-40 font-mono" autoFocus={!f.value} aria-label="Nilai" placeholder={c?.kind === 'date' || c?.kind === 'datetime' ? '2026-12-31' : c?.type} value={f.value} onChange={(e) => edit({ value: e.target.value })} />}
                    {f.op === 'between' && <><span className="text-muted">dan</span><input className="field w-40 font-mono" aria-label="Nilai kedua" value={f.value2} onChange={(e) => edit({ value2: e.target.value })} /></>}
                    <button className="tool px-1" aria-label="Buang saringan" onClick={() => setSpec((s) => ({ ...s, filters: s.filters.filter((_, k) => k !== i) }))}><X size={14} /></button></div>
                )
              })}
              <div className="flex items-center gap-1.5 flex-wrap">
                <button className="tool" disabled={!st(0)} onClick={() => setSpec((s) => ({ ...s, filters: [...s.filters, { table: 0, column: st(0)!.columns[0]!.name, op: 'eq', value: '', value2: '' }] }))}><Plus size={13} />Tambah saringan</button>
                <span className="flex-1" /><span className="text-muted">Urut</span>
                <select className="field w-44" aria-label="Urutkan menurut" value={spec.sort} onChange={(e) => setSpec((s) => ({ ...s, sort: Number(e.target.value) }))}><option value={-1}>bebas</option>{spec.picks.map((p, i) => <option key={i} value={i}>{p.agg ? `${p.agg} ` : ''}{names[p.table]}.{p.column}</option>)}</select>
                {spec.sort >= 0 && <select className="field w-32" aria-label="Arah urutan" value={spec.desc ? 'd' : 'a'} onChange={(e) => setSpec((s) => ({ ...s, desc: e.target.value === 'd' }))}><option value="a">kecil ke besar</option><option value="d">besar ke kecil</option></select>}
                <span className="text-muted">Paling banyak</span><input className="field w-20 tabular-nums" type="number" min={0} aria-label="Batas baris" title="Kosongkan atau isi 0 kalau mau semua baris" value={spec.limit || ''} onChange={(e) => setSpec((s) => ({ ...s, limit: Math.max(0, Math.trunc(Number(e.target.value)) || 0) }))} /><span className="text-muted">baris</span></div>
            </section></>}
        </div>
        <aside className="w-[34%] max-w-[400px] shrink-0 flex flex-col gap-3 min-h-0">
          <pre aria-label="SQL rakitan" className={`flex-1 min-h-24 overflow-auto p-3 rounded-lg border border-line bg-bg font-mono text-xs leading-relaxed select-text whitespace-pre-wrap break-words ${out.error ? 'opacity-50' : ''}`}>
            {out.sql ? tokens(out.sql).map((t, i) => (t.kind ? <span key={i} style={{ color: `var(--syn-${t.kind})`, fontWeight: t.kind === 'kw' ? 600 : undefined }}>{t.text}</span> : t.text)) : <span className="text-muted">SQL-nya tumbuh di sini begitu kamu memilih tabel.</span>}</pre>
          {out.error && spec.tables.length > 0 && <p role="alert" className="text-danger select-text">{out.error}</p>}
          {out.notes.map((n) => <p key={n} role="note" className="flex gap-2 p-2.5 rounded-lg border border-warn"><AlertTriangle size={15} className="text-warn shrink-0 mt-0.5" aria-hidden />{n}</p>)}
          {spec.tables.length > 0 && <section className="max-h-56 overflow-auto shrink-0" aria-label="Artinya"><h3 className="font-semibold mb-1">Artinya</h3><ol className="list-decimal pl-5 text-muted flex flex-col gap-0.5">{story(spec).map((x) => <li key={x}>{x}</li>)}</ol></section>}
        </aside>
      </div>
    </Modal>
  )
}
