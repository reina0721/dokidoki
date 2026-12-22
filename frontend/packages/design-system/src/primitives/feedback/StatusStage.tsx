import { AlertTriangle, Compass, ShieldAlert, WifiOff } from 'lucide-react'
import type { ReactNode } from 'react'

export type StatusStageCode = 403 | 404 | 500 | 'offline'

export interface StatusStageProps {
  readonly code?: StatusStageCode
  readonly title: string
  readonly description?: string
  readonly action?: ReactNode
  readonly secondaryAction?: ReactNode
  readonly testId?: string
}

/**
 * KIRAKIRA HTTP error & offline StatusStage (`403 / 404 / 500 / offline`):
 * - Pure borderless (`border: 0`) recovery stage designed to live inside `CommunityAppShell`
 *   so users retain full navigation, theme, and search context on missing or restricted routes.
 */
export function StatusStage({
  code = 404,
  title,
  description,
  action,
  secondaryAction,
  testId = 'status-stage',
}: StatusStageProps) {
  const codeLabel = code === 'offline' ? 'OFFLINE' : String(code)

  return (
    <section data-testid={testId} data-status={String(code)} className="dkf-status-stage">
      <div className="dkf-status-stage__badge" aria-hidden="true">
        <span className="dkf-status-stage__icon">
          {code === 403 ? (
            <ShieldAlert size={26} />
          ) : code === 500 ? (
            <AlertTriangle size={26} />
          ) : code === 'offline' ? (
            <WifiOff size={26} />
          ) : (
            <Compass size={26} />
          )}
        </span>
        <span className="dkf-status-stage__code dkf-tabular">{codeLabel}</span>
      </div>

      <h1 className="dkf-status-stage__title">{title}</h1>
      {description ? <p className="dkf-status-stage__desc">{description}</p> : null}

      {action || secondaryAction ? (
        <div className="dkf-status-stage__actions">
          {action}
          {secondaryAction}
        </div>
      ) : null}
    </section>
  )
}
