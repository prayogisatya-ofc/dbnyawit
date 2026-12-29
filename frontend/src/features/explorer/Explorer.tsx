import { CONNECTION } from '../../app/words'
import { useVirtualizer } from '@tanstack/react-virtual'
import { ChevronDown, ChevronRight, Database, Eye, Folder, FunctionSquare, Layers, LoaderCircle, Plus, Search, Server, Star, Table2, TriangleAlert, Workflow, type LucideIcon } from 'lucide-react'
import { useCallback, useEffect, useMemo, useRef, useState, type KeyboardEvent } from 'react'
import { api, toError, type AppError, type DesignKind, type ObjectKind, type ObjectRef, type Profile } from '../../bindings/api'
import { connect, copy, deleteProfile, disconnect, duplicateProfile, generate, importInto, lockWrites, newSql, openMark, sameMark, toggleFavorite, unlockWrites, openTable } from '../../app/actions'
import { showMenu, type MenuEntry } from '../../components/Menu'
import { envLabel, set, useApp } from '../../stores/app'
import { openTool, showError } from '../../stores/ui'

interface Node {
  key: string; label: string; icon: LucideIcon; kind: 'group' | 'profile' | 'database' | 'schema' | 'folder' | 'object'
  profile?: Profile; database?: string; schema?: string; objects?: ObjectKind; ref?: ObjectRef; title?: string
}
interface Children { nodes?: Node[]; loading?: boolean; error?: AppError; stale?: boolean }
type Row = { node: Node; depth: number; leaf?: boolean; text?: undefined } | { text: string; tone: 'muted' | 'error'; depth: number; key: string; node?: undefined }

const FAV = 'group:*favourites'
const FOLDERS: [ObjectKind, string][] = [['table', 'Tabel'], ['view', 'View'], ['procedure', 'Procedure'], ['function', 'Function']]
const ICON: Record<ObjectKind, LucideIcon> = { table: Table2, view: Eye, procedure: Workflow, function: FunctionSquare }

const folders = (p: Profile, database: string, schema: string): Node[] =>
  FOLDERS.map(([k, label]) => ({ key: `${p.id}/${database}/${schema}/${k}`, label, icon: Folder, kind: 'folder', profile: p, database, schema, objects: k }))

async function fetchChildren(n: Node, refresh: boolean, schemas: boolean): Promise<Children> {
  const p = n.profile!
  if (n.kind === 'profile') {
    const l = await api.databases(p.id, refresh)
    return { nodes: l.items.map((d) => ({ key: `${p.id}/${d}`, label: d, icon: Database, kind: 'database', profile: p, database: d })), stale: l.stale, error: l.error ?? undefined }
  }
  if (n.kind === 'database' && schemas) {
    const l = await api.schemas(p.id, n.database!, refresh)
    return { nodes: l.items.map((s) => ({ key: `${p.id}/${n.database}/${s}`, label: s, icon: Layers, kind: 'schema', profile: p, database: n.database, schema: s })), stale: l.stale, error: l.error ?? undefined }
  }
  if (n.kind === 'folder') {
    const l = await api.objects(p.id, n.database!, n.schema!, n.objects!, refresh)
    return {
      nodes: l.items.map((o) => ({ key: `${n.key}/${o.name}`, label: o.name, icon: ICON[o.kind], kind: 'object', profile: p, title: o.comment || undefined, ref: { database: n.database!, schema: n.schema!, name: o.name, kind: o.kind } })),
      stale: l.stale, error: l.error ?? undefined,
    }
  }
  return { nodes: folders(p, n.database!, n.schema ?? '') }
}

const DOT = { connected: 'bg-ok', connecting: 'bg-warn', error: 'bg-danger', disconnected: 'bg-line' }

