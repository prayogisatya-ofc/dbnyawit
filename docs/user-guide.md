# Panduan DBNyawit

DBNyawit itu aplikasi desktop buat MySQL, MariaDB, dan SQL Server. Semua data aplikasi disimpan di komputer kamu. Tidak ada akun dan telemetri. DBNyawit cuma menghubungi server database kamu, dan GitHub kalau kamu menekan `Cek pembaruan`.

## Pemasangan

### Ubuntu 22.04, 24.04, dan turunannya

- Pasang dengan `sudo apt install ./dbnyawit_VERSI_amd64.deb`. GTK 3 dan WebKitGTK 4.1 ikut terpasang.
- Buat menyimpan password, komputer perlu layanan keyring seperti GNOME Keyring atau KWallet. Kalau tidak ada, password ditanyakan tiap sesi.
- Hapus dengan `sudo apt remove dbnyawit`. Data di `~/.config/DBNyawit` tidak ikut terhapus.

### Windows 10 dan 11

- Jalankan installer `.exe`. Kalau Microsoft WebView2 belum ada, installer memasangnya, dan itu butuh internet.
- Versi portable ada di file `.zip`. Versi ini juga butuh WebView2.
- Installer belum ditandatangani secara digital, jadi Windows SmartScreen bisa memunculkan peringatan. Cocokkan filenya dengan `SHA256SUMS` sebelum dijalankan.
- Data tersimpan di `%AppData%\DBNyawit`.

### Memperbarui

- Pilih `Tampilan`, lalu `Cek pembaruan…`. Kalau ada versi baru, kamu bisa langsung mengunduhnya lewat browser.
- Di Ubuntu, tutup DBNyawit lalu jalankan `sudo apt install ./NAMA_FILE.deb` dari folder unduhan. Di Windows, tutup DBNyawit lalu jalankan installernya.
- Koneksi, password, dan pengaturan tetap ada.
- Versi kandidat (ada `rc` di nomornya) ditawari kandidat berikutnya juga. Versi final cuma ditawari versi final.

## Koneksi

- Pilih `Koneksi baru`, isi host, port, user, dan password, lalu tekan `Tes koneksi`. Tes ini tidak menyimpan apa pun.
- `Simpan password di penyimpanan kredensial sistem` menaruh password di keyring, tidak pernah di file biasa.
- Tab `SSL/TLS`: bawaannya koneksi terenkripsi dan sertifikat dicek. Kalau server pakai CA sendiri, pilih file PEM-nya di `Sertifikat CA (PEM)`.
- Pilihan di `Server lama` melemahkan enkripsi untuk satu profil saja. Pakai cuma kalau servernya memang tidak bisa di-upgrade.
- Tab `SSH tunnel`: waktu pertama menyambung, aplikasi menampilkan fingerprint server SSH. Cocokkan dengan admin servernya sebelum setuju. Kalau fingerprintnya berubah, koneksi ditolak.
- SQL Server dengan named instance butuh layanan SQL Server Browser di port UDP 1434.
- `File`, `Export koneksi…` memindahkan profil ke komputer lain tanpa password.

### Mode hanya baca

- Profil `Production` otomatis hanya baca. Perintah yang mengubah data, atau yang belum pasti aman, ditolak sebelum dikirim ke server.
- Kalau memang mau menulis, buka kuncinya dengan mengetik nama yang diminta. Berlaku 15 menit dan hilang waktu aplikasi ditutup.
- Mode ini cuma pagar tambahan, bukan pengganti hak akses database. Biar benar-benar aman, pakai akun database yang memang cuma bisa membaca.

## Halaman awal

- Kalau tidak ada tab yang terbuka, kamu melihat kebun koneksi: satu pohon sawit untuk tiap koneksi. Pohon yang berbuah sedang tersambung. Klik pohonnya buat menyambung, atau buat membuka tab SQL kalau sudah tersambung.
- `Panen 7 hari` menghitung query dari riwayat di komputermu. Kalau riwayat dihapus, hitungannya mulai lagi dari nol.

