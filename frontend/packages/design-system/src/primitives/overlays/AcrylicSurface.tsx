import { forwardRef, type ComponentPropsWithoutRef, type ReactNode } from 'react'

export interface AcrylicSurfaceProps extends ComponentPropsWithoutRef<'div'> {
  readonly tier?: 'floating' | 'modal'
  readonly radius?: 'md' | 'lg' | 'pill'
  readonly tinted?: boolean
  readonly children: ReactNode
}

/**
 * Borderless high-saturation specular acrylic surface (static corner radius locked for GPU safety).
 */
export const AcrylicSurface = forwardRef<HTMLDivElement, AcrylicSurfaceProps>(function AcrylicSurface(
  { tier = 'floating', radius = 'lg', tinted = false, className, children, ...rest },
  ref,
) {
  const classes = [
    'dkf-acrylic',
    tier === 'modal' ? 'dkf-acrylic--modal' : null,
    tinted ? 'dkf-acrylic--tinted' : null,
    `dkf-acrylic--radius-${radius}`,
    className,
  ]
    .filter(Boolean)
    .join(' ')

  return (
    <div ref={ref} className={classes} {...rest}>
      {children}
    </div>
  )
})
