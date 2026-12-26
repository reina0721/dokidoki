import { useAppShell } from '@dokidoki/app-shell'
import {
  Avatar,
  AvatarGroup,
  Badge,
  Button,
  CodeBlockCard,
  CoverSceneArt,
  Crop,
  Divider,
  EditorialCardSubAction,
  EditorialPostCard,
  ExternalLink,
  Grid,
  ImageCropper,
  Kbd,
  LayoutGrid,
  LayoutList,
  Lightbox,
  MathFormulaView,
  MediaImage,
  MermaidDiagramView,
  Palette,
  SectionHeader,
  Segmented,
  Spoiler,
  Tag,
  ThumbCard,
  ThumbCardCreatorAction,
  Users,
  type ImageCropResult,
  type LightboxItem,
  type ThumbCardLayout,
} from '@dokidoki/design-system'
import { useMemo, useState } from 'react'
import { LIGHTBOX_GALLERY, type PlaygroundSectionProps } from './shared.ts'

const SAMPLE_MEDIA_SVG =
  'data:image/svg+xml;charset=utf-8,' +
  encodeURIComponent(
    "<svg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 640 360'><defs><linearGradient id='sky' x1='0' y1='0' x2='1' y2='1'><stop offset='0%' stop-color='lightpink'/><stop offset='52%' stop-color='lavender'/><stop offset='100%' stop-color='lightskyblue'/></linearGradient></defs><rect width='640' height='360' fill='url(#sky)'/><circle cx='145' cy='112' r='54' fill='white' opacity='0.55'/><path d='M0 265 Q180 215 360 258 T640 238 L640 360 L0 360 Z' fill='white' opacity='0.42'/></svg>",
  )

