import { useState, type ReactElement } from 'react'
import { useDesignSystemMessages } from '../control-contract.ts'
import { ScrollArea } from '../navigation/ScrollArea.tsx'
import { TabBar } from '../navigation/TabBar.tsx'
import { Flyout, type PopoverPlacementSide } from './Popover.tsx'

export type EmojiKaomojiCategory = 'kaomoji' | 'sparkle' | 'emoji' | 'recent'

const KAOMOJI_PRESETS: Record<Exclude<EmojiKaomojiCategory, 'recent'>, readonly string[]> = {
  kaomoji: [
    'ヾ(≧▽≦*)o',
    'φ(*￣0￣)',
    '(≧∇≦)ﾉ',
    '(*^▽^*)',
    '(｡･ω･｡)ﾉ♡',
    '(☆▽☆)',
    'ヾ(✿ﾟ▽ﾟ)ノ',
    '(๑•̀ㅂ•́)و✧',
    '(つ´ω`)つ',
    '(⁄ ⁄•⁄ω⁄•⁄ ⁄)',
    '∑(っ°Д°;)っ',
    '(´;ω;`)',
    '(￣▽￣)~*',
    '_(:з」∠)_',
    '(；´д｀)ゞ',
  ],
  sparkle: [
    '\\(^o^)/~',
    '✧*｡٩(ˊᗜˋ*)و✧*｡',
    '(ﾉ◕ヮ◕)ﾉ*:･ﾟ✧',
    '٩(๑>◡<๑)۶',
    "(〃'▽'〃)",
    '(❁´◡`❁)',
    "(●'◡'●)ﾉ♥",
    '♪(^∇^*)',
    'o(*≧▽≦)ツ',
    '☆*: .｡. o(≧▽≦)o .｡.:*☆',
    '╰(*°▽°*)╯',
    '(ﾉ´ヮ`)ﾉ*: ･ﾟ',
  ],
  emoji: [
    '🌸',
    '✨',
    '🎉',
    '💖',
    '🔥',
    '😭',
    '🥰',
    '🤣',
    '👍',
    '🙏',
    '🌟',
    '🎀',
    '🍰',
    '🍵',
    '🎵',
    '🎨',
    '📺',
    '🐱',
  ],
}

const INITIAL_RECENT = ['ヾ(≧▽≦*)o', '🌸', '✨', '(๑•̀ㅂ•́)و✧', '🎉', '(*^▽^*)']

export interface EmojiKaomojiPickerProps {
  readonly trigger: ReactElement
  readonly onSelect: (token: string) => void
  readonly closeOnSelect?: boolean
  readonly side?: PopoverPlacementSide
  readonly align?: 'start' | 'center' | 'end'
  readonly tabLabels?: {
    readonly kaomoji?: string
    readonly sparkle?: string
    readonly emoji?: string
    readonly recent?: string
  }
  readonly ariaLabel?: string
  readonly open?: boolean
  readonly onOpenChange?: (open: boolean) => void
  readonly testId?: string
}

/**
 * KIRAKIRA-Cerasus `FlyoutKaomoji.vue`-inspired tabbed Kaomoji & Emoji flyout picker:
 * - Zero outer borders, smooth sliding category TabBar, custom thin ScrollArea, and recent history memory.
 */
export function EmojiKaomojiPicker({
  trigger,
  onSelect,
  closeOnSelect = false,
  side = 'auto',
  align = 'start',
  tabLabels,
  ariaLabel = 'Emoji and Kaomoji categories',
  open: controlledOpen,
  onOpenChange,
  testId = 'kaomoji-picker',
}: EmojiKaomojiPickerProps) {
  const messages = useDesignSystemMessages()
  const [uncontrolledOpen, setUncontrolledOpen] = useState(false)
  const isOpen = controlledOpen ?? uncontrolledOpen
  const setOpen = (next: boolean) => {
    setUncontrolledOpen(next)
    onOpenChange?.(next)
  }

  const [tab, setTab] = useState<EmojiKaomojiCategory>('kaomoji')
  const [recent, setRecent] = useState<readonly string[]>(INITIAL_RECENT)

  const items = tab === 'recent' ? recent : KAOMOJI_PRESETS[tab]
  const isEmojiGrid = tab === 'emoji'

  const handlePick = (token: string) => {
    setRecent(prev => [token, ...prev.filter(x => x !== token)].slice(0, 12))
    onSelect(token)
    if (closeOnSelect) {
      setOpen(false)
    }
  }

  return (
    <Flyout
      trigger={trigger}
      open={isOpen}
      onOpenChange={setOpen}
      side={side}
      align={align}
      noPadding
      testId={testId}
    >
      <div className="dkf-kaomoji-picker">
        <div className="dkf-kaomoji-picker__tabs">
          <TabBar
            ariaLabel={ariaLabel}
            value={tab}
            onValueChange={id => setTab(id)}
            items={[
              { id: 'kaomoji', label: tabLabels?.kaomoji ?? messages.kaomojiTab },
              { id: 'sparkle', label: tabLabels?.sparkle ?? messages.sparkleTab },
              { id: 'emoji', label: tabLabels?.emoji ?? messages.emojiTab },
              { id: 'recent', label: tabLabels?.recent ?? messages.recentTab },
            ]}
          />
        </div>
        <ScrollArea maxHeight={208}>
          <div
            className={[
              'dkf-kaomoji-picker__grid',
              isEmojiGrid ? 'dkf-kaomoji-picker__grid--emoji' : null,
            ]
              .filter(Boolean)
              .join(' ')}
          >
            {items.map(token => (
              <button
                key={token}
                type="button"
                title={token}
                data-testid={`${testId}-item`}
                className="dkf-kaomoji-btn"
                style={isEmojiGrid ? { fontSize: '18px' } : undefined}
                onClick={() => handlePick(token)}
              >
                {token}
              </button>
            ))}
          </div>
        </ScrollArea>
      </div>
    </Flyout>
  )
}
