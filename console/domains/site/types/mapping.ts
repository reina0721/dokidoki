export type MappingRow = { id: string; name: string; value: string }

export function mappingRows(values?: Record<string, string>): MappingRow[] {
  return Object.entries(values ?? {}).map(([name, value], index) => ({ id: `saved-${index}`, name, value }))
}

export function validMapping(rows: MappingRow[]): boolean {
  const keys = rows.map(row => row.name.trim())
  return keys.every(Boolean) && new Set(keys).size === rows.length && rows.every(row => row.value.trim())
}

export function mappingValues(rows: MappingRow[]): Record<string, string> | undefined {
  if (!validMapping(rows)) throw new Error('Invalid or duplicate mapping')
  return rows.length ? Object.fromEntries(rows.map(row => [row.name.trim(), row.value.trim()])) : undefined
}
