import { CommunityAppShell, useAppShell, type ShellNavDestinationId } from '@dokidoki/app-shell'
import {
  Accordion,
  AnimatedStateIcon,
  Badge,
  Bell,
  Breadcrumb,
  Button,
  CapsuleSlider,
  ColorPicker,
  Compass,
  DARK_CANVAS_HEX,
  ExternalLink,
  Field,
  LIGHT_CANVAS_HEX,
  Layers,
  OtpInput,
  PRESET_THEME_PALETTES,
  Pagination,
  Palette,
  PillSwitcher,
  RollingNumber,
  SectionHeader,
  Segmented,
  ShadingIcon,
  Slider,
  SoftIconButton,
  Sparkles,
  StatusStage,
  TextField,
  Textarea,
  deriveOklabColorRamp,
  getDelegatedRippleDocumentCount,
  subscribeRippleTelemetry,
  type RippleTelemetryEvent,
  type StatusStageCode,
  type ToastPlacement,
} from '@dokidoki/design-system'
import type { SupportedLocale } from '@dokidoki/i18n'
import { useEffect, useMemo, useState, type MouseEvent } from 'react'

const FONT_LOCALE_SAMPLES: readonly { readonly id: SupportedLocale; readonly label: string }[] = [
  { id: 'zh-Hans', label: '简中' },
  { id: 'zh-Hant', label: '繁中' },
  { id: 'ja', label: '日' },
  { id: 'ko', label: '韩' },
  { id: 'en', label: '英' },
]

const STATUS_GALLERY_CODES: readonly StatusStageCode[] = [
  233,
  403,
  404,
  500,
  502,
  503,
  'offline',
]

function resolveStatusCopy(code: StatusStageCode): { readonly title: string; readonly desc: string } {
  switch (code) {
    case 233:
      return {
        title: '彩蛋频道 233 信号已捕获',
        desc: '对标 KIRAKIRA /error/233 的轻量互动状态舞台，右下角嵌入 16 步弹性旋转角标水印。',
      }
    case 403:
      return {
        title: '暂无访问该舞台的权限',
        desc: '当前内容仅对受邀创作者或已登录成员开放，可切换账号或返回社区发现页。',
      }
    case 500:
      return {
        title: '舞台连接出现了一点小波折',
        desc: '服务端正在恢复中，已自动保护本地草稿，请稍后重试。',
      }
    case 502:
      return {
        title: '上游网关响应超时（502）',
        desc: '边缘节点正在切换至健康实例，请稍候片刻再次尝试。',
      }
    case 503:
      return {
        title: '舞台正在维护升级（503）',
        desc: '维护期间只读缓存仍可浏览，完整互动能力将在片刻后恢复。',
      }
    case 'offline':
      return {
        title: '当前处于离线状态',
        desc: '网络连接恢复后将自动同步最新动态与稍后再看队列。',
      }
    default:
      return {
        title: '这片舞台似乎迷路了（404）',
        desc: '链接可能已变更或稿件已下架，不妨回到首页探索最新创作。',
      }
  }
}

