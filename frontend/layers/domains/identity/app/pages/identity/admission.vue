<script setup lang="ts">
import { usePermission } from '@dokidoki/platform-auth'
import { reportApiErrorToast } from '@dokidoki/platform-data'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import {
  DkBanner,
  DkWorkPage,
  DkRadio,
  DkBadge,
  DkButton,
  DkElevatedCard,
  DkEmptyState,
  DkConfirmDangerDialog,
  DkQueryError,
  DkField,
  DkIcon,
  DkIconButton,
  DkRefreshVeil,
  DkSkeletonForm,
  DkStateTransition,
  DkSwitch,
  DkTonalRow,
  useToast,
} from '@dokidoki/ui'
import { computed, nextTick, ref, watch } from 'vue'
import type { EntranceQuizQuestionInput, RegistrationPolicyMode } from '../../api/identityApi.ts'
import {
  useIdentityApi,
  usePublicEntranceQuizQuery,
  useRegistrationPolicyQuery,
} from '../../composables/useIdentityQueries.ts'

const { t, formatDateTime } = useConsoleI18n()
const { can } = usePermission()
const toast = useToast()
const api = useIdentityApi()

const canModerate = computed(() => can({ allOf: ['admin.accounts.moderate'] }))

// --- Registration Policy ---
const policyQ = useRegistrationPolicyQuery()
const selectedMode = ref<RegistrationPolicyMode>('invite_only')
const policyUpdatedAt = ref<string | undefined>(undefined)
const policySaving = ref(false)

watch(
  () => policyQ.data.value,
  (data) => {
    if (data?.mode) {
      selectedMode.value = data.mode
      policyUpdatedAt.value = data.updatedAt
    }
  },
  { immediate: true },
)

const modeOptions = computed<
  readonly { mode: RegistrationPolicyMode; icon: string; title: string; desc: string }[]
>(() => [
  {
    mode: 'open',
    icon: 'globe',
    title: t('identity.admission.modeOpen'),
    desc: t('identity.admission.modeOpenDesc'),
  },
  {
    mode: 'invite_only',
    icon: 'ticket',
    title: t('identity.admission.modeInviteOnly'),
    desc: t('identity.admission.modeInviteOnlyDesc'),
  },
  {
    mode: 'quiz_pass',
    icon: 'list-checks',
    title: t('identity.admission.modeQuizPass'),
    desc: t('identity.admission.modeQuizPassDesc'),
  },
])

async function saveRegistrationPolicy() {
  if (!canModerate.value || !policyQ.data.value?.mode) return
  policySaving.value = true
  try {
    const updated = await api.updateRegistrationPolicy(selectedMode.value)
    selectedMode.value = updated.mode
    policyUpdatedAt.value = updated.updatedAt
    toast.success(t('identity.admission.policySaved'))
    void policyQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('identity.admission.policySaveFailed'))
  } finally {
    policySaving.value = false
  }
}

// --- Entrance Quiz Bank Editor ---
const quizQ = usePublicEntranceQuizQuery()
const questions = ref<EntranceQuizQuestionInput[]>([])
const hydratedFromPublic = ref(false)
const quizSaving = ref(false)
const confirmQuizOpen = ref(false)
const activeQuestionIndex = ref(0)
const quizListEl = ref<HTMLElement | null>(null)

watch(
  () => questions.value.length,
  (len) => {
    if (len === 0) {
      activeQuestionIndex.value = 0
    } else if (activeQuestionIndex.value >= len) {
      activeQuestionIndex.value = len - 1
    }
  },
)

function focusQuestion(index: number) {
  if (index < 0 || index >= questions.value.length) return
  activeQuestionIndex.value = index
  const card = quizListEl.value?.querySelector<HTMLElement>(`[data-quiz-idx="${index}"]`)
  card?.scrollIntoView({ behavior: 'smooth', block: 'nearest' })
}

watch(
  () => quizQ.data.value,
  (data) => {
    if (!Array.isArray(data?.questions) || questions.value.length > 0) return
    if (data.questions.length > 0) {
      questions.value = data.questions.map(q => ({
        questionId: q.questionId,
        prompt: q.prompt,
        options: q.options.length >= 2 ? [...q.options] : ['', ''],
        correctIndex: -1,
        active: true,
      }))
      hydratedFromPublic.value = true
    }
  },
  { immediate: true },
)

