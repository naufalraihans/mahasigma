/**
 * Tipe ringkas dari OpenAPI `Package` (GET /v1/shop/packages).
 * Jika nanti `schema.d.ts` di-generate, alias ini bisa diarahkan ke schema.
 */
export interface Package {
  id: number;
  slug: string;
  name: string;
  description: string | null;
  price: number;
  original_price: number | null;
  duration_days: number;
  cover_image_url: string | null;
  tryout_count: number;
}

export type PackageListParams = {
  page?: number;
  per_page?: number;
};

/** Kategori materi (GET /v1/lessons/categories). */
export interface LessonCategory {
  id: number;
  slug: string;
  name: string;
  description: string | null;
  order_index: number;
}

/** Subtes dalam satu kategori (GET /v1/lessons/categories/{category}/subtests). */
export interface LessonSubtest {
  id: number;
  slug: string;
  name: string;
  description: string | null;
  order_index: number;
}

export interface LessonCategoryRef {
  id: number;
  slug: string;
  name: string;
}

export interface LessonSubtestRef {
  id: number;
  slug: string;
  name: string;
}

/** Ringkasan bab (GET /v1/lessons/{category}/{subtest}/chapters). */
export interface LessonChapterSummary {
  id: number;
  slug: string;
  title: string;
  order_index: number;
}

/** Detail bab (GET /v1/lessons/{category}/{subtest}/{chapter}), objek tunggal. */
export interface LessonChapterDetail {
  id: number;
  slug: string;
  title: string;
  content: string;
  order_index: number;
  subtest: LessonSubtestRef;
  category: LessonCategoryRef;
}

/** Gelar program studi (OpenAPI `Degree`). */
export type Degree = 'S1' | 'D3' | 'D4';

/** Program studi pada detail kampus (OpenAPI `Major`). */
export interface Major {
  id: number;
  name: string;
  degree: Degree;
  description: string | null;
  passing_grade: number | null;
}

/** Ringkasan kampus untuk list `/v1/kampus` (OpenAPI `University`). */
export interface University {
  id: number;
  slug: string;
  name: string;
  short_name: string | null;
  city: string | null;
  province: string | null;
  logo_url: string | null;
  website_url: string | null;
  description: string | null;
}

/** Detail kampus + prodi (GET /v1/kampus/{slug}, OpenAPI `UniversityDetail`). */
export interface UniversityDetail extends University {
  majors: Major[];
}

export type UniversityListParams = {
  q?: string;
  province?: string;
  page?: number;
  per_page?: number;
};

/** Ringkasan artikel blog (GET /v1/blog, OpenAPI `BlogPostSummary`). */
export interface BlogPostSummary {
  id: number;
  slug: string;
  title: string;
  excerpt: string | null;
  cover_image_url: string | null;
  published_at: string | null;
}

/** Detail artikel blog (GET /v1/blog/{slug}, OpenAPI `BlogPostDetail`). */
export interface BlogPostDetail {
  id: number;
  slug: string;
  title: string;
  excerpt: string | null;
  content: string;
  cover_image_url: string | null;
  author_name: string;
  published_at: string | null;
}

export type BlogPostListParams = {
  q?: string;
  page?: number;
  per_page?: number;
};

/**
 * Review/testimoni (OpenAPI `Review`); list `/v1/reviews` dan detail `/v1/reviews/{id}`
 * memakai bentuk yang sama dan tidak memuat `user_id`.
 */
export interface Review {
  id: number;
  author_name: string;
  author_school: string | null;
  rating: number;
  content: string;
  created_at: string;
}

export type ReviewSummary = Review;
export type ReviewDetail = Review;

export type ReviewListParams = {
  page?: number;
  per_page?: number;
};

/** Ref tryout published di dalam paket (OpenAPI `PackageTryoutRef`). */
export interface PackageTryoutRef {
  id: number;
  slug: string;
  title: string;
  is_free: boolean;
}

/** Detail paket + tryout published (GET /v1/shop/packages/{slug}, OpenAPI `PackageDetail`). */
export interface PackageDetail extends Package {
  tryouts: PackageTryoutRef[];
}

export type OrderStatus = 'pending' | 'paid' | 'expired' | 'failed' | 'canceled';

export interface OrderPackageRef {
  id: number;
  slug: string;
  name: string;
}

