# Panduan logo DBNyawit

Logonya pohon sawit dengan batang gemuk dari tiga lempeng data. Tiga lempeng itu tanda database, sekaligus ruas batang sawit.

## Berkas

| Kebutuhan | Pakai |
| --- | --- |
| README, dokumen, situs | `master/dbnyawit-horizontal.svg` |
| Ruang sempit atau hampir persegi | `master/dbnyawit-stacked.svg` |
| Latar hijau atau gelap | berkas berakhiran `-on-green` |
| Ikon aplikasi | `ikon/`, sudah berisi `.ico` dan PNG 16 sampai 1024 px |
| 32 px ke bawah | berkas `-small`: empat pelepah dan dua lempeng |
| Cetak satu warna, stempel, bordir | `satu-warna/` |

## Warna

| Nama | HEX | RGB | Dipakai untuk |
| --- | --- | --- | --- |
| Hijau Pelepah (utama) | `#0B5A3E` | 11, 90, 62 | Pelepah, latar ikon, tombol utama |
| Oranye Buah | `#F0701F` | 240, 112, 31 | Batang dan titik i, di latar terang |
| Oranye Terang | `#FF8A3D` | 255, 138, 61 | Batang dan titik i, di latar hijau atau gelap |
| Krem | `#F8F2E4` | 248, 242, 228 | Pelepah dan tulisan di latar hijau |
| Tinta | `#14241C` | 20, 36, 28 | Tulisan |

Oranye hanya untuk bentuk, jangan untuk teks kecil: kontrasnya di latar putih cuma sekitar 3 banding 1. Nilai CMYK dan Pantone belum ditentukan; minta percetakan mencocokkannya dengan contoh cetak.

## Jarak dan ukuran

- Beri ruang kosong di semua sisi, minimal setinggi satu lempeng batang.
- Logo mendatar minimal lebar 110 px di layar atau 28 mm di cetakan.
- Simbol penuh minimal 40 px. Di bawah itu pakai versi `-small`, minimal 16 px.

## Jangan

- Jangan ditarik, dimiringkan, atau diberi bayangan dan gradasi.
- Jangan ganti warna di luar tabel. Kalau warnanya terbatas, pakai versi satu warna.
- Jangan ketik ulang tulisan DBNyawit dengan font. Titik i-nya bentuk khusus.
- Jangan taruh di latar ramai tanpa kotak hijau atau putih di belakangnya.

## Catatan

- Huruf wordmark berasal dari Bricolage Grotesque ExtraBold (lisensi SIL OFL 1.1) dan sudah diubah menjadi kurva, jadi font tidak perlu dipasang.
- Bentuk-bentuk dalam satu warna masih berupa beberapa bagian terpisah. Untuk mesin potong stiker, minta desainer menjalankan perintah *Unite* lebih dulu.
- Merek dagang belum diperiksa.
- Gambar bisa dibuat ulang dengan `python3 final.py` di folder `work`.