function addQuestion() {
  const nextNum = questions.value.length + 1
  questions.value.push({
    questionId: `q_${nextNum}_${Date.now().toString(36).slice(-4)}`,
    prompt: '',
    options: ['', ''],
    correctIndex: -1,
    active: true,
  })
  const addedIndex = questions.value.length - 1
  activeQuestionIndex.value = addedIndex
  void nextTick(() => focusQuestion(addedIndex))
}

function removeQuestion(index: number) {
  questions.value.splice(index, 1)
  if (activeQuestionIndex.value >= questions.value.length) {
    activeQuestionIndex.value = Math.max(0, questions.value.length - 1)
  }
}

function moveQuestion(index: number, delta: -1 | 1) {
  const target = index + delta
  if (target < 0 || target >= questions.value.length) return
  const [moved] = questions.value.splice(index, 1)
  if (moved) {
    questions.value.splice(target, 0, moved)
    if (activeQuestionIndex.value === index) {
      activeQuestionIndex.value = target
    } else if (activeQuestionIndex.value === target) {
      activeQuestionIndex.value = index
    }
  }
}

function addOption(qIndex: number) {
  const q = questions.value[qIndex]
  if (!q || q.options.length >= 10) return
  q.options.push('')
}

function removeOption(qIndex: number, optIndex: number) {
  const q = questions.value[qIndex]
  if (!q || q.options.length <= 2) return
  q.options.splice(optIndex, 1)
  if (q.correctIndex === optIndex) {
    q.correctIndex = -1
  } else if (optIndex < q.correctIndex) {
    q.correctIndex -= 1
  }
}

function setOptionText(qIndex: number, optIndex: number, value: string) {
  const q = questions.value[qIndex]
  if (!q) return
  q.options[optIndex] = value
}

const quizValidationError = computed<string | null>(() => {
  if (questions.value.length === 0) return t('identity.admission.quizErrEmpty')
  if (questions.value.length > 100) return t('identity.admission.quizErrTooMany')
  const seenIds = new Set<string>()
  let activeCount = 0
  for (let i = 0; i < questions.value.length; i++) {
    const q = questions.value[i]!
    const qid = q.questionId.trim()
    if (!qid || qid.length > 64) {
      return t('identity.admission.quizErrId', { index: i + 1 })
    }
    if (seenIds.has(qid)) {
      return t('identity.admission.quizErrDuplicateId', { id: qid })
    }
    seenIds.add(qid)
    if (!q.prompt.trim()) {
      return t('identity.admission.quizErrPrompt', { index: i + 1 })
    }
    if (q.options.length < 2 || q.options.length > 10 || q.options.some(o => !o.trim())) {
      return t('identity.admission.quizErrOptions', { index: i + 1 })
    }
    if (q.correctIndex < 0 || q.correctIndex >= q.options.length) {
      return t('identity.admission.quizErrCorrectIndex', { index: i + 1 })
    }
    if (q.active) activeCount += 1
  }
  if (activeCount === 0) return t('identity.admission.quizErrNoActive')
  return null
})

async function saveEntranceQuiz() {
  if (!canModerate.value || !Array.isArray(quizQ.data.value?.questions)) return
  if (quizValidationError.value) {
    toast.warning(quizValidationError.value)
    return
  }
  quizSaving.value = true
  try {
    const normalized = questions.value.map(q => ({
      questionId: q.questionId.trim(),
      prompt: q.prompt.trim(),
      options: q.options.map(o => o.trim()),
      correctIndex: q.correctIndex,
      active: q.active,
    }))
    const saved = await api.updateEntranceQuiz(normalized)
    questions.value = saved.questions.map(q => ({
      questionId: q.questionId,
      prompt: q.prompt,
      options: [...q.options],
      correctIndex: q.correctIndex,
      active: q.active,
    }))
    confirmQuizOpen.value = false
    hydratedFromPublic.value = false
    toast.success(t('identity.admission.quizSaved', { count: saved.questions.length }))
  } catch (err) {
    reportApiErrorToast(err, t('identity.admission.quizSaveFailed'))
  } finally {
    quizSaving.value = false
  }
}
</script>

