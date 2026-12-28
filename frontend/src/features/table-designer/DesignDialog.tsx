import { ArrowDown, ArrowUp, Plus, X } from 'lucide-react'
import { useEffect, useState, type ReactNode } from 'react'
import { api, toError, type DesignColumn, type DesignKind, type DesignOp } from '../../bindings/api'
import { copy, newSql, runInNewTab } from '../../app/actions'
import { Modal } from '../../components/Overlay'
import { set, useApp, type Design } from '../../stores/app'

const TITLE: Record<DesignKind, string> = {
  'create-table': 'New table', 'rename-table': 'Rename table', 'drop-table': 'Drop table', 'truncate-table': 'Empty table', 'add-column': 'Add column', 'change-column': 'Change column',
  'rename-column': 'Rename column', 'drop-column': 'Drop column', 'add-index': 'Add index', 'drop-index': 'Drop index', 'add-primary-key': 'Add primary key', 'add-foreign-key': 'Add foreign key',
  'drop-foreign-key': 'Drop foreign key', 'add-check': 'Add check', 'create-database': 'New database', 'drop-database': 'Drop database', 'create-schema': 'New schema', 'drop-schema': 'Drop schema',
}
const LOSS: Partial<Record<DesignKind, string>> = {
  'drop-table': 'The table and all its rows are deleted.', 'truncate-table': 'All rows are deleted.', 'drop-column': 'The column and its values are deleted.', 'drop-database': 'The database and everything in it is deleted.',
  'drop-schema': 'The schema is deleted. The server refuses this while it still contains objects.', 'drop-index': 'Queries that use the index can become slower, and a unique index stops being enforced.', 'drop-foreign-key': 'The server stops checking this reference.',
  'change-column': 'Values that do not fit the new type can be lost or make the change fail.',
}
const TYPES = {
  mysql: ['int', 'bigint', 'tinyint(1)', 'decimal(18,2)', 'double', 'varchar(255)', 'char(36)', 'text', 'longtext', 'date', 'datetime', 'datetime(6)', 'timestamp', 'time', 'json', 'varbinary(255)', 'longblob', "enum('a','b')"],
  sqlserver: ['int', 'bigint', 'bit', 'decimal(18,2)', 'float', 'money', 'nvarchar(255)', 'nvarchar(max)', 'varchar(255)', 'nchar(10)', 'date', 'datetime2(7)', 'datetimeoffset(7)', 'time(7)', 'uniqueidentifier', 'varbinary(255)', 'varbinary(max)', 'xml'],
}
const blank = (name = '', x: Partial<DesignColumn> = {}): DesignColumn => ({ name, type: '', nullable: true, default: '', auto: false, key: false, ...x })

const Row = ({ label, children }: { label: string; children: ReactNode }) => <label className="flex flex-col gap-1 flex-1 min-w-0"><span className="label">{label}</span>{children}</label>

function Picker({ all, value, onChange, label }: { all: string[]; value: string[]; onChange: (v: string[]) => void; label: string }) {
  return (
    <fieldset className="flex-1 min-w-0"><legend className="label mb-1">{label}</legend>
      <div className="max-h-40 overflow-auto border border-line rounded p-1.5 flex flex-col gap-1">
        {all.length === 0 && <span className="text-muted">None</span>}
        {all.map((c) => { const i = value.indexOf(c); return (
          <label key={c} className="flex items-center gap-2"><input type="checkbox" checked={i >= 0} onChange={() => onChange(i >= 0 ? value.filter((x) => x !== c) : [...value, c])} />
            <span className="truncate flex-1">{c}</span>{i >= 0 && value.length > 1 && <span className="text-muted text-xs">{i + 1}</span>}</label>) })}
      </div></fieldset>
  )
}

