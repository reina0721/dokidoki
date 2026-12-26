import type {
  CoverSceneId,
  RichDocumentAccessGate,
  RichDocumentAttachmentItem,
  RichDocumentBlock,
  RichDocumentEmbedCard,
  RichDocumentTocItem,
} from '@dokidoki/design-system'
import type { ArticleVisibility } from '../api/articles-api.ts'

export interface SeedArticleCircleMountOption {
  readonly circleId: string
  readonly slug: string
  readonly name: string
  readonly joinMode: 'open' | 'quiz' | 'application' | 'invite_private'
  readonly flairs: readonly {
    readonly flairId: string
    readonly name: string
    readonly templateFields: readonly {
      readonly key: string
      readonly label: string
      readonly required: boolean
      readonly placeholder: string
    }[]
  }[]
}

export interface SeedCollaboratorRecord {
  readonly uid: number
  readonly nickname: string
  readonly roleLabel: string
  readonly status: 'accepted' | 'pending'
  readonly seed: 'pink' | 'blue' | 'purple' | 'green' | 'amber'
}

export interface SeedMarginAnnotation {
  readonly annotationId: string
  readonly articleId: string
  readonly blockId: string
  readonly authorName: string
  readonly authorSeed: 'pink' | 'blue' | 'purple' | 'green' | 'amber'
  readonly quoteText?: string
  readonly body: string
  readonly createdAt: string
}

export interface SeedMainComment {
  readonly commentId: string
  readonly articleId: string
  readonly floorNo: number
  readonly authorUid: number
  readonly authorName: string
  readonly authorSeed: 'pink' | 'blue' | 'purple' | 'green' | 'amber'
  readonly isAuthor: boolean
  readonly sage: boolean
  readonly body: string
  readonly likeCount: number
  readonly createdAt: string
}

export interface SeedRevisionDiffEntry {
  readonly revisionNo: number
  readonly changeNote: string
  readonly createdAt: string
  readonly authorName: string
  readonly addedCount: number
  readonly modifiedCount: number
  readonly removedCount: number
  readonly diffItems: readonly {
    readonly blockId: string
    readonly kind: 'added' | 'modified' | 'removed'
    readonly beforeText?: string
    readonly afterText?: string
  }[]
}

export interface SeedErrataRecord {
  readonly errataId: string
  readonly articleId: string
  readonly publicCode: string
  readonly articleTitle: string
  readonly revisionNo: number
  readonly blockId: string
  readonly proposerName: string
  readonly originalText: string
  readonly suggestedText: string
  readonly reason: string
  readonly status: 'pending' | 'accepted'
  readonly createdAt: string
}

export interface SeedHighlightNote {
  readonly noteId: string
  readonly articleRef: string
  readonly publicCode: string
  readonly articleTitle: string
  readonly blockId?: string
  readonly quoteText: string
  readonly createdAt: string
}

export interface SeedArticleBundle {
  readonly articleId: string
  readonly articleNo: number
  readonly shortCode: string
  readonly publicCode: string
  readonly title: string
  readonly subtitle?: string
  readonly summary: string
  readonly scene: CoverSceneId
  readonly showFeedCover?: boolean
  readonly circle?: {
    readonly circleId: string
    readonly slug: string
    readonly name: string
    readonly flairId: string
    readonly flairName: string
    readonly joinMode: 'open' | 'quiz' | 'application' | 'invite_private'
    readonly circleOnly: boolean
    readonly templateValues: Readonly<Record<string, string>>
  }
  readonly author: {
    readonly uid: number
    readonly nickname: string
    readonly seed: 'pink' | 'blue' | 'purple' | 'green' | 'amber'
  }
  readonly collaborators: readonly SeedCollaboratorRecord[]
  readonly tags: readonly string[]
  readonly wordCount: number
  readonly readingMinutes: number
  readonly pinned: boolean
  readonly essence: boolean
  readonly hasMath: boolean
  readonly hasCode: boolean
  readonly visibility: ArticleVisibility
  readonly unlockPassword?: string
  readonly accessGate?: RichDocumentAccessGate
  readonly currentRevision: number
  readonly workingDraftVersion: number
  readonly hasUnpublishedDraft: boolean
  readonly replyCount: number
  readonly annotationCount: number
  readonly likeCount: number
  readonly favoriteCount: number
  readonly viewCount: number
  readonly hotScore: number
  readonly lastRepliedAt: string
  readonly publishedAt: string
  readonly followingFeed?: boolean
  readonly anthology?: {
    readonly anthologyId: string
    readonly title: string
    readonly chapterOrder: number
    readonly totalChapters: number
    readonly prevRef?: string
    readonly prevTitle?: string
    readonly nextRef?: string
    readonly nextTitle?: string
  }
  readonly toc: readonly RichDocumentTocItem[]
  readonly blocks: readonly RichDocumentBlock[]
  readonly previewBlocks?: readonly RichDocumentBlock[]
  readonly attachments: readonly RichDocumentAttachmentItem[]
  readonly embeddedCards: readonly RichDocumentEmbedCard[]
  readonly revisions: readonly SeedRevisionDiffEntry[]
  readonly comments: readonly SeedMainComment[]
  readonly annotations: readonly SeedMarginAnnotation[]
}

