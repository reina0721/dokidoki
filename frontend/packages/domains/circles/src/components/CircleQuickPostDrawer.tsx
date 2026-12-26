import { STUDIO_UPGRADE_HANDOFF_KEY, useAppShell } from '@dokidoki/app-shell'
import {
  Button,
  Drawer,
  ExternalLink,
  Field,
  InlineAlert,
  Lock,
  Select,
  Send,
  Switch,
  TextField,
  Textarea,
  type SelectOption,
} from '@dokidoki/design-system'
import { useEffect, useMemo, useState } from 'react'
import { SEED_CIRCLES, type SeedCircleBundle, type StudioUpgradeHandoffPayload } from '../data/seed-circles.ts'
import { useCirclesI18n } from '../i18n.ts'

export interface QuickPostCreatedItem {
  readonly postId: string
  readonly articleNo: number
  readonly shortCode: string
  readonly circleId: string
  readonly circleSlug: string
  readonly circleName: string
  readonly flairId?: string
  readonly flairName?: string
  readonly title: string
  readonly body: string
  readonly templateValues: Readonly<Record<string, string>>
  readonly circleOnly: boolean
  readonly authorName: string
}

export interface CircleQuickPostDrawerProps {
  readonly open: boolean
  readonly onOpenChange: (open: boolean) => void
  readonly defaultCircleRef?: string
  readonly defaultFlairId?: string
  readonly circles?: readonly SeedCircleBundle[]
  readonly onCreated?: (created: QuickPostCreatedItem) => void
  readonly onUpgradeToWorkbench?: (handoff: StudioUpgradeHandoffPayload) => void
  readonly testId?: string
}

/**
 * 20-Second Circle Quick Post Drawer with 1-Click Lossless Upgrade to Fullscreen Workbench:
 * - Auto-renders dynamic Flair `templateFields` so structured circle posts take seconds to fill.
 * - Clamps visibility notice automatically when posting inside an `invite_private` circle.
 * - "无损升舱至全屏写作台 ↗" writes a `<= 64 KiB` pure JSON handoff stub into `ResilientStoragePort`
 *   and navigates straight to `/studio/articles?handoff=1` without losing a single character.
 */
