export type Taxon = {
  taxid: number
  name: string
  rank: string
  parent: number | null
  child_count: number
  depth: number
}
export type Identity = Pick<Taxon, 'taxid' | 'name' | 'rank'>
export type Entry = Identity & { requested: string }
export type NodeRecord = Omit<Taxon, 'depth'> & { level: number; omitted_children: number }
export type Branch = {
  root: number
  depth: number
  limit: number
  nodes: NodeRecord[]
  truncated: boolean
}
export type Session = {
  version: string
  taxid: number
  info: { source: string; imported_at: string; index_format: string; current_count: number }
}
export type Match = Pick<Taxon, 'name' | 'taxid' | 'rank'> & {
  matched_name: string
  match_type: string
  name_class: string
}
export type Name = { name: string; name_class: string; unique_name: string }
export type Reply<T> = {
  data: T
  snapshot: string
  schema_version: number
  page?: { next_offset: number | null; offset: number; returned: number }
  redirects?: { position: number; from: number; to: number }[]
  redirect?: { from: number; to: number }
}
export const snapshot = new URL(location.href).searchParams.get('snapshot') ?? ''
export const short = (n: { name: string }, max = 25) =>
  n.name.length > max ? n.name.slice(0, max - 1) + '…' : n.name
type Params = Record<string, string | number>
export const fields = 'taxid,name,rank,parent,depth,child_count,is_leaf'
export function command(op: string, args: Params) {
  const options: string[] = []
  const operands: string[] = []
  for (const [k, v] of Object.entries(args)) {
    switch (k) {
      case 'id':
      case 'to':
        operands.push(String(v))
        break
      case 'q':
        operands.push("'" + String(v).replaceAll("'", "'\\''") + "'")
        break
      case 'format':
        options.push('--newick')
        break
      case 'exact':
        options.push('--exact')
        break
      default:
        options.push(
          '--' + (k === 'class' ? 'name-class' : k),
          typeof v === 'string' ? "'" + v.replaceAll("'", "'\\''") + "'" : String(v),
        )
    }
  }
  if (['get', 'path', 'lineage', 'children'].includes(op)) options.push('--fields', fields)
  if (!args.format) options.push('--json')
  return ['taxogo', op, ...options, '--snapshot', snapshot, '--', ...operands].join(' ')
}

export async function read(op: string, args: Params = {}, signal?: AbortSignal) {
  if (!/^sha256:[a-f0-9]{64}$/.test(snapshot))
    throw Error('Open the pinned URL printed by taxogo serve.')
  const params = new URLSearchParams()
  for (const [key, value] of Object.entries(args)) params.set(key, String(value))
  let response: Response
  try {
    response = await fetch('/api/' + op + '?' + params, {
      headers: { 'X-Taxogo-Snapshot': snapshot },
      signal,
    })
  } catch (e) {
    if (signal?.aborted) throw e
    throw Error('Disconnected. Restart taxogo serve with the same snapshot and open its URL.')
  }
  if (!response.ok) {
    const body = await response.json().catch(() => null)
    throw Error(
      body?.error
        ? body.error.code + ' · ' + body.error.message
        : 'Request failed (' + response.status + ')',
    )
  }
  return response
}
export async function query<T>(
  op: string,
  args: Params = {},
  signal?: AbortSignal,
): Promise<Reply<T>> {
  const response = await read(op, args, signal)
  const body = await response.json()
  if (body.snapshot !== snapshot || body.schema_version !== 1)
    throw Error('Snapshot or contract changed. Reopen the pinned URL.')
  return body
}

export async function chain(op: 'path' | 'lineage', args: Params, signal: AbortSignal) {
  const nodes: Taxon[] = []
  let offset: number | null = 0
  do {
    const result: Reply<Taxon[]> = await query(op, { ...args, offset, limit: 1000 }, signal)
    nodes.push(...result.data)
    offset = result.page!.next_offset
  } while (offset !== null)
  return nodes
}
export function message(e: unknown) {
  return e instanceof Error ? e.message : String(e)
}
