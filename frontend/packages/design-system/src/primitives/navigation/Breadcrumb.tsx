import { ChevronRight } from 'lucide-react'
import type { ReactNode } from 'react'

export interface BreadcrumbItem {
  readonly id?: string
  readonly label: ReactNode
  readonly href?: string
  readonly onClick?: () => void
}

export interface BreadcrumbProps {
  readonly items: readonly BreadcrumbItem[]
  readonly ariaLabel?: string
  readonly testId?: string
}

/**
 * Lightweight borderless Breadcrumb trail with bold accent terminal crumb.
 */
export function Breadcrumb({
  items,
  ariaLabel = 'Breadcrumb',
  testId,
}: BreadcrumbProps) {
  return (
    <nav aria-label={ariaLabel} data-testid={testId}>
      <ol className="dkf-breadcrumb" style={{ listStyle: 'none', margin: 0, padding: 0 }}>
        {items.map((item, idx) => {
          const isLast = idx === items.length - 1
          const key = item.id ?? String(idx)
          return (
            <li
              key={key}
              style={{ display: 'inline-flex', alignItems: 'center', gap: '4px' }}
            >
              {idx > 0 ? (
                <ChevronRight size={13} aria-hidden="true" style={{ color: 'var(--dkf-text-3)' }} />
              ) : null}
              {isLast ? (
                <span aria-current="page" className="dkf-breadcrumb__current">
                  {item.label}
                </span>
              ) : item.href ? (
                <a href={item.href} onClick={item.onClick} className="dkf-breadcrumb__link">
                  {item.label}
                </a>
              ) : (
                <button type="button" onClick={item.onClick} className="dkf-breadcrumb__link">
                  {item.label}
                </button>
              )}
            </li>
          )
        })}
      </ol>
    </nav>
  )
}
