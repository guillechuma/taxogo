import branch from './branch.json'
import { stratify } from 'd3-hierarchy'

export const snapshot = branch.snapshot
export const tree = stratify<(typeof branch.data.nodes)[number]>()
  .id((n) => String(n.taxid))
  .parentId((n) => n.parent?.toString())(branch.data.nodes)
export type Taxon = typeof tree
export const taxa = tree.descendants()
export const byID = (id: number) => taxa.find((n) => n.data.taxid === id)!
export const short = (n: Taxon, max = 26) =>
  n.data.name.length > max ? n.data.name.slice(0, max - 1) + '…' : n.data.name