export interface SeedAnthologyBundle {
  readonly anthologyId: string
  readonly title: string
  readonly description: string
  readonly authorName: string
  readonly authorSeed: 'pink' | 'blue' | 'purple' | 'green' | 'amber'
  readonly scene: CoverSceneId
  readonly subscriberCount: number
  readonly updatedAt: string
  readonly chapterRefs: readonly string[]
}

export interface SeedCollaborationInvite {
  readonly inviteId: string
  readonly articleId: string
  readonly publicCode: string
  readonly articleTitle: string
  readonly inviterName: string
  readonly roleLabel: string
  readonly status: 'pending' | 'accepted' | 'declined'
}

export const SEED_CIRCLE_MOUNT_OPTIONS: readonly SeedArticleCircleMountOption[] = [
  {
    circleId: 'circle-godot-atelier',
    slug: 'godot-atelier',
    name: 'Godot 与独立音游工坊',
    joinMode: 'open',
    flairs: [
      {
        flairId: 'flair-godot-debug',
        name: '排障求助',
        templateFields: [
          { key: '引擎版本', label: '引擎版本', required: true, placeholder: '如 Godot 4.4' },
          { key: '运行平台', label: '运行平台', required: true, placeholder: '如 Linux PipeWire' },
        ],
      },
      {
        flairId: 'flair-godot-devlog',
        name: '开发日志',
        templateFields: [
          { key: '项目阶段', label: '项目阶段', required: false, placeholder: '如 Alpha 试玩' },
        ],
      },
    ],
  },
  {
    circleId: 'circle-shader-lab',
    slug: 'shader-graphics-lab',
    name: '清透水面与二次元渲染研究室',
    joinMode: 'quiz',
    flairs: [
      {
        flairId: 'flair-shader-paper',
        name: '论文与推导',
        templateFields: [
          { key: '渲染管线', label: '渲染管线', required: true, placeholder: '如 WebGPU / Forward+' },
        ],
      },
    ],
  },
  {
    circleId: 'circle-sakuga-notes',
    slug: 'anime-sakuga-study',
    name: '手书与原画律动阅片室',
    joinMode: 'open',
    flairs: [
      {
        flairId: 'flair-sakuga-frame',
        name: '分镜考据',
        templateFields: [
          { key: '作品名称', label: '作品名称', required: true, placeholder: '如 春风高架线' },
        ],
      },
    ],
  },
  {
    circleId: 'circle-synth-harbor',
    slug: 'vocaloid-synth-harbor',
    name: '深夜合成器与虚拟歌姬编曲港',
    joinMode: 'invite_private',
    flairs: [
      {
        flairId: 'flair-synth-patch',
        name: '音色与分轨',
        templateFields: [
          { key: '宿主与音源', label: '宿主与音源', required: false, placeholder: '如 Reaper + Vital' },
        ],
      },
    ],
  },
]

