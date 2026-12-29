export type BlogStatus = 'draft' | 'published';

export type AdminBlogPost = {
  id: number;
  author_id: number;
  author_name: string;
  slug: string;
  title: string;
  excerpt: string | null;
  content: string;
  cover_image_url: string | null;
  status: BlogStatus;
  published_at: string | null;
  created_at: string;
  updated_at: string;
};

export type AdminBlogPostInput = {
  slug: string;
  title: string;
  content: string;
  status: BlogStatus;
  excerpt?: string | null;
  cover_image_url?: string | null;
  published_at?: string | null;
};

/** Nullable values clear fields; omitted values preserve the current server value. */
export type AdminBlogPostUpdate = Partial<AdminBlogPostInput>;
export type AdminBlogPostListParams = {
  status?: BlogStatus;
  q?: string;
  page?: number;
  per_page?: number;
};

export type AdminBlogUpload = { url: string; filename: string; size: number; mime: string };
