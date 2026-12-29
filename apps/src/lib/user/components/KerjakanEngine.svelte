<script lang="ts">
  import { untrack } from 'svelte';
  import { beforeNavigate, goto } from '$app/navigation';
  import { page } from '$app/state';
  import {
    ArrowLeft,
    ChevronLeft,
    ChevronRight,
    CircleAlert,
    Clock3,
    Flag,
    ListChecks,
    LoaderCircle,
    Play,
    RotateCcw,
    Send
  } from 'lucide-svelte';
  import {
    finishSubtest,
    getAttempt,
    saveAnswer,
    startNextSubtest,
    submitAttempt
  } from '#lib/api/endpoints/tryout.ts';
  import type {
    AnswerSaved,
    AttemptObject,
    AttemptQuestion,
    AttemptResult,
    AttemptSubtest,
    QuestionType
  } from '#lib/api/types.ts';
  import Button from '#lib/shared/components/Button.svelte';
  import ErrorBanner from '#lib/shared/components/ErrorBanner.svelte';
  import SeoHead from '#lib/shared/components/SeoHead.svelte';
  import { loginHref } from '#lib/shared/validation/auth.ts';
  import { reset } from '#lib/stores/session.svelte.ts';
  import { clearActiveAttemptId } from '#lib/user/active-attempt.ts';
  import {
    createAutosaveQueue,
    type AutosaveConflictCode,
    type AutosaveQueue,
    type AutosaveState
  } from '#lib/user/answer-queue.ts';
  import {
    canOpenFinishConfirm,
    decideAfterFlush
  } from '#lib/user/attempt-flow.ts';
  import { countUnanswered, isAnswered } from '#lib/user/answers.ts';
  import AutosaveIndicator from '#lib/user/components/AutosaveIndicator.svelte';
  import ExamTimer from '#lib/user/components/ExamTimer.svelte';
  import QuestionNavigator from '#lib/user/components/QuestionNavigator.svelte';
  import QuestionRenderer from '#lib/user/components/QuestionRenderer.svelte';
  import SubtestFinishDialog from '#lib/user/components/SubtestFinishDialog.svelte';
  import SubmitConfirmDialog from '#lib/user/components/SubmitConfirmDialog.svelte';
  import { isRetryableApiError } from '#lib/user/errors.ts';
  import {
    activeAttemptSubtest,
    answerMap,
    attemptDeadlineMs,
    isSubtestAttempt,
    orderedAttemptQuestions,
    orderedAttemptSubtests,
    savedDeadline,
    subtestStatusLabel
  } from '#lib/user/subtests.ts';
  import {
    computeClockOffset,
    parseIsoMs,
    remainingMs,
    syncServerClock
  } from '#lib/user/timer.ts';
  import {
    classifyTryoutError,
    tryoutDetailHref,
    tryoutQuestionTypeLabel,
    tryoutResultHref
  } from '#lib/user/tryout.ts';

  interface Props {
    attempt: AttemptObject;
    slug: string;
  }

  let { attempt, slug }: Props = $props();

  const initial = untrack(() => attempt);
  const attemptId = initial.id;
  const subtestMode = isSubtestAttempt(initial);
  const IDLE_STATE: AutosaveState = { status: 'idle', error: null, retryable: false };
  const AUTO_SUBMIT_WAIT_MS = 3000;
  const SUBMIT_MAX_ATTEMPTS = 3;

  const initialQuestions = orderedAttemptQuestions(initial.questions);
  const initialServerAnswers = answerMap(initial.answers);

  let subtests = $state<AttemptSubtest[]>(orderedAttemptSubtests(initial.subtests));
  let activeSubtestName = $state<string | null>(
    subtestMode ? (activeAttemptSubtest(initial)?.subtest ?? null) : null
  );
  let attemptStatus = $state(initial.status);
  let questions = $state<AttemptQuestion[]>(initialQuestions);
  let answers = $state<Record<number, string[]>>(
    uiAnswersFor(initialQuestions, initialServerAnswers)
  );
  let saveStates = $state<Record<number, AutosaveState>>(
    idleSaveStatesFor(initialQuestions, initialServerAnswers)
  );
  let currentIndex = $state(0);
  let doubtful = $state<Set<number>>(new Set());
  let navOpen = $state(false);

  let serverAnswerByQuestion = initialServerAnswers;

  const activeSubtest = $derived(
    subtests.find((subtest) => subtest.subtest === activeSubtestName && subtest.status === 'in_progress') ?? null
  );
  const paused = $derived(subtestMode && attemptStatus === 'in_progress' && activeSubtestName === null);
  const nextSubtest = $derived(subtests.find((subtest) => subtest.status === 'pending') ?? null);
  const activeSubtestPosition = $derived(
    subtests.findIndex((subtest) => subtest.subtest === activeSubtestName)
  );
  const isLastSubtest = $derived(
    subtestMode && !subtests.some((subtest) => subtest.status === 'pending')
  );
  const completedSubtestCount = $derived(
    subtests.filter((subtest) => subtest.status === 'completed' || subtest.status === 'expired').length
  );

  const startNow = Date.now();
  let offsetMs = $state(computeClockOffset(initial.server_time, startNow) ?? 0);
  let expiresAtMs = $state<number | null>(attemptDeadlineMs(initial));
  let nowTick = $state(startNow);
  // Sinkronisasi jam monoton per scope (subtes/generation) agar response autosave stale
  // tidak memundurkan offset/deadline; scope baru selalu menerima response pertamanya.
  let lastServerTimeMs: number | null = parseIsoMs(initial.server_time);
  let clockSyncScope = 'initial';
  let clockScopeCounter = 0;

  let frozen = $state(false);
  let submitting = $state(false);
  let submitError = $state('');
  let confirmOpen = $state(false);
  let unsavedFlag = $state(false);
  let pausedBusy = $state(false);
  let pausedError = $state('');
  let resyncing = $state(false);
  let resyncNotice = $state('');
  let resyncError = $state('');

  // Flag non-UI: hanya untuk guard efek/navigasi agar tidak memicu render tambahan.
  let expiredTriggered = false;
  let terminal = false;
  let leavingIntentionally = false;
  let transitioning = false;
  let conflictDuringTransition: AutosaveConflictCode | null = null;

  const effectiveDeadlineMs = $derived(expiresAtMs ?? (subtestMode ? null : startNow));
  const timerRunning = $derived(
    subtestMode ? Boolean(activeSubtest && expiresAtMs !== null) : true
  );
  const remaining = $derived(
    effectiveDeadlineMs !== null && timerRunning
      ? remainingMs(effectiveDeadlineMs, nowTick, offsetMs)
      : 0
  );
  const currentQuestion = $derived(questions[currentIndex] ?? null);
  const currentAnswer = $derived(currentQuestion ? (answers[currentQuestion.id] ?? []) : []);
  const currentSaveState = $derived(
    currentQuestion ? (saveStates[currentQuestion.id] ?? IDLE_STATE) : IDLE_STATE
  );
  const unansweredCount = $derived(countUnanswered(questions, answers));
  const answeredCount = $derived(questions.length - unansweredCount);
  const navigatorItems = $derived(
    questions.map((question) => ({
      id: question.id,
      answered: isAnswered(question.type, answers[question.id] ?? []),
      doubtful: doubtful.has(question.id)
    }))
  );
  const failedCount = $derived(
    questions.filter((question) => {
      const state = saveStates[question.id];
      return state?.status === 'error' && state.retryable;
    }).length
  );
  const currentDoubtful = $derived(currentQuestion ? doubtful.has(currentQuestion.id) : false);
  const progressPercent = $derived(
    questions.length > 0 ? Math.round((answeredCount / questions.length) * 100) : 0
  );

  let queueGeneration = 0;
  let queue: AutosaveQueue = createQueueFor(initialQuestions, initialServerAnswers, queueGeneration);

  function uiAnswersFor(
    questionsList: AttemptQuestion[],
    serverAnswers: Map<number, string[]>
  ): Record<number, string[]> {
    const result: Record<number, string[]> = {};
    for (const question of questionsList) {
      const saved = serverAnswers.get(question.id);
      result[question.id] = saved ? [...saved] : [];
    }
    return result;
  }

  function idleSaveStatesFor(
    questionsList: AttemptQuestion[],
    serverAnswers: Map<number, string[]>
  ): Record<number, AutosaveState> {
    const result: Record<number, AutosaveState> = {};
    for (const question of questionsList) {
      result[question.id] = serverAnswers.has(question.id)
        ? { status: 'saved', error: null, retryable: false }
        : { status: 'idle', error: null, retryable: false };
    }
    return result;
  }

  function createQueueFor(
    questionsList: AttemptQuestion[],
    serverAnswers: Map<number, string[]>,
    generation: number
  ): AutosaveQueue {
    const created = createAutosaveQueue({
      save: (questionId, payload) => saveAnswer(attemptId, questionId, payload),
      onState: (questionId, state) => {
        if (generation !== queueGeneration) return;
        handleQueueState(questionId, state);
      },
      onSaved: (questionId, saved) => {
        if (generation !== queueGeneration) return;
        handleSaved(questionId, saved);
      },
      onConflict: (code, message) => {
        if (generation !== queueGeneration) return;
        handleQueueConflict(code, message);
      },
      onNotFound: () => {
        if (generation !== queueGeneration) return;
        handleNotFound();
      },
      onUnauthorized: () => {
        if (generation !== queueGeneration) return;
        handleUnauthorized();
      }
    });
    for (const question of questionsList) {
      const saved = serverAnswers.get(question.id) ?? null;
      created.seed(question.id, question.type as QuestionType, saved === null ? null : [...saved]);
    }
    return created;
  }

  function replaceQueue(
    questionsList: AttemptQuestion[],
    serverAnswers: Map<number, string[]>
  ): void {
    queueGeneration += 1;
    queue.destroy();
    serverAnswerByQuestion = serverAnswers;
    queue = createQueueFor(questionsList, serverAnswers, queueGeneration);
    refreshUnsaved();
  }

  function clearQueue(): void {
    queueGeneration += 1;
    queue.destroy();
    serverAnswerByQuestion = new Map();
    unsavedFlag = false;
  }

  function refreshUnsaved(): void {
    unsavedFlag = queue.hasUnsaved() || queue.hasInFlight();
  }

  function syncOffset(serverTime: string | null | undefined): void {
    const clientNow = Date.now();
    const next = syncServerClock(
      {
        offsetMs,
        expiresAtMs: expiresAtMs ?? 0,
        lastServerTimeMs,
        syncScope: clockSyncScope
      },
      { serverTime, expiresAt: null, clientNow, scope: clockSyncScope }
    );
    offsetMs = next.offsetMs;
    lastServerTimeMs = next.lastServerTimeMs ?? null;
    nowTick = clientNow;
  }

  function syncClock(serverTime: string | null | undefined, expiresAt?: string | null): void {
    const clientNow = Date.now();
    const next = syncServerClock(
      {
        offsetMs,
        expiresAtMs: expiresAtMs ?? 0,
        lastServerTimeMs,
        syncScope: clockSyncScope
      },
      { serverTime, expiresAt: expiresAt ?? null, clientNow, scope: clockSyncScope }
    );
    offsetMs = next.offsetMs;
    lastServerTimeMs = next.lastServerTimeMs ?? null;
    const parsedDeadline = parseIsoMs(expiresAt);
    if (
      parsedDeadline !== null &&
      expiresAt !== undefined &&
      expiresAt !== null &&
      next.expiresAtMs === parsedDeadline
    ) {
      expiresAtMs = parsedDeadline;
    }
    nowTick = clientNow;
  }

  function handleQueueState(questionId: number, state: AutosaveState): void {
    saveStates[questionId] = state;
    refreshUnsaved();
  }

  function handleSaved(questionId: number, saved: AnswerSaved): void {
    if (
      subtestMode &&
      saved.current_subtest !== null &&
      activeSubtestName !== null &&
      saved.current_subtest !== activeSubtestName
    ) {
      void resyncAttempt('Subtes aktif berubah. Menyinkronkan ulang status pengerjaan.');
      return;
    }
    syncClock(saved.server_time, savedDeadline(saved, subtestMode));
    refreshUnsaved();
    if (saved.status !== 'in_progress') goResult();
  }

  function handleQueueConflict(_code: AutosaveConflictCode, _message: string): void {
    if (terminal) return;
    if (transitioning) {
      conflictDuringTransition = _code;
      return;
    }
    if (!subtestMode) {
      goResult();
      return;
    }
    frozen = true;
    confirmOpen = false;
    submitError = '';
    refreshUnsaved();
    const notice =
      _code === 'SUBTEST_EXPIRED'
        ? 'Waktu subtes aktif habis. Memuat status subtes terbaru...'
        : _code === 'NO_ACTIVE_SUBTEST'
          ? 'Tidak ada subtes aktif. Memuat status subtes terbaru...'
          : _code === 'ATTEMPT_EXPIRED' || _code === 'ATTEMPT_FINAL'
            ? 'Status attempt berubah. Memuat hasil terbaru...'
            : 'Status pengerjaan berubah. Menyinkronkan ulang dengan server...';
    void resyncAttempt(notice);
  }

  function handleNotFound(): void {
    goDetail();
  }

  function handleUnauthorized(): void {
    if (terminal) return;
    terminal = true;
    frozen = true;
    confirmOpen = false;
    queue.destroy();
    leavingIntentionally = true;
    reset();
    const target = loginHref({ next: `${page.url.pathname}${page.url.search}` });
    void goto(target, { replace: true }).catch(() => {
      window.location.assign(target);
    });
  }

  function handleOnline(): void {
    queue.retryAll();
  }

  $effect(() => {
    const tick = () => {
      nowTick = Date.now();
    };
    tick();
    const interval = setInterval(tick, 500);
    const onVisibility = () => {
      if (document.visibilityState === 'visible') tick();
    };
    document.addEventListener('visibilitychange', onVisibility);
    return () => {
      clearInterval(interval);
      document.removeEventListener('visibilitychange', onVisibility);
    };
  });

  $effect(() => {
    if (terminal) return;
    if (subtestMode) {
      if (
        activeSubtest &&
        expiresAtMs !== null &&
        remaining <= 0 &&
        !expiredTriggered &&
        !paused
      ) {
        void handleSubtestTimeUp();
      }
      return;
    }
    if (remaining <= 0 && !expiredTriggered) {
      void handleTimeUp();
    }
  });

  $effect(() => () => {
    queue.destroy();
  });

  async function navigateAway(target: string, replace = true): Promise<void> {
    leavingIntentionally = true;
    try {
      await goto(target, { replace });
    } catch {
      window.location.assign(target);
    }
  }

  function goResult(): void {
    if (terminal) return;
    terminal = true;
    frozen = true;
    confirmOpen = false;
    queue.freeze();
    clearActiveAttemptId(slug);
    void navigateAway(tryoutResultHref(slug, attemptId));
  }

  function goDetail(): void {
    if (terminal) return;
    terminal = true;
    frozen = true;
    confirmOpen = false;
    queue.freeze();
    clearActiveAttemptId(slug);
    void navigateAway(tryoutDetailHref(slug), false);
  }

  function handleBeforeUnload(event: BeforeUnloadEvent): void {
    if (leavingIntentionally || terminal) return;
    if (queue.hasUnsaved() || queue.hasInFlight() || submitting) {
      event.preventDefault();
      event.returnValue = '';
    }
  }

  beforeNavigate((navigation) => {
    if (leavingIntentionally || terminal) return;
    // Full unload ditangani beforeunload native; beforeNavigate cukup untuk navigasi client-side.
    if (navigation.willUnload) return;
    if (queue.hasUnsaved() || queue.hasInFlight() || submitting) {
      const leave = window.confirm(
        'Masih ada jawaban yang belum tersimpan. Yakin ingin meninggalkan halaman?'
      );
      if (!leave) navigation.cancel();
    }
  });

  function sleep(ms: number): Promise<void> {
    return new Promise((resolve) => {
      setTimeout(resolve, ms);
    });
  }

  async function submitWithRetry(): Promise<AttemptResult> {
    let lastError: unknown = null;
    for (let round = 0; round < SUBMIT_MAX_ATTEMPTS; round += 1) {
      try {
        return await submitAttempt(attemptId);
      } catch (err) {
        lastError = err;
        if (terminal || !isRetryableApiError(err) || round === SUBMIT_MAX_ATTEMPTS - 1) throw err;
        await sleep(600 * (round + 1));
      }
    }
    throw lastError;
  }

  async function finishSubtestWithRetry(): Promise<AttemptObject> {
    let lastError: unknown = null;
    for (let round = 0; round < SUBMIT_MAX_ATTEMPTS; round += 1) {
      try {
        return await finishSubtest(attemptId);
      } catch (err) {
        lastError = err;
        if (terminal || !isRetryableApiError(err) || round === SUBMIT_MAX_ATTEMPTS - 1) throw err;
        await sleep(600 * (round + 1));
      }
    }
    throw lastError;
  }

  function openConfirm(): void {
    if (subtestMode || frozen || submitting || terminal) return;
    submitError = '';
    confirmOpen = true;
  }

  function openFinishConfirm(): void {
    if (
      !canOpenFinishConfirm({
        subtestMode,
        hasActiveSubtest: Boolean(activeSubtest),
        frozen,
        submitting,
        terminal,
        deadlineAvailable: expiresAtMs !== null,
        remainingMs: remaining
      })
    ) {
      return;
    }
    submitError = '';
    confirmOpen = true;
  }

  function cancelConfirm(): void {
    if (submitting) return;
    confirmOpen = false;
  }

  async function handleTimeUp(): Promise<void> {
    if (subtestMode || terminal || expiredTriggered) return;
    expiredTriggered = true;
    frozen = true;
    confirmOpen = false;
    queue.freeze();
    refreshUnsaved();
    if (submitting) return;
    await performSubmit();
  }

  async function performSubmit(): Promise<void> {
    if (subtestMode || terminal || submitting) return;
    submitting = true;
    submitError = '';
    frozen = true;
    refreshUnsaved();
    const expiredAtStart = remaining <= 0;
    if (expiredAtStart) queue.freeze();
    else queue.closeForSubmit();
    refreshUnsaved();
    const idle = await queue.waitForIdle(AUTO_SUBMIT_WAIT_MS);
    if (terminal) return;

    const flushDecision = decideAfterFlush(remaining <= 0 ? 'timeout' : 'manual', {
      idle,
      hasUnsaved: queue.hasUnsaved(),
      hasErrors: queue.hasErrors(),
      conflict: false
    });
    if (flushDecision.action === 'abort') {
      queue.resume();
      frozen = false;
      submitError = flushDecision.message;
      refreshUnsaved();
      return;
    }
    if (flushDecision.action === 'resync') {
      await resyncAttempt(flushDecision.message);
      return;
    }

    try {
      await submitWithRetry();
      if (terminal) return;
      terminal = true;
      confirmOpen = false;
      clearActiveAttemptId(slug);
      await navigateAway(tryoutResultHref(slug, attemptId));
    } catch (err) {
      if (terminal) return;
      const info = classifyTryoutError(err, 'Gagal mengumpulkan jawaban. Coba lagi ya.');
      if (info.kind === 'unauthorized') {
        handleUnauthorized();
        return;
      }
      if (info.action === 'result') {
        goResult();
        return;
      }
      if (info.kind === 'not_found') {
        goDetail();
        return;
      }
      submitError = info.message;
    } finally {
      if (!terminal) submitting = false;
    }
  }

  async function handleSubtestTimeUp(): Promise<void> {
    if (!subtestMode || terminal || expiredTriggered) return;
    expiredTriggered = true;
    if (transitioning) return;
    await finishActiveSubtest('timeout');
  }

  async function finishActiveSubtest(reason: 'manual' | 'timeout'): Promise<void> {
    if (!subtestMode || terminal || transitioning || !activeSubtest) return;
    transitioning = true;
    submitting = true;
    confirmOpen = false;
    submitError = '';
    resyncError = '';
    pausedError = '';
    conflictDuringTransition = null;
    frozen = true;
    refreshUnsaved();
    if (reason === 'timeout') expiredTriggered = true;

    try {
      // Flush jawaban tertunda dulu; saat deadline lewat server dapat membalas 409
      // (queue membeku dan mencatat konflik) lalu finish tetap memberi state otoritatif.
      queue.closeForSubmit();
      refreshUnsaved();
      const idle = await queue.waitForIdle(AUTO_SUBMIT_WAIT_MS);
      if (terminal) return;

      const deadlineExpired = expiresAtMs !== null && remaining <= 0;
      const effectiveReason = reason === 'timeout' || deadlineExpired ? 'timeout' : 'manual';
      const flushDecision = decideAfterFlush(effectiveReason, {
        idle,
        hasUnsaved: queue.hasUnsaved(),
        hasErrors: queue.hasErrors(),
        conflict: conflictDuringTransition !== null
      });
      if (flushDecision.action === 'resync') {
        await resyncAttempt(flushDecision.message);
        return;
      }
      if (flushDecision.action === 'abort') {
        // Jangan panggil finish: jawaban terakhir masih tertunda di antrean.
        queue.resume();
        frozen = false;
        submitError = flushDecision.message;
        refreshUnsaved();
        return;
      }

      const next = await finishSubtestWithRetry();
      if (terminal) return;
      resyncNotice =
        effectiveReason === 'timeout'
          ? 'Waktu subtes habis. Status pengerjaan diperbarui.'
          : '';
      applyAttemptState(next);
    } catch (err) {
      if (terminal) return;
      const info = classifyTryoutError(err, 'Gagal menyelesaikan subtes. Coba lagi ya.');
      if (info.kind === 'unauthorized') {
        handleUnauthorized();
        return;
      }
      if (info.kind === 'not_found') {
        goDetail();
        return;
      }
      if (
        info.status === 409 ||
        info.kind === 'attempt_final' ||
        info.kind === 'attempt_expired' ||
        info.kind === 'subtest_not_supported'
      ) {
        await resyncAttempt('Status pengerjaan berubah. Menyinkronkan ulang dengan server.');
        return;
      }
      submitError = info.message;
    } finally {
      if (!terminal) submitting = false;
      transitioning = false;
      conflictDuringTransition = null;
    }
  }

  async function handleStartNext(): Promise<void> {
    if (!subtestMode || terminal || pausedBusy || transitioning || !paused) return;
    pausedBusy = true;
    pausedError = '';
    resyncError = '';
    resyncNotice = '';
    try {
      const next = await startNextSubtest(attemptId);
      if (terminal) return;
      applyAttemptState(next);
    } catch (err) {
      if (terminal) return;
      const info = classifyTryoutError(err, 'Gagal memulai subtes berikutnya. Coba lagi ya.');
      if (info.kind === 'unauthorized') {
        handleUnauthorized();
        return;
      }
      if (info.kind === 'not_found') {
        goDetail();
        return;
      }
      if (info.status === 409) {
        await resyncAttempt('Status pengerjaan berubah. Menyinkronkan ulang dengan server.');
        return;
      }
      pausedError = info.message;
    } finally {
      pausedBusy = false;
    }
  }

  async function resyncAttempt(notice = ''): Promise<void> {
    if (terminal || resyncing) return;
    resyncing = true;
    frozen = true;
    confirmOpen = false;
    pausedError = '';
    resyncNotice = notice;
    resyncError = '';
    submitError = '';
    refreshUnsaved();
    try {
      const fresh = await getAttempt(attemptId);
      if (terminal) return;
      if (fresh.tryout?.slug !== slug) {
        goDetail();
        return;
      }
      applyAttemptState(fresh);
    } catch (err) {
      if (terminal) return;
      const info = classifyTryoutError(err, 'Gagal menyinkronkan status pengerjaan. Coba lagi ya.');
      if (info.kind === 'unauthorized') {
        handleUnauthorized();
        return;
      }
      if (info.kind === 'not_found') {
        goDetail();
        return;
      }
      resyncError = info.message;
    } finally {
      resyncing = false;
    }
  }

  function applyAttemptState(next: AttemptObject): void {
    clockScopeCounter += 1;
    clockSyncScope = `attempt-state-${clockScopeCounter}`;
    lastServerTimeMs = null;
    attemptStatus = next.status;
    syncOffset(next.server_time);
    if (next.status !== 'in_progress') {
      goResult();
      return;
    }
    subtests = orderedAttemptSubtests(next.subtests);
    const active = activeAttemptSubtest(next);
    confirmOpen = false;
    submitError = '';
    pausedError = '';
    resyncError = '';
    navOpen = false;
    if (active) {
      activeSubtestName = active.subtest;
      expiresAtMs = parseIsoMs(active.expires_at);
      expiredTriggered = false;
      const ordered = orderedAttemptQuestions(next.questions);
      const serverMap = answerMap(next.answers);
      questions = ordered;
      answers = uiAnswersFor(ordered, serverMap);
      saveStates = idleSaveStatesFor(ordered, serverMap);
      currentIndex = 0;
      frozen = false;
      replaceQueue(ordered, serverMap);
    } else {
      // Jeda antar-subtes: tidak ada soal/jawaban yang boleh ditampilkan atau dikirim.
      activeSubtestName = null;
      expiresAtMs = null;
      expiredTriggered = false;
      questions = [];
      answers = {};
      saveStates = {};
      currentIndex = 0;
      frozen = false;
      clearQueue();
    }
  }

  function handleAnswer(raw: string[]): void {
    const question = currentQuestion;
    if (!question || frozen || submitting || terminal) return;
    if (subtestMode && !activeSubtest) return;
    resyncNotice = '';
    answers[question.id] = raw;
    queue.setAnswer(question.id, raw);
    refreshUnsaved();
  }

  function toggleDoubtful(): void {
    const question = currentQuestion;
    if (!question || frozen || submitting) return;
    const next = new Set(doubtful);
    if (next.has(question.id)) next.delete(question.id);
    else next.add(question.id);
    doubtful = next;
  }

  function selectQuestion(index: number): void {
    if (index < 0 || index >= questions.length) return;
    if (subtestMode && !activeSubtest) return;
    currentIndex = index;
    navOpen = false;
  }

  const NAV_BUTTON =
    'inline-flex min-h-11 items-center justify-center gap-1.5 rounded-full border border-input bg-card px-4 py-2 text-sm font-semibold text-foreground transition-colors duration-200 hover:bg-surface focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring disabled:cursor-not-allowed disabled:opacity-50';
  const PRIMARY_BUTTON =
    'inline-flex min-h-11 items-center justify-center gap-2 rounded-full bg-primary px-5 py-2.5 text-sm font-semibold text-primary-foreground transition-colors duration-200 hover:bg-primary-hover focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring disabled:cursor-not-allowed disabled:opacity-60';
  const CARD =
    'rounded-2xl border border-border bg-card p-5 shadow-[0_10px_40px_rgba(18,93,114,0.06)]';