export function DisplaySection({
  globalDisabled,
  stressMode,
  viewMode,
  onViewModeChange,
}: PlaygroundSectionProps & {
  readonly viewMode: ThumbCardLayout
  readonly onViewModeChange: (next: ThumbCardLayout) => void
}) {
  const { t, effectiveSeedHex, pushToast } = useAppShell()

  const [checkedTags, setCheckedTags] = useState<readonly string[]>(['sakura', 'synth'])
  const [editableTagLabel, setEditableTagLabel] = useState('点击原位改名标签')
  const [removableTagLabel, setRemovableTagLabel] = useState('可改名可移除标签')
  const [removableTagVisible, setRemovableTagVisible] = useState(true)
  const [cropResult, setCropResult] = useState<ImageCropResult | null>(null)
  const [lightboxOpen, setLightboxOpen] = useState(false)
  const [lightboxIdx, setLightboxIdx] = useState(0)

  const lightboxItems = useMemo<readonly LightboxItem[]>(
    () =>
      LIGHTBOX_GALLERY.map(item => ({
        id: item.id,
        title: item.title,
        subtitle: item.subtitle,
        renderMedia: () => (
          <div style={{ width: '100%', aspectRatio: '16 / 9' }}>
            <CoverSceneArt scene={item.scene} />
          </div>
        ),
      })),
    [],
  )

  return (
    <section id="section-display" data-testid="section-display" className="dkf-pg-section">
      <SectionHeader
        icon={<Crop size={18} />}
        title="交互式图像裁剪器、三态作品卡、真实图像 MediaImage、原位可编辑标签与灯箱"
        watermark="MEDIA & DISPLAY"
        badge={233}
      />

      {/* Interactive ImageCropper & 3-Mode ThumbCard */}
      <div className="dkf-pg-grid-2">
        <div className="dkf-pg-card">
          <div className="dkf-pg-card__title">
            交互式图像裁剪器 ImageCropper（纯 CSS 棋盘格 · 8 点控制柄 · 三分构图线 · 比例切换）
          </div>
          <ImageCropper
            defaultAspectPreset="16:9"
            testId="playground-image-cropper"
            onCropConfirm={res => {
              setCropResult(res)
              pushToast(`已完成 ${res.aspectPreset} 裁剪导出`, 'success')
            }}
          >
            <CoverSceneArt scene="sakura-train" />
          </ImageCropper>
        </div>

        <div className="dkf-pg-card">
          <div className="dkf-pg-row" style={{ justifyContent: 'space-between' }}>
            <span className="dkf-pg-card__title">三态作品卡片（列表 / 网格 / 磁贴）与裁剪产物实时预览</span>
            <Segmented<ThumbCardLayout>
              size="sm"
              ariaLabel="卡片三态切换"
              value={viewMode}
              onValueChange={onViewModeChange}
              testId="playground-card-layout-switch"
              options={[
                { id: 'list', label: '列表', icon: <LayoutList size={14} /> },
                { id: 'grid', label: '网格', icon: <LayoutGrid size={14} /> },
                { id: 'tile', label: '磁贴', icon: <Grid size={14} /> },
              ]}
            />
          </div>

          <div
            className="dkf-video-grid"
            data-view={viewMode}
            data-testid="playground-card-showcase"
            style={viewMode === 'grid' ? { gridTemplateColumns: 'repeat(auto-fit, minmax(200px, 1fr))' } : undefined}
          >
            <ThumbCard
              layout={viewMode}
              testId="playground-thumb-card-1"
              cover={<CoverSceneArt scene="sakura-train" />}
              title={stressMode ? 'สวัสดีชาวโลก · 春风穿过海边高架线时的第十七封信' : '【手书动画】春风穿过海边高架线时的第十七封信'}
              description="142 张水彩原画扫描合成，记录海湾樱花雨午后光影。"
              tags={['手书动画', '4K']}
              creator="星野绘梨香"
              creatorNode={
                <ThumbCardCreatorAction
                  testId="playground-thumb-card-1-creator"
                  onClick={() => pushToast('前往创作者空间：@星野绘梨香', 'info')}
                >
                  <Avatar size="xs" fallback="星" illustrationSeed="pink" />
                  <span>星野绘梨香</span>
                </ThumbCardCreatorAction>
              }
              viewsText="12.8万"
              duration="04:18"
              badge="动画"
              onClick={() => pushToast('点击了三态演示卡片 #1', 'info')}
            />
            <ThumbCard
              layout={viewMode}
              testId="playground-thumb-card-2"
              cover={<CoverSceneArt scene="starlight-live" />}
              title="【原创曲】夜色星轨与不眠合成器 · Starlight Reverie"
              description="双合成器琶音与清透人声叠录，附干声分轨下载。"
              tags={['Synthpop', '原创曲']}
              creator="AoiSynth"
              creatorNode={
                <ThumbCardCreatorAction
                  testId="playground-thumb-card-2-creator"
                  onClick={() => pushToast('前往创作者空间：@AoiSynth', 'info')}
                >
                  <Avatar size="xs" fallback="A" illustrationSeed="blue" />
                  <span>AoiSynth</span>
                </ThumbCardCreatorAction>
              }
              viewsText="8.4万"
              duration="03:52"
              badge="音乐"
              onClick={() => pushToast('点击了三态演示卡片 #2', 'info')}
            />
          </div>

          {cropResult?.previewDataUrl ? (
            <div className="dkf-pg-crop-output" data-testid="playground-crop-preview">
              <img
                src={cropResult.previewDataUrl}
                alt="Cropped output preview"
                className="dkf-pg-crop-output__img"
              />
              <div style={{ fontSize: '12.5px', color: 'var(--dkf-text-2)' }}>
                <strong>最近一次裁剪产物</strong>
                <div className="dkf-tabular">
                  比例 {cropResult.aspectPreset} · 缩放 {Math.round(cropResult.zoom * 100)}% · 旋转 {cropResult.rotationDeg}°
                </div>
              </div>
            </div>
          ) : null}
        </div>
      </div>

      {/* Avatars, Tags, Lightbox & MediaImage */}
      <div className="dkf-pg-grid-2">
        <div className="dkf-pg-card">
          <div className="dkf-pg-card__title">五尺寸头像、原位可编辑 / 可移除动态 Tag、黑幕与 60fps 焦点缩放灯箱</div>
          <div className="dkf-pg-row">
            <Avatar size="xs" fallback="心" illustrationSeed="pink" />
            <Avatar size="sm" fallback="智" illustrationSeed="blue" online />
            <Avatar size="md" fallback="理" illustrationSeed="purple" verified />
            <Avatar
              size="lg"
              alt="千夜创作者主页"
              fallback="千"
              illustrationSeed="green"
              hasFrame
              verified
              interactive
              testId="playground-avatar-interactive-lg"
              onClick={() => pushToast('点击了可交互创作者头像：千夜', 'info')}
            />
            <Avatar
              size="xl"
              alt="纱路创作者主页"
              fallback="纱"
              illustrationSeed="amber"
              hasFrame
              interactive
              testId="playground-avatar-interactive-xl"
              onClick={() => pushToast('点击了可交互创作者头像：纱路', 'info')}
            />

            <div style={{ marginInlineStart: 'auto', display: 'flex', flexDirection: 'column', gap: '4px' }}>
              <span style={{ fontSize: '12px', color: 'var(--dkf-text-3)' }}>放映厅同场观众</span>
              <AvatarGroup max={4} size="sm" testId="playground-avatar-group">
                <Avatar size="sm" fallback="心" illustrationSeed="pink" />
                <Avatar size="sm" fallback="智" illustrationSeed="blue" />
                <Avatar size="sm" fallback="理" illustrationSeed="purple" />
                <Avatar size="sm" fallback="千" illustrationSeed="green" />
                <Avatar size="sm" fallback="纱" illustrationSeed="amber" />
                <Avatar size="sm" fallback="麻" illustrationSeed="blue" />
              </AvatarGroup>
            </div>
          </div>

          <Divider label="点击第一个胶囊可原位编辑文字 · 可移除标签主动作区自带 O(1) 水波纹" />

          <div className="dkf-pg-row">
            <Tag
              editable
              disabled={globalDisabled}
              testId="playground-editable-tag"
              onEditCommit={next => {
                setEditableTagLabel(next)
                pushToast(`标签已原位更新为：${next}`, 'success')
              }}
            >
              {editableTagLabel}
            </Tag>

            {removableTagVisible ? (
              <Tag
                editable
                removable
                disabled={globalDisabled}
                testId="playground-removable-tag"
                onEditCommit={next => {
                  setRemovableTagLabel(next)
                  pushToast(`可移除标签已改名为：${next}`, 'success')
                }}
                onRemove={() => {
                  setRemovableTagVisible(false)
                  pushToast('已移除示例标签', 'info')
                }}
              >
                {removableTagLabel}
              </Tag>
            ) : (
              <Button size="sm" variant="tertiary" onClick={() => setRemovableTagVisible(true)}>
                恢复可移除标签
              </Button>
            )}

            {[
              { id: 'sakura', label: '手书动画', original: true },
              { id: 'synth', label: '合成器流行', original: false },
              { id: 'watercolor', label: '透明水彩', original: false },
            ].map(item => (
              <Tag
                key={item.id}
                checked={checkedTags.includes(item.id)}
                original={item.original}
                disabled={globalDisabled}
                testId={`playground-tag-${item.id}`}
                onCheckedChange={next =>
                  setCheckedTags(prev =>
                    next ? [...prev, item.id] : prev.filter(id => id !== item.id),
                  )
                }
              >
                {item.label}
              </Tag>
            ))}
            <Badge count={8} />
            <Badge count={256} max={99} tone="soft" />
          </div>

          <div style={{ fontSize: '13.5px', lineHeight: 1.85, color: 'var(--dkf-text-1)' }}>
            剧透防雷测试：列车最终停靠在{' '}
            <Spoiler testId="playground-spoiler-dark">
              <ruby>
                星野海岬<rt>ほしのみさき</rt>
              </ruby>
              第三站台
            </Spoiler>{' '}
            ，车票背面写着{' '}
            <Spoiler tone="accent" testId="playground-spoiler-accent">
              明年樱花盛开时再见
            </Spoiler>
            。快捷键：<Kbd>/</Kbd> 搜索 · <Kbd>?</Kbd> 速查表 · <Kbd>Esc</Kbd> 退出灯箱。
          </div>

          <div className="dkf-pg-row" style={{ justifyContent: 'space-between', paddingTop: '4px' }}>
            <span style={{ fontSize: '12.5px', fontWeight: 650, color: 'var(--dkf-text-2)' }}>
              60fps 焦点缩放 + 速度识别快划切图 + 1x 下拉阻尼收起灯箱（画廊使用标准 ThumbCard 无障碍触发）
            </span>
            <Button
              size="sm"
              variant="primary"
              shape="capsule"
              testId="open-lightbox-btn"
              onClick={() => {
                setLightboxIdx(0)
                setLightboxOpen(true)
              }}
            >
              打开看图灯箱
            </Button>
          </div>

          <div className="dkf-pg-grid-3">
            {LIGHTBOX_GALLERY.map((art, idx) => (
              <ThumbCard
                key={art.id}
                layout="tile"
                cover={<CoverSceneArt scene={art.scene} />}
                title={art.title}
                creator={art.subtitle.split(' · ')[0] ?? ''}
                viewsText="原画设定"
                onClick={() => {
                  setLightboxIdx(idx)
                  setLightboxOpen(true)
                }}
              />
            ))}
          </div>
        </div>

        {/* Real CDN MediaImage Primitive + Link to /dev OKLab Color Lab */}
        <div className="dkf-pg-card" data-testid="playground-media-image-lab">
          <div className="dkf-pg-card__title">
            真实图像原语 MediaImage（固有宽高比零 CLS / 加载渐显 / 断链降级 / 剧透防剧透遮罩）
          </div>
          <div className="dkf-pg-grid-3">
            <div style={{ display: 'flex', flexDirection: 'column', gap: '6px' }}>
              <MediaImage
                src={SAMPLE_MEDIA_SVG}
                alt="海湾樱花光影封面"
                aspectRatio="16 / 9"
                priority
                testId="playground-media-normal"
              />
              <span style={{ fontSize: '12px', color: 'var(--dkf-text-3)' }}>正常加载与零位移占位</span>
            </div>

            <div style={{ display: 'flex', flexDirection: 'column', gap: '6px' }}>
              <MediaImage
                src={SAMPLE_MEDIA_SVG}
                alt="片尾剧透彩蛋分镜"
                aspectRatio="16 / 9"
                spoiler
                spoilerLabel="点击揭开剧透封面"
                priority
                testId="playground-media-spoiler"
              />
              <span style={{ fontSize: '12px', color: 'var(--dkf-text-3)' }}>敏感 / 剧透高斯模糊遮罩</span>
            </div>

            <div style={{ display: 'flex', flexDirection: 'column', gap: '6px' }}>
              <MediaImage
                src={null}
                alt="失效封面降级态"
                aspectRatio="16 / 9"
                testId="playground-media-fallback"
              />
              <span style={{ fontSize: '12px', color: 'var(--dkf-text-3)' }}>CDN 失效温和兜底态</span>
            </div>
          </div>

          <Divider label="OKLab 十阶色彩空间与多语种 RTL 诊断已集中托管于 /dev 总控台" />

          <div
            style={{
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'space-between',
              gap: '12px',
              flexWrap: 'wrap',
              padding: '12px 14px',
              borderRadius: 'var(--dkf-radius-md)',
              backgroundColor: 'var(--dkf-inset-bg)',
            }}
          >
            <div style={{ display: 'flex', flexDirection: 'column', gap: '3px' }}>
              <strong style={{ fontSize: '13.5px', color: 'var(--dkf-text-1)' }}>
                当前种子色 <span className="dkf-tabular">{effectiveSeedHex.toUpperCase()}</span>
              </strong>
              <span style={{ fontSize: '12px', color: 'var(--dkf-text-3)' }}>
                为消除重复实验室，十阶色板对比度、多语种字形与 RTL 镜像检测统一收敛在 /dev。
              </span>
            </div>
            <Button
              size="sm"
              variant="secondary"
              shape="capsule"
              href="/dev"
              leadingIcon={<Palette size={14} />}
              trailingIcon={<ExternalLink size={13} />}
              testId="playground-goto-color-lab"
            >
              前往 /dev 色彩与字形实验室
            </Button>
          </div>
        </div>
      </div>

      {/* Family 8: Editorial Post Cards, MathML LaTeX, Scriptless Mermaid SVG & Code Cards */}
      <div className="dkf-pg-grid-2" data-testid="playground-editorial-showcase">
        <div className="dkf-pg-card">
          <div className="dkf-pg-card__title">
            社区讨论与专栏卡片 EditorialPostCard（无强制 16:9 封面 · 圈子与联合主创双子热区焦点礼让）
          </div>
          <EditorialPostCard
            testId="playground-editorial-card"
            title="音游音频时钟抗抖动推导：用最小二乘漂移补偿把判定方差压到 0.4ms 以内"
            excerpt="针对混音器回调间隔抖动推导滑动窗口线性回归时钟，附代码卡片与基准工程包。"
            publicCode="cv10042"
            flairLabel="排障求助"
            pinned
            essence
            hasMath
            hasCode
            attachmentCount={1}
            templateFields={[
              { label: '引擎版本', value: 'Godot 4.4' },
              { label: '运行平台', value: 'Linux PipeWire' },
            ]}
            circleNode={
              <EditorialCardSubAction
                tone="accent"
                testId="playground-editorial-card-circle"
                onClick={() => pushToast('点击了圈子独立子热区：Godot 与独立音游工坊', 'info')}
              >
                <Users size={12} aria-hidden="true" />
                <span>Godot 与独立音游工坊</span>
              </EditorialCardSubAction>
            }
            authorNode={
              <EditorialCardSubAction
                testId="playground-editorial-card-author"
                onClick={() => pushToast('点击了创作者独立子热区：@PixelHarbor', 'info')}
              >
                <Avatar size="xs" fallback="P" illustrationSeed="blue" />
                <span>PixelHarbor</span>
              </EditorialCardSubAction>
            }
            coAuthorCount={1}
            coAuthorLabel="+1 位联合主创"
            readTimeText="约 9 分钟"
            replyCount={48}
            likeCount={312}
            viewCount={5490}
            onClick={() => pushToast('点击了专栏主热区：打开 cv10042 正文', 'info')}
          />
          <CodeBlockCard
            language="go"
            filename="clock_sync.go"
            highlightLines="2-3"
            code={'slope, intercept := fitLeastSquares(samples)\nclamped := math.Max(0.998, math.Min(1.002, slope))\nreturn clamped*nowSec + intercept'}
            testId="playground-code-block-card"
          />
        </div>

        <div className="dkf-pg-card">
          <div className="dkf-pg-card__title">
            原生 MathML 公式排版 MathFormulaView 与无脚本沙盒架构图 MermaidDiagramView
          </div>
          <MathFormulaView
            displayMode
            latex={'\\hat{t}_{\\text{audio}}(t) = \\bar{y} + \\frac{\\sum_{i=1}^{N}(x_i - \\bar{x})(y_i - \\bar{y})}{\\sum_{i=1}^{N}(x_i - \\bar{x})^2}(t - \\bar{x})'}
            testId="playground-math-formula"
          />
          <MermaidDiagramView
            code={'flowchart LR\n  A["声卡周期上报"] --> B["32 点滑动最小二乘"]\n  B --> C["单调斜率钳制"]'}
            testId="playground-mermaid-diagram"
          />
        </div>
      </div>

      <Lightbox
        open={lightboxOpen}
        onOpenChange={setLightboxOpen}
        items={lightboxItems}
        activeIndex={lightboxIdx}
        onActiveIndexChange={setLightboxIdx}
        closeLabel={t('common.close')}
        testId="playground-lightbox"
      />
    </section>
  )
}
