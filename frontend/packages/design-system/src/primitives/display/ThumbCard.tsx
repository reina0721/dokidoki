import { Play, User } from 'lucide-react'
import { useEffect, useRef, type ComponentPropsWithoutRef, type ReactNode } from 'react'
import { attachRipple } from '../../motion/ripple.ts'

export interface ThumbCardProps extends Omit<ComponentPropsWithoutRef<'article'>, 'title'> {
  readonly cover: ReactNode
  readonly title: string
  readonly creator: string
  readonly viewsText: string
  readonly duration?: string
  readonly badge?: string
  readonly topRightAction?: ReactNode
}

/**
 * KIRAKIRA-inspired borderless pure-white-resting video & creation card:
 * - Zero border and zero box fill at rest so the white canvas breathes cleanly.
 * - Lifts -6px on hover with soft air-halo shadow and turns title to accent pink.
 * - Strictly isolates nested top-right action button clicks from parent ripple/press.
 */
export function ThumbCard({
  cover,
  title,
  creator,
  viewsText,
  duration,
  badge,
  topRightAction,
  className,
  onClick,
  ...rest
}: ThumbCardProps) {
  const ref = useRef<HTMLElement>(null)

  useEffect(() => {
    if (!ref.current) return
    return attachRipple(ref.current, { tone: 'tinted' })
  }, [])

  return (
    <article
      ref={ref}
      tabIndex={onClick ? 0 : undefined}
      role={onClick ? 'button' : undefined}
      className={['dkf-thumb-card', className].filter(Boolean).join(' ')}
      onClick={onClick}
      onKeyDown={e => {
        if (!onClick) return
        if (e.key === 'Enter' || e.key === ' ') {
          if (e.target !== ref.current) return
          e.preventDefault()
          onClick(e as unknown as React.MouseEvent<HTMLElement>)
        }
      }}
      {...rest}
    >
      <div className="dkf-thumb-card__cover">
        {cover}
        {badge ? <span className="dkf-thumb-card__badge">{badge}</span> : null}
        {duration ? <span className="dkf-thumb-card__duration dkf-tabular">{duration}</span> : null}
        {topRightAction ? (
          <div
            className="dkf-thumb-card__action"
            onClick={e => e.stopPropagation()}
            onKeyDown={e => e.stopPropagation()}
          >
            {topRightAction}
          </div>
        ) : null}
      </div>
      <div className="dkf-thumb-card__body">
        <h3 className="dkf-thumb-card__title">{title}</h3>
        <div className="dkf-thumb-card__meta">
          <span className="dkf-thumb-card__meta-item">
            <User size={13} />
            <span>{creator}</span>
          </span>
          <span className="dkf-thumb-card__meta-item dkf-tabular">
            <Play size={12} />
            <span>{viewsText}</span>
          </span>
        </div>
      </div>
    </article>
  )
}
