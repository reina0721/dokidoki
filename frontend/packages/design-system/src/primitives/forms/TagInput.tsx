import { useRef, useState, type KeyboardEvent } from 'react'
import { Tag } from '../display/Tag.tsx'

export interface TagInputProps {
  readonly tags: readonly string[]
  readonly onTagsChange: (next: string[]) => void
  readonly placeholder?: string
  readonly maxTags?: number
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
 * - Adds tags on `Enter` or `,` with full CJK IME composition protection.
 * - Removes last tag on `Backspace` when input draft is empty.
 */
export function TagInput({
  tags,
  onTagsChange,
  placeholder = '输入标签后按回车添加…',
  maxTags = 12,
  disabled = false,
  removeTagLabel = 'Remove tag',
  ariaLabel = 'Tag input',
  testId = 'tag-input',
}: TagInputProps) {
  const [draft, setDraft] = useState('')
  const inputRef = useRef<HTMLInputElement>(null)
  const compositionEndedAtRef = useRef(0)

  const commitDraft = (raw: string) => {
    const clean = normalizeTag(raw)
    if (!clean) {
      setDraft('')
      return
    }
    if (tags.includes(clean) || tags.length >= maxTags) {
      setDraft('')
      return
    }
    onTagsChange([...tags, clean])
    setDraft('')
  }

  const handleKeyDown = (event: KeyboardEvent<HTMLInputElement>) => {
    const nativeEvent = event.nativeEvent as globalThis.KeyboardEvent
    const recentlyEndedIme = performance.now() - compositionEndedAtRef.current < 16
    if (nativeEvent.isComposing || event.keyCode === 229 || recentlyEndedIme) return

    if (event.key === 'Enter' || event.key === ',') {
      event.preventDefault()
      commitDraft(draft)
    } else if (event.key === 'Backspace' && draft.length === 0 && tags.length > 0) {
      event.preventDefault()
      onTagsChange(tags.slice(0, -1))
    }
  }

  return (
    <div
      data-testid={testId}
      className="dkf-tag-input"
      onClick={() => {
        if (!disabled) inputRef.current?.focus()
      }}
    >
      {tags.map(tag => (
        <Tag
          key={tag}
          removable={!disabled}
          removeLabel={`${removeTagLabel} ${tag}`}
          onRemove={() => onTagsChange(tags.filter(t => t !== tag))}
        >
          {tag}
        </Tag>
      ))}
      {tags.length < maxTags ? (
        <input
          ref={inputRef}
          type="text"
          value={draft}
          disabled={disabled}
          placeholder={tags.length === 0 ? placeholder : ''}
          aria-label={ariaLabel}
          data-testid={`${testId}-entry`}
          className="dkf-tag-input__entry"
          onChange={e => setDraft(e.target.value)}
          onCompositionEnd={() => {
            compositionEndedAtRef.current = performance.now()
          }}
          onKeyDown={handleKeyDown}
          onBlur={() => {
            if (draft.trim()) commitDraft(draft)
          }}
        />
      ) : null}
      <span className="dkf-field__stripe" aria-hidden="true" />
    </div>
  )
}