<template>
  <DkWorkPage class="dk-admission-page" :title="t('identity.admission.title')" :description="t('identity.admission.subtitle')">
    <template #actions>
      <DkButton
        variant="tonal"
        size="sm"
        icon="refresh"
        :loading="policyQ.isFetching.value || quizQ.isFetching.value"
        @click="() => { void policyQ.refetch(); void quizQ.refetch() }"
      >
        {{ t('identity.common.refresh') }}
      </DkButton>
    </template>

    <DkStateTransition>
      <DkQueryError v-if="policyQ.isError.value || (policyQ.isSuccess.value && !policyQ.data.value?.mode)" key="pol-err" @retry="policyQ.refetch()" />
      <DkSkeletonForm v-else-if="policyQ.isPending.value && !policyQ.data.value?.mode" key="pol-sk" :fields="3" />
      <DkElevatedCard v-else-if="policyQ.data.value?.mode" key="pol-ready" padding="lg" class="dk-admission-card">
        <DkRefreshVeil :active="policyQ.isFetching.value && Boolean(policyQ.data.value?.mode)">
          <div class="dk-card-head">
            <div class="dk-card-head__title">
              <DkIcon name="key-round" :size="18" />
              <h2>{{ t('identity.admission.policyCardTitle') }}</h2>
            </div>
            <span v-if="policyUpdatedAt" class="dk-muted-copy">
              {{ t('identity.users.colUpdated') }}: {{ formatDateTime(policyUpdatedAt) }}
            </span>
          </div>

          <div class="dk-mode-grid">
            <DkRadio
              v-for="opt in modeOptions"
              :key="opt.mode"
              name="registration-policy"
              :value="opt.mode"
              :model-value="selectedMode"
              :disabled="!canModerate"
              @update:model-value="selectedMode = opt.mode"
            >
              <span class="dk-mode-copy">
                <span class="dk-mode-tile__top">
                  <DkIcon :name="opt.icon" :size="18" />
                  <span class="dk-mode-tile__name">{{ opt.title }}</span>
                  <DkBadge v-if="selectedMode === opt.mode" tone="primary" size="sm">
                    {{ t('identity.admission.activeMode') }}
                  </DkBadge>
                </span>
                <span class="dk-mode-tile__desc">{{ opt.desc }}</span>
              </span>
            </DkRadio>
          </div>

          <div v-if="canModerate" class="dk-card-footer">
            <DkButton
              variant="filled"
              icon="check"
              :loading="policySaving"
              @click="saveRegistrationPolicy"
            >
              {{ t('identity.admission.savePolicy') }}
            </DkButton>
          </div>
        </DkRefreshVeil>
      </DkElevatedCard>
    </DkStateTransition>

    <DkStateTransition>
      <DkQueryError v-if="quizQ.isError.value || (quizQ.isSuccess.value && !Array.isArray(quizQ.data.value?.questions))" key="quiz-err" @retry="quizQ.refetch()" />
      <DkSkeletonForm v-else-if="quizQ.isPending.value && !Array.isArray(quizQ.data.value?.questions)" key="quiz-sk" :fields="4" />
      <DkElevatedCard v-else-if="Array.isArray(quizQ.data.value?.questions)" key="quiz-ready" padding="lg" class="dk-admission-card">
        <DkRefreshVeil :active="quizQ.isFetching.value && Array.isArray(quizQ.data.value?.questions)">
          <div class="dk-card-head">
            <div class="dk-card-head__title">
              <DkIcon name="list-checks" :size="18" />
              <h2>{{ t('identity.admission.quizCardTitle') }}</h2>
              <DkBadge tone="primary" size="sm">{{ questions.length }}</DkBadge>
            </div>
            <div class="dk-page-actions">
              <DkButton
                v-if="canModerate"
                variant="tonal"
                size="sm"
                icon="plus"
                :disabled="questions.length >= 100"
                @click="addQuestion"
              >
                {{ t('identity.admission.addQuestion') }}
              </DkButton>
              <DkButton
                v-if="canModerate"
                variant="filled"
                size="sm"
                icon="check"
                :loading="quizSaving"
                :disabled="Boolean(quizValidationError)"
                @click="confirmQuizOpen = true"
              >
                {{ t('identity.admission.saveQuiz') }}
              </DkButton>
            </div>
          </div>

          <DkBanner v-if="hydratedFromPublic" tone="info" class="dk-admission-banner">
            {{ t('identity.admission.publicHydrationNotice') }}
          </DkBanner>

          <DkBanner v-if="quizValidationError && questions.length > 0" tone="warning" class="dk-admission-banner">
            {{ quizValidationError }}
          </DkBanner>

          <DkEmptyState
            v-if="questions.length === 0"
            icon="list-checks"
            :title="t('identity.admission.quizEmptyTitle')"
            :description="t('identity.admission.quizEmptyDesc')"
            :action-label="canModerate ? t('identity.admission.addQuestion') : undefined"
            @action="addQuestion"
          />

          <div v-else class="dk-quiz-workspace">
            <nav class="dk-quiz-rail" :aria-label="t('identity.admission.quizCardTitle')">
              <DkTonalRow
                v-for="(navQ, navIdx) in questions"
                :key="navIdx"
                interactive
                :pressed="activeQuestionIndex === navIdx"
                :action-label="`#${navIdx + 1} ${navQ.prompt.trim() || navQ.questionId}`"
                class="dk-quiz-rail__item"
                :class="{ 'dk-quiz-rail__item--active': activeQuestionIndex === navIdx }"
                @click="focusQuestion(navIdx)"
              >
                <div class="dk-quiz-rail__main">
                  <div class="dk-quiz-rail__top">
                    <DkBadge :tone="activeQuestionIndex === navIdx ? 'primary' : 'neutral'" size="sm" class="dk-tabular">
                      #{{ navIdx + 1 }}
                    </DkBadge>
                    <DkBadge v-if="!navQ.active" tone="neutral" size="sm">
                      {{ t('identity.admission.questionInactive') }}
                    </DkBadge>
                  </div>
                  <span class="dk-quiz-rail__prompt">{{ navQ.prompt.trim() || navQ.questionId }}</span>
                </div>
              </DkTonalRow>
            </nav>

            <div ref="quizListEl" class="dk-quiz-list">
              <DkElevatedCard
                v-for="(q, qIdx) in questions"
                :key="qIdx"
                :data-quiz-idx="qIdx"
                padding="md"
                tone="low"
                class="dk-quiz-card"
                @focusin="activeQuestionIndex = qIdx"
              >
                <div class="dk-quiz-item-head">
                  <div class="dk-quiz-item-title">
                    <DkBadge tone="primary" size="sm">#{{ qIdx + 1 }}</DkBadge>
                    <DkSwitch
                      v-model="q.active"
                      :label="q.active ? t('identity.admission.questionActive') : t('identity.admission.questionInactive')"
                      :disabled="!canModerate"
                    />
                  </div>
                  <div v-if="canModerate" class="dk-quiz-item-actions">
                    <DkIconButton
                      icon="chevron-left"
                      :label="t('identity.admission.moveUp')"
                      :disabled="qIdx === 0"
                      @click="moveQuestion(qIdx, -1)"
                    />
                    <DkIconButton
                      icon="chevron-right"
                      :label="t('identity.admission.moveDown')"
                      :disabled="qIdx === questions.length - 1"
                      @click="moveQuestion(qIdx, 1)"
                    />
                    <DkIconButton
                      icon="trash"
                      :label="t('identity.common.delete')"
                      @click="removeQuestion(qIdx)"
                    />
                  </div>
                </div>

                <div class="dk-quiz-fields">
                  <DkField
                    v-model="q.questionId"
                    :label="t('identity.admission.questionId')"
                    :maxlength="64"
                    :disabled="!canModerate"
                  />
                  <DkField
                    v-model="q.prompt"
                    type="textarea"
                    :rows="2"
                    :label="t('identity.admission.questionPrompt')"
                    :maxlength="500"
                    :disabled="!canModerate"
                  />
                </div>

                <div class="dk-options-section">
                  <div class="dk-options-head">
                    <span class="dk-options-label">{{ t('identity.admission.optionsTitle') }}</span>
                    <DkButton
                      v-if="canModerate && q.options.length < 10"
                      variant="text"
                      size="sm"
                      icon="plus"
                      @click="addOption(qIdx)"
                    >
                      {{ t('identity.admission.addOption') }}
                    </DkButton>
                  </div>

                  <div class="dk-options-list">
                    <div
                      v-for="(opt, optIdx) in q.options"
                      :key="optIdx"
                      class="dk-option-row"
                      :class="{ 'dk-option-row--correct': q.correctIndex === optIdx }"
                    >
                      <DkRadio
                        :name="'quiz-answer-' + qIdx"
                        :value="String(optIdx)"
                        :model-value="String(q.correctIndex)"
                        :label="q.correctIndex === optIdx ? t('identity.admission.correctAnswer') : '#' + (optIdx + 1)"
                        :disabled="!canModerate"
                        @update:model-value="q.correctIndex = optIdx"
                      />
                      <DkField
                        :model-value="opt"
                        :placeholder="t('identity.admission.optionPlaceholder', { index: optIdx + 1 })"
                        :maxlength="300"
                        :disabled="!canModerate"
                        @update:model-value="v => setOptionText(qIdx, optIdx, v)"
                      />
                      <DkIconButton
                        v-if="canModerate && q.options.length > 2"
                        icon="x"
                        :label="t('identity.common.delete')"
                        @click="removeOption(qIdx, optIdx)"
                      />
                    </div>
                  </div>
                </div>
              </DkElevatedCard>
            </div>
          </div>
        </DkRefreshVeil>
      </DkElevatedCard>
    </DkStateTransition>
    <DkConfirmDangerDialog
      v-model:open="confirmQuizOpen" :title="t('identity.admission.saveQuiz')" :impact-summary="t('identity.admission.replaceImpact', { count: questions.length })"
      :confirm-label="t('identity.admission.saveQuiz')" :cancel-label="t('identity.common.cancel')" :require-reason="false" :loading="quizSaving" @confirm="saveEntranceQuiz"
    />
  </DkWorkPage>
