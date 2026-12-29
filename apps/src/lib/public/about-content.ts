export const ABOUT_META = {
  title: 'Tentang Mahasigma: Belajar terarah, tumbuh berdampak.',
  description:
    'Kenali Mahasigma, ruang belajar untuk persiapan SNBT-UTBK, serta baca kebijakan privasi, syarat dan ketentuan, dan kebijakan cookie kami.',
  canonical: 'https://mahasigma.cloud/about',
  image: '/images/og-image.png',
  imageAlt: 'Mahasigma: Belajar terarah, tumbuh berdampak.'
} as const;

export const ABOUT_HERO = {
  titleLead: 'Belajar terarah,',
  titleAccent: 'tumbuh berdampak.',
  summary:
    'Mahasigma adalah ruang belajar untuk mempersiapkan SNBT-UTBK: materi terarah, latihan soal, dan informasi kampus dalam satu tempat.',
  secondary:
    'Kami percaya belajar yang baik bukan soal mengejar banyak materi, melainkan memahami langkah berikutnya dengan jelas. Karena itu Mahasigma disusun bertahap, fleksibel, dan terasa dekat.',
  image: '/images/metode-bersama.webp',
  imageAlt: 'Guru dan sekelompok siswa duduk melingkar membaca buku bersama di bawah pohon',
  imageCaption: 'Belajar bersama, selangkah demi selangkah.'
} as const;

export type AboutValueIcon = 'target' | 'flexible' | 'together';

export interface AboutValue {
  icon: AboutValueIcon;
  title: string;
  description: string;
}

export const ABOUT_VALUES: readonly AboutValue[] = [
  {
    icon: 'target',
    title: 'Belajar terarah',
    description:
      'Materi dan latihan disusun bertahap sehingga kamu tahu apa yang perlu dipelajari berikutnya.'
  },
  {
    icon: 'flexible',
    title: 'Belajar fleksibel',
    description:
      'Atur ritme belajarmu sendiri dan lanjutkan latihan kapan pun kamu sudah siap.'
  },
  {
    icon: 'together',
    title: 'Belajar bersama',
    description:
      'Jaga semangat belajar dengan pengalaman yang terasa dekat dan saling menguatkan.'
  }
];

export type AboutLegalSectionId = 'privasi' | 'ketentuan' | 'cookie';

export interface AboutCodeItem {
  name: string;
  description: string;
}

export interface AboutLegalBlock {
  heading?: string;
  paragraphs?: readonly string[];
  items?: readonly string[];
  codes?: readonly AboutCodeItem[];
}

export interface AboutLegalSection {
  id: AboutLegalSectionId;
  label: string;
  title: string;
  titleAccent: string;
  summary: string;
  blocks: readonly AboutLegalBlock[];
}