export const SEED_ARTICLES: readonly SeedArticleBundle[] = [
  {
    articleId: 'art-cv10042',
    articleNo: 10042,
    shortCode: 'DA1k9mPq7Vx2',
    publicCode: 'cv10042',
    title: '音游音频时钟抗抖动推导：用最小二乘漂移补偿把判定方差压到 0.4ms 以内',
    subtitle: '跨越 WASAPI 与 Linux PipeWire 混音回调抖动的单调采样时钟滤波方案与工程复现包',
    summary:
      '针对跨平台混音器回调间隔抖动导致音游 Perfect 判定漂移的问题，推导滑动窗口最小二乘线性回归时钟，并提供 Go 与 GDScript 双端代码及基准谱面工程附件。',
    scene: 'chiptune-night',
    showFeedCover: false,
    circle: {
      circleId: 'circle-godot-atelier',
      slug: 'godot-atelier',
      name: 'Godot 与独立音游工坊',
      flairId: 'flair-godot-debug',
      flairName: '排障求助',
      joinMode: 'open',
      circleOnly: false,
      templateValues: {
        引擎版本: 'Godot 4.4',
        运行平台: 'Linux PipeWire',
      },
    },
    author: {
      uid: 1024,
      nickname: 'PixelHarbor',
      seed: 'blue',
    },
    collaborators: [
      {
        uid: 2010,
        nickname: 'AoiSynth',
        roleLabel: 'DSP 采样实测',
        status: 'accepted',
        seed: 'purple',
      },
    ],
    tags: ['音频时钟', 'Godot4', '最小二乘推导', '独立音游'],
    wordCount: 3420,
    readingMinutes: 9,
    pinned: true,
    essence: true,
    hasMath: true,
    hasCode: true,
    visibility: 'public',
    currentRevision: 2,
    workingDraftVersion: 3,
    hasUnpublishedDraft: true,
    replyCount: 48,
    annotationCount: 3,
    likeCount: 312,
    favoriteCount: 184,
    viewCount: 5490,
    hotScore: 98.4,
    lastRepliedAt: '2026-04-15 11:20',
    publishedAt: '2026-04-14 09:10',
    followingFeed: true,
    anthology: {
      anthologyId: 'anth-indie-audio-craft',
      title: '独立音游低延迟音频与手感工程手记',
      chapterOrder: 1,
      totalChapters: 2,
      nextRef: 'cv10088',
      nextTitle: '第二章：混音总线动态限幅与谱面打击声零削波母带笔记',
    },
    toc: [
      { id: 'blk-10042-h1', blockId: 'blk-10042-h1', level: 2, text: '一、为什么裸读混音缓冲区游标会抖动' },
      { id: 'blk-10042-h2', blockId: 'blk-10042-h2', level: 2, text: '二、滑动窗口最小二乘时钟拟合推导' },
      { id: 'blk-10042-h3', blockId: 'blk-10042-h3', level: 2, text: '三、无锁环形队列时钟校准实现与实测对比' },
    ],
    blocks: [
      {
        id: 'blk-10042-h1',
        type: 'heading',
        level: 2,
        text: '一、为什么裸读混音缓冲区游标会抖动',
      },
      {
        id: 'blk-10042-p1',
        type: 'paragraph',
        text: '在 120Hz 渲染循环中直接读取音频线程上报的 `playbackPosition` 时，操作系统声卡中断往往以 $2.67\\text{ ms} \\sim 10\\text{ ms}$ 的离散块推进[^1]。若直接将该阶梯值喂给音符下落插值器，高速谱面会出现肉眼可见的微颤，隐藏彩蛋测试曲 ||星港零号高速练习曲|| 尤为明显。',
      },
      {
        id: 'blk-10042-call1',
        type: 'callout',
        calloutKind: 'important',
        title: '单调时钟铁律',
        text: '谱面渲染线程严禁向后回退音频时间戳：即便发生声卡欠载重同步，视觉时间轴也应通过斜率微调平滑收敛，而非瞬移跳帧。',
      },
      {
        id: 'blk-10042-h2',
        type: 'heading',
        level: 2,
        text: '二、滑动窗口最小二乘时钟拟合推导',
      },
      {
        id: 'blk-10042-math1',
        type: 'math_block',
        text: '\\hat{t}_{\\text{audio}}(t) = \\bar{y} + \\frac{\\sum_{i=1}^{N}(x_i - \\bar{x})(y_i - \\bar{y})}{\\sum_{i=1}^{N}(x_i - \\bar{x})^2}(t - \\bar{x})',
      },
      {
        id: 'blk-10042-merm1',
        type: 'mermaid',
        text: 'flowchart LR\n  A["PipeWire 声卡中断"] --> B["无锁采样对 (x_i, y_i)"]\n  B --> C["32 点滑动最小二乘拟合"]\n  C --> D["单调斜率钳制输出"]',
      },
      {
        id: 'blk-10042-h3',
        type: 'heading',
        level: 2,
        text: '三、无锁环形队列时钟校准实现与实测对比',
      },
      {
        id: 'blk-10042-code1',
        type: 'code',
        language: 'go',
        filename: 'audio_clock_estimator.go',
        highlightLines: '3-6',
        text: 'func (e *ClockEstimator) PredictAudioSec(monoNowSec float64) float64 {\n\tslope, intercept := e.fitWindowLeastSquares()\n\tclampedSlope := math.Max(0.998, math.Min(1.002, slope))\n\testimated := clampedSlope*monoNowSec + intercept\n\tif estimated < e.lastEmittedSec {\n\t\treturn e.lastEmittedSec\n\t}\n\te.lastEmittedSec = estimated\n\treturn estimated\n}',
      },
      {
        id: 'blk-10042-tbl1',
        type: 'table',
        headers: ['音频后端', '裸游标标准差', '拟合后标准差', '120Hz 掉帧率'],
        alignments: ['left', 'right', 'right', 'right'],
        rows: [
          ['Linux PipeWire (128f)', '1.84 ms', '0.31 ms', '0.00%'],
          ['Windows WASAPI Shared', '2.46 ms', '0.38 ms', '0.00%'],
          ['macOS CoreAudio (64f)', '0.92 ms', '0.22 ms', '0.00%'],
        ],
      },
      {
        id: 'blk-10042-emb1',
        type: 'embed',
        embedKind: 'video',
        embedId: 'chiptune-odyssey',
        startSeconds: 90,
      },
      {
        id: 'blk-10042-att1',
        type: 'attachment',
        attachmentId: 'att-godot-clock-bench',
      },
      {
        id: 'blk-10042-fn1',
        type: 'footnote_def',
        footnoteId: '1',
        text: '采样窗口取最近 N = 32 次非重复音频硬件周期上报，内存占用仅 512 Bytes。',
      },
    ],
    attachments: [
      {
        attachmentId: 'att-godot-clock-bench',
        articleId: 'art-cv10042',
        filename: 'godot4-audio-clock-bench-v2.zip',
        mimeType: 'application/zip',
        sizeBytes: 428_910,
        sha256: 'e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855',
        description: '含 Godot 4.4 最小可运行音频延迟校准场景、180BPM 测试谱面与 CSV 采样脚本',
        downloadCount: 419,
      },
    ],
    embeddedCards: [
      {
        kind: 'video',
        id: 'chiptune-odyssey',
        title: '8-Bit 星际漫游独立音游开发日志与谱面手感调校（空降 01:30 示波器对比）',
        summary: '实拍未滤波阶梯时钟与 32 点最小二乘平滑时钟在 120fps 高速轨道上的对比画面。',
        authorName: 'PixelHarbor',
        available: true,
      },
    ],
    revisions: [
      {
        revisionNo: 2,
        changeNote: '补充斜率钳制区间 [0.998, 1.002] 与 PipeWire 128 frames 实测表格',
        createdAt: '2026-04-15 09:30',
        authorName: 'PixelHarbor',
        addedCount: 1,
        modifiedCount: 1,
        removedCount: 0,
        diffItems: [
          {
            blockId: 'blk-10042-code1',
            kind: 'modified',
            beforeText: 'estimated := slope*monoNowSec + intercept',
            afterText: 'clampedSlope := math.Max(0.998, math.Min(1.002, slope))\nestimated := clampedSlope*monoNowSec + intercept',
          },
          {
            blockId: 'blk-10042-tbl1',
            kind: 'added',
            afterText: '新增 Linux PipeWire / Windows WASAPI / CoreAudio 三平台抖动方差对比表',
          },
        ],
      },
      {
        revisionNo: 1,
        changeNote: '初版发布：最小二乘音频时钟推导与基础基准工程包',
        createdAt: '2026-04-14 09:10',
        authorName: 'PixelHarbor',
        addedCount: 10,
        modifiedCount: 0,
        removedCount: 0,
        diffItems: [],
      },
    ],
    comments: [
      {
        commentId: 'cmt-10042-1',
        articleId: 'art-cv10042',
        floorNo: 1,
        authorUid: 2010,
        authorName: 'AoiSynth',
        authorSeed: 'purple',
        isAuthor: false,
        sage: false,
        body: '已用 SteamDeck 实测附件里的 `godot4-audio-clock-bench-v2.zip`，开启蓝牙耳机休眠唤醒重连时斜率钳制非常稳，没有再出现音符瞬移！',
        likeCount: 46,
        createdAt: '2026-04-14 11:05',
      },
      {
        commentId: 'cmt-10042-2',
        articleId: 'art-cv10042',
        floorNo: 2,
        authorUid: 1024,
        authorName: 'PixelHarbor',
        authorSeed: 'blue',
        isAuthor: true,
        sage: true,
        body: '补充一条细节备忘（开启 Sage 免顶帖以免刷屏圈子首页）：当声卡休眠挂起超过 500ms 恢复时，直接清空 32 点窗口重新冷启动对齐即可。',
        likeCount: 29,
        createdAt: '2026-04-14 14:22',
      },
    ],
    annotations: [
      {
        annotationId: 'ann-10042-1',
        articleId: 'art-cv10042',
        blockId: 'blk-10042-math1',
        authorName: 'KiraLab',
        authorSeed: 'green',
        quoteText: '(x_i - \\bar{x})^2',
        body: '建议先把窗口内的时间戳减去 x_0 做中心化平移，避免双精度浮点在长时运行 72 小时后损失尾数精度。',
        createdAt: '2026-04-14 13:10',
      },
      {
        annotationId: 'ann-10042-2',
        articleId: 'art-cv10042',
        blockId: 'blk-10042-code1',
        authorName: '星港谱面师',
        authorSeed: 'pink',
        body: '0.998 到 1.002 的 ±0.2% 斜率限幅设计太妙了，既能追回时钟漂移又完全听不出变调感。',
        createdAt: '2026-04-14 17:45',
      },
    ],
  },
  {
    articleId: 'art-cv10064',
    articleNo: 10064,
    shortCode: 'DA1m7Yt5Qp9H',
    publicCode: 'cv10064',
    title: '在纯白画布下保持通透色彩：感知均匀色彩明度钳制与双层光学亚克力合成器开销实测',
    subtitle: '为什么全屏铺满淡粉主题雾会让社区发闷发脏，以及静态圆角模糊层的零重绘边界',
    summary:
      '拆解高明度主色在 90% 纯白背景上的视觉透气原理，推导局部封面氛围提取的明度彩度安全盒与双层信笺托盘透光率差值。',
    scene: 'summer-sea',
    showFeedCover: false,
    circle: {
      circleId: 'circle-shader-lab',
      slug: 'shader-graphics-lab',
      name: '清透水面与二次元渲染研究室',
      flairId: 'flair-shader-paper',
      flairName: '论文与推导',
      joinMode: 'quiz',
      circleOnly: false,
      templateValues: {
        渲染管线: 'WebGPU + CSS Compositor',
      },
    },
    author: {
      uid: 2048,
      nickname: 'KiraLab',
      seed: 'green',
    },
    collaborators: [],
    tags: ['色彩感知', '光学亚克力', '合成器性能'],
    wordCount: 2760,
    readingMinutes: 7,
    pinned: false,
    essence: true,
    hasMath: true,
    hasCode: true,
    visibility: 'public',
    currentRevision: 1,
    workingDraftVersion: 1,
    hasUnpublishedDraft: false,
    replyCount: 34,
    annotationCount: 1,
    likeCount: 289,
    favoriteCount: 162,
    viewCount: 4120,
    hotScore: 93.1,
    lastRepliedAt: '2026-04-15 09:45',
    publishedAt: '2026-04-13 20:15',
    followingFeed: true,
    toc: [
      { id: 'blk-10064-h1', blockId: 'blk-10064-h1', level: 2, text: '一、净白画布与局部色彩作用域边界' },
      { id: 'blk-10064-h2', blockId: 'blk-10064-h2', level: 2, text: '二、静态圆角模糊层与离屏遮罩零重算' },
    ],
    blocks: [
      {
        id: 'blk-10064-h1',
        type: 'heading',
        level: 2,
        text: '一、净白画布与局部色彩作用域边界',
      },
      {
        id: 'blk-10064-p1',
        type: 'paragraph',
        text: '当主舞台维持纯净白底而仅在头图或局部横幅内限制彩度 $C \\in [0.06, 0.16]$ 时，高明度角色主色才能呈现出清亮通透的呼吸感。',
      },
      {
        id: 'blk-10064-h2',
        type: 'heading',
        level: 2,
        text: '二、静态圆角模糊层与离屏遮罩零重算',
      },
      {
        id: 'blk-10064-code1',
        type: 'code',
        language: 'glsl',
        filename: 'acrylic_specular_pass.glsl',
        highlightLines: '2-4',
        text: 'vec4 sampleAcrylicTray(vec4 backdrop, vec3 tint, float alpha) {\n  vec3 lifted = mix(backdrop.rgb, tint, alpha);\n  float topHighlight = smoothstep(0.0, 0.02, vUv.y);\n  return vec4(lifted + vec3(0.04) * (1.0 - topHighlight), 1.0);\n}',
      },
    ],
    attachments: [],
    embeddedCards: [],
    revisions: [
      {
        revisionNo: 1,
        changeNote: '初版发布',
        createdAt: '2026-04-13 20:15',
        authorName: 'KiraLab',
        addedCount: 4,
        modifiedCount: 0,
        removedCount: 0,
        diffItems: [],
      },
    ],
    comments: [],
    annotations: [],
  },
  {
    articleId: 'art-cv10079',
    articleNo: 10079,
    shortCode: 'DA1v2Cx6Nj8L',
    publicCode: 'cv10079',
    title: '高架线列车擦肩瞬间的摄影散景与片头微斜切字卡节奏拆解（附 01:30 空降分镜）',
    subtitle: '水彩原画扫描层、前景樱花散景虚化与一拍三律动字距的逐帧对齐笔记',
    summary:
      '结合手书动画《第十七封信》01:30 高架桥交会镜头，统计三层水彩背景视差速率比与片头副标微斜切留白节拍。',
    scene: 'sakura-train',
    showFeedCover: true,
    circle: {
      circleId: 'circle-sakuga-notes',
      slug: 'anime-sakuga-study',
      name: '手书与原画律动阅片室',
      flairId: 'flair-sakuga-frame',
      flairName: '分镜考据',
      joinMode: 'open',
      circleOnly: false,
      templateValues: {
        作品名称: '春风高架线 第十七封信',
      },
    },
    author: {
      uid: 3012,
      nickname: '澄空视觉组',
      seed: 'pink',
    },
    collaborators: [
      {
        uid: 3099,
        nickname: '星野绘梨香',
        roleLabel: '原画分镜授权',
        status: 'accepted',
        seed: 'amber',
      },
    ],
    tags: ['作画考据', '手书动画', '摄影后期', '片头排版'],
    wordCount: 2150,
    readingMinutes: 6,
    pinned: false,
    essence: true,
    hasMath: false,
    hasCode: false,
    visibility: 'public',
    currentRevision: 1,
    workingDraftVersion: 1,
    hasUnpublishedDraft: false,
    replyCount: 27,
    annotationCount: 1,
    likeCount: 235,
    favoriteCount: 148,
    viewCount: 3680,
    hotScore: 90.6,
    lastRepliedAt: '2026-04-15 08:12',
    publishedAt: '2026-04-13 14:20',
    followingFeed: false,
    toc: [
      { id: 'blk-10079-h1', blockId: 'blk-10079-h1', level: 2, text: '一、三层水彩背景视差滚动比' },
      { id: 'blk-10079-h2', blockId: 'blk-10079-h2', level: 2, text: '二、片尾车票彩蛋分镜折叠解析' },
    ],
    blocks: [
      {
        id: 'blk-10079-h1',
        type: 'heading',
        level: 2,
        text: '一、三层水彩背景视差滚动比',
      },
      {
        id: 'blk-10079-p1',
        type: 'paragraph',
        text: '在 01:30 列车驶入海湾高架桥的 48 帧里，远景积雨云层、中景防波堤与近景电线杆采用 `1 : 3.5 : 12` 的横向像素步进比，配合柔和摄影散景让水彩纸纹既保持手绘颗粒又不抢主体轮廓。',
      },
      {
        id: 'blk-10079-emb1',
        type: 'embed',
        embedKind: 'video',
        embedId: 'sakura-express',
        startSeconds: 90,
      },
      {
        id: 'blk-10079-h2',
        type: 'heading',
        level: 2,
        text: '二、片尾车票彩蛋分镜折叠解析',
      },
      {
        id: 'blk-10079-det1',
        type: 'details',
        title: '展开查看第十七封信片尾站台彩蛋考据',
        spoiler: true,
        text: '第 138 张原画右下角站牌编号 04-17 呼应了第一封信寄出的春日午后，车窗倒影里提前出现了第二季的海港灯塔轮廓。',
      },
    ],
    attachments: [],
    embeddedCards: [
      {
        kind: 'video',
        id: 'sakura-express',
        title: '【手书动画】春风穿过海边高架线时的第十七封信（空降 01:30 高架交会分镜）',
        summary: '142 张水彩原画扫描合成，点击直达 01:30 分镜对照段落。',
        authorName: '星野绘梨香',
        available: true,
      },
    ],
    revisions: [],
    comments: [],
    annotations: [],
  },
  {
    articleId: 'art-cv10088',
    articleNo: 10088,
    shortCode: 'DA1p8Lm3Qr5T',
    publicCode: 'cv10088',
    title: '混音总线动态限幅与谱面打击声零削波母带笔记（含口令试读解锁演示）',
    subtitle: '多轨按键采样叠加时的瞬态波峰抑制与响度均衡，输入访问口令 dokidoki 可解锁完整参数表与工程附件',
    summary:
      '当音游高密度四押同时触发打击音效时，简单线性相加会瞬间冲破 0dBFS；本文前半部分公开试读推导软膝限幅器，后半部分含完整母带参数表与受控 PDF 笔记（演示口令：dokidoki）。',
    scene: 'starlight-live',
    showFeedCover: false,
    author: {
      uid: 1024,
      nickname: 'PixelHarbor',
      seed: 'blue',
    },
    collaborators: [],
    tags: ['母带限幅', '音频DSP', '连载专栏', '试读解锁'],
    wordCount: 2480,
    readingMinutes: 7,
    pinned: false,
    essence: false,
    hasMath: true,
    hasCode: true,
    visibility: 'password',
    unlockPassword: 'dokidoki',
    accessGate: {
      locked: true,
      gateKind: 'password',
      previewBlockCount: 3,
      hiddenBlockCount: 4,
      hiddenWordCount: 1620,
      hiddenAttachmentCount: 1,
    },
    currentRevision: 1,
    workingDraftVersion: 1,
    hasUnpublishedDraft: false,
    replyCount: 12,
    annotationCount: 0,
    likeCount: 158,
    favoriteCount: 97,
    viewCount: 1940,
    hotScore: 86.5,
    lastRepliedAt: '2026-04-15 07:30',
    publishedAt: '2026-04-15 06:00',
    followingFeed: true,
    anthology: {
      anthologyId: 'anth-indie-audio-craft',
      title: '独立音游低延迟音频与手感工程手记',
      chapterOrder: 2,
      totalChapters: 2,
      prevRef: 'cv10042',
      prevTitle: '第一章：音游音频时钟抗抖动推导',
    },
    toc: [
      { id: 'blk-10088-h1', blockId: 'blk-10088-h1', level: 2, text: '一、四押打击音并发叠加的瞬态削波机理' },
      { id: 'blk-10088-h2', blockId: 'blk-10088-h2', level: 2, text: '二、软膝前瞻限幅器完整参数矩阵（解锁可见）' },
    ],
    previewBlocks: [
      {
        id: 'blk-10088-h1',
        type: 'heading',
        level: 2,
        text: '一、四押打击音并发叠加的瞬态削波机理',
      },
      {
        id: 'blk-10088-p1',
        type: 'paragraph',
        text: '单颗清脆打击采样的峰值通常定标在 $-4.5\\text{ dBFS}$；当四轨采样在同帧相位对齐叠加时，瞬态峰值可抬升 $+12\\text{ dB}$ 直冲削波区。（提示：在下方试读门禁输入口令 `dokidoki` 即可现场解锁后半部分公式、代码与 PDF 附件。）',
      },
      {
        id: 'blk-10088-call1',
        type: 'callout',
        calloutKind: 'tip',
        title: '服务端物理截断保护',
        text: '未持有效解锁凭据时，试读分界线之后的章节块与附件哈希均在服务端内存中物理剥离，不会随 HTML 或接口载荷下发。',
      },
    ],
    blocks: [
      {
        id: 'blk-10088-h1',
        type: 'heading',
        level: 2,
        text: '一、四押打击音并发叠加的瞬态削波机理',
      },
      {
        id: 'blk-10088-p1',
        type: 'paragraph',
        text: '单颗清脆打击采样的峰值通常定标在 $-4.5\\text{ dBFS}$；当四轨采样在同帧相位对齐叠加时，瞬态峰值可抬升 $+12\\text{ dB}$ 直冲削波区。',
      },
      {
        id: 'blk-10088-call1',
        type: 'callout',
        calloutKind: 'tip',
        title: '服务端物理截断保护',
        text: '口令验证已通过，下方已完整呈现试读分界线后的全部推导块与受控 PDF 附件。',
      },
      {
        id: 'blk-10088-paywall',
        type: 'paywall_divider',
      },
      {
        id: 'blk-10088-h2',
        type: 'heading',
        level: 2,
        text: '二、软膝前瞻限幅器完整参数矩阵（已解锁全文）',
      },
      {
        id: 'blk-10088-math1',
        type: 'math_block',
        text: 'g(x) = \\begin{cases} x, & |x| \\le T \\\\ T + \\frac{\\tanh(k(|x| - T))}{k}, & |x| > T \\end{cases}',
      },
      {
        id: 'blk-10088-att1',
        type: 'attachment',
        attachmentId: 'att-mixer-mastering-pdf',
      },
    ],
    attachments: [
      {
        attachmentId: 'att-mixer-mastering-pdf',
        articleId: 'art-cv10088',
        filename: 'low-latency-hitsound-mastering-notes.pdf',
        mimeType: 'application/pdf',
        sizeBytes: 612_480,
        sha256: '9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08',
        description: '完整 1.5ms 前瞻软膝限幅器滤波系数速查手册（PDF 矢量排版）',
        downloadCount: 126,
      },
    ],
    embeddedCards: [],
    revisions: [],
    comments: [],
    annotations: [],
  },
]

