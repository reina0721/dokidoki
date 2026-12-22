import { Plus } from 'lucide-react'
import {
  useEffect,
  useMemo,
  useRef,
  useState,
  type ClipboardEvent,
  type KeyboardEvent,
} from 'react'
import {
  useDesignSystemMessages,
  useFieldControl,
  type ControlSize,
} from '../control-contract.ts'
import { Tag } from '../display/Tag.tsx'

export interface TagInputProps {
  readonly id?: string
  readonly tags: readonly string[]
  readonly onTagsChange: (next: string[]) => void
  readonly suggestions?: readonly string[]
  readonly editableTags?: boolean
  readonly placeholder?: string
  readonly maxTags?: number
  readonly size?: ControlSize
  readonly invalid?: boolean
  readonly disabled?: boolean
  readonly removeTagLabel?: string
  readonly ariaLabel?: string
  readonly testId?: string
}

function normalizeTag(raw: string): string {
  return raw.trim().replace(/\s+/g, ' ')
}

/**
 * Multi-tag pill editor inspired by KIRAKIRA `TagsEditor.vue`:
 * - Integrated with `<Field>` (`<Field label>` click-to-focus + `<Field error>` coral-red stripe).
 * - Adds tags on `Enter` or `,` with full CJK IME composition protection.
 * - Splits multi-delimiter clipboard pastes (`,`, `，`, `、`, `;`, `\n`) into distinct deduplicated tags.
 * - Highlights existing duplicate tag pills briefly (`data-duplicate="true"`) when re-entered.
 * - Supports optional `suggestions` quick-pick popup and inline editable pills (`editableTags`).
 */