export function CircleQuickPostDrawer({
  open,
  onOpenChange,
  defaultCircleRef,
  defaultFlairId,
  circles = SEED_CIRCLES,
  onCreated,
  onUpgradeToWorkbench,
  testId = 'circle-quick-post-drawer',
}: CircleQuickPostDrawerProps) {
  const { ports, session, requireAuthThen, pushToast } = useAppShell()
  const { tc } = useCirclesI18n()

  const initialCircle = useMemo(
    () =>
      circles.find(
        c => c.circleId === defaultCircleRef || c.slug === defaultCircleRef,
      ) ?? circles[0],
    [circles, defaultCircleRef],
  )

  const [selectedCircleId, setSelectedCircleId] = useState<string>(initialCircle?.circleId ?? '')
  const activeCircle = useMemo(
    () => circles.find(c => c.circleId === selectedCircleId) ?? circles[0],
    [circles, selectedCircleId],
  )

  const [selectedFlairId, setSelectedFlairId] = useState<string>(
    defaultFlairId || activeCircle?.flairs[0]?.flairId || '',
  )
  const [title, setTitle] = useState('')
  const [body, setBody] = useState('')
  const [circleOnly, setCircleOnly] = useState(false)
  const [templateValues, setTemplateValues] = useState<Record<string, string>>({})
  const [shakeCount, setShakeCount] = useState(0)

  useEffect(() => {
    if (!open) return
    const matched =
      circles.find(
        c => c.circleId === defaultCircleRef || c.slug === defaultCircleRef,
      ) ?? circles[0]
    if (matched) {
      setSelectedCircleId(matched.circleId)
      const flair =
        matched.flairs.find(f => f.flairId === defaultFlairId) ?? matched.flairs[0]
      setSelectedFlairId(flair?.flairId ?? '')
    }
  }, [circles, defaultCircleRef, defaultFlairId, open])

  const activeFlair = useMemo(
    () => activeCircle?.flairs.find(f => f.flairId === selectedFlairId) ?? activeCircle?.flairs[0],
    [activeCircle, selectedFlairId],
  )

  const circleOptions = useMemo<readonly SelectOption[]>(
    () => circles.map(c => ({ value: c.circleId, label: c.name })),
    [circles],
  )

  const flairOptions = useMemo<readonly SelectOption[]>(
    () => (activeCircle?.flairs ?? []).map(f => ({ value: f.flairId, label: f.name })),
    [activeCircle],
  )

  const isPrivateCircle = activeCircle?.joinMode === 'invite_private'
  const isDirty = Boolean(
    title.trim() ||
      body.trim() ||
      Object.values(templateValues).some(v => v.trim().length > 0),
  )

  const resetForm = () => {
    setTitle('')
    setBody('')
    setCircleOnly(false)
    setTemplateValues({})
  }

  const handleUpgrade = async () => {
    if (!activeCircle) return
    const handoff: StudioUpgradeHandoffPayload = {
      circleId: activeCircle.circleId,
      circleSlug: activeCircle.slug,
      circleName: activeCircle.name,
      joinMode: activeCircle.joinMode,
      flairId: activeFlair?.flairId ?? '',
      flairName: activeFlair?.name ?? '',
      templateValues,
      circleOnly: isPrivateCircle ? true : circleOnly,
      title,
      markdown: body,
      updatedAt: Date.now(),
    }
    await ports.storage.setJSON(STUDIO_UPGRADE_HANDOFF_KEY, handoff)
    resetForm()
    onOpenChange(false)
    pushToast(tc('circles.upgradeToast'), 'info')
    onUpgradeToWorkbench?.(handoff)
  }

  const handlePublishQuick = async () => {
    if (!activeCircle) return
    if (!title.trim() || !body.trim()) {
      setShakeCount(c => c + 1)
      return
    }
    for (const tf of activeFlair?.templateFields ?? []) {
      if (tf.required && !(templateValues[tf.key] ?? '').trim()) {
        setShakeCount(c => c + 1)
        return
      }
    }

    const doPublish = async () => {
      const nextNo = 10100 + Math.floor(Date.now() % 8900)
      const created: QuickPostCreatedItem = {
        postId: `art-cv${nextNo}`,
        articleNo: nextNo,
        shortCode: `DA1q${String(nextNo).slice(-4)}Zx8P`,
        circleId: activeCircle.circleId,
        circleSlug: activeCircle.slug,
        circleName: activeCircle.name,
        flairId: activeFlair?.flairId,
        flairName: activeFlair?.name,
        title: title.trim(),
        body: body.trim(),
        templateValues: { ...templateValues },
        circleOnly: isPrivateCircle ? true : circleOnly,
        authorName: session.displayName || 'KiraCreator',
      }
      onCreated?.(created)
      pushToast(tc('circles.publishedToast', { circle: activeCircle.name }), 'success')
      resetForm()
      onOpenChange(false)
    }

    if (!session.authenticated) {
      requireAuthThen(tc('circles.publishQuickBtn'), doPublish)
      return
    }
    await doPublish()
  }

  return (
    <Drawer
      open={open}
      onOpenChange={onOpenChange}
      side="right"
      title={tc('circles.quickDrawerTitle')}
      unsavedChanges={isDirty}
      testId={testId}
    >
      <div style={{ display: 'flex', flexDirection: 'column', gap: '14px', paddingBottom: '18px' }}>
        <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(180px, 1fr))', gap: '10px' }}>
          <Field label={tc('circles.selectCircleLabel')}>
            <Select
              value={activeCircle?.circleId ?? ''}
              onValueChange={nextId => {
                setSelectedCircleId(nextId)
                const nextCircle = circles.find(c => c.circleId === nextId)
                setSelectedFlairId(nextCircle?.flairs[0]?.flairId ?? '')
                setTemplateValues({})
              }}
              options={circleOptions}
              ariaLabel={tc('circles.selectCircleLabel')}
              testId={`${testId}-circle-select`}
            />
          </Field>

          {flairOptions.length > 0 ? (
            <Field label={tc('circles.selectFlairLabel')}>
              <Select
                value={activeFlair?.flairId ?? ''}
                onValueChange={nextFlair => {
                  setSelectedFlairId(nextFlair)
                }}
                options={flairOptions}
                ariaLabel={tc('circles.selectFlairLabel')}
                testId={`${testId}-flair-select`}
              />
            </Field>
          ) : null}
        </div>

        {(activeFlair?.templateFields?.length ?? 0) > 0 ? (
          <div
            style={{
              display: 'grid',
              gridTemplateColumns: 'repeat(auto-fit, minmax(180px, 1fr))',
              gap: '10px',
              padding: '12px',
              borderRadius: 'var(--dkf-radius-card)',
              backgroundColor: 'var(--dkf-inset-bg)',
            }}
            data-testid={`${testId}-template-fields`}
          >
            {(activeFlair?.templateFields ?? []).map(tf => (
              <Field
                key={tf.key}
                label={`${tf.label}${tf.required ? ' *' : ''}`}
                required={tf.required}
              >
                <TextField
                  size="sm"
                  value={templateValues[tf.key] ?? ''}
                  onValueChange={val =>
                    setTemplateValues(prev => ({
                      ...prev,
                      [tf.key]: val,
                    }))
                  }
                  placeholder={tf.label}
                  shakeTrigger={tf.required && !(templateValues[tf.key] ?? '').trim() ? shakeCount : 0}
                  testId={`${testId}-tf-${tf.key}`}
                />
              </Field>
            ))}
          </div>
        ) : null}

        <Field label={tc('circles.postTitleLabel')} required>
          <TextField
            value={title}
            onValueChange={setTitle}
            placeholder={tc('circles.postTitlePlaceholder')}
            maxLength={160}
            invalid={shakeCount > 0 && !title.trim()}
            shakeTrigger={!title.trim() ? shakeCount : 0}
            testId={`${testId}-title-input`}
          />
        </Field>

        <Field label={tc('circles.postBodyLabel')} required>
          <Textarea
            value={body}
            onValueChange={setBody}
            placeholder={tc('circles.postBodyPlaceholder')}
            minRows={6}
            maxRows={14}
            invalid={shakeCount > 0 && !body.trim()}
            shakeTrigger={!body.trim() ? shakeCount : 0}
            testId={`${testId}-body-input`}
          />
        </Field>

        {isPrivateCircle ? (
          <InlineAlert tone="warning" testId={`${testId}-private-clamp-alert`}>
            <Lock size={14} aria-hidden="true" /> {tc('circles.privateCircleClampHint')}
          </InlineAlert>
        ) : (
          <div
            style={{
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'space-between',
              gap: '10px',
              padding: '10px 12px',
              borderRadius: 'var(--dkf-radius-card)',
              backgroundColor: 'var(--dkf-inset-bg)',
            }}
          >
            <span style={{ fontSize: '13px', fontWeight: 620, color: 'var(--dkf-text-2)' }}>
              {tc('circles.circleOnlyLabel')}
            </span>
            <Switch
              size="sm"
              ariaLabel={tc('circles.circleOnlyLabel')}
              checked={circleOnly}
              onCheckedChange={setCircleOnly}
              testId={`${testId}-circle-only-switch`}
            />
          </div>
        )}

        <div
          style={{
            display: 'flex',
            flexWrap: 'wrap',
            alignItems: 'center',
            justifyContent: 'space-between',
            gap: '10px',
            paddingTop: '6px',
          }}
        >
          <Button
            size="sm"
            variant="secondary"
            shape="capsule"
            trailingIcon={<ExternalLink size={13} />}
            testId={`${testId}-upgrade-workbench-btn`}
            onAsyncClick={handleUpgrade}
          >
            {tc('circles.upgradeWorkbenchBtn')}
          </Button>

          <Button
            variant="primary"
            shape="capsule"
            leadingIcon={<Send size={14} />}
            testId={`${testId}-publish-btn`}
            onAsyncClick={handlePublishQuick}
          >
            {tc('circles.publishQuickBtn')}
          </Button>
        </div>
      </div>
    </Drawer>
  )
}