## Rakit query

Lupa cara menulis `JOIN`? Buka `Rakit query` dari halaman awal, menu `Query`, atau klik kanan sebuah tabel.

- Pilih tabel pokoknya dulu. Tabel lain yang punya foreign key ke sana muncul sebagai tombol, tinggal diklik.
- Pilih apa yang terjadi pada baris yang tidak punya pasangan. `Semua orders, walau tidak punya customers` jadi `LEFT JOIN`. `Cuma orders yang punya customers` jadi `INNER JOIN`.
- Centang kolom yang mau dilihat. Di sebelah kolom bisa dipilih `jumlahkan`, `hitung ada berapa`, dan lainnya. Kolom yang tidak diringkas jadi kelompoknya.
- SQL-nya selalu terlihat di kanan. `Panen hasilnya` menjalankannya di tab baru, `Taruh di editor` cuma membukanya.
- Tabel tanpa foreign key ditambah lewat `Tabel lain…`. Kalau DBNyawit menebak kolom sambungannya dari nama, ada tanda `tebakan, cek dulu`.
- Tabel dari database lain di server yang sama juga bisa: klik `Tabel lain…`, lalu ganti databasenya. Tabel dari server atau koneksi yang berbeda tidak bisa digabung, karena satu query cuma dikerjakan satu server.
- Perhatikan peringatan berwarna kuning. Contohnya, total bisa terhitung dobel kalau satu pesanan ditempeli banyak barang.

## Menulis dan menjalankan SQL

- `Ctrl+Enter` menjalankan teks yang dipilih, atau perintah di posisi kursor. `Ctrl+Shift+Enter` menjalankan seluruh skrip.
- Skrip mengerti `GO` untuk SQL Server dan `DELIMITER` untuk MySQL. Kalau batas perintahnya tidak jelas, misalnya ada tanda kutip yang belum ditutup, tidak ada yang dijalankan.
- Tiap tab SQL punya sesi sendiri. Tabel sementara, variabel sesi, dan transaksi tidak tercampur dengan tab lain.
- `Auto-commit` bisa diganti jadi transaksi manual. Waktu menutup tab yang transaksinya masih terbuka, kamu diminta pilih commit atau rollback.
- `Stop` meminta server menghentikan perintah. Kalau hasil akhirnya tidak bisa dipastikan, statusnya `Hasil belum pasti`. Cek datanya dulu sebelum mengulang.
- Hasil dibatasi 1.000 baris per query dan ditandai kalau terpotong. Batas ini tidak mengubah SQL kamu. Pakai `Export…` kalau butuh semua baris.
- `Lihat perkiraan plan` tidak menjalankan query.
- Setelah mengetik `JOIN` dan spasi, tabel yang punya foreign key ditawarkan lengkap dengan `ON`-nya.
- Pesan error dari server tetap ditampilkan apa adanya, biasanya bahasa Inggris. Untuk error yang sering muncul, DBNyawit menambahkan artinya di bawahnya.

## Tabel

- Klik dua kali sebuah tabel buat membuka datanya. Halaman, saringan, dan urutan dikerjakan server.
- Ubah sel dengan klik dua kali atau `F2`, tandai baris buat dihapus dengan `Delete`, dan tambah baris dengan `Tambah baris`. Belum ada yang tersimpan sampai kamu tekan `Cek dan simpan`.
- Semua perubahan disimpan sekaligus atau tidak sama sekali. Kalau orang lain sudah mengubah baris yang sama, penyimpanan ditolak.
- Salah simpan? Klik `Urungkan` di atas tabel, cek SQL-nya, lalu setujui. Bisa berkali-kali, dari simpanan paling akhir.
  - Cuma buat perubahan yang kamu simpan lewat tabel, bukan yang lewat SQL atau import. Isi lamanya disimpan di memori dan hilang waktu DBNyawit ditutup.
  - Kalau barisnya sudah diubah orang lain, tidak ada yang dikembalikan.
  - Baris di tabel lain yang ikut terhapus karena foreign key tidak ikut kembali. DBNyawit memberi tahu kalau itu mungkin terjadi.
  - Kalau sebuah simpanan tidak bisa diurungkan, alasannya langsung muncul setelah disimpan.