export default function DeveloperHub() {
  const {
    ports,
    t,
    visualPrefs,
    effectiveSeedHex,
    isDark,
    toggleDarkMode,
    selectPalette,
    setCustomSeedHex,
    openSettingsCenter,
    pushToast,
    promiseToast,
    toastPlacement,
    setToastPlacement,
    showAlert,
    confirm,
    networkStatus,
    simulatedOffline,
    setSimulatedOffline,
    backgroundTasks,
    upsertBackgroundTask,
  } = useAppShell()

  const chromeMetrics = ports.viewport.getWindowChromeMetrics()
  const activeThemeColor = isDark ? DARK_CANVAS_HEX : LIGHT_CANVAS_HEX

  const [activeNav, setActiveNav] = useState<ShellNavDestinationId>('discover')
  const [shakeCount, setShakeCount] = useState(0)
  const [invalidHandle, setInvalidHandle] = useState('admin')
  const [otpVal, setOtpVal] = useState('233')

  // Pointer & Ripple Telemetry Lab
  const [pointerType, setPointerType] = useState('等待点击探测')
  const [touchPoints, setTouchPoints] = useState(0)
  const [lastRipple, setLastRipple] = useState<RippleTelemetryEvent | null>(null)
  const [rippleSeg, setRippleSeg] = useState<'a' | 'b' | 'c'>('a')
  const [ripplePage, setRipplePage] = useState(2)

  // Editable Typography, CJK & RTL Lab
  const [fontLang, setFontLang] = useState<SupportedLocale>('zh-Hans')
  const [previewDir, setPreviewDir] = useState<'ltr' | 'rtl'>('ltr')
  const [rtlSliderVal, setRtlSliderVal] = useState(64)
  const [rtlCapsuleVal, setRtlCapsuleVal] = useState(72)
  const [delegationCount, setDelegationCount] = useState(0)
  const [fontText, setFontText] = useState(
    '骨 直 令 关 门 羽 刃 道 海 窗 · 繁簡日韓漢字字形對照\nThe quick brown fox jumps over 0123456789 桜吹雪の午後。',
  )
  const [fontSizePx, setFontSizePx] = useState(22)
  const [fontWeight, setFontWeight] = useState(500)
  const [lineHeightRatio, setLineHeightRatio] = useState(1.65)

  // Status Gallery Lab
  const [statusCode, setStatusCode] = useState<StatusStageCode>(233)

  useEffect(() => {
    if (typeof navigator !== 'undefined') {
      setTouchPoints(navigator.maxTouchPoints ?? 0)
    }
    setDelegationCount(getDelegatedRippleDocumentCount())
    return subscribeRippleTelemetry(ev => {
      setLastRipple(ev)
      setPointerType(ev.pointerType)
      setDelegationCount(getDelegatedRippleDocumentCount())
    })
  }, [])

  const colorRamp = useMemo(
    () => deriveOklabColorRamp(effectiveSeedHex, isDark),
    [effectiveSeedHex, isDark],
  )

  const activeStatusCopy = resolveStatusCopy(statusCode)

  const handleThemeToggle = (e: MouseEvent<HTMLElement>) => {
    void toggleDarkMode({ x: e.clientX, y: e.clientY })
  }

  return (
    <CommunityAppShell activeNav={activeNav} onSelectNav={setActiveNav}>
      <div className="dkf-pg" data-testid="dev-hub-stage">
        {/* Top Hero with ShadingIcon */}
        <section className="dkf-pg-hero dkf-dev-hub-hero">
          <ShadingIcon preset="sparkles" position="top-right" size={142} motion="elastic-steps" />
          <div className="dkf-pg-hero__top">
            <div>
              <Breadcrumb
                items={[
                  { id: 'home', label: t('nav.discover'), href: '/' },
                  { id: 'dev', label: '开发测试页面' },
                ]}
              />
              <h1 className="dkf-pg-hero__title">DokiDoki 开发测试与灵动生态总控台</h1>
              <p className="dkf-pg-hero__subtitle">
                对标 KIRAKIRA /dev 诊断体系，集中收纳组件靶场入口、四层立体反馈与钟摆摇晃实验室、指针水波纹物理探测、OKLab 十阶动态色板、多语种字形排版与全状态页画廊。
              </p>
            </div>
            <div className="dkf-pg-row">
              <Button variant="primary" shape="capsule" href="/dev/components" testId="dev-hub-goto-components" trailingIcon={<ExternalLink size={14} />}>
                进入 /dev/components 组件靶场
              </Button>
              <Button variant="secondary" shape="capsule" leadingIcon={<Palette size={15} />} onClick={() => openSettingsCenter('appearance')}>
                {t('nav.appearance')}
              </Button>
              <Button
                variant="tertiary"
                shape="capsule"
                leadingIcon={<AnimatedStateIcon kind="sun-moon" active={isDark} size={15} />}
                onClick={handleThemeToggle}
              >
                {isDark ? t('appearance.light') : t('appearance.dark')}
              </Button>
            </div>
          </div>

          <div className="dkf-pg-row">
            {PRESET_THEME_PALETTES.map(preset => {
              const selected = visualPrefs.paletteId === preset.id
              return (
                <Button
                  key={preset.id}
                  size="sm"
                  shape="capsule"
                  variant={selected ? 'primary' : 'secondary'}
                  aria-pressed={selected}
                  testId={`dev-hub-palette-${preset.id}`}
                  onClick={() => selectPalette(preset.id)}
                >
                  {t(preset.labelKey)}
                </Button>
              )
            })}
          </div>
        </section>

        {/* Lab 1: Multi-Tier Feedback & Outside-Click Pendulum Swing */}
        <section className="dkf-pg-section" data-testid="dev-hub-feedback-lab">
          <SectionHeader
            icon={<Bell size={18} />}
            title="四层立体反馈、点击空白钟摆摇晃与表单摇头实验室"
            watermark="FEEDBACK & SWING"
            badge={233}
          />

          <div className="dkf-pg-grid-2">
            <div className="dkf-pg-card">
              <div className="dkf-pg-card__title">
                1. 三阶风险提示弹窗 AlertModal（信息/成功清透软关闭 · 必读/警告/危险去饱和摇晃）与 Confirm
              </div>
              <div className="dkf-pg-row">
                <Button
                  size="sm"
                  variant="primary"
                  testId="dev-hub-alert-info"
                  onClick={() =>
                    void showAlert({
                      severity: 'info',
                      title: t('alert.defaultTitle'),
                      description: '零损失单向知会默认保留背景鲜活色彩，点击弹窗外空白区域或按 Esc 均可顺滑关闭。',
                      acknowledgeLabel: t('alert.acknowledge'),
                    })
                  }
                >
                  信息轻回执（点空白关闭）
                </Button>
                <Button
                  size="sm"
                  variant="primary"
                  severity="success"
                  testId="dev-hub-alert-success"
                  onClick={() =>
                    void showAlert({
                      severity: 'success',
                      title: '投稿发布成功',
                      description: '4K 60帧视频母带已通过全链路校验并推流至发现舞台。背景保持鲜活，点击外部空白即可轻快收起。',
                      acknowledgeLabel: t('alert.acknowledge'),
                    })
                  }
                >
                  成功提示框
                </Button>
                <Button
                  size="sm"
                  variant="secondary"
                  testId="dev-hub-alert-mandatory"
                  onClick={() =>
                    void showAlert({
                      severity: 'info',
                      dismissible: false,
                      title: '请妥善保存一次性主恢复码',
                      description: '该安全密钥仅显示这一次。显式声明必读守护后，点击外部空白或按 Esc 均会触发顶部轴心钟摆摇晃防误关。',
                      acknowledgeLabel: '我已妥善保存',
                    })
                  }
                >
                  必读恢复码（强制摇晃）
                </Button>
                <Button
                  size="sm"
                  variant="primary"
                  severity="warning"
                  testId="dev-hub-alert-warning"
                  onClick={() =>
                    void showAlert({
                      severity: 'warning',
                      title: '即将切换音轨规格',
                      description: '当前项目包含未保存的章节时间码，切换前建议先本地暂存草稿。点击空白或按 Esc 将触发钟摆摇晃提醒。',
                      acknowledgeLabel: t('alert.acknowledge'),
                    })
                  }
                >
                  警告提示框（摇晃）
                </Button>
                <Button
                  size="sm"
                  variant="primary"
                  severity="danger"
                  testId="dev-hub-alert-danger"
                  onClick={() =>
                    void showAlert({
                      severity: 'danger',
                      title: '操作被安全策略拦截',
                      description: '检测到异常高频提交，已保护当前草稿，请稍后重试。',
                      acknowledgeLabel: t('alert.acknowledge'),
                    })
                  }
                >
                  危险提示框（摇晃）
                </Button>
                <Button
                  size="sm"
                  variant="secondary"
                  severity="danger"
                  testId="dev-hub-confirm-btn"
                  onClick={() =>
                    void confirm({
                      severity: 'danger',
                      title: '确认永久删除该草稿？',
                      description: '删除后无法恢复；点击外部空白区域将触发钟摆摇晃防呆提示，按 Esc 安全归结为取消。',
                      confirmLabel: '确认删除',
                      cancelLabel: t('common.cancel'),
                    }).then(ok => {
                      pushToast(ok ? '已确认删除草稿' : '已安全取消操作', ok ? 'danger' : 'info')
                    })
                  }
                >
                  Confirm 确认框
                </Button>
              </div>

              <div className="dkf-pg-row" style={{ justifyContent: 'space-between', paddingTop: '6px' }}>
                <span className="dkf-pg-card__title">2. 五语义着色发光紧凑 Toast 与位置切换</span>
                <PillSwitcher<ToastPlacement>
                  size="sm"
                  tone="soft"
                  ariaLabel="通知位置切换"
                  value={toastPlacement}
                  onValueChange={setToastPlacement}
                  testId="dev-hub-toast-placement"
                  options={[
                    { id: 'bottom-right', label: '右下叠卡' },
                    { id: 'top-center', label: '顶部居中' },
                  ]}
                />
              </div>

              <div className="dkf-pg-row">
                <Button size="sm" variant="secondary" testId="dev-hub-toast-info" onClick={() => pushToast('已同步观看到 02:18 进度', 'info')}>
                  Info 主题光晕
                </Button>
                <Button size="sm" variant="secondary" severity="success" testId="dev-hub-toast-success" onClick={() => pushToast('操作成功完成~', 'success')}>
                  Success 翠绿光晕
                </Button>
                <Button size="sm" variant="secondary" severity="warning" testId="dev-hub-toast-warning" onClick={() => pushToast('弱网波动，已平滑切至 720P 缓冲轨', 'warning')}>
                  Warning 琥珀光晕
                </Button>
                <Button size="sm" variant="secondary" severity="danger" testId="dev-hub-toast-danger" onClick={() => pushToast('网络连接失败，请稍后重试', 'danger')}>
                  Danger 绯红光晕
                </Button>
                <Button
                  size="sm"
                  variant="tertiary"
                  testId="dev-hub-toast-promise"
                  onClick={() =>
                    void promiseToast(
                      new Promise<string>(resolve => setTimeout(() => resolve('4K 封面已入库'), 900)),
                      {
                        loading: '正在校验封面分辨率与色彩配置⋯⋯',
                        success: msg => `处理完成：${msg}`,
                        error: () => '校验失败',
                      },
                    )
                  }
                >
                  异步 Loading → Success
                </Button>
              </div>
            </div>

            <div className="dkf-pg-card">
              <div className="dkf-pg-card__title">3. 表单校验非法提交水平阻尼摇头（Headshake）与底部红线展开</div>
              <Field label="非法短链校验（按回车或点按钮触发阻尼摇头）" error="该标识属于系统保留词，请更换其他名称" required>
                <TextField
                  value={invalidHandle}
                  onValueChange={setInvalidHandle}
                  shakeTrigger={shakeCount}
                  showInlineErrorIcon
                  prefix="dokidoki.moe/@"
                  testId="dev-hub-shake-input"
                />
              </Field>
              <Field label="六位验证码错误摇头反馈" error="验证码不匹配，请重新输入">
                <OtpInput
                  value={otpVal}
                  onValueChange={setOtpVal}
                  shakeTrigger={shakeCount}
                  testId="dev-hub-shake-otp"
                />
              </Field>
              <div className="dkf-pg-row">
                <Button
                  size="sm"
                  variant="primary"
                  severity="danger"
                  testId="dev-hub-trigger-shake"
                  onClick={() => setShakeCount(c => c + 1)}
                >
                  模拟校验失败摇头
                </Button>
                <Badge tone="neutral" testId="dev-hub-shake-counter">
                  已触发 <RollingNumber value={shakeCount} /> 次
                </Badge>
              </div>
            </div>
          </div>
        </section>

        {/* Lab 2: Pointer & Multi-Wave Ripple Physics Lab */}
        <section className="dkf-pg-section" data-testid="dev-hub-pointer-lab">
          <SectionHeader
            icon={<Sparkles size={18} />}
            title="指针事件类型与全组件跟色水波纹物理检测台"
            watermark="POINTER & RIPPLE"
            badge="实时遥测"
          />
          <div className="dkf-pg-grid-2">
            <div className="dkf-pg-card">
              <div className="dkf-pg-card__title">全组件水波纹压力采样区（按主题色与按钮语义自动跟色）</div>
              <div className="dkf-pg-row">
                <Button variant="primary" testId="dev-hub-ripple-primary">主按钮波纹</Button>
                <Button variant="secondary" severity="success" testId="dev-hub-ripple-success">翠绿语义波纹</Button>
                <Button variant="secondary" severity="warning" testId="dev-hub-ripple-warning">琥珀语义波纹</Button>
                <Button variant="secondary" severity="danger" testId="dev-hub-ripple-danger">珊瑚语义波纹</Button>
                <SoftIconButton label="图标波纹">
                  <Sparkles size={17} />
                </SoftIconButton>
              </div>
              <div className="dkf-pg-row">
                <Segmented<'a' | 'b' | 'c'>
                  ariaLabel="波纹分段检测"
                  value={rippleSeg}
                  onValueChange={setRippleSeg}
                  testId="dev-hub-ripple-segmented"
                  options={[
                    { id: 'a', label: '列表波纹' },
                    { id: 'b', label: '双层反白' },
                    { id: 'c', label: '像素贴合' },
                  ]}
                />
                <Pagination
                  page={ripplePage}
                  totalPages={12}
                  onPageChange={setRipplePage}
                  testId="dev-hub-ripple-pagination"
                />
              </div>
              <Accordion
                testId="dev-hub-ripple-accordion"
                items={[
                  {
                    id: 'r1',
                    title: '整行标题全宽水波纹检验（点击任意位置触发扩散包络圆）',
                    content: '展开面板采用零外框柔光过渡，与 KIRAKIRA AccordionItem 头部整行波纹完全一致。',
                  },
                ]}
              />
            </div>

            <div className="dkf-pg-card">
              <div className="dkf-pg-card__title">实时指针与波纹物理指标（点击左侧任意控件更新）</div>
              <div className="dkf-pg-diag-metrics">
                <div className="dkf-pg-diag-chip">
                  <span>最新指针类型（pointerType）</span>
                  <strong className="dkf-tabular" data-testid="dev-hub-pointer-type">{pointerType}</strong>
                </div>
                <div className="dkf-pg-diag-chip">
                  <span>设备最大触点数（maxTouchPoints）</span>
                  <strong className="dkf-tabular">{touchPoints}</strong>
                </div>
                <div className="dkf-pg-diag-chip">
                  <span>最近一次波纹色调通道</span>
                  <strong className="dkf-tabular" data-testid="dev-hub-ripple-tone">
                    {lastRipple ? lastRipple.tone : '—'}
                  </strong>
                </div>
                <div className="dkf-pg-diag-chip">
                  <span>包络扩散半径（对角最远顶点）</span>
                  <strong className="dkf-tabular" data-testid="dev-hub-ripple-radius">
                    {lastRipple ? `${lastRipple.radiusPx} px` : '—'}
                  </strong>
                </div>
                <div className="dkf-pg-diag-chip">
                  <span>触屏 70ms 滚动防误触取消</span>
                  <strong className="dkf-tabular">
                    {lastRipple ? (lastRipple.cancelledByScroll ? '已拦截滚动误触' : '正常释放扩散') : '待触发'}
                  </strong>
                </div>
                <div className="dkf-pg-diag-chip">
                  <span>全局 O(1) 文档委托监听引擎</span>
                  <strong className="dkf-tabular" data-testid="dev-hub-ripple-delegation-count">
                    {delegationCount}
                  </strong>
                </div>
                <div className="dkf-pg-diag-chip">
                  <span>浏览器 theme-color 实时同步</span>
                  <strong className="dkf-tabular" data-testid="dev-hub-theme-color">
                    {activeThemeColor}
                  </strong>
                </div>
                <div className="dkf-pg-diag-chip">
                  <span>宿主窗口安全区（ViewportPort）</span>
                  <strong className="dkf-tabular" data-testid="dev-hub-chrome-metrics">
                    {chromeMetrics.isFrameless ? 'frameless' : 'standard'} · top {chromeMetrics.titleBarHeight}px · L{' '}
                    {chromeMetrics.leadingControlsInset}px / R {chromeMetrics.trailingControlsInset}px
                  </strong>
                </div>
                <div className="dkf-pg-diag-chip">
                  <span>网络连通性与后台任务数</span>
                  <strong className="dkf-tabular" data-testid="dev-hub-resilience-metrics">
                    {networkStatus} · tasks {backgroundTasks.length}
                  </strong>
                </div>
              </div>
              <div className="dkf-pg-row" style={{ marginTop: '4px' }}>
                <Button
                  size="sm"
                  variant="secondary"
                  shape="capsule"
                  testId="dev-hub-toggle-offline"
                  onClick={() => setSimulatedOffline(!simulatedOffline)}
                >
                  {networkStatus === 'offline' ? '恢复在线态' : '演练离线横幅'}
                </Button>
                <Button
                  size="sm"
                  variant="tertiary"
                  shape="capsule"
                  testId="dev-hub-spawn-task"
                  onClick={() =>
                    upsertBackgroundTask({
                      id: 'hub-transcode',
                      title: '封面色板批量校验',
                      detail: '跨路由驻留任务演示',
                      progress: 64,
                      status: 'running',
                    })
                  }
                >
                  注入后台任务
                </Button>
              </div>
            </div>
          </div>
        </section>

        {/* Lab 3: OKLab 10-Step Dynamic Color Ramp Lab */}
        <section className="dkf-pg-section" data-testid="dev-hub-color-lab">
          <SectionHeader
            icon={<Palette size={18} />}
            title="OKLab 十阶感知色板与自动深浅墨水翻转实验室"
            watermark="OKLAB RAMP"
            badge={effectiveSeedHex.toUpperCase()}
          />
          <div className="dkf-pg-grid-2">
            <div className="dkf-pg-card">
              <div className="dkf-pg-card__title">
                当前种子色十阶 OKLab 派生梯队（按 WCAG 对比度自动择优切换深浅墨水）
              </div>
              <div className="dkf-dev-ramp-grid" data-testid="dev-hub-oklab-ramp">
                {colorRamp.map(item => (
                  <div
                    key={item.step}
                    className="dkf-dev-ramp-swatch"
                    style={{ backgroundColor: item.hex, color: item.onHex }}
                  >
                    <span className="dkf-tabular" style={{ fontWeight: 800 }}>
                      {item.step}
                    </span>
                    <span className="dkf-tabular" style={{ fontSize: '11px', opacity: 0.9 }}>
                      {item.hex.toUpperCase()}
                    </span>
                    <span className="dkf-tabular" style={{ fontSize: '10.5px', opacity: 0.78 }}>
                      Y={item.luminance.toFixed(2)}
                    </span>
                  </div>
                ))}
              </div>
            </div>

            <div className="dkf-pg-card">
              <div className="dkf-pg-card__title">实时自定义种子色拖动（十阶色板与跟色水波纹联动）</div>
              <ColorPicker
                showPresets
                value={effectiveSeedHex}
                onValueChange={hex => setCustomSeedHex(hex, { persist: false })}
                onValueCommit={hex => setCustomSeedHex(hex, { persist: true })}
              />
            </div>
          </div>
        </section>

        {/* Lab 4: Editable Multilingual Typography & CJK Glyph Lab */}
        <section className="dkf-pg-section" data-testid="dev-hub-font-lab">
          <SectionHeader
            icon={<Layers size={18} />}
            title="可编辑多语种字重与 CJK 异体字形渲染测试台"
            watermark="TYPOGRAPHY"
            actions={
              <div className="dkf-pg-row">
                <PillSwitcher<'ltr' | 'rtl'>
                  size="sm"
                  tone="chip"
                  ariaLabel="读写方向切换"
                  value={previewDir}
                  onValueChange={setPreviewDir}
                  testId="dev-hub-dir-toggle"
                  options={[
                    { id: 'ltr', label: 'LTR' },
                    { id: 'rtl', label: 'RTL' },
                  ]}
                />
                <PillSwitcher<SupportedLocale>
                  size="sm"
                  tone="soft"
                  ariaLabel="字形测试语言"
                  value={fontLang}
                  onValueChange={setFontLang}
                  testId="dev-hub-font-lang"
                  options={FONT_LOCALE_SAMPLES}
                />
              </div>
            }
          />
          <div className="dkf-pg-card">
            <div className="dkf-pg-grid-3">
              <Field label={`字号：${fontSizePx}px`}>
                <Slider value={fontSizePx} min={14} max={42} onValueChange={setFontSizePx} resetValue={22} />
              </Field>
              <Field label={`字重：${fontWeight}`}>
                <Slider value={fontWeight} min={400} max={800} step={50} onValueChange={setFontWeight} resetValue={500} />
              </Field>
              <Field label={`行高：${lineHeightRatio.toFixed(2)}`}>
                <Slider
                  value={lineHeightRatio}
                  min={1.2}
                  max={2.2}
                  step={0.05}
                  onValueChange={setLineHeightRatio}
                  resetValue={1.65}
                />
              </Field>
            </div>
            <div
              dir={previewDir}
              lang={fontLang}
              data-testid="dev-hub-font-preview"
              className="dkf-dev-font-stage dkf-tabular"
              style={{
                fontSize: `${fontSizePx}px`,
                fontWeight,
                lineHeight: lineHeightRatio,
              }}
            >
              {fontText}
            </div>
            <div className="dkf-dev-locale-matrix" data-testid="dev-hub-locale-matrix">
              {FONT_LOCALE_SAMPLES.map(sample => (
                <div
                  key={sample.id}
                  lang={sample.id}
                  data-testid={`dev-hub-lang-specimen-${sample.id}`}
                  className="dkf-dev-locale-cell"
                >
                  <div className="dkf-dev-locale-cell__head">
                    <span>{sample.label}</span>
                    <span className="dkf-tabular">{sample.id}</span>
                  </div>
                  <div className="dkf-dev-locale-cell__sample">骨 直 令 关 门 羽 刃 道 海 窗</div>
                </div>
              ))}
            </div>
            <div dir={previewDir} className="dkf-pg-grid-2" data-testid="dev-hub-rtl-slider-stage">
              <Field label={`方向镜像 Slider（${previewDir.toUpperCase()}）：${rtlSliderVal}%`}>
                <Slider value={rtlSliderVal} onValueChange={setRtlSliderVal} resetValue={64} />
              </Field>
              <Field label={`方向镜像 CapsuleSlider（${previewDir.toUpperCase()}）`}>
                <CapsuleSlider label="弹幕密度" value={rtlCapsuleVal} onValueChange={setRtlCapsuleVal} resetValue={72} />
              </Field>
            </div>
            <Textarea
              value={fontText}
              onValueChange={setFontText}
              aria-label="编辑多语种测试样张"
              testId="dev-hub-font-editor"
              minRows={2}
            />
          </div>
        </section>

        {/* Lab 5: Full Status & Error Stage Gallery (233 / 403 / 404 / 500 / 502 / 503 / Offline) */}
        <section className="dkf-pg-section" data-testid="dev-hub-status-lab">
          <SectionHeader
            icon={<Compass size={18} />}
            title="全站状态与错误舞台画廊（含 16 步弹性角标水印）"
            watermark="ERROR STAGES"
            badge={STATUS_GALLERY_CODES.length}
            actions={
              <PillSwitcher<string>
                size="sm"
                tone="soft"
                ariaLabel="错误状态码切换"
                value={String(statusCode)}
                onValueChange={val =>
                  setStatusCode(val === 'offline' ? 'offline' : (Number(val) as StatusStageCode))
                }
                testId="dev-hub-status-segmented"
                options={STATUS_GALLERY_CODES.map(c => ({
                  id: String(c),
                  label: c === 'offline' ? 'Offline' : String(c),
                }))}
              />
            }
          />
          <StatusStage
            code={statusCode}
            testId="dev-hub-status-preview"
            title={activeStatusCopy.title}
            description={activeStatusCopy.desc}
            action={
              <Button variant="primary" shape="capsule" href="/">
                {t('status.backHome')}
              </Button>
            }
            secondaryAction={
              <Button
                variant="secondary"
                shape="capsule"
                onClick={() =>
                  void showAlert({
                    severity: 'info',
                    title: `状态舞台 ${String(statusCode)} 诊断`,
                    description: '所有异常舞台均保留社区导航外壳、主题偏好与温和恢复动作，不暴露底层技术堆栈。',
                    acknowledgeLabel: t('alert.acknowledge'),
                  })
                }
              >
                查看设计说明
              </Button>
            }
          />
        </section>
      </div>
    </CommunityAppShell>
  )
}
