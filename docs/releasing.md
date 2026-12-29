# Merilis versi baru

Semua langkah lewat situs GitHub. Contohnya memakai versi `1.0.1`.

1. Tambah bagian `## 1.0.1, TANGGAL` di paling atas `CHANGELOG.md`, tulis yang berubah, lalu push ke `main`. Tunggu workflow `ci` hijau.
2. Buka tab **Actions**, pilih **release**, klik **Run workflow**, isi `1.0.1` (tanpa `v`), lalu jalankan. Workflow ini membuat semua paket, mencoba memasangnya, dan menyiapkan draft.
3. Buka tab **Releases**, klik ikon pensil di draft `DBNyawit 1.0.1`. Pastikan ada enam file dan catatannya benar.
4. Klik **Publish release**. Tag `v1.0.1` dibuat otomatis, dan `Cek pembaruan` langsung menemukannya.

Angka ketiga naik buat perbaikan (`1.0.1`), angka kedua buat fitur baru (`1.1.0`), angka pertama buat perubahan yang bikin cara lama tidak cocok lagi (`2.0.0`).

Kalau versi baru mau dicoba orang dulu, pakai kandidat seperti `1.1.0-rc.1`. Kandidat otomatis ditandai pre-release dan tidak ditawarkan ke pengguna versi final.

Jangan mengganti file di rilis yang sudah terbit. Kalau ada yang salah, terbitkan nomor berikutnya.
