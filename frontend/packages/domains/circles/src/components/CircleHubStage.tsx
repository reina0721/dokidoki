import { useAppShell } from '@dokidoki/app-shell'
import {
  Avatar,
  Badge,
  Button,
  COVER_SCENE_ACCENT_HEX,
  CheckCircle2,
  CoverAtmosphereScope,
  CoverSceneArt,
  Dialog,
  Drawer,
  DropdownMenu,
  EditorialCardSubAction,
  EditorialPostCard,
  EmptyState,
  Field,
  FluidCollection,
  FluidItem,
  Lock,
  MessageSquarePlus,
  MoreHorizontal,
  PenTool,
  PillSwitcher,
  RollingNumber,
  Segmented,
  ShadingIcon,
  Shield,
  SoftIconButton,
  Sparkles,
  TextField,
  Textarea,
  Users,
  fireConfetti,
  runFluidTransition,
  type MenuEntry,
} from '@dokidoki/design-system'
import { useMemo, useState } from 'react'
import type { CircleBoardSort, CircleModLog, CirclePost } from '../api/circles-api.ts'
import {
  SEED_CIRCLES,
  findSeedCircle,
  type SeedCircleBundle,
  type StudioUpgradeHandoffPayload,
} from '../data/seed-circles.ts'
import { useCirclesI18n } from '../i18n.ts'
import { CircleQuickPostDrawer, type QuickPostCreatedItem } from './CircleQuickPostDrawer.tsx'

const RANK_LADDER = [
  { level: 1, minExp: 0, title: '初见同好 LV1' },
  { level: 2, minExp: 30, title: '新锐驻场 LV2' },
  { level: 3, minExp: 80, title: '核心研习 LV3' },
  { level: 4, minExp: 180, title: '殿堂主创 LV4' },
] as const

export interface CircleHubStageProps {
  readonly circleRef: string
  readonly initialFlairId?: string
  readonly initialSort?: CircleBoardSort
  readonly isModeratorView?: boolean
  readonly onOpenArticle?: (articleRef: string) => void
  readonly onUpgradeToWorkbench?: (handoff: StudioUpgradeHandoffPayload) => void
  readonly testId?: string
}

/**
 * Circle Hub Stage (`/circles/$circleRef`):
 * - OKLCH-clamped `CoverAtmosphereScope` header, 4-mode onboarding (`open / quiz / application / invite_private`),
 *   Daily Check-In + EXP Rank Promotion celebration (`fireConfetti`), Flair pills, 4-sort `FluidCollection`,
 *   20s Quick Post Drawer with 1-click Workbench Upgrade, non-destructive Moderator Ejection (`移出本圈`),
 *   and public Autonomous Moderation Logs Drawer.
 */
