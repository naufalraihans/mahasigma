/** Exact admin assessment schemas; deliberately separate from public catalog types. */
export type AssessmentTryoutStatus = 'draft' | 'published';
export type AssessmentPackageStatus = 'draft' | 'active' | 'archived';
export type AssessmentQuestionType = 'single_choice' | 'multi_choice' | 'true_false' | 'short_text';
export type AssessmentQuestionStatus = 'draft' | 'ready';
export type AssessmentListParams = { page?: number; per_page?: number };
export type AssessmentTryoutListParams = AssessmentListParams & { status?: AssessmentTryoutStatus };
export type AssessmentPackageListParams = AssessmentListParams & { status?: AssessmentPackageStatus };
export type AssessmentQuestionListParams = AssessmentListParams & {
  subtest?: string;
  type?: AssessmentQuestionType;
  status?: AssessmentQuestionStatus;
  q?: string;
};
export interface AssessmentQuestionMetadata {
  id: number;
  subtest: string;
  type: AssessmentQuestionType;
}
export interface AssessmentQuestionListItem extends AssessmentQuestionMetadata {
  tryout_id: number;
  order_index: number;
  status: AssessmentQuestionStatus;
  created_at: string;
}
export interface AssessmentTryoutQuestion extends AssessmentQuestionMetadata {
  order_index: number;
  status: AssessmentQuestionStatus;
}
export interface AssessmentTryoutInput {
  slug: string;
  title: string;
  description?: string | null;
  is_free: boolean;
  status: AssessmentTryoutStatus;
}
export type AssessmentTryoutUpdate = Partial<AssessmentTryoutInput>;
export interface AssessmentTryout extends AssessmentTryoutInput {
  id: number;
  description: string | null;
  /** Total durasi (menit) turunan dari jumlah durasi subtes; 0 bila draft belum memiliki subtes. */
  duration_minutes: number;
  question_count?: number;
  created_at: string;
  updated_at: string;
}
/** Respons 200 PUT /v1/admin/tryouts/{id}/subtests (OpenAPI `TryoutAdminDetail`). */
export interface AssessmentTryoutDetail extends AssessmentTryout {
  questions: AssessmentTryoutQuestion[];
  subtests: AssessmentTryoutSubtest[];
}
export interface AssessmentTryoutSubtest {
  id: number;
  name: string;
  duration_minutes: number;
  order_index: number;
  question_count: number;
}
export interface AssessmentTryoutSubtestInput {
  name: string;
  duration_minutes: number;
}
export interface AssessmentPackageInput {
  slug: string;
  name: string;
  description?: string | null;
  price: number;
  original_price?: number | null;
  duration_days: number;
  cover_image_url?: string | null;
  status: AssessmentPackageStatus;
}
export type AssessmentPackageUpdate = Partial<AssessmentPackageInput>;
export interface AssessmentPackage extends AssessmentPackageInput {
  id: number;
  description: string | null;
  original_price: number | null;
  cover_image_url: string | null;
  created_at: string;
  updated_at: string;
}
export interface AssessmentPackageTryout { id: number; slug: string; title: string; is_free: boolean }
export interface AssessmentPackageDetail extends AssessmentPackage { tryouts: AssessmentPackageTryout[] }
export interface AssessmentUpload { url: string; filename: string; size: number; mime: string }
