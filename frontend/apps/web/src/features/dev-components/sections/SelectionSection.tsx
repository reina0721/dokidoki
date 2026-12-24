import { useAppShell } from '@dokidoki/app-shell'
import {
  Autocomplete,
  Badge,
  Button,
  CapsuleSlider,
  CheckCard,
  Checkbox,
  CheckboxGroup,
  Combobox,
  CoverSceneArt,
  Divider,
  Download,
  DropdownMenu,
  Field,
  MoreHorizontal,
  RadioGroup,
  SectionHeader,
  Select,
  Share2,
  Slider,
  SlidersHorizontal,
  Switch,
  Trash2,
} from '@dokidoki/design-system'
import { useState } from 'react'
import {
  ALL_SYNC_KEYS,
  CREATOR_OPTIONS,
  STRESS_CREATOR_OPTIONS,
  type PlaygroundSectionProps,
} from './shared.ts'

export function SelectionSection({ globalDisabled, stressMode }: PlaygroundSectionProps) {
  const { t, pushToast } = useAppShell()
  const activeCreatorOptions = stressMode ? STRESS_CREATOR_OPTIONS : CREATOR_OPTIONS

  const [checkedSync, setCheckedSync] = useState<string[]>(['timeline', 'danmakuGuard'])
  const [selectedCards, setSelectedCards] = useState<readonly string[]>(['sakura-train', 'atelier-clouds'])
  const [autoplayOn, setAutoplayOn] = useState(true)
  const [hiResAudio, setHiResAudio] = useState(false)
  const [sponsorTier, setSponsorTier] = useState<'monthly' | 'season' | 'annual'>('season')
  const [quality, setQuality] = useState<'4k' | '1080p60' | '720p'>('1080p60')
  const [coCreator, setCoCreator] = useState<string | null>('hoshino')
  const [multiCreators, setMultiCreators] = useState<string[]>(['hoshino', 'aoisynth'])
  const [autoQuery, setAutoQuery] = useState('')
  const [volume, setVolume] = useState(68)
  const [pitchShift, setPitchShift] = useState(4)
  const [durationRange, setDurationRange] = useState<readonly [number, number]>([10, 75])
  const [danmakuOpacity, setDanmakuOpacity] = useState(62)

  return (
    <section id="section-selection" data-testid="section-selection" className="dkf-pg-section">
      <SectionHeader
        icon={<SlidersHorizontal size={18} />}
        title="全选/半选复选框、枚举检索 Combobox、自由联想与双极滑条"
        watermark="SELECTION"
        badge="8 项原语"
      />

      <div className="dkf-pg-grid-2">
        <div className="dkf-pg-card">
          <div className="dkf-pg-card__title">全选 / 半选双向联动与统一描边动画的批量封面勾选卡</div>
          <CheckboxGroup
            value={checkedSync}
            allValues={ALL_SYNC_KEYS}
            onValueChange={setCheckedSync}
            disabled={globalDisabled}
            testId="playground-checkbox-group"
          >
            <Checkbox
              parent
              label="全选投稿发布联动项"
              description="当前已勾选 2/3 子项时自动呈现柔和半选横杠态"
              testId="playground-checkbox-parent"
            />
            <div style={{ paddingInlineStart: '22px', display: 'flex', flexDirection: 'column', gap: '4px' }}>
              <Checkbox value="timeline" label="同步推送至关注者动态时间线" testId="playground-checkbox-timeline" />
              <Checkbox value="danmakuGuard" label="开启高能弹幕防剧透智能保护" testId="playground-checkbox-guard" />
              <Checkbox value="remixLicense" label="允许社区同人二创与混音演绎" testId="playground-checkbox-remix" />
            </div>
          </CheckboxGroup>

          <div className="dkf-pg-grid-3">
            {(['sakura-train', 'atelier-clouds', 'starlight-live'] as const).map((scene, i) => {
              const checked = selectedCards.includes(scene)
              return (
                <CheckCard
                  key={scene}
                  checked={checked}
                  disabled={globalDisabled}
                  testId={`playground-checkcard-${scene}`}
                  cover={<CoverSceneArt scene={scene} />}
                  title={`精选分镜 #0${i + 1}`}
                  onCheckedChange={next =>
                    setSelectedCards(prev =>
                      next ? [...prev, scene] : prev.filter(id => id !== scene),
                    )
                  }
                />
              )
            })}
          </div>
        </div>

        <div className="dkf-pg-card">
          <div className="dkf-pg-card__title">正交分工：Select（固定枚举）/ Combobox（受控多选）/ Autocomplete（自由输入）</div>
          <div className="dkf-pg-row">
            <span className="dkf-pg-inline-switch">
              <Switch checked={autoplayOn} onCheckedChange={setAutoplayOn} ariaLabel="自动连播" disabled={globalDisabled} />
              <span>播单自动连播</span>
            </span>
            <span className="dkf-pg-inline-switch">
              <Switch checked={hiResAudio} onCheckedChange={setHiResAudio} ariaLabel="无损音质" disabled={globalDisabled} />
              <span>无损母带音轨</span>
            </span>
            <Select
              value={quality}
              onValueChange={setQuality}
              disabled={globalDisabled}
              ariaLabel="清晰度选择"
              testId="playground-select-quality"
              options={[
                { value: '4k', label: stressMode ? '4K · สวัสดีชาวโลก' : '4K 臻彩高码率' },
                { value: '1080p60', label: '1080P 60帧高帧率' },
                { value: '720p', label: '720P 省流流畅' },
              ]}
            />
            <DropdownMenu
              testId="playground-selection-compare-menu"
              trigger={
                <Button
                  size="sm"
                  variant="secondary"
                  disabled={globalDisabled}
                  leadingIcon={<MoreHorizontal size={14} />}
                  testId="playground-selection-compare-menu-btn"
                >
                  对比：磨砂命令菜单
                </Button>
              }
              items={[
                { id: 'share', label: '复制分享链接', icon: <Share2 size={14} />, shortcut: 'C', onSelect: () => pushToast('已复制链接', 'info') },
                { id: 'dl', label: '离线缓存原画', icon: <Download size={14} />, shortcut: 'D', onSelect: () => pushToast('已加入离线缓存队列', 'success') },
                { id: 'sep-1', type: 'separator' },
                { id: 'del', label: '移出播放列表', icon: <Trash2 size={14} />, danger: true, onSelect: () => pushToast('已移出列表', 'warning') },
              ]}
            />
          </div>

          <RadioGroup
            variant="cards"
            value={sponsorTier}
            onValueChange={setSponsorTier}
            disabled={globalDisabled}
            ariaLabel="创作者应援方案"
            testId="playground-radio-cards"
            options={[
              {
                value: 'monthly',
                label: '月度星光应援',
                description: '解锁专属粉丝徽章与高清壁纸原档',
                badge: <Badge tone="soft">¥12</Badge>,
              },
              {
                value: 'season',
                label: '季度连载通行证',
                description: '含先行分镜草稿集与限定动态头像框',
                badge: <Badge>推荐</Badge>,
              },
              {
                value: 'annual',
                label: '年度制片伙伴',
                description: '片尾鸣谢署名与周年纪念设定册',
                badge: <Badge tone="warning">限定</Badge>,
              },
            ]}
          />

          <div className="dkf-pg-grid-2">
            <Field label="主创单选检索（受控枚举 Combobox）">
              <Combobox
                items={activeCreatorOptions}
                value={coCreator}
                onValueChange={setCoCreator}
                emptyText={t('common.noMatches')}
                disabled={globalDisabled}
                testId="playground-combobox"
              />
            </Field>

            <Field label="自由搜索建议（非受控 Autocomplete）">
              <Autocomplete
                value={autoQuery}
                onValueChange={setAutoQuery}
                onSubmit={q => pushToast(`自由提交：${q}`, 'info')}
                disabled={globalDisabled}
                testId="playground-autocomplete"
                suggestions={[
                  { id: 's1', value: '手书动画分镜集', subtitle: '热门创作话题' },
                  { id: 's2', value: '透明水彩云层笔刷', subtitle: '插画技法教程' },
                  { id: 's3', value: '夜色合成器干声分轨', subtitle: '音频工程' },
                ]}
              />
            </Field>
          </div>

          <Field label="联合制作组受控多选（Combobox multiple · 与 TagInput 共用浮层与选项微滑）">
            <Combobox
              multiple
              items={activeCreatorOptions}
              value={multiCreators}
              onValueChange={setMultiCreators}
              disabled={globalDisabled}
              testId="playground-multi-combobox"
            />
          </Field>
        </div>
      </div>

      <div className="dkf-pg-card">
        <div className="dkf-pg-card__title">标准表单滑条 Slider（越界橡皮筋阻尼 / 双极零点微磁吸 / 复位平滑滑回 · 全 RTL 镜像）</div>
        <div className="dkf-pg-grid-3">
          <Field label={`主音量（悬停预览 · 中键或长按复位 68%）：${volume}%`}>
            <Slider
              value={volume}
              onValueChange={setVolume}
              resetValue={68}
              buffered={[[0, 0.86]]}
              tooltip="cursor"
              formatValue={v => `${v}%`}
              disabled={globalDisabled}
              ariaLabel="主音量"
              testId="playground-slider-buffered"
            />
          </Field>

          <Field label={`双极性音频变调（中心 0 半音双向展开）：${pitchShift > 0 ? `+${pitchShift}` : pitchShift} st`}>
            <Slider
              value={pitchShift}
              onValueChange={setPitchShift}
              min={-24}
              max={24}
              origin={0}
              resetValue={0}
              formatValue={v => `${v > 0 ? `+${v}` : v} st`}
              disabled={globalDisabled}
              ariaLabel="音频变调"
              testId="playground-slider-bipolar"
            />
          </Field>

          <Field label={`片长筛选区间：${durationRange[0]} – ${durationRange[1]} 分钟`}>
            <Slider
              value={durationRange}
              onValueChange={next => setDurationRange(next)}
              min={0}
              max={120}
              step={5}
              formatValue={v => `${v}m`}
              disabled={globalDisabled}
              ariaLabel="时长区间"
              testId="playground-slider-range"
            />
          </Field>
        </div>

        <Divider label="播放器与弹幕紧凑浮层专用 CapsuleSlider（限定于媒体面板，不与常规表单滑条混用）" />

        <div style={{ maxWidth: '340px' }}>
          <CapsuleSlider
            label="弹幕不透明度"
            value={danmakuOpacity}
            onValueChange={setDanmakuOpacity}
            resetValue={80}
            disabled={globalDisabled}
            testId="playground-capsule-slider"
          />
        </div>
      </div>
    </section>
  )
}
