# Changelog

Mulai 1.0.0-rc.5 catatan ini ditulis dalam bahasa Indonesia, karena tampil juga di aplikasi waktu ada versi baru.

## 1.0.0, 2026-12-29

Rilis resmi pertama. DBNyawit adalah aplikasi desktop ringan buat MySQL, MariaDB, dan SQL Server: menulis SQL, mengubah isi dan struktur tabel, serta import dan export. Gratis, open source, tanpa akun, dan tanpa telemetri.

**Buat pengguna Windows:** aplikasinya sudah dibangun dan sebagian sudah diuji, tapi belum pernah dijalankan di Windows 10 atau 11 asli. Kalau ada yang aneh, laporkan lewat Issues.

Yang baru sejak 1.0.0-rc.5:

- **Urungkan simpanan.** Salah simpan di tabel? Klik `Urungkan`, isi lamanya kembali. SQL-nya ditampilkan dulu, dan kalau barisnya sudah diubah orang lain, tidak ada yang disentuh. Berlaku buat perubahan lewat tabel, sampai DBNyawit ditutup.
- **Kebun koneksi.** Halaman awal menyapa kamu dan menampilkan satu pohon sawit per koneksi, yang berbuah kalau tersambung. Di bawahnya ada jumlah query 7 hari terakhir, tabel langganan, dan query tersimpan.
- **Salin buat WhatsApp.** Klik kanan hasil query, lalu tabelnya jadi gambar yang tinggal ditempel di chat atau disimpan sebagai PNG.
- **Error bahasa manusia.** Di bawah pesan error dari server ada artinya dan cara membetulkannya. Penjelasannya sudah ada di aplikasi, jadi tidak ada yang dikirim ke internet.
- **Rakit query.** Pilih tabel, klik tabel yang nyambung, centang kolomnya, dan `JOIN`-nya tertulis sendiri. SQL-nya terlihat terus, lengkap dengan artinya. Ada peringatan kalau angkanya bisa terhitung dobel. Tabelnya boleh dari database lain, asal di server yang sama.
- Di editor, setelah mengetik `JOIN`, sarannya langsung lengkap sampai `ON` kalau tabelnya punya foreign key.
- Huruf yang diketik cepat tepat setelah lompat ke baris jauh (misalnya `Ctrl+End`) tidak lagi hilang.
- Tulisan `Memuat…` tidak lagi sesekali nyangkut padahal datanya sudah siap.
- Dialog lebar tidak lagi terpotong di jendela kecil.

## 1.0.0-rc.5, 2026-12-29

- Menu Tampilan punya `Cek pembaruan…`. DBNyawit menanyakan rilis terbaru ke GitHub cuma waktu kamu klik, lalu membuka unduhannya di browser.
- Baris di tabel tanpa primary key sekarang bisa diubah dan dihapus. DBNyawit minta kamu memilih kolom acuan, dan pilihan itu tidak mengubah tabelnya.
- Tabel dikunci selama perubahan disimpan. Dulu perubahan yang kamu buat di saat itu bisa hilang tanpa pemberitahuan.
- Kalau sebuah dialog dibuka tepat setelah menutup tab SQL, ketikanmu tidak lagi nyasar ke editor di belakangnya.

## 1.0.0-rc.4, 2026-12-29

- Rows of a table without a primary key or unique key can be changed. The first edit asks which columns tell the rows apart. The choice lasts until DBNyawit closes and does not touch the table. A key that fits several rows is refused when saving.
- The source code is released under the MIT licence.
- Fixed: a dialog opened right after closing a SQL tab could lose the keyboard to the editor behind it, so that typing changed the SQL text.
- The frontend builds on Windows: two modules differed from others only in the case of their names.

## 1.0.0-rc.3, 2026-12-29

- Fixed: on a scaled display, dragging the edge of the left panel stored a fraction of a pixel. From then on no setting was saved, and each attempt showed an error.
- The same notice is shown once instead of several times.
- The last message that was still in English is now Indonesian.

## 1.0.0-rc.2, 2026-12-29

- New logo: an oil palm whose trunk is three data discs, as the application icon, in the menu bar and on the start screen. Files and usage guide in design/logo/kit.
- New colours: palm green as the primary colour, with a light and a dark theme derived from it.
- The interface, error messages, dialogs, installer and user guide are now in informal Indonesian. Numbers and dates follow Indonesian notation.
- Fixed: a SQL Server that signs its own certificate could be unreachable by chance, because of a negative serial number in that certificate.
- Large SQL files are recognised by an error code instead of by the text of the message.

## 1.0.0-rc.1, 2026-12-28

First release candidate.

- Connections to MySQL, MariaDB and SQL Server with verified TLS, SSH tunnels, named instances, groups, environments, and passwords in the system credential store.
- Explorer with lazy loading, search, favourites and recent objects.
- SQL editor with completion, formatting, snippets, scripts with `GO` and `DELIMITER`, cancellation, several result sets, transactions per tab, history and saved queries.
- Table browsing with server-side paging, filters and sorting. Edits are reviewed, saved as one transaction and checked for conflicts.
- Table designer with a SQL preview.
- Export to CSV, JSON, Excel and SQL. Import from CSV, JSON and Excel. SQL files of any size run without opening them.
- Estimated plans, server sessions, and a diagram of declared foreign keys.
- Packages: `.deb` and `.tar.gz` for Linux, installer and `.zip` for Windows, with checksums and licences.

Open before 1.0.0: a run on real Windows, the memory target, and the comparison with DBeaver. See docs/known-limitations.md.
