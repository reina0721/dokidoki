import { Check, Copy } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { Button, type ButtonSeverity, type ButtonVariant } from './Button.tsx'

export interface CopyButtonProps {
  readonly text: string
  readonly label?: string
  readonly copiedLabel?: string
  readonly size?: 'sm' | 'md'
  readonly variant?: ButtonVariant
  readonly disabled?: boolean
  readonly testId?: string
  readonly onCopied?: (text: string) => void
}

/**
 * Zero-width-shift CopyButton: smoothly switches to emerald success state for 1.6s on copy.
 */
export function CopyButton({
  text,
  label = 'Copy',
  copiedLabel = 'Copied',
  size = 'sm',
  variant = 'secondary',
  disabled = false,
  testId,
  onCopied,
}: CopyButtonProps) {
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
      data-testid={testId}
      leadingIcon={copied ? <Check size={14} /> : <Copy size={14} />}
      onClick={() => {
        void handleCopy()
      }}
    >
      {copied ? copiedLabel : label}
    </Button>
  )
}
