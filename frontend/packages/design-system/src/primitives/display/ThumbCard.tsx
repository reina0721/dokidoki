import { Play, User } from 'lucide-react'
import { useEffect, useRef, type ComponentPropsWithoutRef, type ReactNode } from 'react'
import { attachRipple } from '../../motion/ripple.ts'
import { Tag } from './Tag.tsx'

export type ThumbCardLayout = 'grid' | 'list' | 'tile'

export interface ThumbCardProps extends Omit<ComponentPropsWithoutRef<'article'>, 'title'> {
  readonly layout?: ThumbCardLayout
  readonly cover: ReactNode
  readonly title: string
  readonly creator: string
  readonly creatorNode?: ReactNode
  readonly viewsText: string
  readonly duration?: string
  readonly badge?: string
  readonly description?: string
  readonly tags?: readonly string[]
  readonly topRightAction?: ReactNode
  readonly footerAction?: ReactNode
  readonly testId?: string
}

/**
 * KIRAKIRA-inspired borderless multi-mode creation card (`grid | list | tile`):
 * - Zero border (`border: 0`) and zero box fill at rest so the pure `#ffffff` canvas breathes cleanly.
 * - `grid`: classic 16:9 stage card with `-6px` hover air-halo lift.
 * - `list`: horizontal editorial list row with 16:9 cover, synopsis, tags, and trailing action slot.
 * - `tile`: compact visual mosaic card with bottom legibility gradient and quick metadata.
 * - Strictly isolates nested action/menu/creator clicks from parent ripple and card navigation.
 */
export function ThumbCard({
  layout = 'grid',
  cover,
  title,
  creator,
  creatorNode,
  viewsText,
  duration,
  badge,
  description,
  tags,
  topRightAction,
  footerAction,
  testId,
  className,
  onClick,
  ...rest
}: ThumbCardProps) {
  const ref = useRef<HTMLElement>(null)
  const resolvedTestId =
    testId ?? (rest as Record<string, string | undefined>)['data-testid']

  useEffect(() => {
    if (!ref.current) return
    return attachRipple(ref.current, { tone: 'tinted' })
  }, [])

  const classes = [
    'dkf-thumb-card',
    layout !== 'grid' ? `dkf-thumb-card--${layout}` : null,
    className,
  ]
    .filter(Boolean)
    .join(' ')

  return (
    <article
      ref={ref}
      tabIndex={onClick ? 0 : undefined}
      role={onClick ? 'button' : undefined}
      {...rest}
      data-testid={resolvedTestId}
      data-layout={layout}
      className={classes}
      onClick={onClick}
      onKeyDown={e => {
        if (!onClick) return
        if (e.key === 'Enter' || e.key === ' ') {
          if (e.target !== ref.current) return
          e.preventDefault()
          onClick(e as unknown as React.MouseEvent<HTMLElement>)
        }
      }}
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

        {layout === 'tile' ? (
          <div className="dkf-thumb-card__tile-overlay">
            <h3 className="dkf-thumb-card__tile-title">{title}</h3>
            <div className="dkf-thumb-card__tile-meta">
              <span>{creator}</span>
              <span className="dkf-tabular">
                <Play size={11} />
                <span>{viewsText}</span>
              </span>
            </div>
          </div>
        ) : null}
      </div>

      {layout !== 'tile' ? (
        <div className="dkf-thumb-card__body">
          <div className="dkf-thumb-card__title-row">
            <h3 className="dkf-thumb-card__title">{title}</h3>
            {footerAction ? (
              <span
                className="dkf-thumb-card__more"
                onClick={e => e.stopPropagation()}
                onKeyDown={e => e.stopPropagation()}
              >
                {footerAction}
              </span>
            ) : null}
          </div>

          {layout === 'list' && description ? (
            <p className="dkf-thumb-card__desc">{description}</p>
          ) : null}

          {layout === 'list' && tags && tags.length > 0 ? (
            <div className="dkf-thumb-card__tags">
              {tags.slice(0, 4).map(tag => (
                <Tag key={tag}>{tag}</Tag>
              ))}
            </div>
          ) : null}

          <div className="dkf-thumb-card__meta">
            {creatorNode ? (
              <span
                className="dkf-thumb-card__meta-item"
                onClick={e => e.stopPropagation()}
                onKeyDown={e => e.stopPropagation()}
              >
                {creatorNode}
              </span>
            ) : (
              <span className="dkf-thumb-card__meta-item">
                <User size={13} />
                <span>{creator}</span>
              </span>
            )}
            <span className="dkf-thumb-card__meta-item dkf-tabular">
              <Play size={12} />
              <span>{viewsText}</span>
            </span>
          </div>
        </div>
      ) : null}
    </article>
  )
}
