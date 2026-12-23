import { useSpinDelay } from '@dokidoki/design-system'

export interface TopRouteProgressBarProps {
  readonly active: boolean
  readonly testId?: string
}

/**
 * 2px borderless top viewport route navigation progress bar with spin-delay anti-flicker:
 * - Fast route transitions (< 120ms) finish cleanly without flashing a bar; once revealed,
 *   stays calm for >= 260ms before fading out.
 */
export function TopRouteProgressBar({
  active,
  testId = 'top-route-progress',
}: TopRouteProgressBarProps) {
  const visible = useSpinDelay(active, { delayMs: 120, minDwellMs: 260 })
  return (
    <div
      role="progressbar"
      aria-hidden={!visible}
      aria-label="Page loading"
      data-testid={testId}
      data-active={visible ? 'true' : 'false'}
      className="dkf-route-progress"
    >
      <span className="dkf-route-progress__bar" />
    </div>
  )
}
