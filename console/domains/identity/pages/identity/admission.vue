<script setup lang="ts">
import { usePermission } from '~/platform/auth'
import { reportApiErrorToast } from '~/platform/data'
import { useConsoleI18n } from '~/platform/i18n'
import {
  DkBanner,
  DkWorkPage,
  DkOptionCard,
  DkRadio,
  DkBadge,
  DkButton,
  DkDialog,
  DkElevatedCard,
  DkEmptyState,
  DkConfirmDangerDialog,
  DkQueryError,
  DkField,
  DkIcon,
  DkIconButton,
  DkMasterDetailLayout,
  DkRefreshVeil,
  DkSkeletonForm,
  DkStack,
  DkStateTransition,
  DkSwitch,
  DkText,
  DkVerticalTabs,
  useToast,
  type DkVerticalTabItem,
} from '~/ui'
import { computed, nextTick, reactive, ref, watch } from 'vue'
import type { EntranceQuizQuestionInput, RegistrationPolicyMode } from '../../api/identityApi.ts'
import {
  useAdminEntranceQuizQuery,
  useIdentityApi,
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
const confirmPolicyOpen = ref(false)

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

const selectedModeTitle = computed(
  () => modeOptions.value.find(o => o.mode === selectedMode.value)?.title ?? selectedMode.value,
)

async function saveRegistrationPolicy() {
  if (!canModerate.value || !policyQ.data.value?.mode) return
  policySaving.value = true
  try {
    const updated = await api.updateRegistrationPolicy(selectedMode.value)
    selectedMode.value = updated.mode
    policyUpdatedAt.value = updated.updatedAt
    confirmPolicyOpen.value = false
    toast.success(t('identity.admission.policySaved'))
    void policyQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('identity.admission.policySaveFailed'))
  } finally {
    policySaving.value = false
  }
}

// --- Entrance Quiz Bank Editor (dirty-aware hydration so Refresh always updates cleanly!) ---
const quizQ = useAdminEntranceQuizQuery()
const questions = ref<EntranceQuizQuestionInput[]>([])
const quizDirty = ref(false)
const quizSaving = ref(false)
const confirmQuizOpen = ref(false)
const activeQuestionIndex = ref(0)
const quizListEl = ref<HTMLElement | null>(null)

function hydrateQuestionsFromServer(raw: readonly EntranceQuizQuestionInput[]) {
  questions.value = raw.map(q => ({
    questionId: q.questionId,
    prompt: q.prompt,
    options: q.options.length >= 2 ? [...q.options] : ['', ''],
    correctIndex: q.correctIndex,
    active: q.active,
  }))
  quizDirty.value = false
}

watch(
  () => quizQ.data.value,
  (data) => {
    if (!Array.isArray(data?.questions)) return
    if (!quizDirty.value) {
      hydrateQuestionsFromServer(data.questions)
    }
  },
  { immediate: true },
)

async function refreshAll() {
  quizDirty.value = false
  await Promise.all([policyQ.refetch(), quizQ.refetch()])
  if (Array.isArray(quizQ.data.value?.questions)) {
    hydrateQuestionsFromServer(quizQ.data.value.questions)
  }
}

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

const quizTabItems = computed<DkVerticalTabItem[]>(() =>
  questions.value.map((navQ, navIdx) => ({
    id: String(navIdx),
    label: `#${navIdx + 1} ${navQ.prompt.trim() || navQ.questionId}`,
    code: navQ.questionId,
    badge: !navQ.active ? t('identity.admission.questionInactive') : undefined,
    badgeTone: 'neutral',
  })),
)

function focusQuestion(index: number) {
  if (index < 0 || index >= questions.value.length) return
  activeQuestionIndex.value = index
  const card = quizListEl.value?.querySelector<HTMLElement>(`[data-quiz-idx="${index}"]`)
  card?.scrollIntoView({ behavior: 'smooth', block: 'nearest' })
}

