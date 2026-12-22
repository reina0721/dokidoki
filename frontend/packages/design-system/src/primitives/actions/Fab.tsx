import { useEffect, useRef, type ComponentPropsWithoutRef, type MouseEvent, type ReactNode } from 'react'
import { fireConfetti } from '../../motion/confetti.ts'
import { attachRipple } from '../../motion/ripple.ts'

export interface FabProps extends ComponentPropsWithoutRef<'button'> {
  readonly icon: ReactNode
  readonly label: string
  readonly extended?: boolean
  readonly confetti?: boolean
}

/**
 * KIRAKIRA-inspired circular / extended capsule FloatingActionButton (`52px`) with accent air halo.
 */
export function Fab({
  icon,
  label,
  extended = false,
  confetti = false,
  disabled,
  type = 'button',
  className,
  onClick,
  ...rest
}: FabProps) {
  const ref = useRef<HTMLButtonElement>(null)

  useEffect(() => {
    if (!ref.current) return
    return attachRipple(ref.current, { disabled: Boolean(disabled), tone: 'on-accent' })
  }, [disabled])

  const handleClick = (e: MouseEvent<HTMLButtonElement>) => {
    if (disabled) return
    if (confetti && ref.current) {
      const rect = ref.current.getBoundingClientRect()
      fireConfetti({ originX: rect.left + rect.width / 2, originY: rect.top + rect.height / 2 })
    }
    onClick?.(e)
  }

  return (
    <button
      ref={ref}
      type={type}
      disabled={disabled}
      aria-label={label}
      className={['dkf-fab', !extended ? 'dkf-fab--icon-only' : null, className].filter(Boolean).join(' ')}
      onClick={handleClick}
      {...rest}
    >
      {icon}
      {extended ? <span>{label}</span> : null}
    </button>
  )
}
