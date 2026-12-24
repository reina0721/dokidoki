import { useAppShell } from '@dokidoki/app-shell'
import {
  Bell,
  Button,
  CollapsibleRegion,
  CoverSceneArt,
  EmptyState,
  ErrorState,
  Field,
  InlineAlert,
  PillSwitcher,
  ProgressBar,
  ProgressRing,
  SectionHeader,
  SkeletonAvatar,
  SkeletonText,
  SkeletonThumbCard,
  Slider,
  StatusStage,
  Switch,
  ThumbCard,
  type StatusStageCode,
  type ThumbCardLayout,
  type ToastPlacement,
} from '@dokidoki/design-system'
import type { TranslationKey } from '@dokidoki/i18n'
import { useState } from 'react'
import type { PlaygroundSectionProps } from './shared.ts'

const ALL_STATUS_CODES: readonly StatusStageCode[] = [233, 403, 404, 500, 502, 503, 'offline']

function resolvePlaygroundStatusText(
  code: StatusStageCode,
  t: (key: TranslationKey) => string,
): { readonly title: string; readonly desc: string } {
  switch (code) {
    case 233:
      return {
        title: '彩蛋频道 233 信号已捕获',
        desc: '对标 KIRAKIRA /error/233 的轻快状态舞台，右下角自带 16 步弹性角标水印。',
      }
    case 403:
      return { title: t('status.403.title'), desc: t('status.403.desc') }
    case 500:
      return { title: t('status.500.title'), desc: t('status.500.desc') }
    case 502:
      return {
        title: '上游网关响应超时（502）',
        desc: '边缘节点正在切换至健康实例，请稍候片刻再次尝试。',
      }
    case 503:
      return {
        title: '舞台正在例行维护（503）',
        desc: '维护期间只读缓存可正常访问，完整互动能力将在片刻后恢复。',
      }
    case 'offline':
      return { title: t('status.offline.title'), desc: t('status.offline.desc') }
    default:
      return { title: t('status.404.title'), desc: t('status.404.desc') }
  }
}

