export type LessonCategoryAdmin = {
  id: number;
  slug: string;
  name: string;
  description: string | null;
  order_index: number;
  created_at: string;
  updated_at: string;
};

export type LessonSubtestAdmin = {
  id: number;
  category_id: number;
  slug: string;
  name: string;
  description: string | null;
  order_index: number;
  created_at: string;
  updated_at: string;
};

export type ChapterAdmin = {
  id: number;
  subtest_id: number;
  slug: string;
  title: string;
  content: string;
  order_index: number;
  is_published: boolean;
  created_at: string;
  updated_at: string;
};

export type LessonCategoryInput = {
  slug: string;
  name: string;
  description?: string | null;
  order_index: number;
};
export type LessonCategoryUpdate = Partial<LessonCategoryInput>;

export type LessonSubtestInput = {
  category_id: number;
  slug: string;
  name: string;
  description?: string | null;
  order_index: number;
};
export type LessonSubtestUpdate = Partial<LessonSubtestInput>;

export type ChapterInput = {
  subtest_id: number;
  slug: string;
  title: string;
  content: string;
  order_index: number;
  is_published: boolean;
};
export type ChapterUpdate = Partial<ChapterInput>;

export type LessonAdminListParams = { page?: number; per_page?: number };
export type LessonSubtestListParams = LessonAdminListParams & { category_id?: number };
export type ChapterListParams = LessonAdminListParams & { subtest_id?: number };
