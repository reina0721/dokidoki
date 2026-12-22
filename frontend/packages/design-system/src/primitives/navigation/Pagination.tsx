import { ChevronLeft, ChevronRight } from 'lucide-react'
import { useEffect, useMemo, useRef, useState } from 'react'
import { SoftIconButton } from '../actions/SoftIconButton.tsx'

export type PaginationSlot = number | 'left-ellipsis' | 'right-ellipsis'

export function buildPaginationWindow(
  currentPage: number,
  totalPages: number,
  maxVisible = 7,
): readonly PaginationSlot[] {
  const safeTotal = Math.max(1, Math.floor(totalPages))
  const safeMax = Math.max(5, Math.floor(maxVisible))
  const page = Math.max(1, Math.min(safeTotal, Math.floor(currentPage)))

  if (safeTotal <= safeMax) {
    return Array.from({ length: safeTotal }, (_, i) => i + 1)
  }

  const sideSlots = safeMax - 2 // excluding first & last
  const nearStartThreshold = sideSlots
  const nearEndThreshold = safeTotal - sideSlots + 1

  if (page < nearStartThreshold) {
    const leadingCount = safeMax - 2
    const leading = Array.from({ length: leadingCount }, (_, i) => i + 1)
    return [...leading, 'right-ellipsis', safeTotal]
  }

  if (page > nearEndThreshold) {
    const trailingCount = safeMax - 2
    const start = safeTotal - trailingCount + 1
    const trailing = Array.from({ length: trailingCount }, (_, i) => start + i)
    return [1, 'left-ellipsis', ...trailing]
  }

  const innerCount = safeMax - 4
  const half = Math.floor(innerCount / 2)
  const start = page - half
  const middle = Array.from({ length: innerCount }, (_, i) => start + i)
  return [1, 'left-ellipsis', ...middle, 'right-ellipsis', safeTotal]
}

export interface PaginationProps {
  readonly page: number
  readonly totalPages: number
  readonly onPageChange: (nextPage: number) => void
  readonly displayCount?: number
  readonly disabled?: boolean
  readonly prevLabel?: string
  readonly nextLabel?: string
  readonly jumpAriaLabel?: string
  readonly testId?: string
}

/**
 * KIRAKIRA-Cerasus `Pagination.vue`-inspired borderless recessed Pagination:
 * - Constant-slot window algorithm keeps rail width stable while turning pages.
 * - Smooth sliding accent thumb glides across the active page index (`34px` cell pitch).
 * - Clicking the active thumb turns it into an inline numeric jump input (`Enter` / blur clamps to `[1, totalPages]`).
 */
export function Pagination({
  page,
  totalPages,
  onPageChange,
  displayCount = 7,
  disabled = false,
  prevLabel = 'Previous page',
  nextLabel = 'Next page',
  jumpAriaLabel = 'Jump to page',
  testId = 'pagination',
}: PaginationProps) {
  const safeTotal = Math.max(1, Math.floor(totalPages))
  const clampedPage = Math.max(1, Math.min(safeTotal, Math.floor(page)))
  const slots = useMemo(
    () => buildPaginationWindow(clampedPage, safeTotal, displayCount),
    [clampedPage, displayCount, safeTotal],
  )
  const activeSlotIndex = Math.max(0, slots.indexOf(clampedPage))

  const [editingJump, setEditingJump] = useState(false)
  const [jumpDraft, setJumpDraft] = useState(String(clampedPage))
  const jumpInputRef = useRef<HTMLInputElement>(null)

  useEffect(() => {
    if (!editingJump) {
      setJumpDraft(String(clampedPage))
    }
  }, [clampedPage, editingJump])

  useEffect(() => {
    if (editingJump) {
      jumpInputRef.current?.focus()
      jumpInputRef.current?.select()
    }
  }, [editingJump])

  const commitJump = () => {
    const parsed = Number.parseInt(jumpDraft.trim(), 10)
    setEditingJump(false)
    if (!Number.isFinite(parsed)) {
      setJumpDraft(String(clampedPage))
      return
    }
    const target = Math.max(1, Math.min(safeTotal, parsed))
    setJumpDraft(String(target))
    if (target !== clampedPage) {
      onPageChange(target)
    }
  }

  return (
    <nav
      aria-label="Pagination"
      data-testid={testId}
      data-disabled={disabled ? 'true' : undefined}
      className="dkf-pagination"
    >
      <SoftIconButton
        size="sm"
        label={prevLabel}
        disabled={disabled || clampedPage <= 1}
        data-testid={`${testId}-prev`}
        onClick={() => {
          if (clampedPage > 1) onPageChange(clampedPage - 1)
        }}
      >
        <ChevronLeft size={16} />
      </SoftIconButton>

      <div className="dkf-pagination__rail">
        {slots.map(slot => {
          if (typeof slot !== 'number') {
            return (
              <span
                key={slot}
                aria-hidden="true"
                className="dkf-pagination__cell dkf-pagination__cell--ellipsis"
              >
                …
              </span>
            )
          }
          const isCurrent = slot === clampedPage
          return (
            <button
              key={`slot-${slot}`}
              type="button"
              disabled={disabled}
              aria-current={isCurrent ? 'page' : undefined}
              data-testid={`${testId}-page-${slot}`}
              className="dkf-pagination__cell"
              style={isCurrent ? { color: 'transparent' } : undefined}
              onClick={() => {
                if (isCurrent) {
                  if (safeTotal > 1) {
                    setJumpDraft(String(clampedPage))
                    setEditingJump(true)
                  }
                } else {
                  setEditingJump(false)
                  onPageChange(slot)
                }
              }}
            >
              {slot}
            </button>
          )
        })}

        <div
          className="dkf-pagination__thumb"
          data-testid={`${testId}-thumb`}
          style={{
            transform: `translate3d(${activeSlotIndex * 34}px, 0, 0)`,
            cursor: safeTotal > 1 ? 'text' : 'default',
          }}
          onClick={() => {
            if (!disabled && safeTotal > 1 && !editingJump) {
              setJumpDraft(String(clampedPage))
              setEditingJump(true)
            }
          }}
        >
          {editingJump ? (
            <input
              ref={jumpInputRef}
              type="text"
              inputMode="numeric"
              aria-label={jumpAriaLabel}
              data-testid={`${testId}-jump-input`}
              value={jumpDraft}
              className="dkf-pagination__jump-input"
              onChange={e => setJumpDraft(e.target.value.replace(/[^0-9]/g, ''))}
              onBlur={commitJump}
              onKeyDown={e => {
                if (e.key === 'Enter') {
                  e.preventDefault()
                  commitJump()
                } else if (e.key === 'Escape') {
                  e.preventDefault()
                  setEditingJump(false)
                  setJumpDraft(String(clampedPage))
                }
              }}
            />
          ) : (
            <span className="dkf-tabular" style={{ fontSize: '13px', fontWeight: 750 }}>
              {clampedPage}
            </span>
          )}
        </div>
      </div>

      <SoftIconButton
        size="sm"
        label={nextLabel}
        disabled={disabled || clampedPage >= safeTotal}
        data-testid={`${testId}-next`}
        onClick={() => {
          if (clampedPage < safeTotal) onPageChange(clampedPage + 1)
        }}
      >
        <ChevronRight size={16} />
      </SoftIconButton>
    </nav>
  )
}