export function Explorer() {
  const profiles = useApp((s) => s.profiles)
  const conns = useApp((s) => s.conns)
  const favorites = useApp((s) => s.settings.favorites)
  const versions = useApp((s) => s.metadataVersion)
  const [open, setOpen] = useState<Record<string, boolean>>({})
  const [kids, setKids] = useState<Record<string, Children>>({})
  const [filter, setFilter] = useState('')
  const [cur, setCur] = useState('')
  const box = useRef<HTMLDivElement>(null)
  const kidsNow = useRef(kids)
  useEffect(() => { kidsNow.current = kids }, [kids])

  const load = useCallback(async (n: Node, refresh: boolean) => {
    setKids((k) => ({ ...k, [n.key]: { ...k[n.key], loading: true } }))
    try {
      const c = await fetchChildren(n, refresh, !!useApp.getState().conns[n.profile!.id]?.info?.capabilities.schemas)
      setKids((k) => ({ ...k, [n.key]: c }))
    } catch (e) {
      // Keep what was there: a failed refresh must not look like an empty database.
      setKids((k) => ({ ...k, [n.key]: { nodes: k[n.key]?.nodes, error: toError(e), stale: !!k[n.key]?.nodes } }))
    }
  }, [])

  const profileNodes = useMemo(() => profiles.map((p): Node => ({ key: p.id, label: p.name, icon: Server, kind: 'profile', profile: p, title: `${p.user}@${p.host}:${p.port}` })), [profiles])

  // Forget children of closed connections; reload open folders after DDL.
  const status = profiles.map((p) => conns[p.id]?.status ?? '').join()
  useEffect(() => {
    const dead = profiles.filter((p) => conns[p.id]?.status !== 'connected').map((p) => p.id)
    setKids((k) => Object.fromEntries(Object.entries(k).filter(([key]) => !dead.some((d) => key === d || key.startsWith(d + '/')))))
    // eslint-disable-next-line react-hooks/exhaustive-deps -- only when a status changes
  }, [status])
  const seen = useRef(versions)
  useEffect(() => {
    for (const p of profileNodes) {
      if (versions[p.key] === seen.current[p.key]) continue
      const walk = (n: Node) => { const k = kidsNow.current[n.key]; if (!k?.nodes) return; if (n.kind !== 'schema' && !(n.kind === 'database' && k.nodes[0]?.kind === 'folder')) void load(n, false); k.nodes.forEach(walk) }
      walk(p)
    }
    seen.current = versions
  }, [versions, profileNodes, load])

  const toggle = useCallback(async (n: Node, want?: boolean) => {
    const next = want ?? !open[n.key]
    if (next && n.kind === 'profile' && useApp.getState().conns[n.key]?.status !== 'connected' && !(await connect(n.key))) return
    setOpen((o) => ({ ...o, [n.key]: next }))
    if (next && n.kind !== 'group' && !kidsNow.current[n.key]?.nodes) void load(n, false)
  }, [open, load])

  const rows = useMemo(() => {
    const out: Row[] = []
    const q = filter.trim().toLowerCase()
    const hits = (n: Node): boolean => n.label.toLowerCase().includes(q) || !!kids[n.key]?.nodes?.some(hits)
    const add = (n: Node, depth: number, inHit = false) => {
      const own = !!q && n.label.toLowerCase().includes(q)
      if (q && !inHit && !hits(n)) return
      out.push({ node: n, depth, leaf: n.kind === 'object' })
      const c = kids[n.key]
      if (n.kind === 'object' || !(q ? c?.nodes : open[n.key])) return
      if (c?.error) out.push({ key: n.key + '!', text: (c.stale ? 'Ini data lama: ' : '') + c.error.message, tone: 'error', depth: depth + 1 })
      if (c?.loading && !c.nodes) out.push({ key: n.key + '…', text: 'Memuat…', tone: 'muted', depth: depth + 1 })
      if (c?.nodes?.length === 0 && !c.error) out.push({ key: n.key + '0', text: 'Kosong', tone: 'muted', depth: depth + 1 })
      c?.nodes?.forEach((x) => add(x, depth + 1, inHit || (own && n.kind !== 'profile')))
    }
    const marks = favorites.flatMap((m, i): Node[] => {
      const p = profiles.find((x) => x.id === m.profileId)
      return p && m.ref.name.toLowerCase().includes(q) ? [{ key: `${FAV}/${i}`, label: m.ref.name, icon: ICON[m.ref.kind], kind: 'object', profile: p, ref: m.ref, title: `${p.name}: ${[m.ref.database, m.ref.schema, m.ref.name].filter(Boolean).join('.')}` }] : []
    })
    if (marks.length) {
      out.push({ node: { key: FAV, label: 'Favorit', icon: Star, kind: 'group' }, depth: 0 })
      if (open[FAV] !== false) marks.forEach((node) => out.push({ node, depth: 1, leaf: true }))
    }
    const groups = [...new Set(profiles.map((p) => p.group))].sort()
    for (const g of groups) {
      const mine = profileNodes.filter((n) => n.profile!.group === g)
      if (!g) { mine.forEach((n) => add(n, 0)); continue }
      const key = `group:${g}`
      if (q && !mine.some(hits)) continue
      out.push({ node: { key, label: g, icon: Folder, kind: 'group' }, depth: 0 })
      if (open[key] !== false) mine.forEach((n) => add(n, 1))
    }
    return out
  }, [profiles, profileNodes, kids, open, filter, favorites])

  const virt = useVirtualizer({ count: rows.length, getScrollElement: () => box.current, estimateSize: () => 24, overscan: 15 })

  const activate = (n: Node) => {
    if (n.ref && n.key.startsWith(FAV)) void openMark({ profileId: n.profile!.id, ref: n.ref })
    else if (n.ref) openTable(n.profile!.id, n.ref, n.ref.kind === 'table' || n.ref.kind === 'view' ? 'data' : 'ddl')
    else void toggle(n, n.kind === 'group' ? open[n.key] === false : undefined)
  }

  const menuFor = (n: Node): MenuEntry[] => {
    const p = n.profile
    if (!p) return []
    const c = conns[p.id], live = c?.status === 'connected'
    const design = (kind: DesignKind, ref?: Partial<ObjectRef>) => () => set({ designing: { profileId: p.id, kind, ref: { database: n.database ?? '', schema: n.schema ?? '', name: '', kind: 'table', ...ref } } })
    if (n.ref) {
      const ref = n.ref, data = ref.kind === 'table' || ref.kind === 'view'
      return [
        ...(data ? [{ label: 'Buka data', run: () => openTable(p.id, ref) }, { label: 'Struktur', run: () => openTable(p.id, ref, 'structure') }] : []),
        { label: 'Lihat definisi', run: () => openTable(p.id, ref, 'ddl') },
        ...(data ? [{ label: 'Buatkan SELECT', run: () => generate(p.id, ref, 'select') }] : []),
        ...(ref.kind === 'table' ? [{ label: 'Rakit query dari sini…', run: () => openTool({ kind: 'compose', profileId: p.id, database: ref.database, schema: ref.schema, table: ref.name }) }] : []),
        ...(ref.kind === 'table' ? (['insert', 'update', 'delete'] as const).map((v) => ({ label: `Buatkan ${v.toUpperCase()}`, run: () => generate(p.id, ref, v) })) : []),
        null, { label: favorites.some((m) => sameMark(m, { profileId: p.id, ref })) ? 'Hapus dari favorit' : 'Jadikan favorit', run: () => toggleFavorite({ profileId: p.id, ref }) },
        { label: 'Salin nama', run: () => copy(ref.name, 'Nama') },
        ...(ref.kind === 'table' ? [null, { label: 'Import data…', run: () => importInto(p.id, ref) }, { label: 'Ganti nama tabel…', run: design('rename-table', ref) }, { label: 'Kosongkan tabel…', danger: true, run: design('truncate-table', ref) }, { label: 'Hapus tabel…', danger: true, run: design('drop-table', ref) }] : []),
      ]
    }
    const refresh = { label: 'Refresh', hint: 'F5', disabled: !live, why: 'Belum tersambung', run: () => void load(n, true).then(() => setOpen((o) => ({ ...o, [n.key]: true }))) }
    if (n.kind !== 'profile') return [
      ...(n.kind === 'database' ? [{ label: 'Tab SQL baru di sini', run: () => void newSql({ profileId: p.id, database: n.database }) }] : []), refresh,
      ...(n.kind === 'database' || n.kind === 'schema' ? [null, { label: 'Salin nama', run: () => copy(n.label, 'Nama') }] : []),
      ...(n.kind === 'schema' || (n.kind === 'database' && !c?.info?.capabilities.schemas) ? [{ label: 'Rakit query…', run: () => openTool({ kind: 'compose', profileId: p.id, database: n.database!, schema: n.schema ?? '' }) }, { label: 'Diagram…', run: () => openTool({ kind: 'diagram', profileId: p.id, database: n.database!, schema: n.schema ?? '' }) }] : []),
      ...(n.objects === 'table' ? [{ label: 'Tabel baru…', run: design('create-table') }] : []),
      ...(n.kind === 'database' && c?.info?.capabilities.schemas ? [{ label: 'Schema baru…', run: design('create-schema') }] : []),
      ...(n.kind === 'database' || n.kind === 'schema' ? [{ label: `Hapus ${n.kind}…`, danger: true, run: () => set({ designing: { profileId: p.id, kind: n.kind === 'database' ? 'drop-database' : 'drop-schema', name: n.label, ref: { database: n.database!, schema: '', name: '', kind: 'table' } } }) }] : []),
    ]
    return [
      live ? { label: 'Putuskan', run: () => void disconnect(p.id).catch(showError) } : { label: 'Sambungkan', disabled: c?.status === 'connecting', run: () => void toggle(n, true) },
      ...(live ? [{ label: 'Sambungkan ulang', run: () => void disconnect(p.id).then((ok) => (ok ? toggle(n, true) : undefined)).catch(showError) }] : []),
      { label: 'Tab SQL baru', run: () => void newSql({ profileId: p.id, database: c?.info?.database ?? p.database }) }, { label: 'Database baru…', disabled: !live, why: 'Belum tersambung', run: design('create-database') }, { label: 'Sesi server…', disabled: !live, why: 'Belum tersambung', run: () => openTool({ kind: 'sessions', profileId: p.id }) }, refresh,
      ...(live && p.readOnly ? [null, c.readOnly ? { label: 'Buka kunci…', danger: true, run: () => void unlockWrites(p.id) } : { label: 'Kunci lagi', run: () => lockWrites(p.id) }] : []),
      null, { label: 'Ubah…', run: () => set({ editing: p }) }, { label: 'Gandakan', run: () => duplicateProfile(p.id) }, { label: 'Hapus…', danger: true, run: () => deleteProfile(p) },
    ]
  }

  const onKey = (e: KeyboardEvent) => {
    const i = rows.findIndex((r) => r.node?.key === cur)
    const go = (from: number, d: number) => { let k = from; while (rows[k] && !rows[k]!.node) k += d; const n = rows[k]?.node; if (n) { setCur(n.key); virt.scrollToIndex(k) } }
    const r = rows[i], n = r?.node
    if (e.key === 'ArrowDown') go(i + 1, 1)
    else if (e.key === 'ArrowUp') go(Math.max(0, i - 1), -1)
    else if (e.key === 'Home') go(0, 1)
    else if (e.key === 'End') go(rows.length - 1, -1)
    else if (!n) return
    else if (e.key === 'Enter') activate(n)
    else if (e.key === 'ArrowRight' && !r.leaf) void toggle(n, true)
    else if (e.key === 'ArrowLeft') {
      if (open[n.key] && !r.leaf) void toggle(n, false)
      else { let k = i - 1; while (k >= 0 && rows[k]!.depth >= r.depth) k--; go(k, -1) }
    } else if (e.key === 'F5' && n.kind !== 'group' && !n.key.startsWith(FAV)) void load(n.kind === 'object' ? { ...n, key: n.key.slice(0, n.key.lastIndexOf('/')), kind: 'folder', database: n.ref!.database, schema: n.ref!.schema, objects: n.ref!.kind } : n, true)
    else if ((e.key === 'F10' && e.shiftKey) || e.key === 'ContextMenu') { const b = box.current!.getBoundingClientRect(); showMenu(b.left + 40, b.top + (virt.getVirtualItems().find((v) => v.index === i)?.start ?? 0) - box.current!.scrollTop + 24, menuFor(n)) }
    else return
    e.preventDefault()
    e.stopPropagation()
  }

  return (
    <nav className="flex flex-col h-full bg-panel" aria-label="Penjelajah database">
      <div className="flex items-center gap-1 h-10 px-2 border-b border-line shrink-0">
        <div className="relative flex-1"><Search size={13} className="absolute left-2 top-[7px] text-muted" aria-hidden />
          <input className="field pl-7" aria-label="Cari objek yang sudah dimuat" placeholder="Cari objek yang sudah dimuat" value={filter} onChange={(e) => setFilter(e.target.value)} onKeyDown={(e) => e.key === 'Escape' && setFilter('')} /></div>
        <button className="tool px-1.5" title="Koneksi baru" aria-label="Koneksi baru" onClick={() => set({ editing: {} })}><Plus size={16} /></button>
      </div>
      <div ref={box} role="tree" tabIndex={0} aria-label="Koneksi" className="flex-1 overflow-auto min-h-0 outline-none" onKeyDown={onKey}>
        {profiles.length === 0 && <div className="p-4 text-muted"><p>Belum ada koneksi.</p><button className="btn mt-3 text-fg" onClick={() => set({ editing: {} })}><Plus size={14} />Koneksi baru</button></div>}
        <div className="relative" style={{ height: virt.getTotalSize() }}>
          {virt.getVirtualItems().map((v) => {
            const r = rows[v.index]!, pad = 6 + r.depth * 14
            if (!r.node) return <div key={r.key} className={`absolute inset-x-0 h-6 leading-6 truncate pr-2 ${r.tone === 'error' ? 'text-danger' : 'text-muted'}`} style={{ top: v.start, paddingLeft: pad + 18 }} title={r.text}>{r.text}</div>
            const n = r.node, c = n.kind === 'profile' ? conns[n.key] : undefined, isOpen = n.kind === 'group' ? open[n.key] !== false : !!open[n.key]
            const Icon = n.icon
            return (
              <div key={n.key} role="treeitem" aria-level={r.depth + 1} aria-expanded={r.leaf ? undefined : isOpen} aria-selected={cur === n.key} title={n.title}
                className={`absolute inset-x-0 h-6 flex items-center gap-1 pr-2 ${cur === n.key ? 'bg-selected' : 'hover:bg-hover'}`} style={{ top: v.start, paddingLeft: pad }}
                onClick={() => setCur(n.key)} onDoubleClick={() => activate(n)}
                onContextMenu={(e) => { e.preventDefault(); setCur(n.key); const m = menuFor(n); if (m.length) showMenu(e.clientX, e.clientY, m) }}>
                {r.leaf ? <span className="w-4 shrink-0" /> : (
                  <button className="w-4 h-6 grid place-items-center shrink-0 text-muted" tabIndex={-1} aria-label={isOpen ? 'Lipat' : 'Buka'} onDoubleClick={(e) => e.stopPropagation()} onClick={() => void toggle(n, !isOpen)}>
                    {kids[n.key]?.loading || c?.status === 'connecting' ? <LoaderCircle size={12} className="animate-spin" /> : isOpen ? <ChevronDown size={13} /> : <ChevronRight size={13} />}</button>)}
                <Icon size={14} className="shrink-0 text-muted" style={n.profile?.color && n.kind === 'profile' ? { color: n.profile.color } : undefined} aria-hidden />
                <span className="truncate">{n.label}</span>
                {n.kind === 'profile' && <><span className="flex-1" />
                  {n.profile!.environment === 'production' && <span className="badge h-4 border-danger text-danger" style={{ fontSize: 10 }}>{envLabel(n.profile!)}</span>}
                  {c?.status === 'error' && <TriangleAlert size={12} className="text-danger shrink-0" aria-label={c.error?.message} />}
                  <span className={`w-2 h-2 rounded-full shrink-0 ${DOT[c?.status ?? 'disconnected']}`} role="img" aria-label={CONNECTION[c?.status ?? 'disconnected']} title={CONNECTION[c?.status ?? 'disconnected']} /></>}
              </div>
            )
          })}
        </div>
      </div>
    </nav>
  )
}
