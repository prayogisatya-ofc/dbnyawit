import type { InfoTable as T } from '../../bindings/api'
import { cellText } from '../results/cells'

export function InfoTable({ t, label }: { t: T; label: string }) {
  return (
    <div className="overflow-auto border border-line rounded" style={{ maxHeight: '60vh' }}>
      <table aria-label={label} className="font-mono text-xs select-text"><thead><tr>{t.columns.map((c, i) => <th key={i} className="text-left px-2 py-1 border-b border-r border-line bg-bg whitespace-nowrap sticky top-0">{c.name}</th>)}</tr></thead>
        <tbody>{t.rows.map((r, i) => <tr key={i}>{r.map((c, k) => <td key={k} title={cellText(c).length > 60 ? cellText(c) : undefined} className="px-2 py-0.5 border-b border-r border-line whitespace-pre max-w-[34rem] truncate">{c === null ? '' : cellText(c)}</td>)}</tr>)}</tbody></table>
    </div>
  )
}
