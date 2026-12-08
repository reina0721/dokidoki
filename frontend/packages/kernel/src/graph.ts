export interface GraphNode {
  readonly id: string
  readonly dependencies: readonly string[]
}

export interface TopoSortResult {
  readonly order: readonly string[]
  readonly cycle: readonly string[] | null
}

/**
 * Deterministic Kahn topological sort with lexicographical tie-breaking
 * and DFS cycle reconstruction for actionable startup diagnostics.
 */
export function topoSortDeterministic(nodes: readonly GraphNode[]): TopoSortResult {
  const nodeIds = [...new Set(nodes.map(n => n.id))].sort()
  const nodeSet = new Set(nodeIds)
  const inDegree = new Map<string, number>()
  const dependents = new Map<string, string[]>()
  const depsByNode = new Map<string, string[]>()

  for (const id of nodeIds) {
    inDegree.set(id, 0)
    dependents.set(id, [])
    depsByNode.set(id, [])
  }

  for (const node of nodes) {
    const uniqueDeps = [...new Set(node.dependencies)].filter(dep => nodeSet.has(dep)).sort()
    depsByNode.set(node.id, uniqueDeps)
    for (const dep of uniqueDeps) {
      inDegree.set(node.id, (inDegree.get(node.id) ?? 0) + 1)
      dependents.get(dep)?.push(node.id)
    }
  }

  for (const list of dependents.values()) {
    list.sort()
  }

  const ready: string[] = []
  for (const id of nodeIds) {
    if ((inDegree.get(id) ?? 0) === 0) {
      ready.push(id)
    }
  }
  ready.sort()

  const order: string[] = []
  while (ready.length > 0) {
    const current = ready.shift()!
    order.push(current)
    for (const next of dependents.get(current) ?? []) {
      const nextDeg = (inDegree.get(next) ?? 1) - 1
      inDegree.set(next, nextDeg)
      if (nextDeg === 0) {
        insertSorted(ready, next)
      }
    }
  }

  if (order.length === nodeIds.length) {
    return { order, cycle: null }
  }

  const remaining = new Set(nodeIds.filter(id => !order.includes(id)))
  const cycle = findCycle(remaining, depsByNode)
  return { order: [], cycle }
}

function insertSorted(arr: string[], value: string): void {
  let lo = 0
  let hi = arr.length
  while (lo < hi) {
    const mid = (lo + hi) >>> 1
    if (arr[mid]! < value) {
      lo = mid + 1
    } else {
      hi = mid
    }
  }
  arr.splice(lo, 0, value)
}

function findCycle(remaining: ReadonlySet<string>, depsByNode: ReadonlyMap<string, readonly string[]>): string[] {
  const visited = new Set<string>()
  const onStack = new Set<string>()
  const stack: string[] = []

  const dfs = (id: string): string[] | null => {
    visited.add(id)
    onStack.add(id)
    stack.push(id)

    for (const dep of depsByNode.get(id) ?? []) {
      if (!remaining.has(dep)) continue
      if (onStack.has(dep)) {
        const idx = stack.indexOf(dep)
        return [...stack.slice(idx), dep]
      }
      if (!visited.has(dep)) {
        const found = dfs(dep)
        if (found) return found
      }
    }

    stack.pop()
    onStack.delete(id)
    return null
  }

  for (const id of [...remaining].sort()) {
    if (!visited.has(id)) {
      const cycle = dfs(id)
      if (cycle) return cycle
    }
  }
  return [...remaining].sort()
}
