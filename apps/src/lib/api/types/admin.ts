import type {
  Entitlement,
  Order,
  OrderStatus,
  QuestionType,
  User,
  UserRole
} from '#lib/api/types.ts';

export type AdminDashboard = {
  users_total: number;
  tryouts_total: number;
  questions_total: number;
  orders_paid_total: number;
  revenue_total: number;
  pending_orders: number;
};

export type AdminUserSummary = Pick<
  User,
  'id' | 'email' | 'name' | 'role' | 'is_active' | 'email_verified_at' | 'created_at'
>;

export type AdminUserUpdate = Partial<Pick<User, 'role' | 'is_active'>>;

export type AdminOrderSummary = Pick<
  Order,
  'id' | 'order_code' | 'status' | 'amount' | 'package' | 'created_at' | 'payment_expires_at' | 'paid_at'
>;

export type AdminPaymentWebhook = {
  id: number;
  provider: string;
  order_code: string;
  transaction_status: string | null;
  processed_at: string;
};

export type AdminOrderDetail = Order & {
  entitlement: Entitlement | null;
  webhooks: AdminPaymentWebhook[];
};

export type AdminUserListParams = {
  q?: string;
  role?: UserRole;
  is_active?: boolean;
  page?: number;
  per_page?: number;
};

export type AdminOrderListParams = {
  q?: string;
  status?: OrderStatus;
  user_id?: number;
  package_id?: number;
  page?: number;
  per_page?: number;
};

export type AdminEntitlementListParams = {
  user_id?: number;
  package_id?: number;
  active_only?: boolean;
  page?: number;
  per_page?: number;
};

export type AdminEntitlementGrant = {
  user_id: number;
  package_id: number;
};

export type QuestionStatus = 'draft' | 'ready';

export type AdminQuestionOption = {
  id: number;
  label: string;
  content: string;
  is_correct: boolean;
  order_index: number;
};

export type AdminQuestion = {
  id: number;
  tryout_id: number;
  order_index: number;
  subtest: string;
  type: QuestionType;
  status: QuestionStatus;
  stem: string;
  explanation: string | null;
  short_answer: string | null;
  options: AdminQuestionOption[];
  created_by: number | null;
  created_at: string;
  updated_at: string;
};

export type AdminQuestionListItem = Pick<
  AdminQuestion,
  'id' | 'tryout_id' | 'order_index' | 'subtest' | 'type' | 'status' | 'created_at'
>;

export type AdminQuestionListParams = {
  tryout_id: number;
  subtest?: string;
  type?: QuestionType;
  status?: QuestionStatus;
  q?: string;
  page?: number;
  per_page?: number;
};

export type AdminQuestionOptionInput = {
  label: string;
  content: string;
  is_correct: boolean;
  order_index: number;
};

export type AdminQuestionInput = {
  subtest: string;
  type: QuestionType;
  status?: QuestionStatus;
  stem: string;
  explanation?: string | null;
  short_answer?: string | null;
  options?: AdminQuestionOptionInput[];
};

export type AdminQuestionUpdate = Partial<AdminQuestionInput>;

/** POST /v1/admin/questions selalu wajib menyertakan tryout tujuan. */
export type AdminQuestionCreateInput = AdminQuestionInput & { tryout_id: number };

export type AdminUploadResponse = {
  url: string;
  filename: string;
  size: number;
  mime: string;
};