export function DesignDialog({ d }: { d: Design }) {
  const { profileId, ref, kind } = d
  const profile = useApp((s) => s.profiles.find((p) => p.id === profileId))
  const info = useApp((s) => s.conns[profileId]?.info)
  const ms = profile?.engine === 'sqlserver'
  const [tableName, setTableName] = useState(ref.name)
  const [op, setOp] = useState<DesignOp>(() => {
    const c = d.column
    const columns = kind === 'create-table' ? [blank('id', { type: 'bigint', nullable: false, auto: true, key: true }), blank()]
      : kind === 'add-column' ? [blank()] : c ? [blank(c.name, { type: c.type, nullable: c.nullable, default: c.default ?? '', auto: c.identity })] : []
    return { kind, name: d.name ?? '', newName: kind.startsWith('rename') ? (d.name ?? ref.name) : '', columns, keys: [], unique: false, refSchema: ref.schema || ref.database, refTable: '', refColumns: [], onDelete: '', onUpdate: '', expression: '' }
  })
  const [out, setOut] = useState<{ sql: string[]; error: string }>({ sql: [], error: '' })
  const [tables, setTables] = useState<string[]>([])
  const [refCols, setRefCols] = useState<string[]>([])
  const edit = (x: Partial<DesignOp>) => setOp((o) => ({ ...o, ...x }))
  const col = (i: number, x: Partial<DesignColumn>) => edit({ columns: op.columns.map((c, k) => (k === i ? { ...c, ...x } : c)) })
  const close = () => set({ designing: null })

  const fk = kind === 'add-foreign-key'
  const { refSchema, refTable } = op
  useEffect(() => {
    if (!fk) return
    let on = true
    api.objects(profileId, ref.database, ms ? refSchema : '', 'table', false).then((l) => on && setTables(l.items.map((o) => o.name)), () => on && setTables([]))
    return () => { on = false }
  }, [fk, profileId, ref.database, refSchema, ms])
  useEffect(() => {
    if (!fk || !refTable) return setRefCols([])
    let on = true
    api.structure(profileId, { database: ref.database, schema: ms ? refSchema : '', name: refTable, kind: 'table' }, false).then((s) => on && setRefCols(s.columns.map((c) => c.name)), () => on && setRefCols([]))
    return () => { on = false }
  }, [fk, profileId, ref.database, refSchema, refTable, ms])

  useEffect(() => {
    let on = true
    const t = setTimeout(() => {
      const target = kind === 'create-table' ? { ...ref, name: tableName } : ref
      const sent = kind === 'create-table' ? { ...op, columns: op.columns.filter((c) => c.name || c.type) } : op
      api.generateDdl(profileId, target, sent).then((sql) => on && setOut({ sql, error: '' }), (e) => on && setOut({ sql: [], error: toError(e).message }))
    }, 150)
    return () => { on = false; clearTimeout(t) }
  }, [profileId, ref, kind, op, tableName])

  const text = out.sql.length ? out.sql.join(';\n') + ';\n' : ''
  // A database cannot be dropped or created from inside itself.
  const database = kind.endsWith('-database') ? (ms ? 'master' : (info?.database !== op.name && info?.database) || '') : ref.database
  const title = TITLE[kind]
  const cols = d.columns?.map((c) => c.name) ?? []
  const inTable = kind === 'create-table'
  const what = [ref.database, ref.schema, ref.name].filter(Boolean).join('.')
  return (
    <Modal title={title} onClose={close} width={inTable ? 860 : 620} footer={<>
      <button className="btn mr-auto" disabled={!text} onClick={() => copy(text, 'SQL')}>Copy SQL</button>
      <button className="btn" onClick={close}>Cancel</button>
      <button className="btn" disabled={!text} onClick={() => { close(); newSql({ profileId, database, text, title }) }}>Open in editor</button>
      <button className={`btn ${LOSS[kind] ? 'btn-danger' : 'btn-primary'}`} disabled={!text} onClick={() => { close(); void runInNewTab(profileId, database, text, title) }}>Run</button>
    </>}>
      <div className="flex flex-col gap-3">
        {what && <p className="text-muted select-text">{what}{d.name && !kind.endsWith('-database') && !kind.endsWith('-schema') && `, ${d.name}`}</p>}
        {LOSS[kind] && <p className="text-danger">{LOSS[kind]}</p>}
        {inTable && <Row label="Table name"><input className="field" data-autofocus value={tableName} onChange={(e) => setTableName(e.target.value)} /></Row>}
        {(kind === 'create-database' || kind === 'create-schema' || (kind.startsWith('add-') && kind !== 'add-column')) && <Row label="Name"><input className="field" data-autofocus value={op.name} onChange={(e) => edit({ name: e.target.value })} /></Row>}
        {kind.startsWith('rename') && <Row label="New name"><input className="field" data-autofocus value={op.newName} onChange={(e) => edit({ newName: e.target.value })} /></Row>}
        {op.columns.length > 0 && <>
          <datalist id="column-types">{(ms ? TYPES.sqlserver : TYPES.mysql).map((t) => <option key={t} value={t} />)}</datalist>
          <table aria-label="Columns"><thead><tr className="text-left label"><th className="font-normal">Name</th><th className="font-normal">Type</th><th className="font-normal px-1.5">NULL</th>{inTable && <><th className="font-normal px-1.5">Key</th></>}{kind !== 'change-column' && <th className="font-normal px-1.5" title={ms ? 'IDENTITY' : 'AUTO_INCREMENT'}>Auto</th>}<th className="font-normal">Default (SQL)</th>{inTable && <th aria-label="Order" />}</tr></thead>
            <tbody>{op.columns.map((c, i) => (
              <tr key={i}>
                <td className="pr-1.5 py-0.5"><input className="field" aria-label={`Column ${i + 1} name`} value={c.name} readOnly={kind === 'change-column'} data-autofocus={kind === 'add-column' || undefined} onChange={(e) => col(i, { name: e.target.value })} /></td>
                <td className="pr-1.5 py-0.5"><input className="field font-mono" list="column-types" aria-label={`Column ${i + 1} type`} value={c.type} data-autofocus={kind === 'change-column' || undefined} onChange={(e) => col(i, { type: e.target.value })} /></td>
                <td className="px-1.5"><input type="checkbox" aria-label={`Column ${i + 1} allows NULL`} checked={c.nullable && !c.key} disabled={c.key} onChange={(e) => col(i, { nullable: e.target.checked })} /></td>
                {inTable && <td className="px-1.5"><input type="checkbox" aria-label={`Column ${i + 1} in primary key`} checked={c.key} onChange={(e) => col(i, { key: e.target.checked })} /></td>}
                {kind !== 'change-column' && <td className="px-1.5"><input type="checkbox" aria-label={`Column ${i + 1} automatic number`} checked={c.auto} onChange={(e) => col(i, { auto: e.target.checked, default: '' })} /></td>}
                <td className="py-0.5"><input className="field font-mono" aria-label={`Column ${i + 1} default`} disabled={c.auto} value={c.default} onChange={(e) => col(i, { default: e.target.value })} /></td>
                {inTable && <td className="whitespace-nowrap pl-1.5">
                  {([[-1, 'up'], [1, 'down']] as const).map(([k, l]) => <button key={l} className="tool px-1 h-6" aria-label={`Move column ${i + 1} ${l}`} disabled={!op.columns[i + k]} onClick={() => { const n = [...op.columns]; [n[i], n[i + k]] = [n[i + k]!, n[i]!]; edit({ columns: n }) }}>{k < 0 ? <ArrowUp size={13} /> : <ArrowDown size={13} />}</button>)}
                  <button className="tool px-1 h-6" aria-label={`Remove column ${i + 1}`} onClick={() => edit({ columns: op.columns.filter((_, k) => k !== i) })}><X size={13} /></button></td>}
              </tr>))}</tbody></table></>}
        {inTable && <button className="tool self-start" onClick={() => edit({ columns: [...op.columns, blank()] })}><Plus size={14} />Add column</button>}
        {kind === 'add-column' && <p className="text-muted">Generated columns and other special options need SQL: open the statement in the editor and extend it.</p>}
        {(kind === 'add-index' || kind === 'add-primary-key') && <Picker label="Columns, in the order you choose them" all={cols} value={op.keys} onChange={(keys) => edit({ keys })} />}
        {kind === 'add-index' && <label className="flex items-center gap-2"><input type="checkbox" checked={op.unique} onChange={(e) => edit({ unique: e.target.checked })} />Unique</label>}
        {kind === 'add-check' && <Row label="Condition (SQL)"><input className="field font-mono" placeholder="price >= 0" value={op.expression} onChange={(e) => edit({ expression: e.target.value })} /></Row>}
        {fk && <>
          <div className="flex gap-3">{ms && <Row label="Referenced schema"><input className="field" value={op.refSchema} onChange={(e) => edit({ refSchema: e.target.value, refTable: '', refColumns: [] })} /></Row>}
            <Row label="Referenced table"><select className="field" value={op.refTable} onChange={(e) => edit({ refTable: e.target.value, refColumns: [] })}><option value="" />{tables.map((t) => <option key={t}>{t}</option>)}</select></Row></div>
          <div className="flex gap-3"><Picker label="Columns" all={cols} value={op.keys} onChange={(keys) => edit({ keys })} /><Picker label="Referenced columns" all={refCols} value={op.refColumns} onChange={(refColumns) => edit({ refColumns })} /></div>
          <div className="flex gap-3">{([['On delete', 'onDelete'], ['On update', 'onUpdate']] as const).map(([l, k]) => <Row key={k} label={l}><select className="field" value={op[k]} onChange={(e) => edit({ [k]: e.target.value })}>{['', 'NO ACTION', ...(ms ? [] : ['RESTRICT']), 'CASCADE', 'SET NULL', ...(ms ? ['SET DEFAULT'] : [])].map((x) => <option key={x} value={x}>{x || 'Server default'}</option>)}</select></Row>)}</div>
        </>}
        <div><div className="label mb-1">SQL</div>
          <pre aria-label="Generated SQL" className={`min-h-16 max-h-60 overflow-auto p-2 bg-bg border border-line rounded font-mono text-xs select-text whitespace-pre-wrap break-words ${out.error ? 'text-muted' : ''}`}>{out.error || text}</pre>
          {out.sql.length > 1 && <p className="text-muted mt-1">These statements run one after another. If one fails, the ones before it stay in effect.</p>}</div>
      </div>
    </Modal>
  )
}
