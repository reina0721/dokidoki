import { describe, expect, it } from 'vitest'
import { validRange } from '../app/composables/biReportState.ts'

describe('BI UTC date bounds', () => {
  it('counts both endpoints and permits the configured maximum across a leap day', () => {
    expect(validRange('2023-03-01', '2025-02-27')).toBe(true)
    expect(validRange('2023-03-01', '2025-02-28')).toBe(false)
    expect(validRange('2024-02-29', '2024-02-29')).toBe(true)
  })
  it('rejects reversed or nonexistent calendar dates', () => {
    expect(validRange('2024-02-29', '2024-02-28')).toBe(false)
    expect(validRange('2025-02-29', '2025-03-01')).toBe(false)
    expect(validRange('', '')).toBe(false)
  })
})