</template>

<style scoped>

.dk-admission-banner {
  margin-bottom: 14px;
}

.dk-card-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 16px;
}

.dk-card-head__title {
  display: flex;
  align-items: center;
  gap: 9px;
}

.dk-card-head__title h2 {
  margin: 0;
  font-size: var(--dk-text-md);
  font-weight: var(--dk-weight-semibold);
}

.dk-muted-copy {
  font-size: var(--dk-text-xs);
  color: var(--md-sys-color-on-surface-variant);
}

.dk-mode-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 12px;
}

.dk-mode-copy {
  display: flex;
  flex: 1;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
}

.dk-mode-tile__top {
  display: flex;
  align-items: center;
  gap: 8px;
  width: 100%;
}

.dk-mode-tile__name {
  font-size: var(--dk-text-subhead);
  font-weight: var(--dk-weight-semibold);
  margin-right: auto;
}

.dk-mode-tile__desc {
  margin: 0;
  font-size: var(--dk-text-sm);
  line-height: var(--dk-leading-normal);
  color: var(--md-sys-color-on-surface-variant);
}

.dk-card-footer {
  margin-top: 16px;
  display: flex;
  justify-content: flex-end;
}

.dk-quiz-workspace {
  display: grid;
  grid-template-columns: 220px minmax(0, 1fr);
  gap: 16px;
  align-items: start;
}

