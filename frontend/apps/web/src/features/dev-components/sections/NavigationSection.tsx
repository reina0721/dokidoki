import {
  Accordion,
  Grid,
  ImageIcon,
  LayoutGrid,
  LayoutList,
  Pagination,
  PillSwitcher,
  ScrollArea,
  SectionHeader,
  Segmented,
  SortControl,
  TabBar,
  type SortDirection,
  type ThumbCardLayout,
} from '@dokidoki/design-system'
import { useState } from 'react'
import type { PlaygroundSectionProps } from './shared.ts'

export function NavigationSection({
  globalDisabled,
  stressMode,
  viewMode,
  onViewModeChange,
}: PlaygroundSectionProps & {
  readonly viewMode: ThumbCardLayout
  readonly onViewModeChange: (next: ThumbCardLayout) => void
}) {
  const [hTab, setHTab] = useState<'all' | 'video' | 'illust' | 'article' | 'locked'>('all')
  const [vTab, setVTab] = useState<'profile' | 'notifications' | 'privacy' | 'playback'>('notifications')
  const [page3, setPage3] = useState(2)
  const [page6, setPage6] = useState(3)
  const [page99, setPage99] = useState(5)
  const [page1024, setPage1024] = useState(1020)
  const [sortBy, setSortBy] = useState<'hot' | 'newest' | 'favorites'>('hot')
  const [sortOrder, setSortOrder] = useState<SortDirection>('desc')
  const [accordionVariant, setAccordionVariant] = useState<'unified' | 'separated'>('unified')
  const [surfaceMode, setSurfaceMode] = useState<'summary' | 'timeline' | 'assets'>('summary')
  const [softMode, setSoftMode] = useState<'all' | 'original' | 'remix'>('all')
  const [glassMode, setGlassMode] = useState<'standard' | 'cinema' | 'ambient'>('cinema')

  return (
    <section id="section-navigation" data-testid="section-navigation" className="dkf-pg-section">
      <SectionHeader
        icon={<LayoutGrid size={18} />}
        title="多风格可滑动切换谱系（TabBar / 四态 Segmented / 滑动 PillSwitcher）、SortControl、分页与手风琴"
        watermark="NAVIGATION"
        badge="8 项原语"
      />

      <div className="dkf-pg-grid-2">
        <div className="dkf-pg-card">
          <div className="dkf-pg-card__title">TabBar 弹性指示条 & 四种不同视觉质感的可滑动/可拖拽 Segmented 切换器</div>
          <TabBar
            ariaLabel="投稿体裁分栏"
            value={hTab}
            onValueChange={id => setHTab(id)}
            items={[
              { id: 'all', label: stressMode ? 'สวัสดี · 全部动态' : '全部动态', badge: 42 },
              { id: 'video', label: '视频稿件', badge: 18 },
              { id: 'illust', label: '插画图集', icon: <ImageIcon size={14} /> },
              { id: 'article', label: '专栏长文' },
              { id: 'locked', label: '内测专区', disabled: true },
            ]}
          />

          <div className="dkf-pg-row" style={{ justifyContent: 'space-between', alignItems: 'center' }}>
            <Segmented<ThumbCardLayout>
              variant="recessed"
              ariaLabel="视图排版模式（KIRAKIRA 满高内凹）"
              value={viewMode}
              onValueChange={onViewModeChange}
              disabled={globalDisabled}
              testId="playground-view-segmented"
              options={[
                { id: 'list', label: '列表', icon: <LayoutList size={14} /> },
                { id: 'grid', label: '网格', icon: <LayoutGrid size={14} /> },
                { id: 'tile', label: '磁贴', icon: <Grid size={14} /> },
              ]}
            />

            <SortControl
              sortBy={sortBy}
              sortOrder={sortOrder}
              disabled={globalDisabled}
              testId="playground-sort"
              onSortChange={(id, order) => {
                setSortBy(id)
                setSortOrder(order)
              }}
              options={[
                { id: 'hot', label: '综合热度' },
                { id: 'newest', label: '发布时间' },
                { id: 'favorites', label: '最多收藏' },
              ]}
            />
          </div>

          <div
            style={{
              display: 'flex',
              flexDirection: 'column',
              gap: '10px',
              padding: '12px 14px',
              borderRadius: 'var(--dkf-radius-card)',
              backgroundColor: 'var(--dkf-bg)',
            }}
          >
            <div className="dkf-pg-row" style={{ justifyContent: 'space-between', alignItems: 'center' }}>
              <span style={{ fontSize: '12px', color: 'var(--dkf-text-3)', fontWeight: 600 }}>
                悬浮白瓷滑块（surface · 设置/卡片内联）
              </span>
              <Segmented<'summary' | 'timeline' | 'assets'>
                variant="surface"
                ariaLabel="工作区面板视图（悬浮白瓷）"
                value={surfaceMode}
                onValueChange={setSurfaceMode}
                disabled={globalDisabled}
                testId="playground-segmented-surface"
                options={[
                  { id: 'summary', label: '概览' },
                  { id: 'timeline', label: '时间轴' },
                  { id: 'assets', label: '素材库' },
                ]}
              />
            </div>

            <div className="dkf-pg-row" style={{ justifyContent: 'space-between', alignItems: 'center' }}>
              <span style={{ fontSize: '12px', color: 'var(--dkf-text-3)', fontWeight: 600 }}>
                无轨柔光胶囊（soft · 零凹槽轻盈筛选）
              </span>
              <Segmented<'all' | 'original' | 'remix'>
                variant="soft"
                ariaLabel="创作来源筛选（无轨柔光）"
                value={softMode}
                onValueChange={setSoftMode}
                disabled={globalDisabled}
                testId="playground-segmented-soft"
                options={[
                  { id: 'all', label: '全部稿件' },
                  { id: 'original', label: '原创首发' },
                  { id: 'remix', label: '二创混剪' },
                ]}
              />
            </div>

            <div className="dkf-pg-row" style={{ justifyContent: 'space-between', alignItems: 'center' }}>
              <span style={{ fontSize: '12px', color: 'var(--dkf-text-3)', fontWeight: 600 }}>
                光学亚克力胶囊（glass · 浮岛舞台模式）
              </span>
              <Segmented<'standard' | 'cinema' | 'ambient'>
                variant="glass"
                ariaLabel="观影舞台模式（光学亚克力）"
                value={glassMode}
                onValueChange={setGlassMode}
                disabled={globalDisabled}
                testId="playground-segmented-glass"
                options={[
                  { id: 'standard', label: '标准' },
                  { id: 'cinema', label: '剧场' },
                  { id: 'ambient', label: '沉浸' },
                ]}
              />
            </div>
          </div>

          <div style={{ display: 'grid', gridTemplateColumns: '168px 1fr', gap: '14px', alignItems: 'start' }}>
            <TabBar
              orientation="vertical"
              ariaLabel="设置中心垂直页签"
              value={vTab}
              onValueChange={id => setVTab(id)}
              items={[
                { id: 'profile', label: '个人资料' },
                { id: 'notifications', label: '消息聚合', badge: 5 },
                { id: 'privacy', label: '隐私与拉黑' },
                { id: 'playback', label: '播放与弹幕' },
              ]}
            />
            <ScrollArea maxHeight={148} className="dkf-pg-scroll-box">
              <div style={{ display: 'flex', flexDirection: 'column', gap: '8px', fontSize: '13px' }}>
                {[
                  '00:18 · 第一幕海风与远景鸥鸟环境音渐入',
                  '00:54 · 副歌合成器琶音切入，高密度应援弹幕预警',
                  '01:36 · 海边高架列车擦肩而过慢镜头帧率解析',
                  '02:15 · 透明水彩云层叠色笔刷参数附注',
                  '03:04 · 尾奏木吉他独奏与制作人员鸣谢名单',
                  '03:48 · 彩蛋分镜草稿与下期连载预告',
                ].map(line => (
                  <div key={line} style={{ padding: '6px 10px', borderRadius: '8px', backgroundColor: 'var(--dkf-inset-bg)' }}>
                    {line}
                  </div>
                ))}
              </div>
            </ScrollArea>
          </div>
        </div>

        <div className="dkf-pg-card">
          <div className="dkf-pg-card__title">实测滑块多边界分页器（含 1024 四位页码与直输跳页）与一体式无框手风琴</div>
          <div style={{ display: 'flex', flexDirection: 'column', gap: '10px' }}>
            <div className="dkf-pg-row">
              <Pagination
                page={1}
                totalPages={1}
                onPageChange={() => {}}
                disabled={globalDisabled}
                testId="playground-pagination-1"
              />
              <Pagination
                page={page3}
                totalPages={3}
                onPageChange={setPage3}
                disabled={globalDisabled}
                testId="playground-pagination-3"
              />
            </div>
            <Pagination
              page={page6}
              totalPages={6}
              onPageChange={setPage6}
              disabled={globalDisabled}
              testId="playground-pagination-6"
            />
            <Pagination
              page={page99}
              totalPages={99}
              onPageChange={setPage99}
              disabled={globalDisabled}
              testId="playground-pagination-99"
            />
            <Pagination
              page={page1024}
              totalPages={1024}
              onPageChange={setPage1024}
              disabled={globalDisabled}
              testId="playground-pagination-1024"
            />
          </div>

          <div className="dkf-pg-row" style={{ justifyContent: 'space-between' }}>
            <span style={{ fontSize: '12.5px', fontWeight: 650, color: 'var(--dkf-text-2)' }}>
              无框手风琴容器样式（轻量 PillSwitcher，无冗余凹轨）
            </span>
            <PillSwitcher<'unified' | 'separated'>
              size="sm"
              tone="chip"
              ariaLabel="手风琴容器形态"
              value={accordionVariant}
              onValueChange={setAccordionVariant}
              testId="playground-accordion-variant-pill"
              options={[
                { id: 'unified', label: '一体式浮层' },
                { id: 'separated', label: '独立分卡' },
              ]}
            />
          </div>

          <Accordion
            variant={accordionVariant}
            defaultValue={['ep-notes']}
            disabled={globalDisabled}
            testId="playground-accordion"
            items={[
              {
                id: 'ep-notes',
                title: '制作手记与分集时间轴说明（展开项通栏柔光高亮）',
                content: '全片共绘制 142 张原画卡，背景采用纯手工水彩扫描后叠加柔和体积光，零生硬黑线勾边。',
              },
              {
                id: 'bgm-credits',
                title: '配乐授权与同人二创共享协议',
                content: '遵循署名-非商业性使用共享规范，欢迎社区创作者下载干声分轨进行改编重混。',
              },
            ]}
          />
        </div>
      </div>
    </section>
  )
}
