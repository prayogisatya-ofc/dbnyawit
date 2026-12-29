# Merilis versi baru

Semua langkah lewat situs GitHub. Contohnya memakai versi `1.0.0-rc.6`.

1. Tambah bagian `## 1.0.0-rc.6, TANGGAL` di paling atas `CHANGELOG.md`, tulis yang berubah, lalu push ke `main`. Tunggu workflow `ci` hijau.
2. Buka tab **Actions**, pilih **release**, klik **Run workflow**, isi `1.0.0-rc.6` (tanpa `v`), lalu jalankan. Workflow ini membuat semua paket, mencoba memasangnya, dan menyiapkan draft.
3. Buka tab **Releases**, klik ikon pensil di draft `DBNyawit 1.0.0-rc.6`. Pastikan ada enam file dan catatannya benar.
4. Klik **Publish release**. Tag `v1.0.0-rc.6` dibuat otomatis, dan `Cek pembaruan` langsung menemukannya.

Kandidat memakai `-rc.N` dan otomatis ditandai pre-release. Versi final ditulis `1.0.0`.

Jangan mengganti file di rilis yang sudah terbit. Kalau ada yang salah, terbitkan nomor berikutnya.
