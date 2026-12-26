import type { CoverSceneId } from '@dokidoki/design-system'
import type {
  CircleFlair,
  CircleJoinMode,
  CircleModLog,
  CirclePost,
} from '../api/circles-api.ts'

export interface SeedCircleBundle {
  readonly circleId: string
  readonly slug: string
  readonly name: string
  readonly category: 'game' | 'music' | 'tech' | 'anime' | 'art'
  readonly joinMode: CircleJoinMode
  readonly description: string
  readonly rules: string
  readonly memberCount: number
  readonly postCount: number
  readonly scene: CoverSceneId
  readonly flairs: readonly CircleFlair[]
  readonly posts: readonly CirclePost[]
  readonly modLogs: readonly CircleModLog[]
}

export interface StudioUpgradeHandoffPayload {
  readonly circleId: string
  readonly circleSlug: string
  readonly circleName: string
  readonly joinMode: CircleJoinMode
  readonly flairId: string
  readonly flairName: string
  readonly templateValues: Readonly<Record<string, string>>
  readonly circleOnly: boolean
  readonly title: string
  readonly markdown: string
  readonly updatedAt: number
}

export const SEED_CIRCLES: readonly SeedCircleBundle[] = [
  {
    circleId: 'circle-godot-atelier',
    slug: 'godot-atelier',
    name: 'Godot 与独立音游工坊',
    category: 'game',
    joinMode: 'open',
    description: '围绕 Godot 4 渲染管线、音频采样时钟偏移校准、着色器手感与独立音游谱面编辑器的同好制作圈。',
    rules: '1. 求助帖请选择「排障求助」版块并填写引擎版本与运行平台；\n2. 涉及剧情拆解请使用剧透折叠块保护；\n3. 附带工程包请使用受控附件卡片并核对 SHA-256。',
    memberCount: 4820,
    postCount: 316,
    scene: 'chiptune-night',
    flairs: [
      {
        flairId: 'flair-godot-debug',
        circleId: 'circle-godot-atelier',
        name: '排障求助',
        description: '音频缓冲、帧率抖动与跨端导出排障',
        sortOrder: 1,
        templateFields: [
          { key: '引擎版本', label: '引擎版本', type: 'text', required: true },
          { key: '运行平台', label: '运行平台', type: 'text', required: true },
        ],
        createdAt: '2026-03-01T08:00:00Z',
        updatedAt: '2026-03-01T08:00:00Z',
      },
      {
        flairId: 'flair-godot-devlog',
        circleId: 'circle-godot-atelier',
        name: '开发日志',
        description: '里程碑复盘、渲染实验与试玩包发布',
        sortOrder: 2,
        templateFields: [
          { key: '项目阶段', label: '项目阶段', type: 'text', required: false },
        ],
        createdAt: '2026-03-01T08:00:00Z',
        updatedAt: '2026-03-01T08:00:00Z',
      },
    ],
    posts: [
      {
        postId: 'art-cv10042',
        articleNo: 10042,
        shortCode: 'DA1k9mPq7Vx2',
        circleId: 'circle-godot-atelier',
        flairId: 'flair-godot-debug',
        circleOnly: false,
        authorUid: 1024,
        author: { uid: 1024, nickname: 'PixelHarbor', username: 'pixelharbor' },
        title: '音游音频时钟抗抖动推导：用最小二乘漂移补偿把判定方差压到 0.4ms 以内',
        body: '针对 WASAPI / PipeWire 混音回调抖动，给出带 LaTeX 推导与 Go/GDScript 双实现的代码卡片及测试谱面附件。',
        templateValues: { 引擎版本: 'Godot 4.4', 运行平台: 'Linux PipeWire' },
        mediaKeys: [],
        tagIds: [1, 2],
        status: 'active',
        pinned: true,
        essence: true,
        essenceCategory: '核心音频工程',
        locked: false,
        replyCount: 48,
        likeCount: 312,
        viewCount: 5490,
        hotScore: 98.4,
        lastRepliedAt: '2026-04-15T11:20:00Z',
        createdAt: '2026-04-14T09:10:00Z',
        updatedAt: '2026-04-15T11:20:00Z',
      },
      {
        postId: 'art-cv10051',
        articleNo: 10051,
        shortCode: 'DA1r4Wz8Bn3K',
        circleId: 'circle-godot-atelier',
        flairId: 'flair-godot-devlog',
        circleOnly: false,
        authorUid: 1088,
        author: { uid: 1088, nickname: '星港谱面师', username: 'starlight_chart' },
        title: '轨道下落曲线与按键触底光晕反馈的 60/120Hz 双帧率手感盲测记录',
        body: '整理了 32 位音游同好在零延迟触底收影与悬空阴影两种方案下的准确率对比数据表。',
        templateValues: { 项目阶段: 'Beta 公开测试' },
        mediaKeys: [],
        tagIds: [3],
        status: 'active',
        pinned: false,
        essence: false,
        locked: false,
        replyCount: 19,
        likeCount: 146,
        viewCount: 2180,
        hotScore: 84.2,
        lastRepliedAt: '2026-04-15T10:05:00Z',
        createdAt: '2026-04-14T16:40:00Z',
        updatedAt: '2026-04-15T10:05:00Z',
      },
    ],
    modLogs: [
      {
        logId: 'modlog-1',
        circleId: 'circle-godot-atelier',
        actorUid: 1024,
        actor: { uid: 1024, nickname: 'PixelHarbor' },
        action: 'post.essence',
        targetType: 'article',
        targetId: 'cv10042',
        reason: '完整推导 + 可复现测试工程包，收入核心音频工程精华库',
        createdAt: '2026-04-14T12:00:00Z',
      },
    ],
  },
  {
    circleId: 'circle-shader-lab',
    slug: 'shader-graphics-lab',
    name: '清透水面与二次元渲染研究室',
    category: 'tech',
    joinMode: 'quiz',
    description: '专注 NPR 三渲二卡通着色、水彩边缘明度留白、浅滩焦散折射与浏览器 WebGPU 实验。',
    rules: '1. 论文复现帖建议附带公式推导与 Mermaid 管线图；\n2. 引用他人材质节点请注明原作者。',
    memberCount: 3690,
    postCount: 241,
    scene: 'summer-sea',
    flairs: [
      {
        flairId: 'flair-shader-paper',
        circleId: 'circle-shader-lab',
        name: '论文与推导',
        description: '图形学公式拆解与着色器复现',
        sortOrder: 1,
        templateFields: [
          { key: '渲染管线', label: '渲染管线', type: 'text', required: true },
        ],
        createdAt: '2026-03-02T08:00:00Z',
        updatedAt: '2026-03-02T08:00:00Z',
      },
    ],
    posts: [
      {
        postId: 'art-cv10064',
        articleNo: 10064,
        shortCode: 'DA1m7Yt5Qp9H',
        circleId: 'circle-shader-lab',
        flairId: 'flair-shader-paper',
        circleOnly: false,
        authorUid: 2048,
        author: { uid: 2048, nickname: 'KiraLab', username: 'kiralab' },
        title: '在纯白画布下保持通透色彩：OKLab 明度钳制与双层光学亚克力合成器开销实测',
        body: '从感知均匀色彩空间出发，推导局部封面提色边界与静态圆角模糊层零重绘准则。',
        templateValues: { 渲染管线: 'WebGPU + CSS Compositor' },
        mediaKeys: [],
        tagIds: [4],
        status: 'active',
        pinned: true,
        essence: true,
        locked: false,
        replyCount: 34,
        likeCount: 289,
        viewCount: 4120,
        hotScore: 93.1,
        lastRepliedAt: '2026-04-15T09:45:00Z',
        createdAt: '2026-04-13T20:15:00Z',
        updatedAt: '2026-04-15T09:45:00Z',
      },
    ],
    modLogs: [],
  },
  {
    circleId: 'circle-sakuga-notes',
    slug: 'anime-sakuga-study',
    name: '手书与原画律动阅片室',
    category: 'anime',
    joinMode: 'open',
    description: '逐帧拆解日系动画 OP 字卡呼吸感、一拍三作画张力、摄影柔光叠层与圣地巡礼机位考据。',
    rules: '1. 当季新番核心转折请开启折叠剧透开关；\n2. 鼓励使用视频时间码空降内嵌卡对照分镜。',
    memberCount: 6240,
    postCount: 518,
    scene: 'sakura-train',
    flairs: [
      {
        flairId: 'flair-sakuga-frame',
        circleId: 'circle-sakuga-notes',
        name: '分镜考据',
        description: '逐帧律动与摄影后期分析',
        sortOrder: 1,
        templateFields: [
          { key: '作品名称', label: '作品名称', type: 'text', required: true },
        ],
        createdAt: '2026-03-03T08:00:00Z',
        updatedAt: '2026-03-03T08:00:00Z',
      },
    ],
    posts: [
      {
        postId: 'art-cv10079',
        articleNo: 10079,
        shortCode: 'DA1v2Cx6Nj8L',
        circleId: 'circle-sakuga-notes',
        flairId: 'flair-sakuga-frame',
        circleOnly: false,
        authorUid: 3012,
        author: { uid: 3012, nickname: '澄空视觉组', username: 'sumisora' },
        title: '高架线列车擦肩瞬间的摄影散景与片头微斜切字卡节奏拆解（附 01:30 空降分镜）',
        body: '结合内嵌视频 01:30 空降片段与时间轴表格，拆解水彩背景多层视差滚动速度比。',
        templateValues: { 作品名称: '春风高架线 第十七封信' },
        mediaKeys: [],
        tagIds: [5],
        status: 'active',
        pinned: false,
        essence: true,
        locked: false,
        replyCount: 27,
        likeCount: 235,
        viewCount: 3680,
        hotScore: 90.6,
        lastRepliedAt: '2026-04-15T08:12:00Z',
        createdAt: '2026-04-13T14:20:00Z',
        updatedAt: '2026-04-15T08:12:00Z',
      },
    ],
    modLogs: [],
  },
  {
    circleId: 'circle-synth-harbor',
    slug: 'vocaloid-synth-harbor',
    name: '深夜合成器与虚拟歌姬编曲港',
    category: 'music',
    joinMode: 'invite_private',
    description: '受邀创作者与混音师的干声分轨互评、合成器音色包交流与母带响度实验圈（私密邀请制）。',
    rules: '本圈为私密受邀圈，圈内试听分轨与帖子默认锁定为仅圈内成员可见。',
    memberCount: 740,
    postCount: 129,
    scene: 'starlight-live',
    flairs: [
      {
        flairId: 'flair-synth-patch',
        circleId: 'circle-synth-harbor',
        name: '音色与分轨',
        description: '合成器预设与混音工程互评',
        sortOrder: 1,
        templateFields: [
          { key: '宿主与音源', label: '宿主与音源', type: 'text', required: false },
        ],
        createdAt: '2026-03-04T08:00:00Z',
        updatedAt: '2026-03-04T08:00:00Z',
      },
    ],
    posts: [],
    modLogs: [],
  },
]

export function findSeedCircle(circleRef: string): SeedCircleBundle | undefined {
  const clean = circleRef.trim().toLowerCase()
  return SEED_CIRCLES.find(
    c => c.circleId.toLowerCase() === clean || c.slug.toLowerCase() === clean,
  )
}
