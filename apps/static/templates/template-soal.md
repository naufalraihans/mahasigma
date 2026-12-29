---
format: mahasigma-questions
version: 1
title: Template soal Mahasigma
source: Template Mahasigma
---

<!--
Template soal format mahasigma-questions v1.
- subtest pada setiap soal wajib sama persis dengan nama subtes yang dikonfigurasi di tryout tujuan.
- Soal bergambar merujuk assets/gambar-1.png. Untuk impor ZIP, letakkan gambar sebagai figure/gambar-1.png di dalam ZIP (Markdown tetap menulis assets/gambar-1.png); alternatifnya unggah gambar lewat importer.
- Hapus contoh yang tidak diperlukan. Setiap soal diawali "## Question: key" dengan key unik.
-->

## Question: contoh-pilihan-tunggal
subtest: Penalaran Umum
type: single_choice

### Stem
Jika $3x + 6 = 18$, berapakah nilai $x$?

### Options
- [x] A. 4
- [ ] B. 6
- [ ] C. 8
- [ ] D. 12

### Explanation
Kurangi kedua ruas dengan 6, lalu bagi dengan 3: $x = \frac{18 - 6}{3} = 4$.

## Question: contoh-gambar
subtest: Penalaran Umum
type: single_choice

### Stem
Perhatikan grafik berikut.

![Grafik contoh](assets/gambar-1.png)

Berdasarkan grafik tersebut, berapakah nilai $y$ ketika $x = 2$?

### Options
- [x] A. 4
- [ ] B. 6
- [ ] C. 8
- [ ] D. 10

### Explanation
Grafik menunjukkan hubungan $y = 2x$, sehingga saat $x = 2$ nilai $y = 4$.

## Question: contoh-pilihan-jamak
subtest: Penalaran Umum
type: multi_choice

### Stem
Pilih semua bilangan genap dari pilihan berikut.

### Options
- [x] A. 2
- [ ] B. 3
- [x] C. 6
- [ ] D. 7

### Explanation
2 dan 6 habis dibagi 2, sedangkan 3 dan 7 adalah bilangan ganjil.

## Question: contoh-benar-salah
subtest: Penalaran Umum
type: true_false

### Stem
Bilangan 17 adalah bilangan prima.

### Answer
true

### Explanation
17 hanya habis dibagi oleh 1 dan 17.

## Question: contoh-jawaban-singkat
subtest: Penalaran Umum
type: short_text

### Stem
Apa ibu kota Indonesia?

### Answer
Jakarta

### Explanation
Jakarta adalah ibu kota negara Indonesia.
