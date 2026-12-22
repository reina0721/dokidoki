import { useAppShell } from '@dokidoki/app-shell'
import {
  AnimatedStateIcon,
  Bell,
  Bookmark,
  BrandLogo,
  Button,
  CopyButton,
  Divider,
  Fab,
  Gift,
  Heart,
  MessageCircle,
  PartyPopper,
  Plus,
  SectionHeader,
  Send,
  SoftIconButton,
  Sparkles,
  ThumbsUp,
  ToggleButton,
  ToggleGroup,
  Trash2,
} from '@dokidoki/design-system'
import { useState } from 'react'
import type { PlaygroundSectionProps } from './shared.ts'

export function ActionsSection({ globalDisabled, stressMode }: PlaygroundSectionProps) {
  const { pushToast } = useAppShell()
  const [reactions, setReactions] = useState<readonly string[]>(['up', 'sakura'])
  const [logoCollapsed, setLogoCollapsed] = useState(false)
  const [animPlaying, setAnimPlaying] = useState(true)
  const [animHeart, setAnimHeart] = useState(true)
  const [animSaved, setAnimSaved] = useState(false)
  const [animVolume, setAnimVolume] = useState(true)

  return (
    <section id="section-actions" data-testid="section-actions" className="dkf-pg-section">
      <SectionHeader
        icon={<Sparkles size={18} />}
        title="动作触发、动态品牌字标与状态过渡图标"
        watermark="ACTIONS"
        badge="8 项原语"
      />

      <div className="dkf-pg-grid-2">
        <div className="dkf-pg-card">
          <div className="dkf-pg-card__title">单一三级词表（primary / secondary / tertiary）× 四级语义 × 保宽异步</div>
          <div className="dkf-pg-row">
            <Button variant="primary" disabled={globalDisabled}>
              {stressMode ? 'สวัสดี · 主要强调' : '主要强调'}
            </Button>
            <Button variant="primary" severity="success" disabled={globalDisabled}>
              发布成功
            </Button>
            <Button
              variant="primary"
              severity="warning"
              disabled={globalDisabled}
              testId="playground-warning-emblem-btn"
            >
              限流提醒
            </Button>
            <Button
              variant="primary"
              severity="danger"
              disabled={globalDisabled}
              testId="playground-danger-emblem-btn"
            >
              高危移除
            </Button>
          </div>

          <div className="dkf-pg-row">
            <Button variant="secondary" disabled={globalDisabled}>
              次要轻底
            </Button>
            <Button variant="secondary" severity="success" disabled={globalDisabled}>
              已通过
            </Button>
            <Button variant="secondary" severity="warning" disabled={globalDisabled}>
              待复核
            </Button>
            <Button variant="secondary" severity="danger" disabled={globalDisabled}>
              撤回稿件
            </Button>
          </div>

          <div className="dkf-pg-row">
            <Button variant="tertiary" size="sm" disabled={globalDisabled}>
              紧凑 32px
            </Button>
            <Button variant="tertiary" size="md" leadingIcon={<Send size={14} />} disabled={globalDisabled}>
              标准 38px
            </Button>
            <Button variant="primary" size="lg" shape="capsule" disabled={globalDisabled}>
              胶囊 44px
            </Button>
            <Button variant="secondary" loading>
              静态加载态
            </Button>
            <Button
              variant="primary"
              disabled={globalDisabled}
              testId="playground-async-btn"
              onAsyncClick={async () => {
                await new Promise<void>(r => setTimeout(r, 420))
                pushToast('异步提交完成，按钮宽度全程零跳动', 'success')
              }}
            >
              点击实测保宽异步
            </Button>
          </div>

          <Divider label="流星品牌字标折叠展开 & 矢量状态动效图标" />

          <div className="dkf-pg-row" style={{ justifyContent: 'space-between' }}>
            <div className="dkf-pg-row">
              <BrandLogo collapsed={logoCollapsed} showStripes testId="playground-brand-logo" />
              <Button
                size="sm"
                variant="secondary"
                shape="capsule"
                testId="playground-brand-collapse-btn"
                onClick={() => setLogoCollapsed(v => !v)}
              >
                {logoCollapsed ? '展开字标' : '折叠字标'}
              </Button>
            </div>

            <div className="dkf-pg-row">
              <SoftIconButton
                size="sm"
                active={animPlaying}
                label="播放或暂停状态图标"
                onClick={() => setAnimPlaying(v => !v)}
              >
                <AnimatedStateIcon kind="play-pause" active={animPlaying} />
              </SoftIconButton>
              <SoftIconButton
                size="sm"
                active={animHeart}
                label="喜爱状态图标"
                onClick={() => setAnimHeart(v => !v)}
              >
                <AnimatedStateIcon kind="heart" active={animHeart} />
              </SoftIconButton>
              <SoftIconButton
                size="sm"
                active={animSaved}
                label="收藏状态图标"
                onClick={() => setAnimSaved(v => !v)}
              >
                <AnimatedStateIcon kind="bookmark" active={animSaved} />
              </SoftIconButton>
              <SoftIconButton
                size="sm"
                active={animVolume}
                label="音量状态图标"
                onClick={() => setAnimVolume(v => !v)}
              >
                <AnimatedStateIcon kind="volume" active={animVolume} />
              </SoftIconButton>
            </div>
          </div>
        </div>

        <div className="dkf-pg-card">
          <div className="dkf-pg-card__title">五彩纸屑礼花、双层锁宽 CopyButton、四档图标钮、表态组与悬浮按钮</div>
          <div className="dkf-pg-row">
            <Button
              variant="primary"
              shape="capsule"
              confetti
              disabled={globalDisabled}
              leadingIcon={<PartyPopper size={16} />}
              testId="playground-confetti-btn"
              onClick={() => pushToast('恭喜达成创作者百粉里程碑！', 'success')}
            >
              放礼花庆祝
            </Button>

            <CopyButton
              text="https://dokidoki.moe/v/DK1x9A2k"
              label="复制"
              copiedLabel="已复制完整分享短链"
              disabled={globalDisabled}
              testId="playground-copy-btn"
            />

            <Fab
              extended
              icon={<Plus size={20} />}
              label="发布动态"
              disabled={globalDisabled}
              onClick={() => pushToast('打开发布动态创作面板', 'info')}
            />
            <Fab
              icon={<Sparkles size={20} />}
              label="快捷灵感"
              disabled={globalDisabled}
              onClick={() => pushToast('已记录一条创作灵感', 'success')}
            />
          </div>

          <div className="dkf-pg-row">
            <SoftIconButton size="xs" label="微缩动作（带扩热区）" disabled={globalDisabled}>
              <Heart size={13} />
            </SoftIconButton>
            <SoftIconButton size="sm" label="喜欢" disabled={globalDisabled}>
              <Heart size={16} />
            </SoftIconButton>
            <SoftIconButton size="md" active label="已收藏" disabled={globalDisabled}>
              <Bookmark size={18} />
            </SoftIconButton>
            <SoftIconButton size="md" badgeDot label="新动态红点" disabled={globalDisabled}>
              <Sparkles size={18} />
            </SoftIconButton>
            <SoftIconButton size="lg" badgeCount={12} label="消息通知" disabled={globalDisabled}>
              <Bell size={20} />
            </SoftIconButton>
            <SoftIconButton size="md" badgeCount={128} label="爆满通知" disabled={globalDisabled}>
              <MessageCircle size={18} />
            </SoftIconButton>
            <SoftIconButton size="md" severity="danger" label="移除" disabled={globalDisabled}>
              <Trash2 size={18} />
            </SoftIconButton>
          </div>

          <ToggleGroup
            multiple
            value={reactions}
            onValueChange={setReactions}
            disabled={globalDisabled}
            ariaLabel="社区互动表态"
            testId="playground-reaction-group"
          >
            <ToggleButton value="up">
              <ThumbsUp size={13} />
              <span>赞同 128</span>
            </ToggleButton>
            <ToggleButton value="sakura">🌸 花瓣 64</ToggleButton>
            <ToggleButton value="star">✨ 惊艳 32</ToggleButton>
            <ToggleButton value="gift">
              <Gift size={13} />
              <span>充电 19</span>
            </ToggleButton>
          </ToggleGroup>
        </div>
      </div>
    </section>
  )
}