- Tabel tanpa primary key atau unique key juga bisa diubah. Begitu kamu mengubah atau menghapus baris, DBNyawit minta kamu memilih kolom acuan, yaitu kolom yang isinya membedakan tiap baris.
  - Pilihan itu berlaku sampai DBNyawit ditutup, dan bisa diganti lewat tombol `Acuan` di atas tabel. Struktur tabel di server tidak diubah.
  - Waktu menyimpan, DBNyawit menghitung dulu baris yang acuannya sama. Kalau lebih dari satu, tidak ada yang disimpan dan kamu diminta memilih lagi.
  - Dua baris yang isinya persis sama tidak bisa dibedakan, jadi tidak bisa diubah dari sini. Pakai SQL buat itu.
  - Tanpa index di kolom acuan, server harus membaca seluruh tabel untuk tiap baris yang disimpan dan bisa menguncinya sebentar. Hati-hati di tabel besar yang sedang dipakai orang lain.
- Tab `Struktur` menampilkan kolom, index, foreign key, check constraint, dan trigger. Perubahan struktur selalu menampilkan SQL-nya dulu.
- MySQL dan MariaDB langsung menyimpan tiap perintah DDL. Perubahan struktur di sana tidak bisa di-rollback.

## Import dan export

- Klik kanan hasil query atau tabel, lalu `Salin buat WhatsApp…`, buat menjadikannya gambar. Satu gambar memuat maksimal 50 baris dan 12 kolom. Pilih dulu selnya kalau cuma mau sebagian. Cek pratinjaunya sebelum mengirim, karena gambar di chat tidak bisa ditarik dari HP orang.
- Export: CSV, TSV, JSON, Excel, dan SQL. File baru muncul dengan nama akhirnya setelah export selesai.
- Teks yang diawali `=`, `+`, `-`, atau `@` diamankan di CSV supaya tidak dijalankan sebagai rumus oleh Excel. Pilihan ini bisa dimatikan.
- Angka lebih dari 15 digit ditulis ke Excel sebagai teks, soalnya Excel membulatkan angka sepanjang itu.
- Import: CSV, TSV, JSON, dan Excel ke tabel yang sudah ada. `Cek saja` memeriksa file tanpa menulis apa pun.
- `Jalankan file SQL…` menjalankan file besar tanpa membukanya di editor. Seluruh file dicek dulu sebelum perintah pertama dijalankan.
- Export SQL bukan pengganti backup. User, hak akses, dan jadwal tidak ikut.

## Pintasan

- `Ctrl+Shift+P` mencari perintah, tabel, dan query tersimpan. `Ctrl+Space` menyarankan nama tabel dan kolom.
- Semua pintasan ada di `Tampilan`, `Pintasan keyboard`, dan bisa kamu ganti di sana.

## Privasi

- Riwayat cuma mencatat waktu, database, durasi, dan hasil. Teks SQL baru disimpan kalau kamu menyalakan `Simpan teks SQL di riwayat`.
- Hasil query tidak disimpan ke disk, kecuali yang kamu export. Isi lama buat `Urungkan` cuma ada di memori.
- `Salin info diagnostik` di `Pengaturan` menyalin versi dan jenis sistem, tanpa nama, host, atau SQL.

## Kalau ada masalah

- **Password ditanyakan terus**: layanan keyring tidak jalan atau terkunci.
- **Sertifikat server tidak ditandatangani otoritas yang dipercaya**: pasang CA server di tab `SSL/TLS`. Jangan matikan pengecekan untuk server production.
- **Named instance tidak ketemu**: pastikan SQL Server Browser jalan dan UDP 1434 terbuka, atau isi portnya langsung.
- **Log**: ada di folder data aplikasi. Log tidak berisi password, SQL, atau isi tabel.