/** Order dari POST /v1/user/orders (OpenAPI `Order`). */
export interface Order {
  id: number;
  order_code: string;
  status: OrderStatus;
  amount: number;
  package: OrderPackageRef;
  payment_token: string | null;
  payment_url: string | null;
  created_at: string;
  payment_expires_at: string | null;
  paid_at: string | null;
}

export type UserRole = 'user' | 'admin';

/** User yang sedang login (GET /v1/auth/me, OpenAPI `User`). */
export interface User {
  id: number;
  email: string;
  name: string;
  role: UserRole;
  is_active: boolean;
  email_verified_at: string | null;
  created_at: string;
  updated_at: string;
}

/** Body POST /v1/auth/register (OpenAPI `RegisterRequest`). */
export interface RegisterInput {
  email: string;
  password: string;
  name: string;
}

/** Body POST /v1/auth/login (OpenAPI `LoginRequest`). */
export interface LoginInput {
  email: string;
  password: string;
}

/** Body POST /v1/auth/verify-email (OpenAPI `VerifyEmailRequest`). */
export interface VerifyEmailInput {
  token: string;
}

/** Body POST /v1/auth/resend-verification (OpenAPI `ResendVerificationRequest`). */
export interface ResendVerificationInput {
  email: string;
}

/** Body POST /v1/auth/forgot-password (OpenAPI `ForgotPasswordRequest`). */
export interface ForgotPasswordInput {
  email: string;
}

/** Body POST /v1/auth/reset-password (OpenAPI `ResetPasswordRequest`). */
export interface ResetPasswordInput {
  token: string;
  password: string;
}

/** Respons 200 POST /v1/auth/verify-email (OpenAPI `VerifyEmailResponse`). */
export interface VerifyEmailResponse {
  verified: boolean;
}

/** Respons 202 resend-verification / forgot-password (OpenAPI `SentResponse`). */
export interface SentResponse {
  sent: boolean;
}

/** Respons 200 POST /v1/auth/reset-password (OpenAPI `ResetPasswordResponse`). */
export interface ResetPasswordResponse {
  reset: boolean;
}

/** Status attempt (OpenAPI `AttemptStatus`). */
export type AttemptStatus = 'in_progress' | 'submitted' | 'expired';

/** Ringkasan attempt (OpenAPI `AttemptSummary`). */
export interface AttemptSummary {
  id: number;
  tryout_id: number;
  tryout_slug: string;
  tryout_title: string;
  status: AttemptStatus;
  score: number | null;
  correct_count: number | null;
  total_questions: number | null;
  started_at: string;
  submitted_at: string | null;
}

/** Skor agregat per subtest di dashboard (OpenAPI `SubtestScore`). */
export interface SubtestScore {
  subtest: string;
  average_score: number;
  correct: number;
  total: number;
}

/** Entitlement paket milik user (OpenAPI `Entitlement`). */
export interface Entitlement {
  id: number;
  user_id: number;
  package_id: number;
  order_id: number | null;
  granted_at: string;
  expires_at: string | null;
  revoked_at: string | null;
}

/** Payload GET /v1/user/dashboard (OpenAPI `UserDashboard`). */
export interface UserDashboard {
  attempts_total: number;
  best_score: number | null;
  attempts: AttemptSummary[];
  active_entitlements: Entitlement[];
  subtest_scores: SubtestScore[];
}

/** Tryout published + status akses user (OpenAPI `TryoutAccess`). */
export interface TryoutAccess {
  id: number;
  slug: string;
  title: string;
  description: string | null;
  duration_minutes: number;
  is_free: boolean;
  has_access: boolean;
  last_attempt: AttemptSummary | null;
}

/** Tipe soal (OpenAPI `QuestionType`). */
export type QuestionType = 'single_choice' | 'multi_choice' | 'true_false' | 'short_text';

/** Ref tryout ringkas pada attempt (OpenAPI `TryoutRef`). */
export interface TryoutRef {
  id: number;
  slug: string;
  title: string;
}

/** Subtes publik pada detail tryout (OpenAPI `TryoutSubtestPublic`). */
export interface TryoutSubtestPublic {
  name: string;
  duration_minutes: number;
  order_index: number;
}

/** Detail tryout untuk user + attempt aktif/riwayat (OpenAPI `TryoutUserDetail`). */
export interface TryoutUserDetail {
  id: number;
  slug: string;
  title: string;
  description: string | null;
  duration_minutes: number;
  is_free: boolean;
  has_access: boolean;
  active_attempt_id: number | null;
  attempts: AttemptSummary[];
  subtests: TryoutSubtestPublic[];
}

