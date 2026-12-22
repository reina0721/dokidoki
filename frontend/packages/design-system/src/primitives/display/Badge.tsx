import type { ReactNode } from 'react'

export type BadgeTone = 'accent' | 'soft' | 'neutral' | 'success' | 'warning' | 'danger'

export interface BadgeProps {
  readonly count?: number
  readonly max?: number
  readonly tone?: BadgeTone
  readonly testId?: string
  readonly children?: ReactNode
}

/**
 * KIRAKIRA `Badge.vue`-inspired borderless tabular pill badge (`99+` cap support).
 */
export function Badge({
  count,
  max = 99,
  tone = 'accent',
  testId,
  children,
}: BadgeProps) {
  const classes = ['dkf-badge', tone !== 'accent' ? `dkf-badge--${tone}` : null]
    .filter(Boolean)
    .join(' ')

  const text =
    children !== undefined
      ? children
      : count !== undefined
        ? count > max
          ? `${max}+`
          : String(count)
        : null

  return (
    <span data-testid={testId} className={classes}>
      {text}
    </span>
  )
}

export interface SectionHeaderProps {
  readonly title: ReactNode
  readonly icon?: ReactNode
  readonly badge?: number | string
  readonly actions?: ReactNode
  readonly testId?: string
}

/**
 * KIRAKIRA `Subheader.vue` / `HeadingComments.vue`-inspired section header bar (e.g. `评论 233`).
 */
export function SectionHeader({
  title,
  icon,
  badge,
  actions,
  testId,
}: SectionHeaderProps) {
  return (
    <div data-testid={testId} className="dkf-section-header">
      <div className="dkf-section-header__lead">
        {icon ? <span style={{ color: 'var(--dkf-accent)', display: 'inline-flex' }}>{icon}</span> : null}
        <h3 className="dkf-section-header__title">{title}</h3>
        {badge !== undefined ? (
          <Badge tone="soft">{badge}</Badge>
        ) : null}
      </div>
      {actions ? <div style={{ display: 'inline-flex', alignItems: 'center', gap: '8px' }}>{actions}</div> : null}
    </div>
  )
}
