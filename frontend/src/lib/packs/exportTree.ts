// Дерево файлів для експорту й копіювання збірки.
import type { ExportTreeNodeData } from './ExportTreeNode.svelte'

export function collectPaths(n: ExportTreeNodeData): string[] {
  const out: string[] = []
  const walk = (node: ExportTreeNodeData) => {
    out.push(node.path)
    for (const c of node.children) walk(c)
  }
  walk(n)
  return out
}