export const SEED_ANTHOLOGIES: readonly SeedAnthologyBundle[] = [
  {
    anthologyId: 'anth-indie-audio-craft',
    title: '独立音游低延迟音频与手感工程手记',
    description: '系统整理跨平台声卡回调滤波、谱面插值单调时钟与高并发打击音效母带限幅的实战连载文集。',
    authorName: 'PixelHarbor',
    authorSeed: 'blue',
    scene: 'chiptune-night',
    subscriberCount: 642,
    updatedAt: '2026-04-15 06:00',
    chapterRefs: ['cv10042', 'cv10088'],
  },
]

export const SEED_COLLAB_INVITES: readonly SeedCollaborationInvite[] = [
  {
    inviteId: 'inv-collab-1',
    articleId: 'art-cv10064',
    publicCode: 'cv10064',
    articleTitle: '在纯白画布下保持通透色彩：感知均匀色彩明度钳制与双层光学亚克力合成器开销实测',
    inviterName: 'KiraLab',
    roleLabel: '多语种字形对比实测',
    status: 'pending',
  },
]

export const SEED_ERRATA_LIST: readonly SeedErrataRecord[] = [
  {
    errataId: 'err-10042-1',
    articleId: 'art-cv10042',
    publicCode: 'cv10042',
    articleTitle: '音游音频时钟抗抖动推导：用最小二乘漂移补偿把判定方差压到 0.4ms 以内',
    revisionNo: 2,
    blockId: 'blk-10042-fn1',
    proposerName: 'KiraLab',
    originalText: '内存占用仅 512 Bytes',
    suggestedText: '双精度采样对 (float64 x 2) 乘 32 点环形缓冲，结构体总内存占用仅 512 Bytes',
    reason: '明确说明 512 Bytes 由 32 组双精度 (monoSec, audioSec) 采样对组成，方便读者核算缓存行对齐。',
    status: 'pending',
    createdAt: '2026-04-15 10:15',
  },
]

