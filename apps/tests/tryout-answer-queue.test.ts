import { describe, expect, test } from 'bun:test';
import { ApiError } from '#lib/api/errors.ts';
import type { AnswerSaved, QuestionType } from '#lib/api/types.ts';
import {
  AUTOSAVE_DEBOUNCE_MS,
  AUTOSAVE_MAX_IN_FLIGHT,
  createAutosaveQueue,
  type AutosaveSaveFn,
  type AutosaveState
} from '#lib/user/answer-queue.ts';
import {
  answersEqual,
  canSendBlankAnswer,
  countUnanswered,
  isAnswered,
  isBlankAnswer,
  normalizeAnswer,
  toAnswerPayload
} from '#lib/user/answers.ts';

const sleep = (ms: number) => new Promise<void>((resolve) => setTimeout(resolve, ms));

function saved(questionId: number, overrides: Partial<AnswerSaved> = {}): AnswerSaved {
  return {
    question_id: questionId,
    answered_at: '2026-12-21T10:00:01+07:00',
    updated_at: '2026-12-21T10:00:01+07:00',
    server_time: '2026-12-21T10:00:01+07:00',
    expires_at: '2026-12-21T11:30:00+07:00',
    status: 'in_progress',
    current_subtest: null,
    subtest_expires_at: null,
    ...overrides
  };
}

type Deferred<T> = {
  promise: Promise<T>;
  resolve: (value: T) => void;
  reject: (error: unknown) => void;
};

