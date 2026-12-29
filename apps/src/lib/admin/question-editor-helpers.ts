import type { AdminQuestionOptionInput } from '#lib/api/types/admin.ts';

export type QuestionEditorOptionDraft = Pick<
  AdminQuestionOptionInput,
  'label' | 'content' | 'is_correct'
>;

/**
 * Payload opsi untuk POST/PATCH /v1/admin/questions.
 * Backend hanya menerima tepat empat field (`label`, `content`, `is_correct`, `order_index`)
 * dan menolak objek opsi dengan field tambahan seperti `id` dari GET detail atau `key` internal UI.
 * Karena itu field dipilih eksplisit dan urutan opsi selalu dinomori ulang dari urutan editor.
 */
export function questionEditorOptionPayload(
  options: readonly QuestionEditorOptionDraft[]
): AdminQuestionOptionInput[] {
  return options.map((option, order_index) => ({
    label: option.label.trim(),
    content: option.content,
    is_correct: option.is_correct,
    order_index
  }));
}