</script>

<svelte:window onbeforeunload={handleBeforeUnload} ononline={handleOnline} />

<SeoHead
  title={`${initial.tryout.title} - Pengerjaan | Mahasigma`}
  description="Halaman pengerjaan tryout Mahasigma."
/>

<div class="space-y-5">
  <section class={`${CARD} sm:p-6`} aria-labelledby="work-title">
    <div class="flex flex-col gap-4 lg:flex-row lg:items-start lg:justify-between">
      <div class="min-w-0">
        <p class="text-label text-muted-foreground">
          {#if paused}
            Di antara subtes
          {:else if subtestMode && activeSubtest}
            Subtes {activeSubtestPosition + 1} dari {subtests.length}
          {:else}
            Sedang mengerjakan
          {/if}
        </p>
        <h1
          id="work-title"
          class="mt-1 break-words text-2xl font-bold tracking-tight text-foreground sm:text-3xl"
        >
          {initial.tryout.title}
        </h1>
        {#if subtestMode}
          <p class="mt-2 text-sm text-muted-foreground" aria-live="polite">
            {#if activeSubtest}
              {answeredCount} dari {questions.length} soal terjawab pada subtes {activeSubtest.subtest}
            {:else if paused}
              {completedSubtestCount} dari {subtests.length} subtes selesai. Timer berhenti sampai subtes berikutnya dimulai.
            {:else}
              {completedSubtestCount} dari {subtests.length} subtes selesai
            {/if}
          </p>
        {:else}
          <p class="mt-2 text-sm text-muted-foreground" aria-live="polite">
            {answeredCount} dari {questions.length} soal terjawab
          </p>
        {/if}
      </div>
      <div class="flex shrink-0 flex-wrap items-center gap-3">
        {#if subtestMode}
          {#if activeSubtest && expiresAtMs !== null}
            <ExamTimer remainingMs={remaining} />
          {:else if paused}
            <div class="inline-flex items-center gap-2.5 rounded-2xl border border-border bg-card px-4 py-2.5 text-sm font-semibold text-muted-foreground">
              <Clock3 size={18} aria-hidden="true" />
              <span>Timer berhenti di antara subtes</span>
            </div>
          {/if}
        {:else}
          <ExamTimer remainingMs={remaining} />
        {/if}
      </div>
    </div>

    {#if subtestMode}
      <ol class="mt-4 flex flex-wrap gap-2" aria-label="Status subtes">
        {#each subtests as subtest, index (subtest.subtest)}
          {@const isActive = subtest.status === 'in_progress' && subtest.subtest === activeSubtestName}
          <li
            class={`flex min-w-0 items-center gap-1.5 rounded-full border px-3 py-1.5 text-xs font-semibold ${
              isActive
                ? 'border-primary bg-primary text-primary-foreground'
                : subtest.status === 'completed'
                  ? 'border-secondary-strong/40 bg-surface text-foreground'
                  : subtest.status === 'expired'
                    ? 'border-amber-500/40 bg-amber-500/10 text-amber-800'
                    : 'border-border bg-background text-muted-foreground'
            }`}
            aria-current={isActive ? 'step' : undefined}
          >
            <span class="grid size-5 shrink-0 place-items-center rounded-full bg-black/10 text-[11px] font-bold" aria-hidden="true">{index + 1}</span>
            <span class="max-w-[14rem] truncate" title={subtest.subtest}>{subtest.subtest}</span>
            <span class="font-normal opacity-80">· {subtest.duration_minutes} mnt · {subtestStatusLabel(subtest.status)}</span>
          </li>
        {/each}
      </ol>
    {/if}

    {#if !paused && (subtestMode ? activeSubtest : true)}
      <div class="mt-4 h-2 w-full overflow-hidden rounded-full bg-surface" aria-hidden="true">
        <div
          class="h-full rounded-full bg-primary transition-[width] duration-300"
          style={`width: ${progressPercent}%`}
        ></div>
      </div>
    {/if}

    {#if submitting}
      <div
        class="mt-4 flex items-center gap-2 rounded-xl border border-border bg-surface/70 px-4 py-3 text-sm font-medium text-foreground"
        role="status"
      >
        <LoaderCircle size={16} class="shrink-0 animate-spin text-secondary-strong" aria-hidden="true" />
        {#if subtestMode}
          {expiresAtMs !== null && remaining <= 0 ? 'Waktu subtes habis. Menyelesaikan subtes…' : 'Menyelesaikan subtes…'}
        {:else}
          {remaining <= 0 ? 'Waktu habis. Mengirim jawaban…' : 'Mengirim jawaban…'}
        {/if}
      </div>
    {:else if !subtestMode && remaining <= 0 && !submitError}
      <div
        class="mt-4 flex items-center gap-2 rounded-xl border border-border bg-surface/70 px-4 py-3 text-sm font-medium text-foreground"
        role="status"
      >
        <LoaderCircle size={16} class="shrink-0 animate-spin text-secondary-strong" aria-hidden="true" />
        Waktu habis. Menyelesaikan attempt…
      </div>
    {:else if subtestMode && activeSubtest && expiresAtMs !== null && remaining <= 0 && !submitError && !frozen}
      <div
        class="mt-4 flex items-center gap-2 rounded-xl border border-border bg-surface/70 px-4 py-3 text-sm font-medium text-foreground"
        role="status"
      >
        <LoaderCircle size={16} class="shrink-0 animate-spin text-secondary-strong" aria-hidden="true" />
        Waktu subtes habis. Menyelesaikan subtes…
      </div>
    {/if}

    {#if resyncNotice && !resyncError}
      <p role="status" class="mt-4 rounded-xl border border-border bg-background px-4 py-3 text-sm font-medium text-foreground">
        {resyncNotice}
      </p>
    {/if}
    {#if resyncError}
      <div class="mt-4 space-y-3">
        <ErrorBanner title="Gagal menyinkronkan status" message={resyncError} />
        <button
          type="button"
          class={NAV_BUTTON}
          disabled={resyncing}
          onclick={() => void resyncAttempt(resyncNotice)}
        >
          {resyncing ? 'Menyinkronkan…' : 'Coba sinkronkan lagi'}
        </button>
      </div>
    {/if}

    {#if failedCount > 0 && !paused}
      <div
        class="mt-4 flex flex-wrap items-center justify-between gap-3 rounded-xl border border-destructive/30 bg-destructive/5 px-4 py-3 text-sm text-destructive"
        role="alert"
      >
        <p class="flex items-start gap-2 font-medium">
          <CircleAlert size={18} class="mt-0.5 shrink-0" aria-hidden="true" />
          {failedCount} jawaban gagal tersimpan.
        </p>
        <button
          type="button"
          class="inline-flex min-h-11 items-center gap-1.5 rounded-full border border-input bg-card px-4 py-2 text-xs font-semibold text-foreground transition-colors duration-200 hover:bg-surface focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
          onclick={() => queue.retryAll()}
        >
          <RotateCcw size={14} aria-hidden="true" />
          Coba simpan lagi
        </button>
      </div>
    {/if}
  </section>

  {#if subtestMode && paused}
    <section class={`${CARD} sm:p-6`} aria-labelledby="paused-heading">
      {#if nextSubtest}
        <p class="text-label text-muted-foreground">Jeda antar-subtes</p>
        <h2
          id="paused-heading"
          class="mt-1 break-words text-2xl font-bold tracking-tight text-foreground sm:text-3xl"
        >
          Subtes berikutnya: {nextSubtest.subtest}
        </h2>
        <p class="mt-3 text-sm leading-relaxed text-muted-foreground">
          Durasi <strong class="text-foreground">{nextSubtest.duration_minutes} menit</strong> ·
          {nextSubtest.question_count} soal. Timer subtes berikutnya baru mulai di server setelah
          kamu menekan tombol mulai. Subtes yang sudah selesai atau habis tidak dapat dibuka kembali.
        </p>
        {#if pausedError}
          <ErrorBanner class="mt-4" title="Gagal memulai subtes" message={pausedError} />
        {/if}
        <div class="mt-5 flex flex-wrap gap-3">
          <button
            type="button"
            class={PRIMARY_BUTTON}
            disabled={pausedBusy || resyncing}
            onclick={() => void handleStartNext()}
          >
            {#if pausedBusy}
              <LoaderCircle size={16} class="animate-spin" aria-hidden="true" />
              Memulai subtes…
            {:else}
              <Play size={16} aria-hidden="true" />
              Mulai subtes berikutnya
            {/if}
          </button>
          <button
            type="button"
            class={NAV_BUTTON}
            disabled={pausedBusy || resyncing}
            onclick={() => void resyncAttempt()}
          >
            Muat ulang status
          </button>
        </div>
      {:else}
        <p class="text-label text-muted-foreground">Jeda antar-subtes</p>
        <h2 id="paused-heading" class="mt-1 text-2xl font-bold tracking-tight text-foreground">
          Tidak ada subtes pending
        </h2>
        <p class="mt-3 text-sm leading-relaxed text-muted-foreground">
          Semua subtes sudah selesai atau waktu habis, tetapi status attempt belum final. Muat ulang
          status dari server untuk melanjutkan ke halaman hasil.
        </p>
        {#if pausedError}
          <ErrorBanner class="mt-4" title="Gagal memuat status" message={pausedError} />
        {/if}
        <button
          type="button"
          class={`${PRIMARY_BUTTON} mt-5`}
          disabled={pausedBusy || resyncing}
          onclick={() => void resyncAttempt()}
        >
          {#if resyncing}
            <LoaderCircle size={16} class="animate-spin" aria-hidden="true" />
            Menyinkronkan…
          {:else}
            <RotateCcw size={16} aria-hidden="true" />
            Muat ulang status
          {/if}
        </button>
      {/if}
    </section>
  {:else}
    <div class="lg:hidden">
      <button
        type="button"
        class="flex min-h-11 w-full items-center justify-between gap-2 rounded-xl border border-input bg-card px-4 py-2.5 text-sm font-semibold text-foreground transition-colors duration-200 hover:bg-surface focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
        aria-expanded={navOpen}
        aria-controls="question-nav-mobile"
        onclick={() => (navOpen = !navOpen)}
      >
        <span class="inline-flex items-center gap-2">
          <ListChecks size={18} class="text-secondary-strong" aria-hidden="true" />
          Navigasi soal
        </span>
        <span class="text-xs font-medium text-muted-foreground">
          {answeredCount}/{questions.length} terjawab
        </span>
      </button>
      <section
        id="question-nav-mobile"
        class={`${CARD} mt-3`}
        hidden={!navOpen}
        aria-label="Navigasi nomor soal"
      >
        <QuestionNavigator
          items={navigatorItems}
          {currentIndex}
          onSelect={selectQuestion}
          disabled={submitting || frozen}
        />
      </section>
    </div>

    <div class="grid items-start gap-5 lg:grid-cols-[minmax(0,1fr)_20rem] xl:grid-cols-[minmax(0,1fr)_22rem]">
      <section class={`${CARD} min-w-0 sm:p-6`} aria-labelledby="question-heading">
        {#if currentQuestion}
          <div class="flex flex-wrap items-start justify-between gap-3 border-b border-border pb-4">
            <div class="min-w-0">
              <p class="text-label text-muted-foreground">
                {#if subtestMode && activeSubtest}
                  Subtes {activeSubtestPosition + 1} dari {subtests.length} · Soal {currentIndex + 1} dari {questions.length}
                {:else}
                  Soal {currentIndex + 1} dari {questions.length}
                {/if}
              </p>
              <h2
                id="question-heading"
                class="mt-1 text-xl font-bold tracking-tight text-foreground"
              >
                Soal {currentIndex + 1}
              </h2>
              <div class="mt-2 flex flex-wrap items-center gap-2">
                <span
                  class="rounded-full border border-border bg-background px-3 py-1 text-xs font-semibold text-muted-foreground"
                >
                  {currentQuestion.subtest}
                </span>
                <span
                  class="rounded-full border border-border bg-background px-3 py-1 text-xs font-semibold text-muted-foreground"
                >
                  {tryoutQuestionTypeLabel(currentQuestion.type)}
                </span>
              </div>
            </div>
            <button
              type="button"
              aria-pressed={currentDoubtful}
              onclick={toggleDoubtful}
              disabled={frozen || submitting}
              class={`inline-flex min-h-11 shrink-0 items-center gap-2 rounded-full border px-4 py-2 text-xs font-semibold transition-colors duration-200 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring disabled:cursor-not-allowed disabled:opacity-60 ${
                currentDoubtful
                  ? 'border-accent-foreground/40 bg-accent text-accent-foreground'
                  : 'border-input bg-card text-foreground hover:bg-surface'
              }`}
            >
              <Flag size={14} aria-hidden="true" />
              {currentDoubtful ? 'Batalkan ragu-ragu' : 'Tandai ragu-ragu'}
            </button>
          </div>

          <div class="mt-5">
            <QuestionRenderer
              question={currentQuestion}
              answer={currentAnswer}
              questionNumber={currentIndex + 1}
              disabled={frozen || submitting}
              onAnswer={handleAnswer}
            />
          </div>

          <div class="mt-6 flex flex-col gap-4 border-t border-border pt-4 sm:flex-row sm:items-center sm:justify-between">
            <AutosaveIndicator
              state={currentSaveState}
              onRetry={() => {
                if (currentQuestion) queue.retry(currentQuestion.id);
              }}
            />
            <div class="flex items-center gap-2">
              <button
                type="button"
                class={NAV_BUTTON}
                disabled={currentIndex === 0 || submitting || frozen}
                onclick={() => selectQuestion(currentIndex - 1)}
              >
                <ChevronLeft size={16} aria-hidden="true" />
                Sebelumnya
              </button>
              <button
                type="button"
                class={NAV_BUTTON}
                disabled={currentIndex >= questions.length - 1 || submitting || frozen}
                onclick={() => selectQuestion(currentIndex + 1)}
              >
                Selanjutnya
                <ChevronRight size={16} aria-hidden="true" />
              </button>
            </div>
          </div>
        {:else if subtestMode && activeSubtest}
          <div class="text-center">
            <h2 id="question-heading" class="text-xl font-bold tracking-tight text-foreground">
              Subtes ini tidak memiliki soal
            </h2>
            <p class="mt-2 text-sm leading-relaxed text-muted-foreground">
              Tidak ada soal aktif yang bisa ditampilkan untuk subtes {activeSubtest.subtest}.
              Selesaikan subtes untuk melanjutkan.
            </p>
            {#if submitError}
              <ErrorBanner class="mt-4 text-left" title="Gagal menyelesaikan subtes" message={submitError} />
            {/if}
            <Button class="mt-4" loading={submitting} onclick={() => void finishActiveSubtest('manual')}>
              <Flag size={16} aria-hidden="true" />
              Selesaikan subtes
            </Button>
          </div>
        {:else}
          <div class="text-center">
            <h2 id="question-heading" class="text-xl font-bold tracking-tight text-foreground">
              Soal tidak tersedia
            </h2>
            <p class="mt-2 text-sm leading-relaxed text-muted-foreground">
              Attempt ini tidak memiliki daftar soal yang bisa ditampilkan.
            </p>
            <a
              href={tryoutDetailHref(slug)}
              class="mt-4 inline-flex min-h-11 items-center justify-center gap-2 rounded-full bg-primary px-5 py-2.5 text-sm font-medium text-primary-foreground transition-colors duration-200 hover:bg-primary-hover focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
            >
              <ArrowLeft size={16} aria-hidden="true" />
              Kembali ke detail tryout
            </a>
          </div>
        {/if}
      </section>

      <aside class="min-w-0 space-y-5">
        <section class={`${CARD} hidden lg:block`} aria-labelledby="nav-heading">
          <p class="text-label text-muted-foreground">Navigasi</p>
          <h2 id="nav-heading" class="mt-1 text-lg font-bold tracking-tight text-foreground">
            Nomor soal
          </h2>
          {#if subtestMode && activeSubtest}
            <p class="mt-1 text-xs text-muted-foreground">Hanya soal pada subtes aktif yang dapat dibuka.</p>
          {/if}
          <div class="mt-4">
            <QuestionNavigator
              items={navigatorItems}
              {currentIndex}
              onSelect={selectQuestion}
              disabled={submitting || frozen}
            />
          </div>
        </section>

        {#if subtestMode}
          <section class={CARD} aria-labelledby="subtest-action-heading">
            <p class="text-label text-muted-foreground">Subtes aktif</p>
            <h2 id="subtest-action-heading" class="mt-1 break-words text-lg font-bold tracking-tight text-foreground">
              {activeSubtest?.subtest ?? 'Subtes'}
            </h2>
            <dl class="mt-4 space-y-2 text-sm">
              <div class="flex justify-between gap-3">
                <dt class="text-muted-foreground">Terjawab</dt>
                <dd class="font-semibold text-foreground">{answeredCount} soal</dd>
              </div>
              <div class="flex justify-between gap-3">
                <dt class="text-muted-foreground">Belum dijawab</dt>
                <dd class="font-semibold text-foreground">{unansweredCount} soal</dd>
              </div>
              {#if activeSubtest}
                <div class="flex justify-between gap-3">
                  <dt class="text-muted-foreground">Durasi subtes</dt>
                  <dd class="font-semibold text-foreground">{activeSubtest.duration_minutes} menit</dd>
                </div>
              {/if}
              <div class="flex justify-between gap-3">
                <dt class="text-muted-foreground">Status simpan</dt>
                <dd class="text-right font-semibold text-foreground">
                  {unsavedFlag ? 'Ada yang belum tersimpan' : 'Semua tersimpan'}
                </dd>
              </div>
            </dl>

            {#if activeSubtest && expiresAtMs === null}
              <div
                class="mt-4 rounded-xl border border-amber-500/30 bg-amber-500/5 px-3 py-2.5 text-xs leading-relaxed text-amber-800"
                role="status"
              >
                <p>
                  Timer subtes belum tersedia dari server. Kamu tetap dapat menyelesaikan subtes;
                  sinkronkan ulang untuk memuat timer.
                </p>
                {#if !resyncing && !submitting}
                  <button
                    type="button"
                    class="mt-2 inline-flex min-h-9 items-center gap-1.5 font-semibold underline underline-offset-4"
                    onclick={() => void resyncAttempt('Timer subtes disinkronkan ulang dari server.')}
                  >
                    <RotateCcw size={13} aria-hidden="true" />
                    Sinkronkan ulang timer
                  </button>
                {/if}
              </div>
            {/if}

            {#if submitError && !confirmOpen}
              <ErrorBanner class="mt-4" title="Gagal menyelesaikan subtes" message={submitError} />
            {/if}

            {#if resyncing}
              <Button class="mt-4 w-full" loading disabled>Menyinkronkan status…</Button>
            {:else if resyncError}
              <Button class="mt-4 w-full" onclick={() => void resyncAttempt(resyncNotice)}>
                <RotateCcw size={16} aria-hidden="true" />
                Muat ulang status
              </Button>
            {:else if submitting}
              <Button class="mt-4 w-full" loading disabled>Menyelesaikan subtes…</Button>
            {:else if frozen}
              <Button class="mt-4 w-full" onclick={() => void finishActiveSubtest(expiresAtMs !== null && remaining <= 0 ? 'timeout' : 'manual')}>
                <Flag size={16} aria-hidden="true" />
                Coba selesaikan subtes
              </Button>
            {:else}
              <Button class="mt-4 w-full" onclick={openFinishConfirm}>
                <Flag size={16} aria-hidden="true" />
                Selesai subtes
              </Button>
            {/if}

            <p class="mt-3 text-xs leading-relaxed text-muted-foreground">
              Timer subtes berjalan di server. Setelah subtes selesai, jawaban terkunci dan subtes
              berikutnya baru dimulai saat kamu menekan tombol mulai.
            </p>
          </section>
        {:else}
          <section class={CARD} aria-labelledby="submit-heading">
            <p class="text-label text-muted-foreground">Pengumpulan</p>
            <h2 id="submit-heading" class="mt-1 text-lg font-bold tracking-tight text-foreground">
              Ringkasan pengerjaan
            </h2>
            <dl class="mt-4 space-y-2 text-sm">
              <div class="flex justify-between gap-3">
                <dt class="text-muted-foreground">Terjawab</dt>
                <dd class="font-semibold text-foreground">{answeredCount} soal</dd>
              </div>
              <div class="flex justify-between gap-3">
                <dt class="text-muted-foreground">Belum dijawab</dt>
                <dd class="font-semibold text-foreground">{unansweredCount} soal</dd>
              </div>
              <div class="flex justify-between gap-3">
                <dt class="text-muted-foreground">Status simpan</dt>
                <dd class="text-right font-semibold text-foreground">
                  {unsavedFlag ? 'Ada yang belum tersimpan' : 'Semua tersimpan'}
                </dd>
              </div>
            </dl>

            {#if submitError && !confirmOpen}
              <ErrorBanner class="mt-4" title="Gagal mengumpulkan" message={submitError} />
            {/if}

            {#if submitting}
              <Button class="mt-4 w-full" loading disabled>Mengirim jawaban…</Button>
            {:else if frozen}
              <Button class="mt-4 w-full" onclick={() => void performSubmit()}>
                <Send size={16} aria-hidden="true" />
                Coba kirim lagi
              </Button>
            {:else}
              <Button class="mt-4 w-full" onclick={openConfirm}>
                <Send size={16} aria-hidden="true" />
                Kumpulkan jawaban
              </Button>
            {/if}

            <p class="mt-3 text-xs leading-relaxed text-muted-foreground">
              {frozen && !submitting
                ? 'Jawaban terkunci. Coba kirim lagi untuk menyelesaikan attempt.'
                : 'Timer tetap berjalan di server walau kamu menutup halaman ini.'}
            </p>
          </section>
        {/if}
      </aside>
    </div>
  {/if}
</div>

{#if subtestMode}
  <SubtestFinishDialog
    open={confirmOpen}
    subtestName={activeSubtest?.subtest ?? ''}
    total={questions.length}
    unanswered={unansweredCount}
    hasUnsaved={unsavedFlag}
    lastSubtest={isLastSubtest}
    nextSubtestName={nextSubtest?.subtest ?? null}
    nextSubtestDuration={nextSubtest?.duration_minutes ?? null}
    submitting={submitting}
    error={submitError}
    onConfirm={() => void finishActiveSubtest('manual')}
    onCancel={cancelConfirm}
  />
{:else}
  <SubmitConfirmDialog
    open={confirmOpen}
    total={questions.length}
    unanswered={unansweredCount}
    hasUnsaved={unsavedFlag}
    {submitting}
    error={submitError}
    onConfirm={() => void performSubmit()}
    onCancel={cancelConfirm}
  />
{/if}