export const SEED_HIGHLIGHT_NOTES: readonly SeedHighlightNote[] = [
  {
    noteId: 'hl-seed-1',
    articleRef: 'cv10042',
    publicCode: 'cv10042',
    articleTitle: '音游音频时钟抗抖动推导：用最小二乘漂移补偿把判定方差压到 0.4ms 以内',
    blockId: 'blk-10042-call1',
    quoteText: '即便发生声卡欠载重同步，视觉时间轴也应通过斜率微调平滑收敛，而非瞬移跳帧。',
    createdAt: '2026-04-14 21:30',
  },
]

export const HIGHLIGHT_NOTES_STORAGE_KEY = 'articles:highlights:v1'
export const READER_TYPOGRAPHY_STORAGE_KEY = 'articles:reader-typography:v1'
export const ARTICLE_UNLOCK_STORAGE_PREFIX = 'articles:unlock-token:'
export const CREATED_ARTICLES_STORAGE_KEY = 'articles:created-local:v1'

export function resolveSeedArticle(
  articleRef: string,
  extraArticles: readonly SeedArticleBundle[] = [],
): SeedArticleBundle | undefined {
  const clean = articleRef.trim()
  if (!clean) return undefined
  const lower = clean.toLowerCase()
  const numeric = /^cv(\d+)$/i.exec(clean)?.[1] ?? (/^\d+$/.test(clean) ? clean : null)
  const pool = [...extraArticles, ...SEED_ARTICLES]
  return pool.find(item => {
    if (item.articleId.toLowerCase() === lower) return true
    if (item.publicCode.toLowerCase() === lower) return true
    if (item.shortCode === clean) return true
    if (numeric && item.articleNo === Number(numeric)) return true
    return false
  })
}

export function resolveSeedAnthology(anthologyId: string): SeedAnthologyBundle | undefined {
  const lower = anthologyId.trim().toLowerCase()
  return SEED_ANTHOLOGIES.find(a => a.anthologyId.toLowerCase() === lower)
}