/** Opsi jawaban pada attempt aktif (tanpa kunci; OpenAPI `AttemptOption`). */
export interface AttemptOption {
  id: number;
  label: string;
  content: string;
}

/** Soal dari snapshot attempt (OpenAPI `AttemptQuestion`). */
export interface AttemptQuestion {
  id: number;
  subtest: string;
  type: QuestionType;
  order_index: number;
  stem: string;
  options: AttemptOption[] | null;
}

/** Jawaban tersimpan pada attempt (OpenAPI `AttemptAnswer`). */
export interface AttemptAnswer {
  question_id: number;
  answer: string[];
}

/** Status satu subtes pada snapshot attempt (OpenAPI `AttemptSubtestStatus`). */
export type AttemptSubtestStatus = 'pending' | 'in_progress' | 'completed' | 'expired';

/** Snapshot subtes dengan timer mandiri pada attempt (OpenAPI `AttemptSubtest`). */
export interface AttemptSubtest {
  subtest: string;
  order_index: number;
  duration_minutes: number;
  status: AttemptSubtestStatus;
  started_at: string | null;
  expires_at: string | null;
  ended_at: string | null;
  question_count: number;
}

/** State attempt untuk resume (OpenAPI `AttemptObject`). */
export interface AttemptObject {
  id: number;
  tryout: TryoutRef;
  status: AttemptStatus;
  started_at: string;
  /** Deadline global attempt (legacy); null pada mode subtes. */
  expires_at: string | null;
  server_time: string;
  duration_minutes: number;
  total_questions: number;
  /** Nama subtes in_progress; null saat jeda antar-subtes atau sudah final. */
  current_subtest: string | null;
  subtests: AttemptSubtest[];
  questions: AttemptQuestion[];
  answers: AttemptAnswer[];
  score: number | null;
  correct_count: number | null;
}

export type AttemptListParams = {
  page?: number;
  per_page?: number;
  tryout_id?: number;
  status?: AttemptStatus;
};

/** Respons autosave jawaban (OpenAPI `AnswerSaved`). */
export interface AnswerSaved {
  question_id: number;
  answered_at: string;
  updated_at: string;
  server_time: string;
  /** Deadline global attempt (legacy); null pada mode subtes. */
  expires_at: string | null;
  status: AttemptStatus;
  /** Nama subtes aktif saat jawaban disimpan; null untuk attempt legacy. */
  current_subtest: string | null;
  /** Deadline subtes aktif (durasi + grace 30 detik); null untuk attempt legacy. */
  subtest_expires_at: string | null;
}

/** Hasil final attempt tanpa kunci (OpenAPI `AttemptResult`). */
export interface AttemptResult {
  attempt_id: number;
  tryout: TryoutRef;
  status: AttemptStatus;
  score: number;
  correct_count: number;
  total_questions: number;
  started_at: string;
  submitted_at: string | null;
  score_breakdown: Record<string, unknown>;
}

/** Opsi pada pembahasan (OpenAPI `ReviewOption`). */
export interface ReviewOption {
  id: number;
  label: string;
  content: string;
  is_correct: boolean;
}

/** Satu soal pada pembahasan (OpenAPI `ReviewItem`). */
export interface ReviewItem {
  question_id: number;
  subtest: string;
  type: QuestionType;
  stem: string;
  options: ReviewOption[];
  user_answer: string[];
  correct_answer: string[];
  is_correct: boolean;
  explanation: string | null;
  score: number;
}

/** Pembahasan attempt final (OpenAPI `AttemptReview`). */
export interface AttemptReview {
  attempt_id: number;
  tryout: TryoutRef;
  status: AttemptStatus;
  score: number;
  items: ReviewItem[];
}

/** Ringkasan order di list (OpenAPI `OrderSummary`, tanpa payment_token/payment_url). */
export interface OrderSummary {
  id: number;
  order_code: string;
  status: OrderStatus;
  amount: number;
  package: OrderPackageRef;
  created_at: string;
  payment_expires_at: string | null;
  paid_at: string | null;
}

/** Detail order + entitlement (OpenAPI `OrderDetail`). */
export interface OrderDetail extends Order {
  entitlement: Entitlement | null;
}

/** Body PATCH /v1/user/profile (OpenAPI `UpdateProfileRequest`). */
export interface UpdateProfileInput {
  name: string;
}

/** Body POST /v1/user/profile/password (OpenAPI `ChangePasswordRequest`). */
export interface ChangePasswordInput {
  current_password: string;
  new_password: string;
}