export function FeedbackSection({
  viewMode,
}: PlaygroundSectionProps & {
  readonly viewMode: ThumbCardLayout
}) {
  const { t, pushToast, promiseToast, toastPlacement, setToastPlacement, showAlert, confirm } = useAppShell()

  const [progressIndeterminate, setProgressIndeterminate] = useState(false)
  const [progressValue, setProgressValue] = useState(68)
  const [ringSize, setRingSize] = useState(52)
  const [ringThickness, setRingThickness] = useState(5)
  const [bannerVisible, setBannerVisible] = useState(true)
  const [statusPreviewCode, setStatusPreviewCode] = useState<StatusStageCode>(404)

  const activeStatus = resolvePlaygroundStatusText(statusPreviewCode, t)

  return (
    <section id="section-feedback" data-testid="section-feedback" className="dkf-pg-section">
      <SectionHeader
        icon={<Bell size={18} />}
        title="悬停暂停叠卡通知、长文案滚动 AlertModal、进度环、三态骨架屏与 7 码状态舞台"
        watermark="FEEDBACK"
        badge="8 项原语"
      />

      <div className="dkf-pg-grid-2">
        <div className="dkf-pg-card">
          <div className="dkf-pg-row" style={{ justifyContent: 'space-between' }}>
            <span className="dkf-pg-card__title">四层反馈：钟摆摇晃 AlertModal、Confirm 与语义光晕叠卡 Toast</span>
            <PillSwitcher<ToastPlacement>
              size="sm"
              tone="soft"
              ariaLabel="Toast 显示方位"
              value={toastPlacement}
              onValueChange={setToastPlacement}
              options={[
                { id: 'bottom-right', label: '右下叠卡' },
                { id: 'top-center', label: '顶部居中' },
              ]}
            />
          </div>
          <div className="dkf-pg-row">
            <Button
              size="sm"
              variant="primary"
              severity="success"
              testId="open-soft-alert-btn"
              onClick={() =>
                void showAlert({
                  severity: 'success',
                  title: '投稿发布成功',
                  description: '零损失成功回执保留背景色彩并带翠绿柔光，点击外部空白或按 Esc 可顺滑收起。',
                  acknowledgeLabel: t('alert.acknowledge'),
                })
              }
            >
              成功轻回执（点空白关闭）
            </Button>
            <Button
              size="sm"
              variant="primary"
              severity="warning"
              testId="open-swing-alert-btn"
              onClick={() =>
                void showAlert({
                  severity: 'warning',
                  dismissible: false,
                  title: t('alert.defaultTitle'),
                  description: <em>高风险 / 必读提示启用去饱和聚焦幕布，点击外部空白或按 Esc 触发顶部轴心钟摆摇晃。</em>,
                  acknowledgeLabel: t('alert.acknowledge'),
                })
              }
            >
              必读阻断框（点空白摇晃）
            </Button>
            <Button
              size="sm"
              variant="secondary"
              testId="open-long-alert-btn"
              onClick={() =>
                void showAlert({
                  severity: 'warning',
                  title: '社区创作规范与版权协议变更说明',
                  description: (
                    <div style={{ display: 'flex', flexDirection: 'column', gap: '10px' }}>
                      {Array.from({ length: 8 }, (_, idx) => (
                        <p key={idx} style={{ margin: 0 }}>
                          第 {idx + 1} 条：在矮屏设备或长篇公告场景下，阻断弹窗正文自动进入内置 Flex 感知 ScrollArea 滚动区，确保底部确认按钮永不被挤出可视区域外，同时保留点击空白处钟摆摇晃防呆反馈。
                        </p>
                      ))}
                    </div>
                  ),
                  acknowledgeLabel: t('alert.acknowledge'),
                })
              }
            >
              长文案可滚提示框
            </Button>
            <Button
              size="sm"
              variant="secondary"
              severity="warning"
              testId="open-confirm-queue-btn"
              onClick={() =>
                void confirm({
                  severity: 'warning',
                  title: '确认覆盖当前草稿时间轴？',
                  description: '覆盖后将采用新导入的分镜节点；点击弹窗外空白处会触发摇晃提醒。',
                  confirmLabel: '确认覆盖',
                  cancelLabel: t('common.cancel'),
                }).then(ok => pushToast(ok ? '已覆盖草稿时间轴' : '已保留原时间轴', ok ? 'success' : 'info'))
              }
            >
              Confirm 确认窗
            </Button>
            <Button
              size="sm"
              variant="tertiary"
              onClick={() =>
                void promiseToast(
                  new Promise<void>(resolve => setTimeout(resolve, 800)),
                  {
                    loading: '正在转码并校验音频峰值⋯⋯',
                    success: '音频峰值校验通过~',
                    error: '转码校验异常',
                  },
                )
              }
            >
              异步状态流转
            </Button>
          </div>
          <div className="dkf-pg-row">
            <Button
              size="sm"
              variant="secondary"
              testId="toast-info-trigger"
              onClick={() => pushToast('已为你同步上次观看到 02:18 的进度', 'info')}
            >
              普通提示
            </Button>
            <Button
              size="sm"
              variant="secondary"
              severity="success"
              testId="toast-success-trigger"
              onClick={() => pushToast('高清封面与分片校验已通过', 'success')}
            >
              成功回执
            </Button>
            <Button
              size="sm"
              variant="secondary"
              severity="warning"
              testId="toast-warning-trigger"
              onClick={() =>
                pushToast(
                  '多行自适应高度检验：检测到当前移动网络出现短时抖动，已平滑切换至 720P 缓冲轨并在恢复后无缝切回 4K 原画',
                  'warning',
                )
              }
            >
              多行警告提示
            </Button>
            <Button
              size="sm"
              variant="secondary"
              severity="danger"
              testId="toast-undo-trigger"
              onClick={() =>
                pushToast('已将《海边高架线》移出收藏夹', 'danger', {
                  action: {
                    label: t('common.undo'),
                    onClick: () => pushToast('已恢复收藏该作品', 'success'),
                  },
                })
              }
            >
              带撤销动作
            </Button>
            <Button
              size="sm"
              variant="primary"
              shape="capsule"
              testId="burst-toasts-btn"
              onClick={() => {
                pushToast('第一条：草稿已自动保存至本地', 'info')
                setTimeout(
                  () =>
                    pushToast(
                      '第二条（多行高度测算）：音频响度标准化与双声道峰值保护已完成校验，零重叠展开',
                      'success',
                    ),
                  60,
                )
                setTimeout(() => pushToast('第三条：悬停右下角自动冻结倒计时并展开全部通知', 'warning'), 120)
              }}
            >
              连发 3 层叠卡
            </Button>
          </div>

          <CollapsibleRegion open={bannerVisible}>
            <InlineAlert
              tone="accent"
              title="上次观看到 03:12"
              onDismiss={() => setBannerVisible(false)}
              action={
                <Button size="sm" variant="primary" shape="capsule" onClick={() => pushToast('已跳转至 03:12 续播', 'info')}>
                  立即续播
                </Button>
              }
            >
              检测到你在另一台设备有未看完的分镜解读，可一键无缝衔接播放。
            </InlineAlert>
          </CollapsibleRegion>

          <InlineAlert tone="success" title="分片极速秒传就绪">
            4K 60帧视频母带哈希校验完成，随时可定时排期发布。
          </InlineAlert>
        </div>

        <div className="dkf-pg-card">
          <div className="dkf-pg-card__title">实时参数联动 ProgressRing & ProgressBar（定值 ↔ 双波浪不定态）</div>
          <div className="dkf-pg-row" style={{ gap: '20px' }}>
            <ProgressRing
              value={progressIndeterminate ? null : progressValue}
              size={ringSize}
              thickness={ringThickness}
              testId="playground-progress-ring-main"
            >
              {progressIndeterminate ? null : `${progressValue}%`}
            </ProgressRing>
            <ProgressRing value={null} size={42} thickness={4} tone="success" ariaLabel="不定态加载环" />
            <ProgressRing value={84} size={42} thickness={4} tone="warning" />
            <ProgressRing value={36} size={42} thickness={4} tone="danger" />
            <span className="dkf-pg-inline-switch" style={{ marginInlineStart: 'auto' }}>
              <Switch
                checked={progressIndeterminate}
                onCheckedChange={setProgressIndeterminate}
                ariaLabel="切换不定状态"
                testId="progress-indeterminate-switch"
              />
              <span>不定状态</span>
            </span>
          </div>

          <ProgressBar
            value={progressIndeterminate ? null : progressValue}
            height={4}
            showValueLabel
            testId="playground-progress-bar-main"
          />

          <div className="dkf-pg-row" data-testid="playground-loading-buttons-pair">
            <Button variant="primary" loading testId="feedback-loading-active-btn">
              加载中的按钮
            </Button>
            <Button variant="primary" loading disabled testId="feedback-loading-disabled-btn">
              加载中的禁用按钮
            </Button>
          </div>

          <div className="dkf-pg-grid-3">
            <Field label={`进度值：${progressValue}%`}>
              <Slider value={progressValue} onValueChange={setProgressValue} disabled={progressIndeterminate} />
            </Field>
            <Field label={`环尺寸：${ringSize}px`}>
              <Slider value={ringSize} min={28} max={76} onValueChange={setRingSize} />
            </Field>
            <Field label={`环粗细：${ringThickness}px`}>
              <Slider value={ringThickness} min={2} max={10} step={0.5} onValueChange={setRingThickness} />
            </Field>
          </div>
        </div>
      </div>

      <div className="dkf-pg-card">
        <div className="dkf-pg-card__title">净灰零染脏 Skeleton 骨架占位与真实卡片同轨 1:1 零跳变对照（跟随网格 / 列表 / 磁贴三态）</div>
        <div
          className="dkf-video-grid"
          data-view={viewMode}
          data-testid="playground-skeleton-parity-grid"
          style={viewMode === 'grid' ? { gridTemplateColumns: 'repeat(auto-fit, minmax(240px, 1fr))' } : undefined}
        >
          <SkeletonThumbCard layout={viewMode} testId="playground-skeleton-card" />
          <ThumbCard
            layout={viewMode}
            testId="playground-skeleton-compare-card"
            cover={<CoverSceneArt scene="sakura-train" />}
            title="【手书动画】春风穿过海边高架线时的第十七封信"
            description="142 张水彩原画扫描合成，记录海湾樱花雨午后光影。"
            creator="星野绘梨香"
            viewsText="12.8万"
            duration="04:18"
            badge="动画"
            onClick={() => pushToast('骨架对照卡片点击正常', 'info')}
          />
        </div>
        <div className="dkf-pg-row">
          <SkeletonAvatar size={38} />
          <div style={{ flex: 1 }}>
            <SkeletonText lines={2} />
          </div>
        </div>
      </div>

      <div className="dkf-pg-grid-2">
        <EmptyState
          variant="search"
          title="没有找到符合筛选条件的作品"
          description="试试放宽时长区间或清除当前标签筛选条件，发现更多宝藏创作。"
          action={
            <Button variant="secondary" shape="capsule" onClick={() => pushToast('已重置全部筛选条件', 'info')}>
              一键清除筛选
            </Button>
          }
        />

        <ErrorState
          title="实时评论流暂时连接超时"
          description="已为你保留刚才撰写的全部草稿内容，无需刷新整页即可原位重试。"
          retryLabel={t('common.retry')}
          testId="playground-error-state"
          onRetry={async () => {
            await new Promise<void>(r => setTimeout(r, 380))
            pushToast('评论流重连成功', 'success')
          }}
        />
      </div>

      <div className="dkf-pg-card">
        <div className="dkf-pg-row" style={{ justifyContent: 'space-between' }}>
          <span className="dkf-pg-card__title">全站异常与受挫恢复舞台 StatusStage（全 7 码统一）</span>
          <PillSwitcher<string>
            size="sm"
            tone="soft"
            ariaLabel="HTTP 状态码切换"
            value={String(statusPreviewCode)}
            onValueChange={val =>
              setStatusPreviewCode(val === 'offline' ? 'offline' : (Number(val) as StatusStageCode))
            }
            options={ALL_STATUS_CODES.map(c => ({
              id: String(c),
              label: c === 'offline' ? 'Offline' : String(c),
            }))}
          />
        </div>
        <StatusStage
          code={statusPreviewCode}
          testId="playground-status-stage"
          title={activeStatus.title}
          description={activeStatus.desc}
          action={
            <Button variant="primary" shape="capsule" href="/dev">
              前往 /dev 全态画廊
            </Button>
          }
        />
      </div>
    </section>
  )
}
