import type { CoverSceneId } from '@dokidoki/design-system'
import type { SupportedLocale } from '@dokidoki/i18n'

export type FamilySectionId =
  | 'actions'
  | 'choreography'
  | 'temporal'
  | 'forms'
  | 'selection'
  | 'navigation'
  | 'overlays'
  | 'feedback'
  | 'display'

export interface PlaygroundSectionProps {
  readonly globalDisabled: boolean
  readonly stressMode: boolean
}

export const LOCALE_LABELS: Record<SupportedLocale, string> = {
  'zh-Hans': '简体中文',
  'zh-Hant': '繁體中文',
  en: 'English',
  ja: '日本語',
  ko: '한국어',
}

export const CREATOR_OPTIONS = [
  { value: 'hoshino', label: '@星野绘梨香', subtitle: '手书动画 · 12.8万关注', keywords: ['anime', 'erika'] },
  { value: 'aoisynth', label: '@AoiSynth', subtitle: '合成器与独立电子乐 · 8.4万关注', keywords: ['music', 'synth'] },
  { value: 'shiraha', label: '@白羽插画铺', subtitle: '透明水彩与角色设定 · 6.1万关注', keywords: ['illust', 'art'] },
  { value: 'rhythm', label: '@律动观测站', subtitle: '音MAD与视觉剪辑 · 19.3万关注', keywords: ['otomad'] },
  { value: 'pixel', label: '@Pixel Harbor', subtitle: '独立像素音游制作组 · 7.2万关注', keywords: ['game', 'chiptune'] },
] as const

export const STRESS_CREATOR_OPTIONS = [
  {
    value: 'hoshino',
    label: '@สวัสดีชาวโลก · น้ำใสไหลเย็นเห็นตัวปลา',
    subtitle: '泰语上下标组合字符零裁切行高检验',
    keywords: ['thai'],
  },
  {
    value: 'aoisynth',
    label: '@襫禰覕橾襪襱誽覽諄訓 · 鬱驫麤鸞',
    subtitle: '高笔画生僻汉字与多音节字形抗压',
    keywords: ['kanji'],
  },
  {
    value: 'shiraha',
    label: '@Donaudampfschifffahrtsgesellschaftskapitän',
    subtitle: '超长无空格德语复合词自适应换行检验',
    keywords: ['german'],
  },
] as const

export const TAG_SUGGESTIONS = ['手书动画', '透明水彩', '原创编曲', '4K 60fps', '圣地巡礼', '独立音游'] as const
export const ALL_SYNC_KEYS = ['timeline', 'danmakuGuard', 'remixLicense'] as const

export const LIGHTBOX_GALLERY: readonly {
  readonly id: string
  readonly title: string
  readonly subtitle: string
  readonly scene: CoverSceneId
}[] = [
  {
    id: 'gal-sakura',
    title: '春风穿过海边高架线时的第十七封信 · 原画设定稿',
    subtitle: '星野绘梨香 · 3840 × 2160 · 透明水彩厚涂',
    scene: 'sakura-train',
  },
  {
    id: 'gal-clouds',
    title: '盛夏积雨云与草坡画架 · 光影色彩习作',
    subtitle: '白羽插画铺 · 3840 × 2160 · 清透光感研究',
    scene: 'atelier-clouds',
  },
  {
    id: 'gal-sea',
    title: '夏岛灯塔巡礼 · 午后海风与白帆分镜',
    subtitle: '凪砂映像 · 3840 × 2160 · 胶片色调',
    scene: 'summer-sea',
  },
]
