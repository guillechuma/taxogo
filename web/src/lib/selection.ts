import { query, snapshot, type Entry, type Identity } from './taxa'

export type ConnectionNode = Identity & {
  parent: number | null
  selected: boolean
  collapsed_taxids?: number[]
}
export type Connection = { nodes: ConnectionNode[]; root: number }
export type Prepared = Awaited<ReturnType<typeof resolveSelection>>

export function selectionHash(entries: Entry[], simple: boolean) {
  if (!entries.length) return ''
  return '#selection=' + entries.map((n) => n.requested).join(',') + (simple ? '' : '&full=1')
}

export function launchCommand(entries: Entry[], simple: boolean) {
  return [
    'taxogo',
    'serve',
    '--selection',
    ...entries.map((n) => n.requested),
    ...(simple ? [] : ['--full']),
    '--snapshot',
    snapshot,
  ].join(' ')
}

export function restoreSelection(hash: string, signal: AbortSignal) {
  if (!hash) return
  const params = new URLSearchParams(hash.slice(1))
  if (
    params.getAll('selection').length !== 1 ||
    params.getAll('full').length > 1 ||
    (params.has('full') && params.get('full') !== '1') ||
    [...params.keys()].some((k) => k !== 'selection' && k !== 'full')
  )
    throw Error('Invalid selection link. Open the URL printed by taxogo serve.')
  return resolveSelection(params.get('selection')!.split(','), !params.has('full'), signal)
}

// Resolve link and paste inputs through the same pinned query. Retain the
// first spelling of each TaxID and reuse the validated tree for the first draw.
export async function resolveSelection(values: string[], simple: boolean, signal: AbortSignal) {
  if (values.length > 1000) throw Error('Use at most 1,000 TaxIDs.')
  const bad = values.findIndex((v) => !/^[1-9]\d*$/.test(v) || !Number.isSafeInteger(Number(v)))
  if (bad !== -1) throw Error('Check TaxID at input ' + (bad + 1) + '.')
  const response = await query<Connection>(
    'subtree',
    { ids: values.join(','), ...(simple ? { simplify: 'true' } : {}) },
    signal,
  )
  const redirects = new Map(response.redirects?.map((r) => [r.position, r.to]))
  const nodes = new Map(response.data.nodes.map((n) => [n.taxid, n]))
  const items = new Map<number, Entry>()
  values.forEach((requested, i) => {
    const id = redirects.get(i + 1) ?? Number(requested)
    const n = nodes.get(id)!
    if (!items.has(id)) items.set(id, { taxid: id, requested, name: n.name, rank: n.rank })
  })
  return {
    entries: [...items.values()],
    duplicates: values.length - items.size,
    simple,
    tree: response.data,
  }
}