function addQuestion() {
  quizDirty.value = true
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
  quizDirty.value = true
  questions.value.splice(index, 1)
  if (activeQuestionIndex.value >= questions.value.length) {
    activeQuestionIndex.value = Math.max(0, questions.value.length - 1)
  }
}

function moveQuestion(index: number, delta: -1 | 1) {
  const target = index + delta
  if (target < 0 || target >= questions.value.length) return
  quizDirty.value = true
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
  quizDirty.value = true
  q.options.push('')
}

function removeOption(qIndex: number, optIndex: number) {
  const q = questions.value[qIndex]
  if (!q || q.options.length <= 2) return
  quizDirty.value = true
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
  quizDirty.value = true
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
    hydrateQuestionsFromServer(saved.questions)
    confirmQuizOpen.value = false
    toast.success(t('identity.admission.quizSaved', { count: saved.questions.length }))
    void quizQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('identity.admission.quizSaveFailed'))
  } finally {
    quizSaving.value = false
  }
}

// --- Applicant Quiz Preview Sandbox ---
const previewOpen = ref(false)
const previewAnswers = reactive<Record<string, number>>({})
const previewGraded = ref<{ correct: number; total: number; pct: number; passed: boolean } | null>(null)

const activePreviewQuestions = computed(() => questions.value.filter(q => q.active))

function openQuizPreview() {
  for (const key of Object.keys(previewAnswers)) delete previewAnswers[key]
  previewGraded.value = null
  previewOpen.value = true
}

function gradePreviewAttempt() {
  const active = activePreviewQuestions.value
  if (active.length === 0) return
  let correct = 0
  for (const q of active) {
    if (previewAnswers[q.questionId] === q.correctIndex) correct += 1
  }
  const pct = Math.round((correct / active.length) * 100)
  previewGraded.value = { correct, total: active.length, pct, passed: pct >= 80 }
}

function resetPreviewAttempt() {
  for (const key of Object.keys(previewAnswers)) delete previewAnswers[key]
  previewGraded.value = null
}
</script>

