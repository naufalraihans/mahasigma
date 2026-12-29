export type Degree = 'S1' | 'D3' | 'D4';

export interface UniversityAdmin {
  id: number;
  slug: string;
  name: string;
  short_name: string | null;
  city: string | null;
  province: string | null;
  logo_url: string | null;
  website_url: string | null;
  description: string | null;
  created_at: string;
  updated_at: string;
}

export interface MajorAdmin {
  id: number;
  university_id: number;
  name: string;
  degree: Degree;
  description: string | null;
  passing_grade: number | null;
  created_at: string;
  updated_at: string;
}

export interface UniversityAdminDetail extends UniversityAdmin {
  majors: MajorAdmin[];
}

export type UniversityInput = {
  slug: string;
  name: string;
  short_name?: string | null;
  city?: string | null;
  province?: string | null;
  logo_url?: string | null;
  website_url?: string | null;
  description?: string | null;
};

export type UniversityUpdate = Partial<UniversityInput>;

export type UniversityAdminListParams = {
  q?: string;
  page?: number;
  per_page?: number;
};

export type MajorInput = {
  name: string;
  degree: Degree;
  description?: string | null;
  passing_grade?: number | null;
};

export type MajorUpdate = Partial<MajorInput>;

export interface ReviewAdmin {
  id: number;
  user_id: number | null;
  author_name: string;
  author_school: string | null;
  rating: number;
  content: string;
  is_published: boolean;
  created_at: string;
  updated_at: string;
}

export type ReviewInput = {
  user_id?: number | null;
  author_name: string;
  author_school?: string | null;
  rating: number;
  content: string;
  is_published: boolean;
};

export type ReviewUpdate = Partial<ReviewInput>;

export type ReviewAdminListParams = {
  is_published?: boolean;
  page?: number;
  per_page?: number;
};
