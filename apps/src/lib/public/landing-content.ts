export const LANDING_META = {
  title: 'Mahasigma: Belajar Terarah, Tryout SNBT-UTBK & Materi UTBK',
  description:
    'Platform belajar dan tryout online persiapan SNBT-UTBK dengan tryout terukur, materi belajar terstruktur, analisis skor per subtest, dan info kampus.',
  canonical: 'https://mahasigma.cloud/',
  image: '/images/og-image.png',
  imageAlt: 'Mahasigma: Belajar terarah, tumbuh berdampak.'
} as const;

export type HeroBenefitIcon = 'guide' | 'material' | 'flexible';

export interface HeroBenefit {
  icon: HeroBenefitIcon;
  label: string;
}

export interface HeroContent {
  titleLine1: string;
  titleLine2: string;
  summary: string;
  image: string;
  imageAlt: string;
  benefits: readonly HeroBenefit[];
}

export const HERO_CONTENT: HeroContent = {
  titleLine1: 'Belajar terarah,',
  titleLine2: 'tumbuh berdampak.',
  summary:
    'Latihan soal SNBT-UTBK, materi belajar terarah, dan informasi kampus dalam satu ruang belajar.',
  image: '/images/hero-belajar.webp',
  imageAlt: 'Siswi berseragam fokus menulis di kelas',
  benefits: [
    { icon: 'guide', label: 'Belajar lebih terarah' },
    { icon: 'material', label: 'Materi pilihan' },
    { icon: 'flexible', label: 'Akses belajar fleksibel' }
  ]
};

export const FEATURED_CONTENT = {
  titleLead: 'Paket',
  titleAccent: 'pilihan',
  description: 'Temukan paket belajar sesuai tujuan dan ritmemu.',
  emptyTitle: 'Paket belajar sedang disiapkan',
  emptyDescription:
    'Katalog paket belum bisa ditampilkan saat ini. Kunjungi halaman Paket Tryout untuk melihat informasi terbaru.',
  emptyCta: { label: 'Lihat katalog paket', href: '/shop' }
} as const;

export type TopicGroup = 'TPS' | 'Tes Literasi';

export interface TopicCard {
  id: string;
  /** Kode subtes SNBT-UTBK. */
  code: 'PU' | 'PPU' | 'PBM' | 'PK' | 'LBI' | 'LBE' | 'PM';
  name: string;
  /** Kelompok tes: TPS (90 soal) atau Tes Literasi (70 soal). */
  group: TopicGroup;
  /** Jumlah soal resmi per subtes. */
  questionCount: number;
  image: string;
  imageAlt: string;
}

export interface CollectionContent {
  titleLead: string;
  titleAccent: string;
  description: string;
  hint: string;
  topics: readonly TopicCard[];
}

// Materi UTBK terbaru: TPS 90 soal (PU 30, PPU 20, PBM 20, PK 20) + Tes Literasi 70 soal (LBI 30, LBE 20, PM 20).
export const COLLECTION_CONTENT: CollectionContent = {
  titleLead: 'Jelajahi',
  titleAccent: 'topik',
  description: 'Pilih topik belajar yang ingin kamu dalami.',
  hint: 'Geser ke kiri atau ke kanan untuk melihat topik lainnya',
  topics: [
    {
      id: 'pu',
      code: 'PU',
      name: 'Penalaran Umum',
      group: 'TPS',
      questionCount: 30,
      image: '/images/topik-pu.webp',
      imageAlt: 'Dua siswa berseragam berdiskusi di meja kelas'
    },
    {
      id: 'ppu',
      code: 'PPU',
      name: 'Pengetahuan dan Pemahaman Umum',
      group: 'TPS',
      questionCount: 20,
      image: '/images/topik-ppu.webp',
      imageAlt: 'Tiga siswa memegang buku pelajaran di kelas'
    },
    {
      id: 'pbm',
      code: 'PBM',
      name: 'Pemahaman Bacaan dan Menulis',
      group: 'TPS',
      questionCount: 20,
      image: '/images/topik-pbm.webp',
      imageAlt: 'Siswi berseragam membaca dan menulis catatan di buku pelajaran'
    },
    {
      id: 'pk',
      code: 'PK',
      name: 'Pengetahuan Kuantitatif',
      group: 'TPS',
      questionCount: 20,
      image: '/images/topik-pk.webp',
      imageAlt: 'Guru dan siswa di kelas matematika dengan papan tulis berisi soal'
    },
    {
      id: 'lbi',
      code: 'LBI',
      name: 'Literasi Bahasa Indonesia',
      group: 'Tes Literasi',
      questionCount: 30,
      image: '/images/topik-literasi.webp',
      imageAlt: 'Dua pelajar membaca buku di bangku luar ruangan'
    },
    {
      id: 'lbe',
      code: 'LBE',
      name: 'Literasi Bahasa Inggris',
      group: 'Tes Literasi',
      questionCount: 20,
      image: '/images/topik-lbe.webp',
      imageAlt: 'Pelajar membaca buku grammar bahasa Inggris di perpustakaan'
    },
    {
      id: 'pm',
      code: 'PM',
      name: 'Penalaran Matematika',
      group: 'Tes Literasi',
      questionCount: 20,
      image: '/images/topik-penalaran.webp',
      imageAlt: 'Tangan mengerjakan lembar jawaban pilihan ganda'
    }
  ]
};