<template>
  <DkWorkPage class="dk-admission-page" :title="t('identity.admission.title')" :description="t('identity.admission.subtitle')">
    <template #actions>
      <DkStack direction="row" gap="xs" align="center">
        <DkButton
          v-if="activePreviewQuestions.length > 0"
          variant="tonal"
          size="sm"
          icon="eye"
          @click="openQuizPreview"
        >
          {{ t('identity.admission.previewQuizAction') }}
        </DkButton>
        <DkButton
          variant="tonal"
          size="sm"
          icon="refresh"
          :loading="policyQ.isFetching.value || quizQ.isFetching.value"
          @click="refreshAll"
        >
          {{ t('identity.common.refresh') }}
        </DkButton>
      </DkStack>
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

          <div
            class="dk-mode-grid"
            role="radiogroup"
            :aria-label="t('identity.admission.policyCardTitle')"
          >
            <DkOptionCard
              v-for="opt in modeOptions"
              :key="opt.mode"
              name="registration-policy"
              :value="opt.mode"
              :model-value="selectedMode"
              :icon="opt.icon"
              :title="opt.title"
              :badge="selectedMode === opt.mode ? t('identity.admission.activeMode') : undefined"
              :description="opt.desc"
              :disabled="!canModerate"
              @update:model-value="selectedMode = opt.mode"
            />
          </div>

          <div v-if="canModerate" class="dk-card-footer">
            <DkButton
              variant="filled"
              icon="check"
              :loading="policySaving"
              @click="confirmPolicyOpen = true"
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

          <DkMasterDetailLayout
            v-else
            master-width="236px"
            master-variant="subtle"
            :master-aria-label="t('identity.admission.quizCardTitle')"
          >
            <template #master>
              <DkVerticalTabs
                :model-value="String(activeQuestionIndex)"
                :items="quizTabItems"
                :label="t('identity.admission.quizCardTitle')"
                @update:model-value="idx => focusQuestion(Number(idx))"
              />
            </template>

            <template #detail>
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
                        @update:model-value="quizDirty = true"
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
                      @update:model-value="quizDirty = true"
                    />
                    <DkField
                      v-model="q.prompt"
                      type="textarea"
                      :rows="2"
                      :label="t('identity.admission.questionPrompt')"
                      :maxlength="500"
                      :disabled="!canModerate"
                      @update:model-value="quizDirty = true"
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
                          @update:model-value="() => { q.correctIndex = optIdx; quizDirty = true }"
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
            </template>
          </DkMasterDetailLayout>
        </DkRefreshVeil>
      </DkElevatedCard>
    </DkStateTransition>

    <!-- Policy Switch Confirm Dialog -->
    <DkConfirmDangerDialog
      v-model:open="confirmPolicyOpen"
      :title="t('identity.admission.policyConfirmTitle')"
      :impact-summary="t('identity.admission.policyConfirmImpact', { mode: selectedModeTitle })"
      :require-reason="false"
      :confirm-label="t('identity.admission.savePolicy')"
      :cancel-label="t('identity.common.cancel')"
      :loading="policySaving"
      @confirm="saveRegistrationPolicy"
    />

    <!-- Quiz Bank Save Confirm Dialog -->
    <DkConfirmDangerDialog
      v-model:open="confirmQuizOpen"
      :title="t('identity.admission.saveQuiz')"
      :impact-summary="t('identity.admission.replaceImpact', { count: questions.length })"
      :confirm-label="t('identity.admission.saveQuiz')"
      :cancel-label="t('identity.common.cancel')"
      :require-reason="false"
      :loading="quizSaving"
      @confirm="saveEntranceQuiz"
    />

    <!-- Applicant Quiz Preview Sandbox Dialog -->
    <DkDialog
      v-model:open="previewOpen"
      :title="t('identity.admission.previewQuizTitle')"
      :description="t('identity.admission.previewQuizDesc')"
      size="lg"
    >
      <DkStack gap="md">
        <DkBanner
          v-if="previewGraded"
          :tone="previewGraded.passed ? 'success' : 'warning'"
        >
          {{
            previewGraded.passed
              ? t('identity.admission.previewResultPass', { correct: previewGraded.correct, total: previewGraded.total, pct: previewGraded.pct })
              : t('identity.admission.previewResultFail', { correct: previewGraded.correct, total: previewGraded.total, pct: previewGraded.pct })
          }}
        </DkBanner>

        <DkElevatedCard
          v-for="(q, idx) in activePreviewQuestions"
          :key="q.questionId"
          padding="md"
          tone="low"
        >
          <DkStack gap="sm">
            <DkText variant="body-strong">#{{ idx + 1 }} {{ q.prompt }}</DkText>
            <DkStack gap="xs">
              <DkRadio
                v-for="(opt, optIdx) in q.options"
                :key="optIdx"
                :name="'preview-' + q.questionId"
                :value="String(optIdx)"
                :model-value="previewAnswers[q.questionId] !== undefined ? String(previewAnswers[q.questionId]) : ''"
                :label="opt"
                @update:model-value="previewAnswers[q.questionId] = optIdx"
              />
            </DkStack>
          </DkStack>
        </DkElevatedCard>
      </DkStack>

      <template #footer>
        <DkButton variant="text" @click="resetPreviewAttempt">
          {{ t('identity.admission.previewReset') }}
        </DkButton>
        <DkButton variant="filled" icon="check" @click="gradePreviewAttempt">
          {{ t('identity.admission.previewSubmit') }}
        </DkButton>
      </template>
    </DkDialog>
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

.dk-card-footer {
  margin-top: 16px;
  display: flex;
  justify-content: flex-end;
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
  background: var(--dk-surface-card);
}

.dk-option-row--correct {
  background: color-mix(in srgb, var(--md-sys-color-primary-container) 38%, var(--dk-surface-card));
}

@media (max-width: 900px) {
  .dk-mode-grid,
  .dk-quiz-fields {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
