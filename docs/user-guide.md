# Panduan DBNyawit

DBNyawit adalah client desktop untuk MySQL, MariaDB, dan SQL Server. Semua data aplikasi tersimpan di komputer Anda. Tidak ada akun, telemetri, atau layanan pihak ketiga. Tampilan aplikasi berbahasa Inggris, jadi nama tombol di panduan ini ditulis apa adanya.

## Pemasangan

### Ubuntu 22.04, 24.04, dan turunannya

- Pasang dengan `sudo apt install ./dbnyawit_VERSI_amd64.deb`. Perintah ini ikut memasang GTK 3 dan WebKitGTK 4.1.
- Untuk menyimpan password, komputer perlu layanan keyring seperti GNOME Keyring atau KWallet. Tanpa itu, password diminta setiap sesi.
- Hapus dengan `sudo apt remove dbnyawit`. Data di `~/.config/DBNyawit` tidak ikut terhapus.

### Windows 10 dan 11

- Jalankan installer `.exe`. Installer memasang Microsoft WebView2 bila belum ada, dan langkah itu membutuhkan internet.
- Versi portable ada di berkas `.zip`. Versi ini juga membutuhkan WebView2.
- Installer belum ditandatangani secara digital, jadi Windows SmartScreen dapat menampilkan peringatan. Cocokkan berkas dengan `SHA256SUMS` sebelum menjalankannya.
- Data tersimpan di `%AppData%\DBNyawit`.

## Koneksi

- Pilih `New connection`, isi host, port, user, dan password, lalu tekan `Test connection`. Pengujian tidak menyimpan apa pun.
- `Save password` menyimpan password di keyring sistem, tidak pernah di berkas biasa.
- Tab `SSL/TLS`: bawaannya koneksi terenkripsi dan sertifikat diperiksa. Bila server memakai CA sendiri, pilih berkas PEM di `CA certificate`.
- Pilihan di `Old servers` memperlemah enkripsi untuk satu profil saja. Pakai hanya bila server tidak bisa ditingkatkan.
- Tab `SSH`: pada koneksi pertama, aplikasi menampilkan sidik jari server SSH. Cocokkan dengan administrator server sebelum menyetujui. Bila sidik jari berubah, koneksi ditolak.
- SQL Server dengan named instance membutuhkan layanan SQL Server Browser di port UDP 1434.
- `File`, `Export connections…` memindahkan profil ke komputer lain tanpa password.

### Mode read-only

- Profil `Production` otomatis read-only. Perintah yang mengubah data, dan perintah yang tidak bisa dipastikan aman, ditolak sebelum dikirim.
- Untuk menulis, buka kunci dengan mengetik nama yang diminta. Izin berlaku 15 menit dan hilang saat aplikasi ditutup.
- Mode ini pagar tambahan, bukan pengganti hak akses database. Untuk jaminan, pakai akun database yang memang hanya bisa membaca.

## Menulis dan menjalankan SQL

- `Ctrl+Enter` menjalankan teks yang dipilih, atau perintah di posisi kursor. `Ctrl+Shift+Enter` menjalankan seluruh skrip.
- Skrip memahami `GO` untuk SQL Server dan `DELIMITER` untuk MySQL. Bila batas perintah tidak jelas, misalnya tanda kutip yang tidak ditutup, tidak ada yang dijalankan.
- Setiap tab SQL punya sesi sendiri. Tabel sementara, variabel sesi, dan transaksi tidak tercampur dengan tab lain.
- `Auto-commit` dapat diganti menjadi transaksi manual. Saat menutup tab dengan transaksi terbuka, Anda diminta memilih commit atau rollback.
- `Stop` meminta server menghentikan perintah. Bila hasil akhirnya tidak bisa dipastikan, statusnya `unknown outcome`: periksa data lebih dulu sebelum mengulang.
- Hasil dibatasi 1.000 baris per query dan ditandai bila terpotong. Batas ini tidak mengubah SQL Anda. Gunakan `Export…` untuk mengambil semua baris.
- `Show estimated plan` tidak menjalankan query.

## Tabel

- Klik ganda sebuah tabel untuk membuka datanya. Halaman, filter, dan urutan dikerjakan oleh server.
- Ubah sel dengan klik ganda atau `F2`, tandai baris untuk dihapus dengan `Delete`, dan tambah baris dengan `Add row`. Tidak ada yang tersimpan sampai Anda menekan `Review and save`.
- Semua perubahan disimpan sekaligus atau tidak sama sekali. Bila orang lain sudah mengubah baris yang sama, penyimpanan ditolak.
- Tabel tanpa primary key atau unique key hanya bisa dibaca.
- Tab `Structure` menampilkan kolom, index, foreign key, check constraint, dan trigger. Perubahan struktur selalu menampilkan SQL lebih dulu.
- MySQL dan MariaDB langsung menyimpan setiap perintah DDL. Perubahan struktur di sana tidak bisa di-rollback.

## Import dan export

- Export: CSV, TSV, JSON, Excel, dan SQL. Berkas baru muncul dengan nama akhirnya setelah export selesai.
- Teks yang diawali `=`, `+`, `-`, atau `@` diamankan di CSV supaya tidak dijalankan sebagai rumus oleh Excel. Pilihan ini bisa dimatikan.
- Angka lebih dari 15 digit ditulis ke Excel sebagai teks, karena Excel membulatkan angka sepanjang itu.
- Import: CSV, TSV, JSON, dan Excel ke tabel yang sudah ada. `Check only` memeriksa berkas tanpa menulis.
- `Run SQL file…` menjalankan berkas besar tanpa membukanya di editor. Seluruh berkas diperiksa dulu sebelum perintah pertama dijalankan.
- Export SQL bukan pengganti backup. User, hak akses, dan jadwal tidak ikut.

## Pintasan

- `Ctrl+Shift+P` mencari perintah, tabel, dan query tersimpan. `Ctrl+Space` menyarankan nama tabel dan kolom.
- Semua pintasan ada di `View`, `Keyboard shortcuts`, dan dapat diganti di sana.

## Privasi

- Riwayat hanya mencatat waktu, database, durasi, dan hasil. Teks SQL baru disimpan bila Anda menyalakan `Keep SQL text in history`.
- Hasil query tidak disimpan ke disk, kecuali yang Anda export.
- `Copy diagnostics` di `Settings` menyalin versi dan jenis sistem, tanpa nama, host, atau SQL.

## Bila ada masalah

- **Password diminta terus**: layanan keyring tidak berjalan atau terkunci.
- **The server certificate is not signed by a trusted authority**: pasang CA server di tab `SSL/TLS`. Jangan mematikan pemeriksaan untuk server produksi.
- **Named instance tidak ditemukan**: pastikan SQL Server Browser berjalan dan UDP 1434 terbuka, atau isi port secara langsung.
- **Log**: ada di folder data aplikasi. Log tidak berisi password, SQL, atau isi tabel.
