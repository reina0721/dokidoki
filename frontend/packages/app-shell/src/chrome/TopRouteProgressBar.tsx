export interface TopRouteProgressBarProps {
  readonly active: boolean
  readonly testId?: string
}

/**
 * KIRAKIRA-inspired 2px borderless top viewport route navigation progress bar:
 * - Floats flush against the top viewport edge (`border: 0`) using GPU `transform: scaleX(...)`
 *   and smoothly fades out upon route settle.
 */
export function TopRouteProgressBar({
  active,
  testId = 'top-route-progress',
}: TopRouteProgressBarProps) {
  return (
    <div
      role="progressbar"
      aria-hidden={!active}
      aria-label="Page loading"
      data-testid={testId}
      data-active={active ? 'true' : 'false'}
      className="dkf-route-progress"
    >
      <span className="dkf-route-progress__bar" />
    </div>
  )
}