export function TagInput({
  id: propId,
  tags,
  onTagsChange,
  suggestions,
  editableTags = false,
  placeholder,
  maxTags = 12,
  size = 'md',
  invalid: propInvalid,
  disabled: propDisabled,
  removeTagLabel,
  ariaLabel = 'Tag input',
  testId = 'tag-input',
}: TagInputProps) {
  const messages = useDesignSystemMessages()
  const fieldCtrl = useFieldControl({
    id: propId,
    invalid: propInvalid,
    disabled: propDisabled,
  })
  const isDisabled = fieldCtrl.disabled

  const [draft, setDraft] = useState('')
  const [focused, setFocused] = useState(false)
  const [duplicateTag, setDuplicateTag] = useState<string | null>(null)
  const [shakeCount, setShakeCount] = useState(0)
  const [activeSuggestionIdx, setActiveSuggestionIdx] = useState(0)

  const inputRef = useRef<HTMLInputElement | null>(null)
  const compositionEndedAtRef = useRef(-1000)
  const duplicateTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null)

  useEffect(() => {
    return () => {
      if (duplicateTimerRef.current) clearTimeout(duplicateTimerRef.current)
    }
  }, [])

  const flashDuplicate = (tag: string) => {
    setDuplicateTag(tag)
    setShakeCount(c => c + 1)
    if (duplicateTimerRef.current) clearTimeout(duplicateTimerRef.current)
    duplicateTimerRef.current = setTimeout(() => {
      setDuplicateTag(null)
    }, 650)
  }

  const filteredSuggestions = useMemo(() => {
    if (!suggestions || suggestions.length === 0 || tags.length >= maxTags) return []
    const q = draft.trim().toLowerCase()
    return suggestions
      .filter(s => !tags.includes(s) && (!q || s.toLowerCase().includes(q)))
      .slice(0, 8)
  }, [draft, maxTags, suggestions, tags])

  useEffect(() => {
    setActiveSuggestionIdx(0)
  }, [draft])

  const commitBatch = (candidates: readonly string[]) => {
    const next = [...tags]
    let changed = false
    for (const raw of candidates) {
      const clean = normalizeTag(raw)
      if (!clean) continue
      if (next.includes(clean)) {
        flashDuplicate(clean)
        continue
      }
      if (next.length >= maxTags) {
        setShakeCount(c => c + 1)
        break
      }
      next.push(clean)
      changed = true
    }
    if (changed) {
      onTagsChange(next)
    }
    setDraft('')
  }

  const handlePaste = (event: ClipboardEvent<HTMLInputElement>) => {
    const text = event.clipboardData?.getData('text') ?? ''
    if (/[,\n\r，、;；]/.test(text)) {
      event.preventDefault()
      const parts = text.split(/[,\n\r，、;；]+/)
      commitBatch(parts)
    }
  }

  const handleKeyDown = (event: KeyboardEvent<HTMLInputElement>) => {
    const nativeEvent = event.nativeEvent as globalThis.KeyboardEvent
    const recentlyEndedIme = performance.now() - compositionEndedAtRef.current < 16
    if (nativeEvent.isComposing || event.keyCode === 229 || recentlyEndedIme) return

    if (focused && filteredSuggestions.length > 0) {
      if (event.key === 'ArrowDown') {
        event.preventDefault()
        setActiveSuggestionIdx(prev => (prev + 1) % filteredSuggestions.length)
        return
      }
      if (event.key === 'ArrowUp') {
        event.preventDefault()
        setActiveSuggestionIdx(
          prev => (prev - 1 + filteredSuggestions.length) % filteredSuggestions.length,
        )
        return
      }
    }

    if (event.key === 'Enter' || event.key === ',') {
      event.preventDefault()
      if (draft.trim().length > 0) {
        commitBatch([draft])
      } else if (focused && filteredSuggestions[activeSuggestionIdx]) {
        commitBatch([filteredSuggestions[activeSuggestionIdx]!])
      }
    } else if (event.key === 'Backspace' && draft.length === 0 && tags.length > 0) {
      event.preventDefault()
      onTagsChange(tags.slice(0, -1))
    }
  }

  const showSuggestions = focused && !isDisabled && filteredSuggestions.length > 0
  const shakeParity = shakeCount > 0 ? (shakeCount % 2 === 1 ? 'odd' : 'even') : undefined

  return (
    <div className="dkf-tag-input-wrap">
      <div
        data-testid={testId}
        data-invalid={fieldCtrl.invalid ? 'true' : undefined}
        data-disabled={isDisabled ? 'true' : undefined}
        data-dkf-shake={shakeParity}
        className={[
          'dkf-tag-input',
          size === 'sm' ? 'dkf-tag-input--sm' : size === 'lg' ? 'dkf-tag-input--lg' : null,
        ]
          .filter(Boolean)
          .join(' ')}
        onClick={e => {
          if (!isDisabled && e.target === e.currentTarget) {
            inputRef.current?.focus()
          }
        }}
      >
        {tags.map((tag, idx) => (
          <Tag
            key={`${tag}-${idx}`}
            duplicate={duplicateTag === tag}
            editable={editableTags && !isDisabled}
            onEditCommit={
              editableTags
                ? nextVal => {
                    if (tags.includes(nextVal) && nextVal !== tag) {
                      flashDuplicate(nextVal)
                      return
                    }
                    onTagsChange(tags.map((t, i) => (i === idx ? nextVal : t)))
                  }
                : undefined
            }
            removable={!isDisabled}
            removeLabel={`${removeTagLabel ?? messages.removeTag} ${tag}`}
            onRemove={() => onTagsChange(tags.filter((_, i) => i !== idx))}
          >
            {tag}
          </Tag>
        ))}
        {tags.length < maxTags ? (
          <input
            ref={node => {
              inputRef.current = node
              fieldCtrl.bindFocusTarget(node)
            }}
            id={fieldCtrl.id}
            type="text"
            value={draft}
            disabled={isDisabled}
            placeholder={tags.length === 0 ? (placeholder ?? messages.tagPlaceholder) : ''}
            aria-label={ariaLabel}
            aria-invalid={fieldCtrl.invalid || undefined}
            aria-describedby={fieldCtrl.ariaDescribedBy}
            data-testid={`${testId}-entry`}
            className="dkf-tag-input__entry"
            onFocus={() => setFocused(true)}
            onChange={e => setDraft(e.target.value)}
            onPaste={handlePaste}
            onCompositionEnd={() => {
              compositionEndedAtRef.current = performance.now()
            }}
            onKeyDown={handleKeyDown}
            onBlur={() => {
              setFocused(false)
              if (draft.trim()) commitBatch([draft])
            }}
          />
        ) : null}
        <span className="dkf-field__stripe" aria-hidden="true" />
      </div>

      {showSuggestions ? (
        <div
          role="listbox"
          aria-label={messages.addTag}
          data-testid={`${testId}-suggestions`}
          className="dkf-acrylic dkf-acrylic--radius-md dkf-tag-input__popup"
        >
          {filteredSuggestions.map((item, idx) => (
            <button
              key={item}
              type="button"
              role="option"
              aria-selected={idx === activeSuggestionIdx}
              data-highlighted={idx === activeSuggestionIdx ? '' : undefined}
              data-testid={`${testId}-suggest-${item}`}
              className="dkf-option-item"
              onMouseDown={e => {
                // Keep input focused while committing suggestion
                e.preventDefault()
                commitBatch([item])
              }}
            >
              <span style={{ display: 'inline-flex', alignItems: 'center', gap: '7px' }}>
                <Plus size={13} style={{ color: 'var(--dkf-accent-text)' }} />
                <span className="dkf-option-item__label">{item}</span>
              </span>
            </button>
          ))}
        </div>
      ) : null}
    </div>
  )
}
