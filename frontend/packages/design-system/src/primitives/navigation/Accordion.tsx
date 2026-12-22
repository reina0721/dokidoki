import { Accordion as BaseAccordion } from '@base-ui/react/accordion'
import { Collapsible as BaseCollapsible } from '@base-ui/react/collapsible'
import { ChevronDown } from 'lucide-react'
import { useEffect, useRef, type ReactNode } from 'react'
import { attachRipple } from '../../motion/ripple.ts'

export interface AccordionEntry {
  readonly id: string
  readonly title: ReactNode
  readonly content: ReactNode
  readonly disabled?: boolean
}

export interface AccordionProps {
  readonly items: readonly AccordionEntry[]
  readonly value?: readonly string[]
  readonly defaultValue?: readonly string[]
  readonly onValueChange?: (next: string[]) => void
  readonly multiple?: boolean
  readonly variant?: 'unified' | 'separated'
  readonly chevronPlacement?: 'start' | 'end'
  readonly disabled?: boolean
  readonly testId?: string
}

function RippleAccordionTrigger({
  testId,
  chevronPlacement,
  disabled,
  children,
}: {
  readonly testId?: string
  readonly chevronPlacement: 'start' | 'end'
  readonly disabled?: boolean
  readonly children: ReactNode
}) {
  const ref = useRef<HTMLButtonElement | null>(null)

  useEffect(() => {
    if (!ref.current) return
    return attachRipple(ref.current, { disabled, tone: 'tinted' })
  }, [disabled])

  return (
    <BaseAccordion.Trigger
      ref={ref}
      data-testid={testId}
      data-chevron={chevronPlacement}
      className="dkf-accordion__trigger"
    >
      {children}
    </BaseAccordion.Trigger>
  )
}

/**
 * Borderless KIRAKIRA Accordion (`border: 0` across every item and header, zero 1px divider lines):
 * - Full-width header water ripple (`attachRipple`) matching KIRAKIRA's `.header.ripple-button`.
 * - `variant="unified"` (default, matching `kirakira.moe/dev/components`): single pure-white/elevated
 *   air-halo surface where open item headers softly fill edge-to-edge with `--dkf-accent-soft`.
 * - `variant="separated"`: individual soft luminance cards.
 */
export function Accordion({
  items,
  value,
  defaultValue,
  onValueChange,
  multiple = false,
  variant = 'unified',
  chevronPlacement = 'start',
  disabled = false,
  testId,
}: AccordionProps) {
  return (
    <BaseAccordion.Root
      value={value ? [...value] : undefined}
      defaultValue={defaultValue ? [...defaultValue] : undefined}
      onValueChange={onValueChange ? next => onValueChange(next as string[]) : undefined}
      multiple={multiple}
      disabled={disabled}
      data-testid={testId}
      className={[
        'dkf-accordion',
        variant === 'unified' ? 'dkf-accordion--unified' : 'dkf-accordion--separated',
      ].join(' ')}
    >
      {items.map(item => (
        <BaseAccordion.Item
          key={item.id}
          value={item.id}
          disabled={item.disabled}
          className="dkf-accordion__item"
        >
          <BaseAccordion.Header className="dkf-accordion__header">
            <RippleAccordionTrigger
              testId={testId ? `${testId}-trigger-${item.id}` : undefined}
              chevronPlacement={chevronPlacement}
              disabled={disabled || item.disabled}
            >
              {chevronPlacement === 'start' ? (
                <span aria-hidden="true" className="dkf-accordion__chevron">
                  <ChevronDown size={15} />
                </span>
              ) : null}
              <span style={{ flex: 1 }}>{item.title}</span>
              {chevronPlacement === 'end' ? (
                <span aria-hidden="true" className="dkf-accordion__chevron">
                  <ChevronDown size={16} />
                </span>
              ) : null}
            </RippleAccordionTrigger>
          </BaseAccordion.Header>
          <BaseAccordion.Panel className="dkf-accordion__panel">
            <div className="dkf-accordion__content">{item.content}</div>
          </BaseAccordion.Panel>
        </BaseAccordion.Item>
      ))}
    </BaseAccordion.Root>
  )
}

export interface CollapsibleProps {
  readonly open?: boolean
  readonly defaultOpen?: boolean
  readonly onOpenChange?: (open: boolean) => void
  readonly title: ReactNode
  readonly disabled?: boolean
  readonly testId?: string
  readonly children: ReactNode
}

export function Collapsible({
  open,
  defaultOpen,
  onOpenChange,
  title,
  disabled = false,
  testId,
  children,
}: CollapsibleProps) {
  const triggerRef = useRef<HTMLButtonElement | null>(null)

  useEffect(() => {
    if (!triggerRef.current) return
    return attachRipple(triggerRef.current, { disabled, tone: 'tinted' })
  }, [disabled])

  return (
    <BaseCollapsible.Root
      open={open}
      defaultOpen={defaultOpen}
      onOpenChange={onOpenChange ? next => onOpenChange(next) : undefined}
      disabled={disabled}
      data-testid={testId}
      className="dkf-accordion__item dkf-accordion__item--standalone"
    >
      <BaseCollapsible.Trigger ref={triggerRef} className="dkf-accordion__trigger">
        <span aria-hidden="true" className="dkf-accordion__chevron">
          <ChevronDown size={15} />
        </span>
        <span style={{ flex: 1 }}>{title}</span>
      </BaseCollapsible.Trigger>
      <BaseCollapsible.Panel className="dkf-accordion__panel">
        <div className="dkf-accordion__content">{children}</div>
      </BaseCollapsible.Panel>
    </BaseCollapsible.Root>
  )
}
