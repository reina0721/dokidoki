import { useAppShell } from '@dokidoki/app-shell'
import {
  AlertDialog,
  Avatar,
  Bookmark,
  Button,
  ContextMenu,
  CoverSceneArt,
  Dialog,
  Drawer,
  DropdownMenu,
  EmojiKaomojiPicker,
  Field,
  Flyout,
  HoverCard,
  MoreHorizontal,
  Palette,
  Play,
  RadioGroup,
  RefreshCw,
  SectionHeader,
  Select,
  Share2,
  Slider,
  SlidersHorizontal,
  Smile,
  Switch,
  Tag,
  TagInput,
  TextField,
  Tooltip,
  Trash2,
  UserPlus,
  Volume2,
  type MenuEntry,
} from '@dokidoki/design-system'
import { useMemo, useState } from 'react'
import { LIGHTBOX_GALLERY, TAG_SUGGESTIONS, type PlaygroundSectionProps } from './shared.ts'

const LONG_PLAYLIST_CHANNELS = Array.from({ length: 24 }, (_, idx) => ({
  id: `playlist-item-${idx + 1}`,
  label: `精选合集 #${String(idx + 1).padStart(2, '0')} · 海湾列车与清透水彩`,
}))

export function OverlaysSection({ globalDisabled }: PlaygroundSectionProps) {
  const { t, pushToast } = useAppShell()

  const [dialogOpen, setDialogOpen] = useState(false)
  const [dialogTitle, setDialogTitle] = useState('夏日海风与独立动画精选集')
  const [dialogVisibility, setDialogVisibility] = useState<'public' | 'followers' | 'private'>('public')
  const [dialogTags, setDialogTags] = useState<string[]>(['手书动画', '夏日海风'])
  const [dialogDirty, setDialogDirty] = useState(false)
  const [dialogPublic, setDialogPublic] = useState(true)

  const [alertOpen, setAlertOpen] = useState(false)
  const [rightDrawerOpen, setRightDrawerOpen] = useState(false)
  const [bottomDrawerOpen, setBottomDrawerOpen] = useState(false)
  const [bottomDrawerDirty, setBottomDrawerDirty] = useState(false)
  const [durationRange, setDurationRange] = useState<readonly [number, number]>([10, 75])
  const [drawerQuality, setDrawerQuality] = useState<'4k' | '1080p60' | '720p'>('1080p60')
  const [drawerSubtitles, setDrawerSubtitles] = useState(true)
  const [drawerRawProject, setDrawerRawProject] = useState(false)
  const [drawerTags, setDrawerTags] = useState<readonly string[]>(['4k', '60fps'])

  const [lastEmote, setLastEmote] = useState('(≧∇≦)ﾉ')
  const [rememberSpeed, setRememberSpeed] = useState(true)
  const [loopPlayback, setLoopPlayback] = useState(true)

  const dropdownItems = useMemo<readonly MenuEntry[]>(
    () => [
      {
        id: 'watch-later',
        label: '加入稍后再看',
        icon: <Bookmark size={15} />,
        shortcut: 'W',
        onSelect: () => pushToast('已收纳至稍后再看队列', 'success'),
      },
      {
        id: 'remember-speed',
        type: 'checkbox',
        label: '记忆倍速与音量偏好',
        checked: rememberSpeed,
        onCheckedChange: setRememberSpeed,
      },
      {
        id: 'color-submenu',
        type: 'submenu',
        label: '画面渲染与字幕轨',
        icon: <SlidersHorizontal size={15} />,
        items: [
          {
            id: 'sub-bilingual',
            label: '双语时间轴字幕',
            onSelect: () => pushToast('已切换为双语字幕轨', 'info'),
          },
          {
            id: 'sub-hdr',
            label: '高动态色彩增强',
            onSelect: () => pushToast('已开启色彩增强预览', 'success'),
          },
        ],
      },
      { id: 'sep-1', type: 'separator' },
      {
        id: 'not-interested',
        label: '减少此类推荐',
        icon: <Trash2 size={15} />,
        danger: true,
        onSelect: () => pushToast('将减少类似题材推荐', 'warning'),
      },
    ],
    [pushToast, rememberSpeed],
  )

  const longDropdownItems = useMemo<readonly MenuEntry[]>(
    () =>
      LONG_PLAYLIST_CHANNELS.map(item => ({
        id: item.id,
        label: item.label,
        icon: <Bookmark size={14} />,
        onSelect: () => pushToast(`已收藏至 ${item.label}`, 'success'),
      })),
    [pushToast],
  )

  const playerContextItems = useMemo<readonly MenuEntry[]>(
    () => [
      {
        id: 'ctx-pip',
        label: '开启小窗悬浮连播',
        icon: <Play size={14} />,
        shortcut: 'P',
        onSelect: () => pushToast('已切换至画中画迷你悬浮窗', 'info'),
      },
      {
        id: 'ctx-loop',
        type: 'checkbox',
        label: '单集洗脑循环',
        icon: <RefreshCw size={14} />,
        checked: loopPlayback,
        onCheckedChange: setLoopPlayback,
      },
      {
        id: 'ctx-copy-time',
        label: '复制当前时间点空降链接',
        icon: <Share2 size={14} />,
        shortcut: '⌘ C',
        onSelect: () => pushToast('已复制 01:42 空降短链', 'success'),
      },
      {
        id: 'ctx-quality-sub',
        type: 'submenu',
        label: '画质与声道切换',
        icon: <SlidersHorizontal size={14} />,
        items: [
          {
            id: 'ctx-q-4k',
            label: '4K 60fps 原画',
            onSelect: () => pushToast('已切换至 4K 原画流', 'success'),
          },
          {
            id: 'ctx-q-lossless',
            label: 'Hi-Res 无损伴音',
            onSelect: () => pushToast('已启用无损伴音轨', 'info'),
          },
        ],
      },
      { id: 'ctx-sep', type: 'separator' },
      {
        id: 'ctx-report',
        label: '反馈音画不同步',
        danger: true,
        onSelect: () => pushToast('已记录播放时间轴诊断反馈', 'warning'),
      },
    ],
    [loopPlayback, pushToast],
  )

  return (
    <section id="section-overlays" data-testid="section-overlays" className="dkf-pg-section">
      <SectionHeader
        icon={<Palette size={18} />}
        title="模态窗（含未保存防呆 & Portal 嵌套）、可滚阻尼抽屉、长列表菜单与 8 方位浮层"
        watermark="OVERLAYS"
        badge="9 项原语"
      />

      <div className="dkf-pg-grid-2">
        <div className="dkf-pg-card">
          <div className="dkf-pg-card__title">模态弹窗、统一阻断确认框、可滚抽屉与视口限高菜单</div>
          <div className="dkf-pg-row">
            <Button
              variant="secondary"
              disabled={globalDisabled}
              testId="open-demo-dialog-btn"
              onClick={() => setDialogOpen(true)}
            >
              打开收藏夹编辑窗
            </Button>
            <Button
              variant="primary"
              severity="danger"
              disabled={globalDisabled}
              testId="open-alert-dialog-btn"
              onClick={() => setAlertOpen(true)}
            >
              高危删稿确认框
            </Button>
            <Button
              variant="secondary"
              disabled={globalDisabled}
              testId="open-right-drawer-btn"
              onClick={() => setRightDrawerOpen(true)}
            >
              右侧连播抽屉
            </Button>
            <Button
              variant="tertiary"
              disabled={globalDisabled}
              testId="open-bottom-drawer-btn"
              onClick={() => setBottomDrawerOpen(true)}
            >
              底部阻尼拖拽抽屉
            </Button>
          </div>

          <div className="dkf-pg-row">
            <EmojiKaomojiPicker
              testId="playground-kaomoji-picker"
              onSelect={token => {
                setLastEmote(token)
                pushToast(`已选择表情：${token}`, 'info')
              }}
              trigger={
                <Button
                  variant="secondary"
                  shape="capsule"
                  leadingIcon={<Smile size={15} />}
                  testId="open-kaomoji-flyout-btn"
                >
                  颜文字浮窗 {lastEmote}
                </Button>
              }
            />

            <DropdownMenu
              items={dropdownItems}
              testId="playground-dropdown-menu"
              trigger={
                <Button
                  variant="tertiary"
                  shape="capsule"
                  trailingIcon={<MoreHorizontal size={15} />}
                  testId="open-dropdown-menu-btn"
                >
                  作品更多菜单
                </Button>
              }
            />

            <DropdownMenu
              items={longDropdownItems}
              testId="playground-long-dropdown-menu"
              trigger={
                <Button
                  variant="tertiary"
                  shape="capsule"
                  trailingIcon={<Bookmark size={14} />}
                  testId="open-long-dropdown-btn"
                >
                  24 项限高滚动菜单
                </Button>
              }
            />
          </div>

          <ContextMenu items={playerContextItems} testId="playground-context-menu">
            <div data-testid="playground-context-stage" className="dkf-pg-context-zone">
              <Volume2 size={18} style={{ color: 'var(--dkf-accent)' }} />
              <div>
                <div style={{ fontSize: '13.5px', fontWeight: 700, color: 'var(--dkf-text-1)' }}>
                  在此卡片区域点击鼠标右键（0ms 瞬时直出菜单）
                </div>
                <div style={{ fontSize: '12px', color: 'var(--dkf-text-2)' }}>
                  体验无延迟播放器右键快捷菜单、勾选竖条与键盘快捷键提示
                </div>
              </div>
            </div>
          </ContextMenu>
        </div>

        <div className="dkf-pg-card">
          <div className="dkf-pg-card__title">8 方位自适应碰撞翻转气泡矩阵（0ms 热交接）与触屏可达悬浮名片</div>
          <div className="dkf-pg-placement-grid">
            <Tooltip content="左上对齐气泡（视口边缘自动翻转）" side="top" align="start" testId="tooltip-popup-top">
              <Button variant="tertiary" size="sm" testId="tooltip-trigger-top">
                上左 Top-Start
              </Button>
            </Tooltip>
            <Tooltip content="正上方居中气泡" side="top" align="center">
              <Button variant="tertiary" size="sm">
                正上 Top
              </Button>
            </Tooltip>
            <Tooltip content="右上对齐气泡" side="top" align="end">
              <Button variant="tertiary" size="sm">
                上右 Top-End
              </Button>
            </Tooltip>
            <Tooltip content="左侧居中气泡：全屏沉浸观影 (F)" side="left">
              <Button variant="tertiary" size="sm">
                正左 Left
              </Button>
            </Tooltip>
            <Flyout
              side="auto"
              trigger={
                <Button variant="secondary" size="sm">
                  中心自适应浮窗
                </Button>
              }
            >
              <div style={{ fontSize: '12.5px', maxWidth: '220px', color: 'var(--dkf-text-2)' }}>
                自动测算上下左右剩余视口空间，空间不足时即时翻转朝向并限高滚动。
              </div>
            </Flyout>
            <Tooltip content="右侧居中气泡：开启高能弹幕护盾" side="right">
              <Button variant="tertiary" size="sm">
                正右 Right
              </Button>
            </Tooltip>
            <Tooltip content="左下对齐气泡：连续滑过 0ms 热交接" side="bottom" align="start" testId="tooltip-popup-bottom">
              <Button variant="tertiary" size="sm" testId="tooltip-trigger-bottom">
                下左 Bottom-Start
              </Button>
            </Tooltip>
            <Tooltip content="正下方居中气泡" side="bottom" align="center">
              <Button variant="tertiary" size="sm">
                正下 Bottom
              </Button>
            </Tooltip>
            <Tooltip content="右下对齐气泡" side="bottom" align="end">
              <Button variant="tertiary" size="sm">
                下右 Bottom-End
              </Button>
            </Tooltip>
          </div>

          <div className="dkf-pg-context-zone" style={{ justifyContent: 'space-between' }}>
            <HoverCard
              testId="playground-hover-card"
              trigger={
                <span
                  tabIndex={0}
                  data-testid="hover-card-trigger"
                  style={{
                    display: 'inline-flex',
                    alignItems: 'center',
                    gap: '10px',
                    cursor: 'pointer',
                    padding: '4px 8px',
                    borderRadius: '99px',
                  }}
                >
                  <Avatar fallback="星" illustrationSeed="pink" verified hasFrame />
                  <span>
                    <strong style={{ display: 'block', fontSize: '13.5px', color: 'var(--dkf-accent-text)' }}>
                      @星野绘梨香
                    </strong>
                    <span style={{ fontSize: '12px', color: 'var(--dkf-text-3)' }}>
                      桌面悬停 / 触屏点击均可展开创作者资料卡
                    </span>
                  </span>
                </span>
              }
            >
              <div style={{ display: 'flex', flexDirection: 'column', gap: '12px' }}>
                <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: '10px' }}>
                  <div style={{ display: 'flex', alignItems: 'center', gap: '10px' }}>
                    <Avatar size="lg" fallback="星" illustrationSeed="pink" verified hasFrame />
                    <div>
                      <div style={{ fontSize: '15px', fontWeight: 750 }}>星野绘梨香</div>
                      <div style={{ fontSize: '12px', color: 'var(--dkf-text-3)' }}>独立手书动画师 · 认证创作者</div>
                    </div>
                  </div>
                  <Button
                    size="sm"
                    variant="primary"
                    shape="capsule"
                    leadingIcon={<UserPlus size={13} />}
                    onClick={() => pushToast('已关注 @星野绘梨香', 'success')}
                  >
                    关注
                  </Button>
                </div>
                <div style={{ fontSize: '12.5px', lineHeight: 1.5, color: 'var(--dkf-text-2)' }}>
                  专注于海滨列车、四季风物与透明水彩质感的短篇动画创作，每周六晚更新制作手记。
                </div>
              </div>
            </HoverCard>

            <HoverCard
              testId="playground-hover-card-2"
              trigger={
                <span
                  tabIndex={0}
                  data-testid="hover-card-trigger-2"
                  style={{
                    display: 'inline-flex',
                    alignItems: 'center',
                    gap: '8px',
                    cursor: 'pointer',
                    padding: '4px 8px',
                    borderRadius: '99px',
                  }}
                >
                  <Avatar fallback="A" illustrationSeed="blue" verified />
                  <strong style={{ fontSize: '13px', color: 'var(--dkf-text-1)' }}>@AoiSynth</strong>
                </span>
              }
            >
              <div style={{ display: 'flex', flexDirection: 'column', gap: '8px' }}>
                <div style={{ fontSize: '14px', fontWeight: 750 }}>AoiSynth</div>
                <div style={{ fontSize: '12.5px', color: 'var(--dkf-text-2)', lineHeight: 1.5 }}>
                  从相邻头像滑入时进入 420ms 热切换窗口，并在完整退场前保持瞬发标记不回跳。
                </div>
              </div>
            </HoverCard>
          </div>
        </div>
      </div>

      {/* Live Overlay Instances */}
      <Dialog
        open={dialogOpen}
        onOpenChange={setDialogOpen}
        onOpenChangeComplete={open => {
          if (!open) setDialogDirty(false)
        }}
        unsavedChanges={dialogDirty}
        title="编辑精选播单信息"
        description="内嵌 Portal 浮层 TagInput / Select（穿透零裁切）与未保存更改钟摆防呆守护。"
        closeLabel={t('common.close')}
        testId="playground-demo-dialog"
        footer={
          <>
            <Button
              variant="tertiary"
              testId="dialog-force-cancel-btn"
              onClick={() => {
                setDialogOpen(false)
              }}
            >
              {t('common.cancel')}
            </Button>
            <Button
              variant="primary"
              testId="dialog-save-btn"
              onClick={() => {
                setDialogOpen(false)
                pushToast('已保存播单设置', 'success')
              }}
            >
              {t('common.confirm')}
            </Button>
          </>
        }
      >
        <div style={{ display: 'flex', flexDirection: 'column', gap: '14px' }}>
          <Field label="播单名称" required>
            <TextField value={dialogTitle} onValueChange={setDialogTitle} testId="dialog-title-input" />
          </Field>
          <Field label="公开可见范围">
            <Select
              value={dialogVisibility}
              onValueChange={setDialogVisibility}
              ariaLabel="公开可见范围"
              testId="dialog-visibility-select"
              options={[
                { value: 'public', label: '全站公开可订阅' },
                { value: 'followers', label: '仅关注者可见' },
                { value: 'private', label: '仅自己私密收藏' },
              ]}
            />
          </Field>
          <Field label="播单标签（验证弹窗内 Portal 候选浮层零裁切）">
            <TagInput
              tags={dialogTags}
              onTagsChange={setDialogTags}
              suggestions={TAG_SUGGESTIONS}
              testId="dialog-nested-tag-input"
            />
          </Field>
          <Switch
            checked={dialogDirty}
            onCheckedChange={setDialogDirty}
            testId="dialog-unsaved-switch"
            label="启用未保存更改防呆（unsavedChanges）"
            description="点外部空白或按 Esc 触发钟摆摇晃防误关；显式点击右上角关闭按钮则弹出放弃修改确认"
          />
          <Switch
            checked={dialogPublic}
            onCheckedChange={setDialogPublic}
            label="公开展示于个人空间主页"
            description="允许关注者订阅并在更新时收到聚合提醒"
          />
        </div>
      </Dialog>

      <AlertDialog
        open={alertOpen}
        onOpenChange={setAlertOpen}
        severity="danger"
        title="确认彻底删除该未发布草稿？"
        description="删除后本地分片断点缓存与分镜时间轴批注将一并释放，初始键盘焦点已安全锁定在「取消」按钮上。"
        cancelLabel={t('common.cancel')}
        confirmLabel="确认删除"
        testId="playground-alert-dialog"
        onConfirm={async () => {
          await new Promise<void>(r => setTimeout(r, 260))
          pushToast('草稿已安全移除', 'warning')
        }}
      />

      <Drawer
        open={rightDrawerOpen}
        onOpenChange={setRightDrawerOpen}
        side="right"
        title="稍后再看连播队列"
        description="共 3 部待看作品 · 支持手势右滑收起与跨路由迷你窗不断流播放"
        closeLabel={t('common.close')}
        testId="playground-right-drawer"
        footer={
          <Button variant="primary" shape="capsule" onClick={() => setRightDrawerOpen(false)}>
            完成编排
          </Button>
        }
      >
        <div style={{ display: 'flex', flexDirection: 'column', gap: '12px' }}>
          {LIGHTBOX_GALLERY.map((item, idx) => (
            <div
              key={item.id}
              style={{
                display: 'flex',
                gap: '10px',
                alignItems: 'center',
                padding: '8px',
                borderRadius: '12px',
                backgroundColor: 'var(--dkf-inset-bg)',
              }}
            >
              <div style={{ width: '88px', aspectRatio: '16 / 9', borderRadius: '8px', overflow: 'clip', flexShrink: 0 }}>
                <CoverSceneArt scene={item.scene} />
              </div>
              <div style={{ minWidth: 0 }}>
                <div style={{ fontSize: '13px', fontWeight: 700, color: 'var(--dkf-text-1)' }}>
                  0{idx + 1}. {item.title}
                </div>
                <div style={{ fontSize: '11.5px', color: 'var(--dkf-text-3)', marginTop: '2px' }}>
                  {item.subtitle}
                </div>
              </div>
            </div>
          ))}
        </div>
      </Drawer>

      <Drawer
        open={bottomDrawerOpen}
        onOpenChange={setBottomDrawerOpen}
        onOpenChangeComplete={open => {
          if (!open) setBottomDrawerDirty(false)
        }}
        unsavedChanges={bottomDrawerDirty}
        side="bottom"
        title="全站分区与清晰度筛选抽屉"
        description="支持全表面向下手势拖拽阻尼回弹与未保存修改轴向弹性微震，矮屏下内部 ScrollArea 独立流畅滚动"
        closeLabel={t('common.close')}
        testId="playground-bottom-drawer"
        footer={
          <Button
            variant="primary"
            shape="capsule"
            testId="bottom-drawer-apply-btn"
            onClick={() => {
              setBottomDrawerOpen(false)
            }}
          >
            应用筛选
          </Button>
        }
      >
        <div style={{ display: 'flex', flexDirection: 'column', gap: '14px' }}>
          <Switch
            checked={bottomDrawerDirty}
            onCheckedChange={setBottomDrawerDirty}
            testId="bottom-drawer-unsaved-switch"
            label="启用未保存筛选防呆（unsavedChanges）"
            description="点遮罩、按 Esc 或下滑触发轴向微震；显式点击右上角关闭按钮则弹出放弃修改确认"
          />
          <Field label={`最高片长限制：${durationRange[1]} 分钟`}>
            <Slider
              value={durationRange}
              min={0}
              max={120}
              step={5}
              onValueChange={next => setDurationRange(next)}
            />
          </Field>
          <div className="dkf-pg-row">
            {[
              { id: '4k', label: '4K 原画' },
              { id: '60fps', label: '60fps 高帧' },
              { id: 'bilingual', label: '双语字幕' },
              { id: 'project', label: '附工程文件' },
            ].map(item => (
              <Tag
                key={item.id}
                checked={drawerTags.includes(item.id)}
                onCheckedChange={next =>
                  setDrawerTags(prev => (next ? [...prev, item.id] : prev.filter(x => x !== item.id)))
                }
              >
                {item.label}
              </Tag>
            ))}
          </div>
          <Field label="默认画质档位">
            <RadioGroup
              variant="cards"
              value={drawerQuality}
              onValueChange={setDrawerQuality}
              ariaLabel="抽屉画质筛选"
              options={[
                { value: '4k', label: '4K 臻彩高码率', description: '优先加载高动态范围与无损伴音轨' },
                { value: '1080p60', label: '1080P 60帧流畅', description: '平衡画质与弱网缓冲响应速度' },
                { value: '720p', label: '720P 省流清晰', description: '适合移动网络下快速翻阅发现页' },
              ]}
            />
          </Field>
          <Switch
            checked={drawerSubtitles}
            onCheckedChange={setDrawerSubtitles}
            label="仅显示含 CC 双语时间轴字幕的稿件"
            description="过滤无字幕搬运，优先呈现完整制作字幕作品"
          />
          <Switch
            checked={drawerRawProject}
            onCheckedChange={setDrawerRawProject}
            testId="bottom-drawer-last-switch"
            label="仅看开放二创分轨与工程下载的作品"
            description="便于创作者交流分镜、笔刷参数与音频混音工程"
          />
        </div>
      </Drawer>
    </section>
  )
}
