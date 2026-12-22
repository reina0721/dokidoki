import { OTPField as BaseOTPField } from '@base-ui/react/otp-field'
import { useEffect, useState } from 'react'
import { Button } from '../actions/Button.tsx'

export interface OtpInputProps {
  readonly value: string
  readonly onValueChange: (next: string) => void
  readonly onValueComplete?: (code: string) => void
  readonly length?: number
  readonly invalid?: boolean
  readonly disabled?: boolean
  readonly ariaLabel?: string
  readonly testId?: string
}

/**
 * 6-digit / N-digit borderless recessed verification code grid powered by `@base-ui/react/otp-field`,
 * supporting full clipboard paste, auto-advance, backspace retreat, and 2px focus/danger bottom stripe.
 */
export function OtpInput({
  value,
  onValueChange,
  onValueComplete,
  length = 6,
  invalid = false,
  disabled = false,
  ariaLabel = 'Verification code',
  testId = 'otp-input',
}: OtpInputProps) {
  return (
    <BaseOTPField.Root
      length={length}
      value={value}
      disabled={disabled}
      validationType="numeric"
      aria-label={ariaLabel}
      data-testid={testId}
      data-invalid={invalid ? 'true' : undefined}
      data-disabled={disabled ? 'true' : undefined}
      className="dkf-otp-group"
      onValueChange={next => onValueChange(next)}
      onValueComplete={done => onValueComplete?.(done)}
    >
      {Array.from({ length }, (_, idx) => (
        <span key={idx} className="dkf-otp-slot-wrap">
          <BaseOTPField.Input
            aria-label={`${ariaLabel} ${idx + 1}`}
            data-testid={`${testId}-slot-${idx}`}
            className="dkf-otp-slot"
          />
          <span className="dkf-field__stripe" aria-hidden="true" />
        </span>
      ))}
    </BaseOTPField.Root>
  )
}

export interface CountdownCodeButtonProps {
  readonly cooldownSeconds?: number
  readonly sendLabel?: string
  readonly resendLabel?: string
  readonly disabled?: boolean
  readonly testId?: string
  readonly onSendCode: () => Promise<boolean | void> | boolean | void
}

/**
 * Tabular-nums verification code sender button with cooldown countdown (KIRAKIRA `SendVerificationCode` pattern).
 */
export function CountdownCodeButton({
  cooldownSeconds = 60,
  sendLabel = 'Send Code',
  resendLabel = 'Resend',
  disabled = false,
  testId = 'countdown-code-btn',
  onSendCode,
}: CountdownCodeButtonProps) {
  const [remaining, setRemaining] = useState(0)
  const [hasSentOnce, setHasSentOnce] = useState(false)

  useEffect(() => {
    if (remaining <= 0) return
    const timer = setInterval(() => {
      setRemaining(prev => (prev <= 1 ? 0 : prev - 1))
    }, 1000)
    return () => clearInterval(timer)
  }, [remaining])

  const handleSend = async () => {
    const result = await onSendCode()
    if (result === false) return
    setHasSentOnce(true)
    setRemaining(cooldownSeconds)
  }

  return (
    <Button
      size="sm"
      shape="capsule"
      variant="secondary"
      disabled={disabled || remaining > 0}
      data-testid={testId}
      className="dkf-tabular"
      onAsyncClick={handleSend}
    >
      {remaining > 0
        ? `${hasSentOnce ? resendLabel : sendLabel} (${remaining}s)`
        : hasSentOnce
          ? resendLabel
          : sendLabel}
    </Button>
  )
}