function deferred<T>(): Deferred<T> {
  let resolve!: (value: T) => void;
  let reject!: (error: unknown) => void;
  const promise = new Promise<T>((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
}

describe('normalisasi & helper jawaban sesuai OpenAPI', () => {
  test('toAnswerPayload per tipe soal', () => {
    expect(toAnswerPayload('single_choice', ['B', 'C'])).toEqual(['B']);
    expect(toAnswerPayload('single_choice', [])).toEqual([]);
    expect(toAnswerPayload('multi_choice', ['C', 'A', 'C'])).toEqual(['A', 'C']);
    expect(toAnswerPayload('multi_choice', [])).toEqual([]);
    expect(toAnswerPayload('true_false', ['true'])).toEqual(['true']);
    expect(toAnswerPayload('true_false', ['false'])).toEqual(['false']);
    expect(toAnswerPayload('true_false', ['maybe'])).toEqual([]);
    expect(toAnswerPayload('short_text', ['  jakarta  '])).toEqual(['jakarta']);
    expect(toAnswerPayload('short_text', ['x'.repeat(250)])).toEqual(['x'.repeat(200)]);
    expect(toAnswerPayload('short_text', [])).toEqual(['']);
  });

  test('normalisasi idempotent dan equality tidak bergantung urutan multi_choice', () => {
    const normalized = normalizeAnswer('multi_choice', ['B', 'A', 'B']);
    expect(normalized).toEqual(['A', 'B']);
    expect(normalizeAnswer('multi_choice', normalized)).toEqual(['A', 'B']);
    expect(answersEqual('multi_choice', ['B', 'A'], ['A', 'B'])).toBe(true);
    expect(answersEqual('multi_choice', ['A'], ['A', 'B'])).toBe(false);
    expect(answersEqual('short_text', [' jakarta '], ['jakarta'])).toBe(true);
    expect(answersEqual('single_choice', ['A'], ['B'])).toBe(false);
  });

  test('isBlank/isAnswered/canSendBlank/countUnanswered', () => {
    expect(isBlankAnswer('single_choice', [])).toBe(true);
    expect(isBlankAnswer('single_choice', ['A'])).toBe(false);
    expect(isBlankAnswer('multi_choice', [])).toBe(true);
    expect(isBlankAnswer('multi_choice', ['A'])).toBe(false);
    expect(isBlankAnswer('true_false', [])).toBe(true);
    expect(isBlankAnswer('true_false', ['false'])).toBe(false);
    expect(isBlankAnswer('short_text', ['   '])).toBe(true);
    expect(isBlankAnswer('short_text', ['jakarta'])).toBe(false);
    expect(isAnswered('short_text', ['x'])).toBe(true);
    expect(canSendBlankAnswer('multi_choice')).toBe(true);
    expect(canSendBlankAnswer('short_text')).toBe(true);
    expect(canSendBlankAnswer('single_choice')).toBe(false);
    expect(canSendBlankAnswer('true_false')).toBe(false);

    const questions: { id: number; type: QuestionType }[] = [
      { id: 1, type: 'single_choice' },
      { id: 2, type: 'multi_choice' },
      { id: 3, type: 'short_text' },
      { id: 4, type: 'true_false' }
    ];
    expect(countUnanswered(questions, {})).toBe(4);
    expect(countUnanswered(questions, { 1: ['A'], 2: ['B', 'C'], 3: ['halo'], 4: ['true'] })).toBe(0);
    expect(countUnanswered(questions, { 1: ['A'], 2: [], 3: ['  '], 4: ['false'] })).toBe(2);
  });
});

describe('antrean autosave: debounce, coalesce, dan skip', () => {
  test('konstanta debounce 700ms dan maksimal 2 in-flight', () => {
    expect(AUTOSAVE_DEBOUNCE_MS).toBe(700);
    expect(AUTOSAVE_MAX_IN_FLIGHT).toBe(2);
  });

  test('tiga perubahan dalam debounce hanya mengirim nilai terakhir', async () => {
    const calls: { qid: number; answer: string[] }[] = [];
    const states: AutosaveState[] = [];
    const queue = createAutosaveQueue({
      debounceMs: 15,
      save: async (qid, answer) => {
        calls.push({ qid, answer });
        return saved(qid);
      },
      onState: (_qid, state) => states.push(state)
    });
    queue.seed(1, 'single_choice', null);
    queue.setAnswer(1, ['A']);
    queue.setAnswer(1, ['B']);
    queue.setAnswer(1, ['C']);
    expect(queue.hasUnsaved()).toBe(true);
    expect(states.at(-1)?.status).toBe('pending');
    await sleep(45);
    expect(calls).toEqual([{ qid: 1, answer: ['C'] }]);
    expect(queue.getState(1).status).toBe('saved');
    expect(queue.hasUnsaved()).toBe(false);
  });

  test('payload identik dengan server tidak dikirim ulang', async () => {
    const calls: string[][] = [];
    const queue = createAutosaveQueue({
      debounceMs: 10,
      save: async (qid, answer) => {
        calls.push(answer);
        return saved(qid);
      }
    });
    queue.seed(1, 'single_choice', ['A']);
    queue.setAnswer(1, ['A']);
    await sleep(35);
    expect(calls).toEqual([]);
    expect(queue.getState(1).status).toBe('saved');

    queue.seed(2, 'multi_choice', ['C', 'A']);
    queue.setAnswer(2, ['A', 'C']);
    await sleep(35);
    expect(calls).toEqual([]);
  });

  test('berubah lalu kembali ke nilai tersimpan sebelum debounce membatalkan request', async () => {
    const calls: string[][] = [];
    const queue = createAutosaveQueue({
      debounceMs: 15,
      save: async (qid, answer) => {
        calls.push(answer);
        return saved(qid);
      }
    });
    queue.seed(1, 'single_choice', ['A']);
    queue.setAnswer(1, ['B']);
    expect(queue.hasUnsaved()).toBe(true);
    queue.setAnswer(1, ['A']);
    expect(queue.hasUnsaved()).toBe(false);
    await sleep(45);
    expect(calls).toEqual([]);
    expect(queue.getState(1).status).toBe('saved');
  });

  test('soal belum dijawab tidak di-autosave; multi_choice kosong setelah tersimpan mengirim []', async () => {
    const calls: { qid: number; answer: string[] }[] = [];
    const queue = createAutosaveQueue({
      debounceMs: 10,
      save: async (qid, answer) => {
        calls.push({ qid, answer });
        return saved(qid);
      }
    });
    queue.seed(1, 'multi_choice', null);
    queue.setAnswer(1, ['A']);
    queue.setAnswer(1, []);
    await sleep(35);
    expect(calls).toEqual([]);
    expect(queue.getState(1).status).toBe('idle');
    expect(queue.hasUnsaved()).toBe(false);

    queue.seed(2, 'multi_choice', ['A']);
    queue.setAnswer(2, []);
    await sleep(35);
    expect(calls).toEqual([{ qid: 2, answer: [] }]);
    expect(queue.getState(2).status).toBe('saved');
  });

  test('short_text di-trim, dipotong 200, blank awal tidak dikirim, dan mengosongkan mengirim [""]', async () => {
    const calls: { qid: number; answer: string[] }[] = [];
    const queue = createAutosaveQueue({
      debounceMs: 10,
      save: async (qid, answer) => {
        calls.push({ qid, answer });
        return saved(qid);
      }
    });
    queue.seed(1, 'short_text', null);
    queue.setAnswer(1, ['   ']);
    await sleep(30);
    expect(calls).toEqual([]);

    queue.setAnswer(1, ['  jakarta  ']);
    await sleep(30);
    expect(calls).toEqual([{ qid: 1, answer: ['jakarta'] }]);

    queue.setAnswer(1, ['x'.repeat(240)]);
    await sleep(30);
    expect(calls[1]?.answer).toEqual(['x'.repeat(200)]);
    expect(queue.getState(1).status).toBe('saved');

    queue.setAnswer(1, ['   ']);
    await sleep(30);
    expect(calls[2]).toEqual({ qid: 1, answer: [''] });
    expect(queue.getState(1).status).toBe('saved');
  });
});

describe('antrean autosave: serial per soal dan batas in-flight', () => {
  test('maksimal 2 request in-flight lintas soal, sisanya menunggu', async () => {
    const calls: { qid: number; answer: string[]; d: Deferred<AnswerSaved> }[] = [];
    const save: AutosaveSaveFn = (qid, answer) => {
      const d = deferred<AnswerSaved>();
      calls.push({ qid, answer, d });
      return d.promise;
    };
    const queue = createAutosaveQueue({ debounceMs: 10, maxInFlight: 2, save });
    queue.seed(1, 'single_choice', null);
    queue.seed(2, 'single_choice', null);
    queue.seed(3, 'single_choice', null);
    queue.setAnswer(1, ['A']);
    queue.setAnswer(2, ['A']);
    queue.setAnswer(3, ['A']);
    await sleep(35);
    expect(calls.length).toBe(2);
    expect(queue.getState(1).status).toBe('saving');
    expect(queue.getState(2).status).toBe('saving');
    expect(queue.getState(3).status).toBe('pending');

    calls[0]!.d.resolve(saved(1));
    await sleep(10);
    expect(calls.length).toBe(3);
    expect(calls[2]!.qid).toBe(3);

    calls[1]!.d.resolve(saved(2));
    calls[2]!.d.resolve(saved(3));
    await sleep(10);
    expect(queue.getState(1).status).toBe('saved');
    expect(queue.getState(2).status).toBe('saved');
    expect(queue.getState(3).status).toBe('saved');
    expect(queue.hasUnsaved()).toBe(false);
  });

  test('perubahan saat request soal yang sama in-flight disimpan berurutan tanpa balapan', async () => {
    const calls: { qid: number; answer: string[]; d: Deferred<AnswerSaved> }[] = [];
    const queue = createAutosaveQueue({
      debounceMs: 10,
      save: (qid, answer) => {
        const d = deferred<AnswerSaved>();
        calls.push({ qid, answer, d });
        return d.promise;
      }
    });
    queue.seed(1, 'single_choice', null);
    queue.setAnswer(1, ['A']);
    await sleep(30);
    expect(calls.length).toBe(1);
    expect(calls[0]!.answer).toEqual(['A']);
    expect(queue.hasUnsaved()).toBe(true);

    queue.setAnswer(1, ['B']);
    await sleep(25);
    expect(calls.length).toBe(1); // masih menunggu request pertama selesai

    calls[0]!.d.resolve(saved(1));
    await sleep(10);
    expect(calls.length).toBe(2);
    expect(calls[1]!.answer).toEqual(['B']);
    calls[1]!.d.resolve(saved(1));
    await sleep(10);
    expect(queue.getState(1).status).toBe('saved');
    expect(queue.hasUnsaved()).toBe(false);
  });

  test('berubah ke nilai yang sedang in-flight tidak mengirim request kedua', async () => {
    const calls: string[][] = [];
    const d = deferred<AnswerSaved>();
    const queue = createAutosaveQueue({
      debounceMs: 10,
      save: (_qid, answer) => {
        calls.push(answer);
        return d.promise;
      }
    });
    queue.seed(1, 'single_choice', null);
    queue.setAnswer(1, ['A']);
    await sleep(30);
    expect(calls).toEqual([['A']]);

    queue.setAnswer(1, ['B']);
    queue.setAnswer(1, ['A']);
    d.resolve(saved(1));
    await sleep(20);
    expect(calls).toEqual([['A']]);
    expect(queue.getState(1).status).toBe('saved');
  });
});

describe('antrean autosave: gagal, retry, konflik 409, submit flush', () => {
  test('gagal jaringan menyimpan nilai terbaru dan retryAll mengirim ulang', async () => {
    const calls: string[][] = [];
    const d1 = deferred<AnswerSaved>();
    let attempt = 0;
    const queue = createAutosaveQueue({
      debounceMs: 10,
      save: (_qid, answer) => {
        calls.push(answer);
        attempt += 1;
        if (attempt === 1) return d1.promise;
        return Promise.resolve(saved(1));
      }
    });
    queue.seed(1, 'single_choice', null);
    queue.setAnswer(1, ['A']);
    await sleep(30);
    expect(calls.length).toBe(1);

    queue.setAnswer(1, ['B']);
    await sleep(25);
    d1.reject(new ApiError(0, 'NETWORK_ERROR'));
    await sleep(10);
    expect(queue.getState(1).status).toBe('error');
    expect(queue.getState(1).retryable).toBe(true);
    expect(queue.hasUnsaved()).toBe(true);
    expect(queue.hasErrors()).toBe(true);
    expect(calls.length).toBe(1); // tidak retry otomatis

    queue.retryAll();
    await sleep(10);
    expect(calls).toEqual([['A'], ['B']]);
    expect(queue.getState(1).status).toBe('saved');
    expect(queue.hasUnsaved()).toBe(false);
  });

  test('422 tidak retry otomatis dan retryAll mengabaikannya; mengubah jawaban memulai simpan baru', async () => {
    const calls: string[][] = [];
    const queue = createAutosaveQueue({
      debounceMs: 10,
      save: (_qid, answer) => {
        calls.push(answer);
        if (calls.length === 1) {
          return Promise.reject(new ApiError(422, 'VALIDATION_ERROR', 'Bentuk jawaban salah'));
        }
        return Promise.resolve(saved(1));
      }
    });
    queue.seed(1, 'multi_choice', null);
    queue.setAnswer(1, ['A']);
    await sleep(35);
    expect(queue.getState(1)).toEqual({
      status: 'error',
      error: 'Bentuk jawaban salah',
      retryable: false
    });
    queue.retryAll();
    queue.retry(1);
    await sleep(25);
    expect(calls.length).toBe(1);

    queue.setAnswer(1, ['A', 'B']);
    await sleep(35);
    expect(calls.length).toBe(2);
    expect(calls[1]).toEqual(['A', 'B']);
    expect(queue.getState(1).status).toBe('saved');
  });

  test('409 ATTEMPT_EXPIRED memanggil onConflict, membekukan antrean, dan mengabaikan perubahan baru', async () => {
    const conflicts: { code: string; message: string }[] = [];
    let calls = 0;
    const queue = createAutosaveQueue({
      debounceMs: 10,
      save: async () => {
        calls += 1;
        throw new ApiError(409, 'ATTEMPT_EXPIRED', 'Waktu attempt sudah habis');
      },
      onConflict: (code, message) => conflicts.push({ code, message })
    });
    queue.seed(1, 'single_choice', null);
    queue.seed(2, 'single_choice', null);
    queue.setAnswer(1, ['A']);
    queue.setAnswer(2, ['B']);
    await sleep(40);
    expect(conflicts.length).toBeGreaterThanOrEqual(1);
    expect(conflicts[0]).toEqual({ code: 'ATTEMPT_EXPIRED', message: 'Waktu attempt sudah habis' });
    expect(queue.getState(1).status).toBe('error');

    const callsAfterConflict = calls;
    queue.setAnswer(1, ['C']);
    queue.retryAll();
    await sleep(25);
    expect(calls).toBe(callsAfterConflict);
  });

  test('409 ATTEMPT_FINAL juga memicu onConflict dengan kode yang benar', async () => {
    const conflicts: string[] = [];
    const queue = createAutosaveQueue({
      debounceMs: 10,
      save: async () => {
        throw new ApiError(409, 'ATTEMPT_FINAL', 'Attempt sudah selesai');
      },
      onConflict: (code) => conflicts.push(code)
    });
    queue.seed(1, 'single_choice', null);
    queue.setAnswer(1, ['A']);
    await sleep(35);
    expect(conflicts).toEqual(['ATTEMPT_FINAL']);
  });

  test.each([
    ['SUBTEST_EXPIRED', 'SUBTEST_EXPIRED'],
    ['NO_ACTIVE_SUBTEST', 'NO_ACTIVE_SUBTEST'],
    ['ATTEMPT_EXPIRED', 'ATTEMPT_EXPIRED'],
    ['ATTEMPT_FINAL', 'ATTEMPT_FINAL'],
    ['QUESTION_NOT_IN_ACTIVE_SUBTEST', 'QUESTION_NOT_IN_ACTIVE_SUBTEST'],
    ['SUBTEST_NOT_SUPPORTED', 'SUBTEST_NOT_SUPPORTED']
  ] as const)('409 %s pada mode subtest membekukan antrean dan meneruskan kode konflik', async (serverCode, expectedCode) => {
    const conflicts: { code: string; message: string }[] = [];
    let calls = 0;
    const queue = createAutosaveQueue({
      debounceMs: 10,
      save: async () => {
        calls += 1;
        throw new ApiError(409, serverCode, `Pesan ${serverCode}`);
      },
      onConflict: (code, message) => conflicts.push({ code, message })
    });
    queue.seed(1, 'single_choice', null);
    queue.seed(2, 'single_choice', null);
    queue.setAnswer(1, ['A']);
    queue.setAnswer(2, ['B']);
    await sleep(40);
    expect(conflicts).toEqual([{ code: expectedCode, message: `Pesan ${serverCode}` }]);
    expect(queue.getState(1).status).toBe('error');
    const callsAfterConflict = calls;
    queue.setAnswer(1, ['C']);
    queue.retryAll();
    await sleep(25);
    expect(calls).toBe(callsAfterConflict);
    expect(queue.hasUnsaved()).toBe(false);
  });

  test('onSaved menerima AnswerSaved mode subtest dengan expires_at null dan deadline subtest', async () => {
    const received: AnswerSaved[] = [];
    const queue = createAutosaveQueue({
      debounceMs: 5,
      save: async (qid) => saved(qid, {
        expires_at: null,
        current_subtest: 'PU',
        subtest_expires_at: '2026-12-21T10:20:30+07:00'
      }),
      onSaved: (_qid, value) => received.push(value)
    });
    queue.seed(1, 'single_choice', null);
    queue.setAnswer(1, ['A']);
    await sleep(30);
    expect(received).toHaveLength(1);
    expect(received[0]?.expires_at).toBeNull();
    expect(received[0]?.current_subtest).toBe('PU');
    expect(received[0]?.subtest_expires_at).toBe('2026-12-21T10:20:30+07:00');
  });

  test('404 memanggil onNotFound sekali dan tidak retry', async () => {
    const notFound: string[] = [];
    let calls = 0;
    const queue = createAutosaveQueue({
      debounceMs: 10,
      save: async () => {
        calls += 1;
        throw new ApiError(404, 'NOT_FOUND', 'Attempt atau soal tidak ditemukan');
      },
      onNotFound: (message) => notFound.push(message)
    });
    queue.seed(1, 'single_choice', null);
    queue.seed(2, 'single_choice', null);
    queue.setAnswer(1, ['A']);
    queue.setAnswer(2, ['B']);
    await sleep(40);
    expect(notFound).toEqual(['Attempt atau soal tidak ditemukan']);
    expect(queue.getState(1).error).toBe('Attempt atau soal tidak ditemukan');
    const before = calls;
    queue.retryAll();
    await sleep(20);
    expect(calls).toBe(before);
  });

  test('closeForSubmit langsung mengirim simpanan tertunda dan waitForIdle menunggu selesai', async () => {
    const calls: string[][] = [];
    const d = deferred<AnswerSaved>();
    const queue = createAutosaveQueue({
      debounceMs: 5000,
      save: (_qid, answer) => {
        calls.push(answer);
        return d.promise;
      }
    });
    queue.seed(1, 'single_choice', null);
    queue.setAnswer(1, ['A']);
    expect(calls.length).toBe(0);

    queue.closeForSubmit();
    expect(calls).toEqual([['A']]);
    queue.setAnswer(1, ['B']); // diabaikan setelah dikunci untuk submit
    let idle = false;
    const waiting = queue.waitForIdle(200).then((value) => {
      idle = true;
      return value;
    });
    await sleep(15);
    expect(idle).toBe(false);
    d.resolve(saved(1));
    expect(await waiting).toBe(true);
    expect(calls).toEqual([['A']]);
    expect(queue.getState(1).status).toBe('saved');
  });

  test('gagal saat flush: waitForIdle false, hasUnsaved tetap true, retry mengembalikan true', async () => {
    const calls: string[][] = [];
    let attempt = 0;
    const queue = createAutosaveQueue({
      debounceMs: 5000,
      save: async (qid, answer) => {
        calls.push(answer);
        attempt += 1;
        if (attempt === 1) throw new ApiError(0, 'NETWORK_ERROR');
        return saved(qid);
      }
    });
    queue.seed(1, 'single_choice', null);
    queue.setAnswer(1, ['A']);
    queue.closeForSubmit();

    expect(await queue.waitForIdle(100)).toBe(false);
    expect(queue.hasUnsaved()).toBe(true);
    expect(queue.hasErrors()).toBe(true);
    expect(queue.getState(1)).toMatchObject({ status: 'error', retryable: true });
    expect(calls).toEqual([['A']]); // tidak retry otomatis/loop

    queue.retry(1);
    expect(await queue.waitForIdle(100)).toBe(true);
    expect(queue.hasUnsaved()).toBe(false);
    expect(queue.hasErrors()).toBe(false);
    expect(queue.getState(1).status).toBe('saved');
    expect(calls).toEqual([['A'], ['A']]);
  });

  test('flush gagal sebagian tetap mengirim simpanan lain lalu retryAll menyelesaikan semua', async () => {
    const calls: number[] = [];
    let fail = true;
    const queue = createAutosaveQueue({
      debounceMs: 5000,
      maxInFlight: 2,
      save: async (qid) => {
        calls.push(qid);
        if (fail && qid <= 2) throw new ApiError(0, 'NETWORK_ERROR');
        return saved(qid);
      }
    });
    queue.seed(1, 'single_choice', null);
    queue.seed(2, 'single_choice', null);
    queue.seed(3, 'single_choice', null);
    queue.setAnswer(1, ['A']);
    queue.setAnswer(2, ['B']);
    queue.setAnswer(3, ['C']);
    queue.closeForSubmit();

    expect(await queue.waitForIdle(100)).toBe(false);
    expect(calls).toEqual([1, 2, 3]);
    expect(queue.hasUnsaved()).toBe(true);
    expect(queue.hasErrors()).toBe(true);
    expect(queue.getState(3).status).toBe('saved');

    fail = false;
    queue.retryAll();
    expect(await queue.waitForIdle(100)).toBe(true);
    expect(queue.hasUnsaved()).toBe(false);
    expect(queue.hasErrors()).toBe(false);
    expect(calls).toEqual([1, 2, 3, 1, 2]);
  });

  test('resume setelah flush gagal membuka kembali antrean untuk ubahan dan retry pengguna', async () => {
    const calls: string[][] = [];
    let attempt = 0;
    const queue = createAutosaveQueue({
      debounceMs: 5,
      save: async (qid, answer) => {
        calls.push(answer);
        attempt += 1;
        if (attempt === 1) throw new ApiError(0, 'NETWORK_ERROR');
        return saved(qid);
      }
    });
    queue.seed(1, 'single_choice', null);
    queue.setAnswer(1, ['A']);
    queue.closeForSubmit();
    expect(await queue.waitForIdle(100)).toBe(false);

    queue.resume();
    queue.setAnswer(1, ['B']);
    await sleep(35);
    expect(calls).toEqual([['A'], ['B']]);
    expect(queue.getState(1).status).toBe('saved');
    expect(queue.hasUnsaved()).toBe(false);
  });

  test('freeze membatalkan debounce dan membuang simpanan tertunda', async () => {
    let calls = 0;
    const queue = createAutosaveQueue({
      debounceMs: 15,
      save: async (qid) => {
        calls += 1;
        return saved(qid);
      }
    });
    queue.seed(1, 'single_choice', null);
    queue.setAnswer(1, ['A']);
    queue.freeze();
    expect(await queue.waitForIdle(50)).toBe(true);
    await sleep(35);
    expect(calls).toBe(0);
    expect(queue.hasUnsaved()).toBe(false);
  });

  test('waitForIdle mengembalikan false saat request menggantung melewati timeout', async () => {
    const queue = createAutosaveQueue({
      debounceMs: 5,
      save: () => new Promise<AnswerSaved>(() => {}),
      maxInFlight: 1
    });
    queue.seed(1, 'single_choice', null);
    queue.setAnswer(1, ['A']);
    await sleep(25);
    expect(queue.hasInFlight()).toBe(true);
    expect(await queue.waitForIdle(25)).toBe(false);
    queue.destroy();
    queue.setAnswer(1, ['B']);
    expect(queue.hasInFlight()).toBe(true); // request yang sudah terlanjur jalan tidak bisa dibatalkan
  });
});
