import type { WorkTreeNode } from './api'
export function flattenWorkTree(nodes: WorkTreeNode[], collapsed = new Set<string>()) {
  const rows: { item: WorkTreeNode; depth: number }[] = []
  const stack = [...nodes].reverse().map((item) => ({ item, depth: 0 }))
  while (stack.length) {
    const row = stack.pop()!
    rows.push(row)
    if (!collapsed.has(row.item.id))
      for (const child of [...row.item.children].reverse()) stack.push({ item: child, depth: row.depth + 1 })
  }
  return rows
}