.dk-quiz-rail {
  display: flex;
  flex-direction: column;
  gap: 6px;
  align-self: start;
  position: sticky;
  top: calc(var(--dk-topbar-height, 56px) + var(--dk-layout-gap, 16px));
  max-block-size: calc(100dvh - var(--dk-topbar-height, 56px) - 2 * var(--dk-layout-gap, 16px));
  overflow-y: auto;
  overscroll-behavior: contain;
}

.dk-quiz-rail__item--active {
  background: color-mix(in srgb, var(--md-sys-color-primary-container) 56%, var(--md-sys-color-surface-container-low));
}

.dk-quiz-rail__main {
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
  width: 100%;
}

.dk-quiz-rail__top {
  display: flex;
  align-items: center;
  gap: 6px;
}

.dk-quiz-rail__prompt {
  font-size: var(--dk-text-xs);
  color: var(--md-sys-color-on-surface);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.dk-quiz-list {
  display: flex;
  flex-direction: column;
  gap: 14px;
  min-width: 0;
}

.dk-quiz-card {
  scroll-margin-top: calc(var(--dk-topbar-height, 56px) + var(--dk-layout-gap, 16px));
}

.dk-quiz-item-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  margin-bottom: 12px;
}

.dk-quiz-item-title {
  display: flex;
  align-items: center;
  gap: 12px;
}

.dk-quiz-item-actions {
  display: flex;
  align-items: center;
  gap: 2px;
}

.dk-quiz-fields {
  display: grid;
  grid-template-columns: 220px minmax(0, 1fr);
  gap: 12px;
}

.dk-options-section {
  margin-top: 14px;
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.dk-options-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
}

.dk-options-label {
  font-size: var(--dk-text-sm);
  font-weight: var(--dk-weight-semibold);
  color: var(--md-sys-color-on-surface-variant);
}

.dk-options-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.dk-option-row {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 6px 10px;
  border-radius: var(--dk-radius-md);
  background: var(--md-sys-color-surface-container-lowest);
}

.dk-option-row--correct {
  background: color-mix(in srgb, var(--md-sys-color-primary-container) 38%, var(--md-sys-color-surface-container-lowest));
}

@media (max-width: 900px) {
  .dk-mode-grid,
  .dk-quiz-workspace,
  .dk-quiz-fields {
    grid-template-columns: minmax(0, 1fr);
  }

  .dk-quiz-rail {
    position: static;
    max-block-size: none;
    overflow-y: visible;
  }
}
</style>