export function CircleHubStage({
  circleRef,
  initialFlairId = 'all',
  initialSort = 'last_replied',
  isModeratorView = true,
  onOpenArticle,
  onUpgradeToWorkbench,
  testId = 'circle-hub-stage',
}: CircleHubStageProps) {
  const { isDark, effectiveSeedHex, visualPrefs, session, requireAuthThen, pushToast } = useAppShell()
  const { tc } = useCirclesI18n()

  const baseCircle: SeedCircleBundle = useMemo(
    () => findSeedCircle(circleRef) ?? SEED_CIRCLES[0]!,
    [circleRef],
  )

  const [joined, setJoined] = useState(() => baseCircle.joinMode === 'open')
  const [joinDialogOpen, setJoinDialogOpen] = useState(false)
  const [joinInput, setJoinInput] = useState('')
  const [checkedInToday, setCheckedInToday] = useState(false)
  const [streakDays, setStreakDays] = useState(4)
  const [totalExp, setTotalExp] = useState(65)
  const [flairFilter, setFlairFilter] = useState<string>(initialFlairId)
  const [sortMode, setSortMode] = useState<CircleBoardSort>(initialSort)
  const [posts, setPosts] = useState<readonly CirclePost[]>(() => baseCircle.posts)
  const [modLogs, setModLogs] = useState<readonly CircleModLog[]>(() => baseCircle.modLogs)
  const [quickPostOpen, setQuickPostOpen] = useState(false)
  const [modLogsOpen, setModLogsOpen] = useState(false)
  const [ejectTarget, setEjectTarget] = useState<CirclePost | null>(null)
  const [ejectReason, setEjectReason] = useState('')

  const currentRank = useMemo(() => {
    let cur: (typeof RANK_LADDER)[number] = RANK_LADDER[0]
    for (const tier of RANK_LADDER) {
      if (totalExp >= tier.minExp) cur = tier
    }
    return cur
  }, [totalExp])

  const flairById = useMemo(
    () => new Map(baseCircle.flairs.map(f => [f.flairId, f])),
    [baseCircle.flairs],
  )

  const displayedPosts = useMemo(() => {
    const filtered = posts.filter(p => {
      if (p.status !== 'active') return false
      if (flairFilter !== 'all' && p.flairId !== flairFilter) return false
      if (sortMode === 'essence' && !p.essence) return false
      return true
    })
    return [...filtered].sort((a, b) => {
      if (a.pinned !== b.pinned) return a.pinned ? -1 : 1
      if (sortMode === 'hot') return b.hotScore - a.hotScore
      if (sortMode === 'latest') return b.createdAt.localeCompare(a.createdAt)
      return b.lastRepliedAt.localeCompare(a.lastRepliedAt)
    })
  }, [flairFilter, posts, sortMode])

  const handleJoinTrigger = () => {
    const execJoin = () => {
      if (baseCircle.joinMode === 'open') {
        setJoined(true)
        pushToast(tc('circles.joinedToast', { name: baseCircle.name }), 'success')
        return
      }
      setJoinDialogOpen(true)
    }
    if (!session.authenticated) {
      requireAuthThen(tc('circles.joinOpen'), execJoin)
      return
    }
    execJoin()
  }

  const handleConfirmGatedJoin = () => {
    if (!joinInput.trim()) return
    setJoinDialogOpen(false)
    setJoinInput('')
    if (baseCircle.joinMode === 'application') {
      pushToast(tc('circles.appliedToast'), 'info')
      return
    }
    setJoined(true)
    pushToast(tc('circles.joinedToast', { name: baseCircle.name }), 'success')
  }

  const handleCheckIn = () => {
    if (checkedInToday) return
    const doCheckIn = () => {
      const prevRank = currentRank.level
      const nextExp = totalExp + 20
      const nextStreak = streakDays + 1
      let nextTier: (typeof RANK_LADDER)[number] = RANK_LADDER[0]
      for (const tier of RANK_LADDER) {
        if (nextExp >= tier.minExp) nextTier = tier
      }
      setCheckedInToday(true)
      setTotalExp(nextExp)
      setStreakDays(nextStreak)
      pushToast(
        tc('circles.checkinSuccess', {
          exp: 20,
          days: nextStreak,
          rank: nextTier.title,
        }),
        'success',
      )
      if (nextTier.level > prevRank) {
        if (!visualPrefs.reducedMotion) {
          fireConfetti()
        }
        pushToast(tc('circles.promotedToast', { rank: nextTier.title }), 'success')
      }
    }
    if (!session.authenticated) {
      requireAuthThen(tc('circles.checkinBtn'), doCheckIn)
      return
    }
    doCheckIn()
  }

  const handleQuickPostCreated = (created: QuickPostCreatedItem) => {
    const nowIso = new Date().toISOString()
    const nextPost: CirclePost = {
      postId: created.postId,
      articleNo: created.articleNo,
      shortCode: created.shortCode,
      circleId: baseCircle.circleId,
      flairId: created.flairId,
      circleOnly: created.circleOnly,
      authorUid: 9001,
      author: { uid: 9001, nickname: created.authorName },
      title: created.title,
      body: created.body,
      templateValues: { ...created.templateValues },
      mediaKeys: [],
      tagIds: [],
      status: 'active',
      pinned: false,
      essence: false,
      locked: false,
      replyCount: 0,
      likeCount: 1,
      viewCount: 1,
      hotScore: 80,
      lastRepliedAt: nowIso,
      createdAt: nowIso,
      updatedAt: nowIso,
    }
    runFluidTransition(() => {
      setPosts(prev => [nextPost, ...prev])
    }, 'dkf-fluid-mutate')
  }

  const togglePostFlag = (post: CirclePost, field: 'pinned' | 'essence') => {
    const nextVal = !post[field]
    runFluidTransition(() => {
      setPosts(prev =>
        prev.map(p => (p.postId === post.postId ? { ...p, [field]: nextVal } : p)),
      )
    }, 'dkf-fluid-reorder')
    const logEntry: CircleModLog = {
      logId: `modlog-${Date.now()}`,
      circleId: baseCircle.circleId,
      actorUid: 9001,
      actor: { uid: 9001, nickname: session.displayName || 'CircleMod' },
      action: field === 'pinned' ? (nextVal ? 'post.pin' : 'post.unpin') : nextVal ? 'post.essence' : 'post.unessence',
      targetType: 'article',
      targetId: post.articleNo ? `cv${post.articleNo}` : post.postId,
      createdAt: new Date().toISOString(),
    }
    setModLogs(prev => [logEntry, ...prev])
  }

  const confirmNonDestructiveEject = () => {
    if (!ejectTarget) return
    const target = ejectTarget
    const targetCode = target.articleNo ? `cv${target.articleNo}` : target.postId
    runFluidTransition(() => {
      setPosts(prev => prev.filter(p => p.postId !== target.postId))
    }, 'dkf-fluid-mutate')
    const logEntry: CircleModLog = {
      logId: `modlog-${Date.now()}`,
      circleId: baseCircle.circleId,
      actorUid: 9001,
      actor: { uid: 9001, nickname: session.displayName || 'CircleMod' },
      action: 'post.eject_non_destructive',
      targetType: 'article',
      targetId: targetCode,
      reason: ejectReason.trim() || '版块主题整理（仅移出本圈，原作者空间文章完整保留）',
      createdAt: new Date().toISOString(),
    }
    setModLogs(prev => [logEntry, ...prev])
    setEjectTarget(null)
    setEjectReason('')
    pushToast(tc('circles.ejectedToast'), 'info')
  }

  const joinBtnLabel =
    baseCircle.joinMode === 'quiz'
      ? tc('circles.joinQuiz')
      : baseCircle.joinMode === 'application'
        ? tc('circles.joinApply')
        : baseCircle.joinMode === 'invite_private'
          ? tc('circles.joinInvite')
          : tc('circles.joinOpen')

  return (
    <div
      data-testid={testId}
      style={{ display: 'flex', flexDirection: 'column', gap: '20px' }}
    >
      {/* Circle Atmosphere Hero */}
      <CoverAtmosphereScope
        coverHex={COVER_SCENE_ACCENT_HEX[baseCircle.scene]}
        dark={isDark}
        fallbackSeedHex={effectiveSeedHex}
        testId={`${testId}-hero`}
        style={{ padding: '22px 24px' }}
      >
        <ShadingIcon preset="sparkles" position="bottom-right" size={118} motion="elastic-steps" />
        <div
          style={{
            position: 'relative',
            zIndex: 1,
            display: 'flex',
            flexWrap: 'wrap',
            alignItems: 'center',
            justifyContent: 'space-between',
            gap: '18px',
          }}
        >
          <div style={{ display: 'flex', alignItems: 'center', gap: '16px', minWidth: 0, flex: '1 1 320px' }}>
            <div
              style={{
                width: '72px',
                height: '72px',
                borderRadius: '20px',
                overflow: 'clip',
                flexShrink: 0,
                boxShadow: 'var(--dkf-shadow-air)',
              }}
            >
              <CoverSceneArt scene={baseCircle.scene} />
            </div>

            <div style={{ display: 'flex', flexDirection: 'column', gap: '6px', minWidth: 0 }}>
              <div style={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', gap: '8px' }}>
                <h1 style={{ margin: 0, fontSize: '22px', fontWeight: 840, color: 'var(--dkf-text-1)' }}>
                  {baseCircle.name}
                </h1>
                <Badge tone="soft">{currentRank.title}</Badge>
                {baseCircle.joinMode === 'invite_private' ? (
                  <Badge tone="warning">
                    <Lock size={11} aria-hidden="true" />
                    <span>Invite-Only</span>
                  </Badge>
                ) : null}
              </div>
              <p style={{ margin: 0, fontSize: '13.5px', color: 'var(--dkf-text-2)', maxWidth: '68ch' }}>
                {baseCircle.description}
              </p>
              <div
                style={{ display: 'flex', flexWrap: 'wrap', gap: '12px', fontSize: '12.5px', color: 'var(--dkf-text-3)' }}
                className="dkf-tabular"
              >
                <span>
                  <Users size={13} aria-hidden="true" />{' '}
                  {tc('circles.membersCount', { count: baseCircle.memberCount })}
                </span>
                <span>·</span>
                <span>{tc('circles.postsCount', { count: posts.length })}</span>
                <span>·</span>
                <span>EXP <RollingNumber value={totalExp} /></span>
              </div>
            </div>
          </div>

          <div style={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', gap: '8px' }}>
            {joined ? (
              <Button
                size="sm"
                variant={checkedInToday ? 'secondary' : 'primary'}
                shape="capsule"
                leadingIcon={checkedInToday ? <CheckCircle2 size={14} /> : <Sparkles size={14} />}
                onClick={handleCheckIn}
                testId={`${testId}-checkin-btn`}
              >
                {checkedInToday
                  ? tc('circles.checkedInBtn', { days: streakDays })
                  : tc('circles.checkinBtn')}
              </Button>
            ) : (
              <Button
                size="sm"
                variant="primary"
                shape="capsule"
                onClick={handleJoinTrigger}
                testId={`${testId}-join-btn`}
              >
                {joinBtnLabel}
              </Button>
            )}

            <Button
              size="sm"
              variant="primary"
              shape="capsule"
              leadingIcon={<MessageSquarePlus size={14} />}
              testId={`${testId}-quick-post-btn`}
              onClick={() => setQuickPostOpen(true)}
            >
              {tc('circles.quickPostBtn')}
            </Button>

            <Button
              size="sm"
              variant="secondary"
              shape="capsule"
              leadingIcon={<PenTool size={14} />}
              href={`/studio/articles?circle=${encodeURIComponent(baseCircle.slug)}`}
              testId={`${testId}-full-workbench-btn`}
            >
              {tc('circles.fullWorkbenchBtn')}
            </Button>

            <Button
              size="sm"
              variant="tertiary"
              shape="capsule"
              leadingIcon={<Shield size={14} />}
              testId={`${testId}-mod-logs-btn`}
              onClick={() => setModLogsOpen(true)}
            >
              {tc('circles.modLogsBtn')}
            </Button>
          </div>
        </div>
      </CoverAtmosphereScope>

      {/* Flair Filter Strip & 4-Sort Switcher */}
      <div
        style={{
          display: 'flex',
          flexWrap: 'wrap',
          alignItems: 'center',
          justifyContent: 'space-between',
          gap: '12px',
        }}
      >
        <PillSwitcher<string>
          size="sm"
          tone="soft"
          ariaLabel={tc('circles.selectFlairLabel')}
          value={flairFilter}
          onValueChange={nextFlair => {
            runFluidTransition(() => {
              setFlairFilter(nextFlair)
            }, 'dkf-fluid-reorder')
          }}
          testId={`${testId}-flair-pills`}
          options={[
            { id: 'all', label: tc('circles.flairAll') },
            ...baseCircle.flairs.map(f => ({ id: f.flairId, label: f.name })),
          ]}
        />

        <Segmented<CircleBoardSort>
          size="sm"
          ariaLabel="Circle discussion sort order"
          value={sortMode}
          onValueChange={nextSort => {
            runFluidTransition(() => {
              setSortMode(nextSort)
            }, 'dkf-fluid-reorder')
          }}
          testId={`${testId}-sort-segmented`}
          options={[
            { id: 'last_replied', label: tc('circles.sortLastReplied') },
            { id: 'hot', label: tc('circles.sortHot') },
            { id: 'latest', label: tc('circles.sortLatest') },
            { id: 'essence', label: tc('circles.sortEssence') },
          ]}
        />
      </div>

      {/* Unified Discussion & Article Board */}
      {displayedPosts.length > 0 ? (
        <FluidCollection scopeId={`circle-board-${baseCircle.slug}`}>
          <div
            style={{ display: 'flex', flexDirection: 'column', gap: '12px' }}
            data-testid={`${testId}-posts-list`}
          >
            {displayedPosts.map((post, idx) => {
              const flair = post.flairId ? flairById.get(post.flairId) : undefined
              const articleCode = post.articleNo ? `cv${post.articleNo}` : post.shortCode || post.postId
              const templateEntries = Object.entries(post.templateValues ?? {}).map(
                ([label, value]) => ({ label, value }),
              )
              const modMenuItems: MenuEntry[] = [
                {
                  id: 'pin',
                  label: post.pinned ? tc('circles.modActionUnpin') : tc('circles.modActionPin'),
                  onSelect: () => togglePostFlag(post, 'pinned'),
                },
                {
                  id: 'essence',
                  label: post.essence ? tc('circles.modActionUnessence') : tc('circles.modActionEssence'),
                  onSelect: () => togglePostFlag(post, 'essence'),
                },
                { type: 'separator', id: 'sep-eject' },
                {
                  id: 'eject',
                  label: tc('circles.modActionEject'),
                  danger: true,
                  onSelect: () => {
                    setEjectTarget(post)
                    setEjectReason('')
                  },
                },
              ]

              return (
                <FluidItem key={post.postId} itemKey={post.postId} index={idx}>
                  <EditorialPostCard
                    testId={`circle-post-card-${articleCode}`}
                    title={post.title}
                    excerpt={post.body}
                    publicCode={articleCode}
                    pinned={post.pinned}
                    essence={post.essence}
                    flairLabel={flair?.name}
                    templateFields={templateEntries}
                    hasMath={post.title.includes('推导') || post.body.includes('LaTeX')}
                    hasCode={post.body.includes('代码') || post.body.includes('实现')}
                    href={`/articles/${encodeURIComponent(articleCode)}`}
                    onClick={
                      onOpenArticle
                        ? e => {
                            e.preventDefault()
                            onOpenArticle(articleCode)
                          }
                        : undefined
                    }
                    authorNode={
                      <EditorialCardSubAction
                        testId={`circle-post-author-${articleCode}`}
                        href={`/?stage=community&q=${encodeURIComponent(post.author?.nickname || String(post.authorUid))}`}
                      >
                        <Avatar
                          size="xs"
                          fallback={(post.author?.nickname || 'U').slice(0, 1)}
                          illustrationSeed="blue"
                        />
                        <span>{post.author?.nickname || `UID ${post.authorUid}`}</span>
                      </EditorialCardSubAction>
                    }
                    replyCount={post.replyCount}
                    likeCount={post.likeCount}
                    viewCount={post.viewCount}
                    topRightAction={
                      isModeratorView ? (
                        <DropdownMenu
                          align="end"
                          items={modMenuItems}
                          testId={`circle-post-mod-menu-${articleCode}`}
                          trigger={
                            <SoftIconButton
                              size="xs"
                              label="圈务治理菜单"
                              data-testid={`circle-post-mod-trigger-${articleCode}`}
                            >
                              <MoreHorizontal size={15} />
                            </SoftIconButton>
                          }
                        />
                      ) : undefined
                    }
                  />
                </FluidItem>
              )
            })}
          </div>
        </FluidCollection>
      ) : (
        <EmptyState
          title={tc('circles.emptyPostsTitle')}
          description={tc('circles.emptyPostsDesc')}
          action={
            <Button
              variant="primary"
              shape="capsule"
              leadingIcon={<MessageSquarePlus size={14} />}
              onClick={() => setQuickPostOpen(true)}
            >
              {tc('circles.quickPostBtn')}
            </Button>
          }
        />
      )}

      {/* 20s Circle Quick Post Drawer */}
      <CircleQuickPostDrawer
        open={quickPostOpen}
        onOpenChange={setQuickPostOpen}
        defaultCircleRef={baseCircle.circleId}
        defaultFlairId={flairFilter !== 'all' ? flairFilter : undefined}
        onCreated={handleQuickPostCreated}
        onUpgradeToWorkbench={onUpgradeToWorkbench}
      />

      {/* Non-Destructive Eject ("移出本圈") Confirmation Dialog */}
      <Dialog
        open={ejectTarget !== null}
        onOpenChange={open => {
          if (!open) setEjectTarget(null)
        }}
        title={tc('circles.ejectDialogTitle')}
        testId="circle-eject-dialog"
      >
        <div style={{ display: 'flex', flexDirection: 'column', gap: '14px' }}>
          <p style={{ margin: 0, fontSize: '13.5px', lineHeight: 1.6, color: 'var(--dkf-text-2)' }}>
            {tc('circles.ejectDialogDesc')}
          </p>
          <Field label={tc('circles.modLogsTitle')}>
            <Textarea
              value={ejectReason}
              onValueChange={setEjectReason}
              placeholder={tc('circles.ejectReasonPlaceholder')}
              minRows={3}
              testId="circle-eject-reason-input"
            />
          </Field>
          <div style={{ display: 'flex', justifyContent: 'flex-end', gap: '8px' }}>
            <Button
              variant="secondary"
              shape="capsule"
              onClick={() => setEjectTarget(null)}
            >
              取消
            </Button>
            <Button
              variant="primary"
              severity="warning"
              shape="capsule"
              testId="circle-eject-confirm-btn"
              onClick={confirmNonDestructiveEject}
            >
              {tc('circles.ejectConfirm')}
            </Button>
          </div>
        </div>
      </Dialog>

      {/* Public Autonomous Moderation Logs Drawer */}
      <Drawer
        open={modLogsOpen}
        onOpenChange={setModLogsOpen}
        side="right"
        title={tc('circles.modLogsTitle')}
        testId="circle-mod-logs-drawer"
      >
        <div style={{ display: 'flex', flexDirection: 'column', gap: '10px' }}>
          {modLogs.length > 0 ? (
            modLogs.map(log => (
              <div
                key={log.logId}
                style={{
                  display: 'flex',
                  flexDirection: 'column',
                  gap: '4px',
                  padding: '12px 14px',
                  borderRadius: 'var(--dkf-radius-card)',
                  backgroundColor: 'var(--dkf-surface-subtle)',
                }}
              >
                <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: '8px' }}>
                  <Badge tone="soft">{log.action}</Badge>
                  <span style={{ fontSize: '11.5px', color: 'var(--dkf-text-3)' }} className="dkf-tabular">
                    {log.targetType}:{log.targetId}
                  </span>
                </div>
                <div style={{ fontSize: '13px', fontWeight: 680, color: 'var(--dkf-text-1)' }}>
                  @{log.actor?.nickname || `UID ${log.actorUid}`}
                </div>
                {log.reason ? (
                  <div style={{ fontSize: '12.5px', color: 'var(--dkf-text-2)' }}>{log.reason}</div>
                ) : null}
              </div>
            ))
          ) : (
            <EmptyState title={tc('circles.modLogsEmpty')} />
          )}
        </div>
      </Drawer>

      {/* Gated Join Dialog (Quiz / Application / Invite) */}
      <Dialog
        open={joinDialogOpen}
        onOpenChange={setJoinDialogOpen}
        title={tc('circles.joinDialogTitle', { name: baseCircle.name })}
        testId="circle-join-dialog"
      >
        <div style={{ display: 'flex', flexDirection: 'column', gap: '14px' }}>
          <Field
            label={
              baseCircle.joinMode === 'quiz'
                ? tc('circles.quizPromptLabel')
                : baseCircle.joinMode === 'invite_private'
                  ? tc('circles.inviteCodeLabel')
                  : tc('circles.applyReasonLabel')
            }
          >
            <TextField
              value={joinInput}
              onValueChange={setJoinInput}
              placeholder={tc('circles.quizAnswerPlaceholder')}
              testId="circle-join-input"
            />
          </Field>
          <div style={{ display: 'flex', justifyContent: 'flex-end' }}>
            <Button
              variant="primary"
              shape="capsule"
              disabled={!joinInput.trim()}
              testId="circle-join-submit-btn"
              onClick={handleConfirmGatedJoin}
            >
              {joinBtnLabel}
            </Button>
          </div>
        </div>
      </Dialog>
    </div>
  )
}