export interface LearningMethod {
  id: string;
  name: string;
  description: string;
  image: string;
  imageAlt: string;
}

export interface MaterialsContent {
  pickerLabel: string;
  items: readonly LearningMethod[];
}

export const MATERIALS_CONTENT: MaterialsContent = {
  pickerLabel: 'Pilih pendekatan belajar',
  items: [
    {
      id: 'terarah',
      name: 'Belajar terarah',
      description:
        'Materi dan latihan disusun bertahap sehingga kamu tahu apa yang perlu dipelajari berikutnya.',
      image: '/images/metode-terarah.webp',
      imageAlt: 'Ilustrasi belajar terarah'
    },
    {
      id: 'fleksibel',
      name: 'Belajar fleksibel',
      description:
        'Atur ritme belajarmu sendiri dan lanjutkan latihan kapan pun kamu sudah siap.',
      image: '/images/metode-fleksibel.webp',
      imageAlt: 'Ilustrasi belajar fleksibel'
    },
    {
      id: 'bersama',
      name: 'Belajar bersama',
      description:
        'Jaga semangat belajar dengan pengalaman yang terasa dekat dan saling menguatkan.',
      image: '/images/metode-bersama.webp',
      imageAlt: 'Ilustrasi belajar bersama'
    }
  ]
};

export type WhyPointIcon = 'tryout' | 'analysis' | 'materials' | 'campus' | 'package' | 'review';

export interface WhyPoint {
  icon: WhyPointIcon;
  title: string;
  description: string;
}

export interface WhyContent {
  titleLead: string;
  titleAccent: string;
  description: string;
  closing: string;
  items: readonly WhyPoint[];
}

export const WHY_MAHASIGMA_CONTENT: WhyContent = {
  titleLead: 'Kenapa',
  titleAccent: 'Mahasigma',
  description:
    'Setiap bagian Mahasigma dirancang untuk membantu kamu belajar lebih terarah, dari latihan pertama hingga evaluasi hasil. Berikut hal-hal yang bisa kamu andalkan selama mempersiapkan SNBT-UTBK.',
  closing:
    'Belum yakin harus mulai dari mana? Mulai dari materi belajar atau tryout yang tersedia, lalu gunakan skor dan pembahasannya untuk menentukan langkah berikutnya.',
  items: [
    {
      icon: 'tryout',
      title: 'Tryout terukur dengan timer per subtes',
      description:
        'Kerjakan tryout SNBT-UTBK secara berurutan dengan timer mandiri di setiap subtes yang dihitung server. Subtes berikutnya baru dimulai saat kamu menekan tombol mulai, sehingga ritme pengerjaan tetap terkendali dan setiap jawaban tersimpan otomatis.'
    },
    {
      icon: 'analysis',
      title: 'Skor dan analisis per subtes',
      description:
        'Setelah seluruh subtes selesai, halaman hasil menampilkan skor akhir dan rincian skor per subtes. Kamu juga dapat membuka pembahasan soal untuk memahami bagian mana yang sudah kuat dan mana yang masih perlu diperdalam.'
    },
    {
      icon: 'materials',
      title: 'Materi belajar yang tersusun bertahap',
      description:
        'Materi belajar dikelompokkan per kategori, subtes, dan bab agar alur belajarmu lebih jelas. Kamu bisa membaca ulang topik tertentu kapan saja, lalu melanjutkan ke bagian berikutnya sesuai kebutuhan dan ritme belajarmu.'
    },
    {
      icon: 'campus',
      title: 'Informasi kampus dan program studi',
      description:
        'Telusuri daftar kampus beserta program studi dan informasi passing grade yang tersedia. Informasi ini membantumu mempertimbangkan pilihan jurusan, menyesuaikan target belajar, dan menyiapkan langkah berikutnya sebelum mendaftar SNBT.'
    },
    {
      icon: 'package',
      title: 'Paket belajar dengan informasi jelas',
      description:
        'Pilih paket yang sesuai dengan kebutuhan dan waktu persiapanmu. Setiap paket mencantumkan masa akses dan jumlah tryout, sementara pembayaran diproses melalui DOKU Checkout setelah kamu yakin dengan pilihan.'
    },
    {
      icon: 'review',
      title: 'Cerita belajar dari pengguna lain',
      description:
        'Baca testimoni yang dibagikan pengguna Mahasigma tentang pengalaman mereka menggunakan layanan. Jadikan cerita tersebut sebagai bahan pertimbangan saat menyusun rencana belajar yang paling sesuai untukmu.'
    }
  ]
};

