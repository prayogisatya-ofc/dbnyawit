import type { Column, FilterOp } from '../../bindings/api'

export const OPS: [FilterOp, string][] = [['eq', 'sama dengan'], ['ne', 'tidak sama dengan'], ['contains', 'berisi'], ['lt', '<'], ['le', '≤'], ['gt', '>'], ['ge', '≥'], ['between', 'di antara'], ['null', 'NULL'], ['notnull', 'bukan NULL']]
export const opsFor = (c?: Column) => OPS.filter(([o]) => o !== 'contains' || c?.kind !== 'binary')