export const ABOUT_LEGAL_SECTIONS: readonly AboutLegalSection[] = [
  {
    id: 'privasi',
    label: 'Kebijakan Privasi',
    title: 'Privasi dan',
    titleAccent: 'data kamu.',
    summary:
      'Kebijakan ini menjelaskan data apa yang kami kumpulkan saat kamu menggunakan Mahasigma, bagaimana data tersebut dipakai, dan pilihan yang kamu miliki.',
    blocks: [
      {
        heading: 'Data yang kami kumpulkan',
        paragraphs: [
          'Saat kamu membuat akun atau memperbarui profil, kami menyimpan nama dan alamat email. Kata sandi disimpan dalam bentuk hash, bukan teks asli, sehingga tidak dapat dibaca langsung oleh pengelola layanan.'
        ],
        items: [
          'Data akun: nama, alamat email, dan hash kata sandi.',
          'Data belajar: jawaban, hasil, dan riwayat pengerjaan tryout yang terhubung ke akunmu.',
          'Data transaksi: riwayat pembelian paket dan status pembayaran yang diperlukan untuk memberikan akses.'
        ]
      },
      {
        heading: 'Cara data digunakan',
        items: [
          'Membuat dan mengamankan akun, termasuk verifikasi email, login, dan reset kata sandi.',
          'Menyimpan progres belajar, hasil tryout, dan pembahasan yang terkait dengan akunmu.',
          'Memproses pembelian paket dan mengaktifkan akses setelah pembayaran dikonfirmasi.',
          'Menjaga keandalan dan keamanan layanan serta mencegah penyalahgunaan.'
        ]
      },
      {
        heading: 'Sesi dan cookie',
        paragraphs: [
          'Kami menggunakan cookie untuk menjaga sesi login. Rincian nama cookie dan fungsinya dijelaskan pada bagian Cookie di halaman ini. Kami tidak menyimpan token sesi di localStorage atau sessionStorage.'
        ]
      },
      {
        heading: 'Pembayaran',
        paragraphs: [
          'Transaksi pembelian paket diproses melalui DOKU Checkout. Data pembayaran sensitif, seperti informasi kartu atau metode pembayaran yang kamu pilih, diproses oleh DOKU di halaman pembayaran mereka dan tidak disimpan oleh Mahasigma.'
        ]
      },
      {
        heading: 'Berbagi data dan iklan',
        paragraphs: [
          'Kami tidak menjual data pribadimu. Mahasigma tidak menampilkan iklan pihak ketiga dan tidak memasang cookie iklan atau pelacak iklan. Data hanya dibagikan kepada pihak yang diperlukan untuk mengoperasikan layanan, seperti penyedia infrastruktur dan pemroses pembayaran DOKU, atau jika diwajibkan oleh hukum.'
        ]
      },
      {
        heading: 'Pilihan dan pembaruan data',
        paragraphs: [
          'Kamu dapat memperbarui nama profil dan mengganti kata sandi melalui halaman profil. Kamu juga dapat keluar kapan saja untuk mengakhiri sesi di perangkat tersebut. Kebijakan ini dapat diperbarui sewaktu-waktu; perubahan penting akan tercermin pada halaman ini.'
        ]
      }
    ]
  },
  {
    id: 'ketentuan',
    label: 'Syarat & Ketentuan',
    title: 'Aturan main',
    titleAccent: 'belajar bersama.',
    summary:
      'Dengan menggunakan Mahasigma, kamu menyetujui ketentuan berikut agar layanan tetap aman, adil, dan bermanfaat untuk semua pengguna.',
    blocks: [
      {
        heading: 'Akun dan keamanan',
        items: [
          'Kamu perlu mendaftar dengan data yang benar dan memverifikasi email sebelum dapat masuk.',
          'Jaga kerahasiaan kata sandi dan jangan membagikan akses akun kepada orang lain.',
          'Aktivitas yang terjadi melalui akunmu menjadi tanggung jawabmu. Segera ganti kata sandi jika kamu menduga akun digunakan tanpa izin.'
        ]
      },
      {
        heading: 'Penggunaan layanan',
        items: [
          'Mahasigma boleh digunakan untuk keperluan belajar dan persiapan ujian, termasuk SNBT-UTBK.',
          'Dilarang menyalin, menjual, atau menyebarluaskan ulang materi dan soal untuk kepentingan komersial tanpa izin.',
          'Dilarang mencoba mengakses area terlarang, mengganggu layanan, atau menggunakan otomasi yang membebani sistem.'
        ]
      },
      {
        heading: 'Materi dan hasil belajar',
        paragraphs: [
          'Materi, soal, dan pembahasan disediakan untuk membantu proses belajar dan dapat diperbarui dari waktu ke waktu. Hasil tryout adalah alat ukur latihan dan bukan jaminan hasil ujian sesungguhnya.'
        ]
      },
      {
        heading: 'Paket dan pembayaran',
        items: [
          'Pembelian paket dilakukan melalui DOKU Checkout. Akses paket diberikan setelah pembayaran dikonfirmasi oleh sistem, bukan hanya karena kamu kembali dari halaman pembayaran.',
          'Masa akses mengikuti informasi yang tercantum pada paket yang kamu beli.',
          'Status pembayaran dan akses paket dapat dilihat melalui halaman transaksi dan halaman profilmu.',
          'Pengembalian dana tidak diproses otomatis. Jika diperlukan, permintaan akan ditinjau sesuai ketentuan yang berlaku.'
        ]
      },
      {
        heading: 'Penghentian akses dan perubahan layanan',
        paragraphs: [
          'Kami dapat membatasi atau menghentikan akses jika terjadi pelanggaran terhadap ketentuan ini atau penyalahgunaan layanan. Fitur dan materi dapat berubah, ditambah, atau dihentikan seiring pengembangan layanan.'
        ]
      },
      {
        heading: 'Batasan hasil',
        paragraphs: [
          'Mahasigma berupaya menjaga materi tetap akurat dan bermanfaat, tetapi tidak menjamin hasil ujian tertentu. Keputusan dan hasil ujianmu tetap sepenuhnya berada di tanganmu.'
        ]
      }
    ]
  },
  {
    id: 'cookie',
    label: 'Kebijakan Cookie',
    title: 'Cookie yang',
    titleAccent: 'kami gunakan.',
    summary:
      'Cookie adalah berkas kecil yang disimpan browser untuk mengingat sesi dan preferensi. Mahasigma memakai cookie seperlunya agar proses login dan navigasi berjalan dengan baik.',
    blocks: [
      {
        heading: 'Cookie yang kami pasang',
        codes: [
          {
            name: 'mahasigma_session',
            description:
              'Cookie sesi login milik API Mahasigma (api.mahasigma.cloud). Bersifat HttpOnly, SameSite=Lax, Secure, dan Path=/, sehingga tidak dapat dibaca oleh JavaScript halaman. Browser mengirimkannya secara otomatis ke API saat kamu memakai fitur yang membutuhkan login.'
          },
          {
            name: 'mahasigma_authed',
            description:
              'Cookie penanda yang diatur oleh halaman web setelah login berhasil. Sengaja tidak HttpOnly dan hanya dipakai untuk membantu pengalihan halaman pengguna. Cookie ini bukan sesi, tidak berisi token atau data pribadi, dan bukan bukti autentikasi; validasi sesungguhnya tetap dilakukan API.'
          }
        ]
      },
      {
        heading: 'Yang tidak kami gunakan',
        items: [
          'Tidak ada cookie iklan, cookie pelacak pihak ketiga, atau piksel pemasaran.',
          'Tidak ada token sesi yang disimpan di localStorage atau sessionStorage.'
        ]
      },
      {
        heading: 'Pembayaran pihak ketiga',
        paragraphs: [
          'Saat kamu melanjutkan pembayaran, kamu diarahkan ke DOKU Checkout. Halaman DOKU berada di domain terpisah dan dapat memasang cookie miliknya sendiri sesuai kebijakan privasi dan cookie DOKU.'
        ]
      },
      {
        heading: 'Mengelola cookie',
        paragraphs: [
          'Kamu dapat memblokir atau menghapus cookie melalui pengaturan browser. Jika cookie sesi dihapus atau diblokir, kamu akan keluar dari akun dan perlu login kembali untuk mengakses fitur yang membutuhkan sesi. Memblokir cookie penanda dapat membuat halaman pengguna mengarahkanmu ke halaman masuk.'
        ]
      }
    ]
  }
];