export interface FaqItem {
  id: string;
  question: string;
  answer: string;
}

export interface FaqContent {
  titleLead: string;
  titleAccent: string;
  description: string;
  items: readonly FaqItem[];
}

export const FAQ_CONTENT: FaqContent = {
  titleLead: 'Pertanyaan',
  titleAccent: 'umum',
  description:
    'Jawaban singkat untuk pertanyaan yang paling sering muncul seputar Mahasigma, tryout, materi, dan paket belajar.',
  items: [
    {
      id: 'apa-itu-mahasigma',
      question: 'Apa itu Mahasigma?',
      answer:
        'Mahasigma adalah platform belajar daring untuk persiapan SNBT-UTBK. Kamu dapat mengerjakan tryout, membaca materi terstruktur, menelusuri informasi kampus, dan melihat testimoni pengguna dalam satu tempat.'
    },
    {
      id: 'cara-tryout',
      question: 'Bagaimana tryout SNBT-UTBK berjalan di Mahasigma?',
      answer:
        'Tryout dikerjakan per subtes secara berurutan. Setiap subtes punya timer sendiri yang dihitung server. Setelah satu subtes selesai atau waktunya habis, subtes berikutnya baru dimulai saat kamu menekan tombol mulai.'
    },
    {
      id: 'skor-dan-analisis',
      question: 'Bagaimana skor tryout dihitung dan dianalisis?',
      answer:
        'Skor dihitung dari jawaban yang kamu kumpulkan di setiap subtes. Setelah semua subtes selesai, halaman hasil menampilkan skor akhir dan rincian skor per subtes. Pembahasan soal juga tersedia untuk membantu kamu mengevaluasi jawaban.'
    },
    {
      id: 'materi-belajar',
      question: 'Apakah ada materi belajar yang bisa dipelajari?',
      answer:
        'Ada. Halaman Materi menyediakan bahan belajar yang dikelompokkan per kategori, subtes, dan bab. Kamu dapat membaca materi kapan saja, lalu menguji pemahaman melalui tryout yang tersedia.'
    },
    {
      id: 'akses-paket',
      question: 'Bagaimana cara mengakses paket belajar?',
      answer:
        'Pilih paket di halaman Paket Tryout, lalu selesaikan pembelian melalui DOKU Checkout. Akses paket aktif setelah pembayaran dikonfirmasi sistem, dan masa akses mengikuti informasi pada paket yang kamu beli.'
    },
    {
      id: 'perlu-akun',
      question: 'Apakah saya perlu membuat akun untuk belajar?',
      answer:
        'Untuk melihat materi, info kampus, blog, testimoni, dan katalog paket, kamu tidak perlu akun. Akun diperlukan saat ingin mengerjakan tryout, menyimpan hasil belajar, atau membuka paket yang sudah dibeli.'
    },
    {
      id: 'perangkat',
      question: 'Perangkat apa saja yang didukung untuk belajar?',
      answer:
        'Mahasigma berbasis web sehingga dapat dibuka melalui browser di komputer, laptop, tablet, maupun ponsel dengan koneksi internet. Tidak perlu memasang aplikasi tambahan; pastikan browser kamu diperbarui agar semua fitur berjalan lancar.'
    },
    {
      id: 'jaminan-kelulusan',
      question: 'Apakah hasil tryout menjamin kelulusan SNBT?',
      answer:
        'Tidak. Hasil tryout adalah alat ukur latihan untuk melihat perkembangan belajarmu, bukan jaminan hasil ujian sesungguhnya. Gunakan skor dan pembahasan sebagai panduan memperbaiki bagian yang masih lemah.'
    }
  ]
};

export const NEWSLETTER_CONTENT = {
  titleLead: 'Mulai belajar',
  titleAccent: 'bersama Mahasigma.',
  description:
    'Satu langkah lagi untuk mulai berlatih soal SNBT-UTBK dan memantau progres belajarmu.',
  label: 'Alamat email',
  placeholder: 'Alamat email kamu',
  submit: 'Daftar sekarang',
  action: '/register',
  privacyPrefix: 'Dengan mendaftar, kamu menyetujui ',
  privacyLinkLabel: 'Kebijakan Privasi',
  privacyHref: '/about#privasi',
  privacySuffix: '.'
} as const;

export const PACKAGE_FALLBACK_IMAGES = [
  '/images/paket-intensif.webp',
  '/images/paket-ujian.webp',
  '/images/paket-belajar.webp'
] as const;

export const PLACEHOLDER_IMAGE = '/images/placeholder.webp';
