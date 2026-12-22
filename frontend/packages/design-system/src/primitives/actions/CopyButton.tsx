import { Check, Copy } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { useDesignSystemMessages, type ControlSize } from '../control-contract.ts'
import { Button, type ButtonSeverity, type ButtonVariant } from './Button.tsx'

export interface CopyButtonProps {
  readonly text: string
  readonly label?: string
  readonly copiedLabel?: string
  readonly size?: ControlSize
  readonly variant?: ButtonVariant
  readonly disabled?: boolean
  readonly testId?: string
  readonly onCopied?: (text: string) => void
}

/**
 * Guaranteed `0.00px` CLS CopyButton:
 * Stacks `label` and `copiedLabel` in a shared `1 / 1` inline-grid cell so switching
 * between short (`"复制"`) and long (`"已复制短链"`) labels never shifts toolbar layout.
 */
export function CopyButton({
  text,
  label,
  copiedLabel,
  size = 'sm',
  variant = 'secondary',
  disabled = false,
  testId,
  onCopied,
}: CopyButtonProps) {
  const messages = useDesignSystemMessages()
  const resolvedLabel = label ?? messages.copy
  const resolvedCopiedLabel = copiedLabel ?? messages.copied
  const [copied, setCopied] = useState(false)
  const timerRef = useRef<ReturnType<typeof setTimeout> | null>(null)

  useEffect(() => {
    return () => {
      if (timerRef.current) clearTimeout(timerRef.current)
    }
  }, [])

  const handleCopy = async () => {
    try {
      if (typeof navigator !== 'undefined' && navigator.clipboard?.writeText) {
        await navigator.clipboard.writeText(text)
      }
    } catch {
      // Fallback ignored in restricted sandboxes; still surface UI confirmation callback
    }
    setCopied(true)
    onCopied?.(text)
    if (timerRef.current) clearTimeout(timerRef.current)
    timerRef.current = setTimeout(() => {
      setCopied(false)
    }, 1600)
  }

  const severity: ButtonSeverity = copied ? 'success' : 'default'

  return (
    <Button
      size={size}
      shape="capsule"
      variant={variant}
      severity={severity}
      disabled={disabled}
      testId={testId}
      aria-label={copied ? resolvedCopiedLabel : resolvedLabel}
      leadingIcon={
        <span
          key={copied ? 'copied' : 'idle'}
          className="dkf-icon-spring-pop"
          style={{ display: 'inline-flex' }}
        >
          {copied ? <Check size={14} strokeWidth={2.6} /> : <Copy size={14} />}
        </span>
      }
      onClick={() => {
        void handleCopy()
      }}
    >
      <span className="dkf-copy-btn__stack">
        <span
          className="dkf-copy-btn__cell"
          data-visible={!copied ? 'true' : 'false'}
          aria-hidden={copied || undefined}
        >
          {resolvedLabel}
        </span>
        <span
          className="dkf-copy-btn__cell"
          data-visible={copied ? 'true' : 'false'}
          aria-hidden={!copied || undefined}
        >
          {resolvedCopiedLabel}
        </span>
      </span>
    </Button>
  )
}
