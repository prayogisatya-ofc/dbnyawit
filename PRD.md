# Product Requirements Document (PRD) — QueryKit

> Database client desktop yang ringan, cepat, modern, dan praktis untuk MySQL, MariaDB, dan Microsoft SQL Server.

| Atribut | Detail |
| --- | --- |
| Nama produk sementara | QueryKit |
| Versi dokumen | 1.0 |
| Status | Proposed — siap dijadikan acuan implementasi |
| Tanggal | 28 Desember 2026 |
| Target produk | Desktop database client, local-first |
| Target platform | Windows 10/11 x64 dan Linux x64 |
| Stack utama | Go + Wails + React + TypeScript |
| Bahasa antarmuka awal | English (struktur i18n disiapkan untuk Bahasa Indonesia) |
| Referensi kategori | DBeaver, HeidiSQL, Beekeeper Studio, dan database clients lain — bukan replika UI |
| Intended audience | Product owner, developer, AI coding agent, QA, dan maintainer |

**Prioritas:** keamanan data → fungsi inti yang benar → responsivitas → kenyamanan pengguna → fitur tambahan. Nama, skema versi release, dan target numerik adalah keputusan desain sementara, bukan hasil pengujian atau merek yang telah diperiksa ketersediaannya.

---

## 1. Executive summary

QueryKit adalah aplikasi desktop untuk menghubungkan, menjelajahi, mengelola, dan menjalankan SQL pada database. Produk berfokus pada kebutuhan developer sehari-hari, khususnya ketika bekerja dengan beberapa database lokal maupun remote, termasuk server development dan production.

QueryKit ingin memberikan pengalaman yang lebih ringkas dibandingkan database manager universal. Aplikasi tidak mengejar dukungan puluhan engine, marketplace plugin, atau ekosistem enterprise sejak awal. Keunggulan yang dituju adalah waktu buka aplikasi yang pendek, penggunaan resource terkendali, UI yang sederhana, akses objek database cepat, dan pengerjaan query yang nyaman.

Aplikasi harus dapat digunakan sepenuhnya tanpa akun QueryKit, subscription, server aplikasi, internet untuk fitur inti, maupun telemetry. Koneksi ke database tetap membutuhkan akses jaringan atau tunnel sesuai lokasi server.

### 1.1 Problem statement

- Aplikasi manajemen database yang terlalu umum bisa memuat fitur yang tidak diperlukan pengguna.
- Beberapa aplikasi memakai runtime besar atau UI padat sehingga terasa berat pada laptop developer.
- Developer sering berpindah antara database MySQL/MariaDB dan SQL Server.
- Koneksi SQL Server legacy memerlukan penanganan kompatibilitas dan error TLS yang jelas.
- Pekerjaan database bukan hanya membaca data: pengguna perlu mengedit tabel, menjalankan script, memeriksa struktur, mengelola transaksi, dan mengekspor data.
- Risiko salah menjalankan query ke production harus dikurangi dengan pemisahan koneksi dan guardrail yang nyata.
- File SQL besar, hasil query besar, dan pekerjaan yang lama harus dapat ditangani tanpa membuat UI berhenti merespons.

### 1.2 Product vision

> Satu workspace desktop sederhana untuk bekerja dengan database secara cepat, transparan, aman, dan nyaman.

### 1.3 Product principles

1. **Local-first:** data pengguna, konfigurasi, query, dan file berada di perangkat pengguna.
2. **Fast by design:** lazy loading, pagination, bounded buffering, virtualisasi, dan I/O asinkron sejak fase pertama.
3. **Database correctness:** SQL, data type, transaction, error, dan metadata tidak boleh disamakan secara keliru lintas engine.
4. **Safe defaults:** koneksi terenkripsi dan tervalidasi bila didukung; read-only dan peringatan production mudah dikendalikan.
5. **No unnecessary UI:** setiap elemen layar memiliki fungsi navigasi atau tindakan yang jelas.
6. **Predictable behavior:** pengguna mengetahui server, database, schema, session, status transaksi, dan efek tindakan sebelum mengeksekusi perubahan.
7. **Maintainable:** dependency terpilih, modular, typed API, dokumentasi, dan integration test.
8. **Honest performance:** klaim lebih ringan atau cepat dibandingkan DBeaver hanya boleh berdasarkan pengukuran apple-to-apple.

---

## 2. Pengguna, kebutuhan, dan alur kerja

| Persona | Kebutuhan |
| --- | --- |
| Backend developer | Menjalankan query, memeriksa data, mengedit tabel, melihat schema, menguji migration |
| Full-stack developer | Berpindah koneksi lokal/remote dan membuka file SQL dengan cepat |
| IT support / application support | Memeriksa data, error, dan kondisi database tanpa perubahan yang tidak disengaja |
| Database administrator ringan | Memeriksa metadata, DDL, index, session aktif, backup/restore sesuai izin |
| Developer sistem legacy | Menghubungkan database versi lama dan baru dengan konfigurasi driver yang terpisah |

### 2.1 User journey utama

1. Jalankan aplikasi → workspace kosong atau sesi sebelumnya dipulihkan.
2. Buat koneksi → pilih engine, isi host, port, autentikasi, database, opsi TLS/tunnel → Test Connection.
3. Simpan profil → connect → objek database dimuat saat tree dibuka.
4. Buka tabel atau SQL editor → pastikan konteks server/database benar.
5. Jalankan query, pilih sebagian script, cancel, atau lihat hasil dan pesan server.
6. Edit data melalui grid atau SQL → review perubahan → apply → commit/rollback jika relevan.
7. Simpan query sebagai file SQL atau export result → tutup workspace dengan penanganan transaksi dan unsaved changes yang aman.

---

## 3. Scope, rilis, dan prioritas

Prioritas menggunakan **P0** (release blocker), **P1** (fungsi penting versi 1.0), **P2** (setelah core stabil), dan **Out of Scope**.

| Modul | MVP stabil (P0) | Versi 1.0 (P1) | Roadmap (P2) |
| --- | --- | --- | --- |
| Koneksi | CRUD profil, test, connect/disconnect, SQL auth, TLS, read-only | SSH tunnel, named instance/advanced auth sesuai kemampuan driver, import/export profil tanpa secret | SSO/Entra atau metode autentikasi lanjutan |
| Explorer | Database/schema/tabel/view/kolom/key/index | Trigger, procedure, function, definisi objek, refresh/search | Metadata dependency graph |
| SQL editor | Run selection/current statement/script, cancel, file SQL, multi-tab, history minimal, result grid | Autocomplete, formatter, multiple result sets, saved queries, transaction controls, plan viewer dasar | Snippets lanjutan dan session sharing non-secret |
| Data viewer | Baca, paging, sort, filter, copy | Insert/update/delete dengan review SQL, edit TEXT/JSON/BLOB, export pilihan | Compare rows lintas koneksi |
| Table designer | Lihat structure dan DDL | Create/alter/drop, constraints dan indexes dengan preview | Schema compare dan draft migration |
| Import/export | CSV export streaming, save SQL | CSV/JSON/Excel dan SQL sesuai engine, SQL dump import bertahap | Cross-engine data transfer |
| Workspace | Tab, panel, tema, shortcut, settings | Layout persist, recovery, favorites, command palette | Pengaturan workspace yang dapat dibagikan |
| Administrasi | Informasi koneksi dan server version | Process/session monitor dasar, ERD dari foreign key | Backup/restore lanjutan dan schema diff |
| Distribusi | Build Windows dan Linux, smoke test | Installer, paket Linux, dokumentasi, CI release | Auto-update yang tervalidasi |

**MVP bukan sekadar prototype:** semua fungsi P0 wajib bekerja pada database nyata. Versi 1.0 adalah produk awal yang cukup lengkap untuk pekerjaan harian. Jangan menahan MVP untuk menyelesaikan P2.

### 3.1 Out of scope versi 1.0

- PostgreSQL, SQLite sebagai target koneksi pengguna, Oracle, MongoDB, Redis, dan engine lain.
- Cloud sync, akun, kolaborasi realtime, subscription, plugin marketplace, dan AI assistant.
- Replikasi DBeaver secara visual maupun dukungan seluruh fitur enterprise-nya.
- Database engine sendiri, manajemen cluster tingkat lanjut, dan tooling DBA menyeluruh.
- Menyalin credential, query history, data pasien, atau hasil query ke server pihak ketiga.
- Menjanjikan restore lintas engine dari SQL dump arbitrer.

SQLite internal untuk konfigurasi aplikasi bukan fitur koneksi database SQLite untuk pengguna.

---

## 4. Platform dan kompatibilitas

### 4.1 Sistem operasi

| Platform | Target | Distribusi awal |
| --- | --- | --- |
| Windows | 10/11 x64 | Installer .exe; portable bila layak |
| Linux | Ubuntu 22.04/24.04 atau distro berbasis Ubuntu yang kompatibel, termasuk Zorin OS | .deb dan/atau AppImage sesuai hasil pengujian |
| Linux lainnya | Best effort setelah validasi dependency WebView | Paket tambahan setelah demand nyata |

Gunakan WebView sistem melalui Wails. Dokumentasikan dependency sistem Windows (WebView2) dan Linux (GTK/WebKitGTK sesuai versi Wails yang dipilih). Build dan smoke-test pada OS masing-masing; jangan menganggap satu binary Linux berjalan di semua distro. Pilih rilis Wails stabil yang kompatibel dengan baseline Linux—jika baseline tidak dapat dipenuhi, keputusan perubahan minimum OS harus dicatat.

### 4.2 Database engine

| Engine | Versi sasaran | Catatan |
| --- | --- | --- |
| MySQL | 5.7, 8.0, 8.4 | Versi 5.7 adalah target legacy; validasi versi driver yang kompatibel |
| MariaDB | 10.6, 10.11, 11.x | Gunakan adapter keluarga MySQL dengan capability checks |
| SQL Server | 2014, 2016, 2017, 2019, 2022 | 2014 prioritas legacy khusus; uji koneksi, TLS, tipe TEXT/NTEXT, query paging, metadata |
| SQL Server Express | Versi yang lolos matrix | Named instance dan dynamic port diuji terpisah |

Angka di atas merupakan **target kompatibilitas**, bukan klaim support yang telah terverifikasi. Publikasikan compatibility matrix berisi Tested / Partial / Unsupported, driver version, OS, test date, dan batasan. Jangan menjanjikan support legacy sebelum integration test berhasil. Jangan menurunkan enkripsi global untuk mengatasi server lama; sarankan patch/server upgrade terlebih dahulu.

### 4.3 Proof of concept teknis (release gate awal)

Sebelum mengembangkan seluruh UI, buat aplikasi CLI kecil untuk:

- Koneksi MySQL, MariaDB, SQL Server 2014 dan 2022 dengan database test yang diizinkan.
- Test Connection, version detection, metadata, SELECT, parameterized write, transaction, cancel, multiple result sets, dan pagination.
- Pengujian TLS dengan sertifikat valid dan certificate error (tidak auto-bypass).
- Lossless conversion untuk BIGINT, DECIMAL, BINARY/VARBINARY, Unicode, DATETIME/DATETIME2, NULL, TEXT/NTEXT.
- Build shell Wails minimal pada Windows dan Linux.

Jika SQL Server 2014 memerlukan konfigurasi legacy yang belum aman atau driver tidak kompatibel, tandai partial/unsupported dan dokumentasikan; jangan menyembunyikan kegagalan. SQL Server 2014 yang masih digunakan pengguna harus diuji hanya pada environment authorized non-production atau fixture yang setara.

---

## 5. Functional requirements

Setiap requirement mempunyai ID untuk tracing ke test dan issue tracker.

### 5.1 Connection manager — CON

| ID | Prioritas | Requirement |
| --- | --- | --- |
| CON-01 | P0 | Create, edit, duplicate, delete, search, dan group connection profile |
| CON-02 | P0 | Engine, profile name, host, port, default database, user, password, connect/query timeout, environment, warna koneksi |
| CON-03 | P0 | Test Connection tanpa menyimpan secret sementara; tampilkan engine/version, status, latency, dan pesan error yang sanitized |
| CON-04 | P0 | Connect/disconnect beberapa profil sekaligus; status disconnected/connecting/connected/error |
| CON-05 | P0 | Simpan konfigurasi local; password disimpan hanya bila pengguna memilih Save password dan secure credential store tersedia |
| CON-06 | P0 | TLS dengan validasi certificate/hostname secara default; custom CA bila driver mendukung |
| CON-07 | P0 | Per-profile read-only dan environment Development/Staging/Production/Custom; production default read-only |
| CON-08 | P0 | Reconnect untuk session idle/read aman saja; jangan pernah mengulang write, COMMIT, atau batch yang outcome-nya tidak diketahui |
| CON-09 | P1 | SSH tunnel dengan host-key verification, fingerprint review, key/passphrase atau password; local ephemeral port dan cleanup |
| CON-10 | P1 | Dukungan named instance SQL Server dan advanced auth yang diuji; method yang tidak kompatibel pada OS disembunyikan/ditandai |
| CON-11 | P1 | Export/import profil tanpa credentials, dan duplicate dengan secret tidak tersalin secara default |
| CON-12 | P1 | Connection configuration advanced yang dipetakan dan divalidasi per engine; tidak menyimpan raw secret di UI logs |

**Connection dialog:**
- Tab General: name, engine, host, port (3306/1433 default, editable), default database, authentication.
- Tab SSL/TLS: encryption, CA, server name, diagnosis, warning opsi yang berisiko. Default modern aman; jangan silent downgrade.
- Tab SSH (P1): bastion, port, username, auth, key file, verified fingerprint.
- Tab Advanced: timeout, pool limit, driver-specific supported options.
- Test Connection, Save, Connect, Cancel.
- Password masked; Copy/Reveal hanya dengan tindakan pengguna.

**Acceptance:** koneksi salah tidak crash; profile dapat digunakan kembali setelah restart; password tidak terdapat di SQLite dalam plaintext, logs, error, dump, atau export. Gagal secure store → minta password setiap sesi, bukan fallback plaintext.

### 5.2 Database explorer — EXP

| ID | Prioritas | Requirement |
| --- | --- | --- |
| EXP-01 | P0 | Tree navigation hierarchical per koneksi |
| EXP-02 | P0 | Lazy-load child nodes saat expand, cache metadata per connection/database/schema |
| EXP-03 | P0 | List/inspect databases, schemas, tables, views, columns, indexes, primary/foreign keys, nullability, data type |
| EXP-04 | P0 | Refresh node/subtree, reconnect, disconnect, expand/collapse, quick search pada tree |
| EXP-05 | P0 | Double-click table/view membuka data viewer; context menu open, structure, generate SELECT, copy name |
| EXP-06 | P1 | Stored procedures, functions, triggers, definitions, constraints, sequences bila didukung, object comments |
| EXP-07 | P1 | Generate engine-specific SELECT/INSERT/UPDATE/DELETE dan object DDL yang dapat disimpan sebagai SQL |
| EXP-08 | P1 | Favorites, recently opened objects, search object names lintas metadata melalui action yang dibatasi |
| EXP-09 | P1 | Invalidate cache setelah DDL, reconnect, explicit refresh, atau metadata error; stale indicator bila perlu |

**Hierarchy contoh:**
- MySQL/MariaDB → Connection → Database (schema) → Tables / Views / Procedures / Functions → Object.
- SQL Server → Connection → Database → Schema → Tables / Views / Procedures / Functions → Object.
- Jangan menyamakan MySQL database/schema dengan SQL Server database/schema.
- Metadata harus menggunakan information_schema/system catalog yang tepat per engine, dan permission failure tidak menghapus data cache secara diam-diam. Fitur yang tidak didukung dimatikan dengan alasan yang jelas.

### 5.3 SQL editor dan execution engine — SQL

| ID | Prioritas | Requirement |
| --- | --- | --- |
| SQL-01 | P0 | Editor syntax highlighting sesuai dialect, line number, selection, undo/redo, search/replace, indentation |
| SQL-02 | P0 | Multi-tab, uncached/unsaved state, rename tab, close confirmation, koneksi/database/schema context per tab |
| SQL-03 | P0 | Execute selection, current statement, dan entire script sebagai aksi yang berbeda |
| SQL-04 | P0 | Execute asynchronous dan cancellable dengan query ID; no UI freeze |
| SQL-05 | P0 | Hasil SELECT, DML affected rows jika driver menyediakan, messages, error detail, elapsed time |
| SQL-06 | P0 | Query history lokal minimal: timestamp, context, duration, outcome; SQL text history opt-in dan dapat dihapus |
| SQL-07 | P0 | Query tanpa active connection tidak dijalankan; backend memvalidasi target session dan hak baca/tulis |
| SQL-08 | P0 | Parser batch aware: SQL Server GO sebagai batch separator; MySQL DELIMITER directives; awareness quote/comments/dialect |
| SQL-09 | P0 | Stop on error default untuk script; error menampilkan batch/statement dan lokasi yang dapat ditentukan |
| SQL-10 | P1 | Multi-result sets termasuk procedure/batch; per-result grid, messages dan progress |
| SQL-11 | P1 | Autocomplete keyword, database/schema, table, column (metadata + context), manual trigger |
| SQL-12 | P1 | Dialect-aware SQL formatter, tidak mengubah literal dan semantik; jika parsing unsupported, tampilkan error |
| SQL-13 | P1 | Saved query collection lokal, named tabs, snippets dasar |
| SQL-14 | P1 | Tab/session transaction control: auto-commit, begin, commit, rollback; status selalu terlihat |
| SQL-15 | P1 | Explain/estimated execution plan sesuai engine dan izin; actual plan hanya melalui aksi eksplisit karena dapat mengeksekusi query |
| SQL-16 | P1 | Keyboard shortcut configurable, execute from editor, cancel, find; support platform-specific Ctrl/Cmd jika diperlukan |

**Execution design:**

- SQL text yang dimasukkan pengguna tidak dimodifikasi diam-diam. Tidak menambah LIMIT/TOP pada arbitrary query; row-fetch cap di sisi client dijelaskan sebagai batas hasil, bukan perubahan query.
- Selection dijalankan persis sesuai selection yang dipilih. Current statement harus dipilih berdasarkan token/batch boundary yang aman; jika tidak dapat dikenali, minta pengguna memilih selection.
- Jangan memecah SQL hanya menggunakan split(';') atau split('GO'). Pertahankan string, identifier quoted, bracket identifiers, escaped characters, komentar, procedure body, dan dialect semantics. GO hanya dikenali bila valid pada posisi separator; GO count hanya jika diuji, dengan batas repetisi serta review agar tidak menjalankan write berulang tanpa disadari. DELIMITER adalah directive client, bukan SQL statement yang dikirim ke server.
- Submission mendapatkan execution ID, immutable context, cancel token, lifecycle state, result metadata, dan diagnostic.
- State: idle → queued → running → streaming → completed/failed/cancelled/cancel-requested/unknown-outcome.
- Cancellation menggunakan context plus fasilitas driver; jangan mengklaim sukses sebelum konfirmasi yang tersedia. Jika tidak dapat dipastikan, tampilkan outcome unknown, session state, dan instruksi refresh/reconnect. Jangan retry write.
- Query result boleh dibatasi per setting (default 1.000 rows untuk editor dan tabel page 200), dengan indikator truncated/partial. Limit bukan jaminan server hanya memproses jumlah tersebut.
- Untuk durable transaction dan session variables/temp tables, gunakan pinned dedicated connection per active session/tab; jangan mengasumsikan connection pool menjaga session affinity. Database selection memakai session yang benar dan dialect-specific identifier quoting.
- Ketika pengguna menutup tab dengan active transaction, minta commit/rollback/cancel penutupan; disconnect tidak boleh auto-commit. Jika koneksi putus, jelaskan status ambigu bila relevan.
- Data perubahan melalui UI memakai parameterized statements; tidak membentuk WHERE dari text yang belum divalidasi.
- Multi-result set dan transaction semantics diuji per driver. DDL dapat implicit commit pada MySQL; jangan menjanjikan setiap perubahan dapat di-rollback.

### 5.4 SQL file editor dan script runner — FIL

| ID | Prioritas | Requirement |
| --- | --- | --- |
| FIL-01 | P0 | New/open/save/save as file .sql, beberapa file/tab, file dialog native |
| FIL-02 | P0 | Buka dan edit SQL tanpa koneksi database (offline) |
| FIL-03 | P0 | Recent files, dirty state, unsaved changes confirmation, external modification detection |
| FIL-04 | P0 | UTF-8/UTF-8 BOM; deteksi dan dukungan UTF-16 LE/BE yang tervalidasi; encoding lain melalui pemilihan pengguna |
| FIL-05 | P0 | Menjaga line endings dan encoding bila memungkinkan; atomic write via temp file + replace aman |
| FIL-06 | P1 | Jalankan script dari file tanpa memuat seluruh isi ke editor; baca streaming dengan bounded tokenizer/batch buffer |
| FIL-07 | P1 | Progress berdasarkan bytes read/batch, cancel, final summary; stop on error default |
| FIL-08 | P1 | Peringatan file besar dan fallback large-file read-only preview bila melebihi editor budget |
| FIL-09 | P1 | Export selected history/saved query sebagai .sql melalui dialog, tanpa menyertakan secret |

**Large file policy:** default editor membuka file hingga 20 MiB; di atas batas, tawarkan preview terbatas atau Execute SQL File (P1). Batas batch tunggal default 16 MiB, configurable dengan ceiling yang terdokumentasi; gagal dengan pesan jelas jika batch tidak dapat diproses aman. Preview bukan editor penuh; jangan memotong script diam-diam saat execute. Jika user ingin menjalankan SQL dari file, tampilkan nama file, ukuran, engine, koneksi, database, pilihan stop/continue on error, dan guardrail production sebelum mulai. Progress tidak mengimplikasikan persentase eksekusi server.

### 5.5 Result grid dan table data viewer — DAT

| ID | Prioritas | Requirement |
| --- | --- | --- |
| DAT-01 | P0 | Tampilkan column names/metadata, row index, value, NULL marker yang berbeda dari empty string |
| DAT-02 | P0 | Virtual rendering rows/columns, resize column, scroll, copy cell/row/selection |
| DAT-03 | P0 | Table browse dengan server-side pagination, deterministic sorting bila unique key tersedia, default page 200 |
| DAT-04 | P0 | Filter sederhana dengan operator type-aware: equal, not equal, IS NULL, IS NOT NULL, contains, ranges; parameterized values |
| DAT-05 | P0 | Table count optional/manual, tidak COUNT(*) setiap membuka tabel besar |
| DAT-06 | P0 | Result cap, loading/error/empty indicators, refresh, status jumlah row yang benar-benar dimuat |
| DAT-07 | P1 | Inline edit cell, insert row, duplicate row, delete selected row; pending changes buffer dan undo sebelum apply |
| DAT-08 | P1 | SQL preview untuk perubahan, affected rows verification, review/confirm, discard; transaction bila tindakan dan engine mendukung |
| DAT-09 | P1 | Table tanpa stable unique row identity default read-only; perubahan lebih dari 1 row ditolak/rollback bila semestinya satu row |
| DAT-10 | P1 | Long TEXT/NTEXT, JSON, BLOB/VARBINARY viewer dengan lazy fetch, export binary, file import bila didukung |
| DAT-11 | P1 | Copy as CSV, TSV, JSON atau SQL INSERT; pilihan include column headers |
| DAT-12 | P1 | Column visibility/order, sticky header, record detail panel, keyboard grid navigation |
| DAT-13 | P1 | Optimistic concurrency check untuk row edit bila nilai asli dapat dibandingkan dengan benar; konflik memerlukan refresh/review |

**Data integrity:**
- MySQL/MariaDB: LIMIT/OFFSET atau keyset bila memungkinkan. SQL Server 2014+: ORDER BY dengan OFFSET/FETCH atau strategi yang sesuai. Tanpa key stabil, tampilkan warning bahwa paging bisa berubah ketika data berubah.
- Kutip identifier berdasarkan dialect (backtick MySQL; bracket SQL Server sesuai aturan escaping). Identifier harus berasal dari metadata terverifikasi atau user input yang divalidasi; values parameterized.
- Editable hanya pada base table dengan identity unik yang dapat dibuktikan. Arbitrary query/join/view result read-only secara default; tidak menebak target update.
- Simpan original primary/unique key (termasuk composite key) dan nilai yang dibutuhkan untuk concurrency check. NULL-safe predicates, transaksi dan affected rows sesuai driver. Jika key/row count tidak dapat dipercaya, jangan melakukan grid write.
- Batas jumlah pending changes per apply (mis. 500 default); bulk operation harus melalui explicit review. Default apply atomik untuk DML transactional yang didukung; report partial result bila tidak dapat atomik.
- Distinguish SQL NULL, empty string, zero, false, JSON null, dan binary.
- BIGINT/DECIMAL ditransfer sebagai string bertipe, bukan lossy JS Number. Date/time/timezone semantics engine-preserving, binary dengan metadata/payload terbatas, Unicode aman. Tipe yang tidak dikenal ditampilkan read-only.
- Result kolom dengan alias duplikat diidentifikasi lewat ordinal, jangan map data hanya berdasarkan nama kolom.

### 5.6 Table designer dan object operations — DDL

| ID | Prioritas | Requirement |
| --- | --- | --- |
| DDL-01 | P0 | Structure inspector untuk nama, tipe, panjang/precision/scale, nullable, default, identity/auto increment, keys, index |
| DDL-02 | P0 | View DDL/definition bila tersedia, copy/open in editor; error jika izin tidak cukup |
| DDL-03 | P1 | Create table visual, reorder columns blueprint, type selector per engine |
| DDL-04 | P1 | Add/alter/rename/drop column dan table, PK, FK, unique/check constraints, indexes jika dialect mendukung |
| DDL-05 | P1 | SQL preview wajib sebelum execute; pengguna boleh membuka SQL di editor untuk modifikasi |
| DDL-06 | P1 | Destructive operations (DROP/TRUNCATE/column drop) warning dan explicit confirmation; production read-only block |
| DDL-07 | P1 | Refresh affected metadata setelah sukses; tampilkan error asli yang sanitized dan partial state jika terjadi |
| DDL-08 | P1 | Create database/schema, rename/drop jika didukung dan aman melalui capability checks |
| DDL-09 | P1 | View/edit object definition via SQL editor, termasuk view/procedure/function/trigger; bukan visual designer universal |

Tidak mengasumsikan ALTER syntax seragam. Gunakan generator per engine dan version. Semua opsi kolom yang tidak dapat diterjemahkan aman harus disabled, bukan menghasilkan SQL salah. DDL multiple steps tidak boleh menjanjikan atomic rollback lintas engine.

### 5.7 Import, export, dan transfer — IO

| ID | Prioritas | Requirement |
| --- | --- | --- |
| IO-01 | P0 | Export visible/selected result ke CSV, streaming dan progress; query/table scope terlihat |
| IO-02 | P1 | Export table atau query result ke CSV/TSV/JSON/Excel (.xlsx), opsi header, delimiter, encoding, NULL representation |
| IO-03 | P1 | Export SQL dialect-native: structure only, data only, structure + data; metadata/limitations eksplisit |
| IO-04 | P1 | Import CSV dengan preview, column mapping, delimiter, encoding, null/empty rules, type validation |
| IO-05 | P1 | Import JSON dan Excel untuk tabel existing melalui mapping dan validasi; pilih sheet/range bila relevan |
| IO-06 | P1 | Import SQL dump menggunakan script runner, tidak arbitrary split |
| IO-07 | P1 | Batch insert transactional bila tersedia, configurable batch size, stop-on-error; report inserted/skipped/failed tanpa secret |
| IO-08 | P1 | Export all table rows dengan query server-side streaming, bukan render UI seluruh data |
| IO-09 | P2 | Wizard transfer lintas koneksi dengan mapping tipe data, preview DDL, validation, dry-run, checkpoint dan opt-in overwrite |

**Rules:** export all dari arbitrary query yang sudah truncated hanya melalui explicit rerun yang aman, disertai review bila statement tidak terbukti read-only; jangan rerun DML secara tersembunyi. Excel maximum worksheet rows/columns dihormati dengan split atau pilihan CSV. CSV/Excel formula injection mitigation untuk data tidak tepercaya (escape/serialize sebagai text sesuai format, dengan opsi raw yang disadari dan warning). Export besar menggunakan temp file dan final rename setelah sukses, partial file ditandai/dihapus sesuai pilihan. SQL export harus mendokumentasikan objek yang tidak didukung, serta escaping/NULL/binary/time type fidelity; tidak diasumsikan setara backup native.

### 5.8 ERD dan monitoring — ADM

| ID | Prioritas | Requirement |
| --- | --- | --- |
| ADM-01 | P1 | ERD read-only dari table metadata dan FK yang diketahui, pilih schema/tabel, pan/zoom, export PNG/SVG bila tervalidasi |
| ADM-02 | P1 | Informasi engine/version, current database/schema/session/user, status connection |
| ADM-03 | P1 | Monitor session/process list melalui query yang sesuai engine/permission, manual refresh atau interval yang dibatasi |
| ADM-04 | P1 | Monitor query duration/status, bukan klaim host CPU/RAM jika metadata tidak menyediakan |
| ADM-05 | P2 | Schema compare: source vs target read-only inspection, diff columns/keys/indexes, generate reviewed migration |
| ADM-06 | P2 | Backup/restore wizard berbasis native tools bila tersedia, capability-aware dengan file path server vs client yang benar |

Tidak ada automatic KILL session atau aksi admin destruktif di versi awal. ERD tidak menebak relasi tanpa FK. Schema compare tidak menerapkan perubahan otomatis.

### 5.9 Workspace dan preferences — WSP

| ID | Prioritas | Requirement |
| --- | --- | --- |
| WSP-01 | P0 | Multi-tab SQL, table data, structure; split SQL editor/results; resize/collapse explorer |
| WSP-02 | P0 | Light/dark/system theme, font size, SQL editor tab size, page size, row cap, timeout |
| WSP-03 | P0 | Persist window size, panel widths, theme, preferences, recent connections |
| WSP-04 | P0 | Clear query history, reset preferences, delete profile dengan confirmation dan secret cleanup |
| WSP-05 | P1 | Restore last opened tabs/file paths dengan opt-in recovery untuk buffer SQL; tidak menjalankan query secara otomatis saat startup |
| WSP-06 | P1 | Command palette dan configurable shortcut, favorites |
| WSP-07 | P1 | About/version, copy sanitized diagnostics, link dokumentasi, export settings tanpa credential |
| WSP-08 | P1 | Struktur translation keys untuk English dan Bahasa Indonesia; initial UI boleh English |

Recovery file tidak menyimpan result data atau password. Jika query text mungkin sensitif, user harus dapat menonaktifkan history/recovery dan clear data lokal. Tab restore tidak pernah menyimpan active transaction sebagai transaksi yang dapat direplay.

---

## 6. UX/UI specification

### 6.1 Design direction

Original professional developer workstation: flat, compact, crisp, keyboard-friendly, aksesibel, tanpa card-dashboard berlebihan. Tidak membuat UI yang identik dengan DBeaver atau proprietary client tertentu.

| Token | Light | Dark |
| --- | --- | --- |
| Workspace background | #F8FAFC | #111318 |
| Panel surface | #FFFFFF | #181B22 |
| Border | #E2E8F0 | #2C3340 |
| Text primary | #162033 | #E7EBF2 |
| Text secondary | #526174 | #9AA5B5 |
| Accent | #2563EB | #7DA8FF |
| Success | #16794B | #5DDA96 |
| Warning | #A85A0A | #F2B55B |
| Danger | #B42318 | #FF8585 |

Palet initial proposal; QA contrast dan usability sebelum final. Font: system UI untuk interface, monospace system atau JetBrains Mono/Fira Code jika tersedia tanpa download runtime. Radius 4–6 px, gap kelipatan 4 px, icon Lucide 14–18 px, tabel compact ~28 px row height yang dapat diatur. Hindari gradient, heavy shadow, decorative labels, dan animasi lambat. Fokus keyboard harus terlihat.

### 6.2 Wireframe desktop (konseptual)

```text
┌──────────────────────────────────────────────────────────────────────────────┐
│ QueryKit     File   Edit   View   Query   Tools   Help                       │
├──────────────────────────────────────────────────────────────────────────────┤
│ + Connection    New SQL    Open SQL    Refresh        [DEV • MariaDB ▼]     │
├───────────────────────┬──────────────────────────────────────────────────────┤
│ CONNECTIONS          │ query.sql *  ×  | customers × | +                   │
│ [Search objects    ]  ├──────────────────────────────────────────────────────┤
│ ▾ Local MySQL         │ [Run ▷] [Run script] [Stop]  [Format]  [Auto-commit] │
│   ▾ app_db            │  1  SELECT id, name, status                         │
│     ▾ Tables          │  2  FROM customers                                 │
│       customers       │  3  WHERE status = 'active';                        │
│       orders          │                                                     │
│     ▸ Views           ├──────────────────────────────────────────────────────┤
│ ▸ Office SQL Server   │ Results (1) | Messages      [Filter] [Export]       │
│ ▸ Staging             │ # │ id │ name             │ status                 │
│                       │ 1 │  1 │ Andi             │ active                 │
│                       │ 2 │  2 │ Bunga            │ active                 │
├───────────────────────┴──────────────────────────────────────────────────────┤
│ ● Connected  | Local MySQL / app_db | 2 rows | 14 ms | Auto-commit         │
└──────────────────────────────────────────────────────────────────────────────┘
```

Wireframe hanya untuk menunjukkan information architecture. UI akhir memerlukan styling konsisten dan fungsi nyata.

### 6.3 Layout dan layar

- **Empty workspace:** New Connection, Open SQL File, recent connection/file; tanpa login/wizard wajib.
- **Main workspace:** top menu/toolbar ringkas, explorer kiri (default 250–280 px; resizable), tabs utama, editor dan results split vertically, bottom status bar. Context indicator selalu terlihat.
- **Connection modal:** grouped tabs dan validasi inline; Test Connection spinner; panel hasil sanitized.
- **Table data tab:** toolbar filter/sort/pagination, grid virtual, edit state indicators, Apply/Discard, record inspector opsional.
- **Structure tab:** Columns, Keys, Indexes, Foreign Keys, DDL. P1 mode editable punya preview dan confirmation.
- **SQL execution:** Run/Stop selalu dekat editor, stop aktif saat running, shortcut tooltip, result tab per result set, messages/error with line info.
- **Import/export wizard:** source/target → options/mapping → review → progress → summary.
- **ERD:** selectable nodes, pan/zoom, fit, filter; graph read-only dan error/empty state.
- **Settings:** General, Appearance, Editor, Data Grid, Security/Privacy, Connections, About.
- **Error UI:** actionable error, engine error code/message bila aman, copy diagnostics; tidak tampil raw connection string atau stack trace pada default.
- **Production:** label + warna yang konsisten (bukan warna saja); konfirmasi dengan context aktual saat tindakan berisiko.

### 6.4 Keyboard shortcuts awal

| Shortcut | Action |
| --- | --- |
| Ctrl+N | New SQL tab |
| Ctrl+O | Open SQL file |
| Ctrl+S | Save |
| Ctrl+Shift+S | Save As |
| Ctrl+Enter | Run selection jika ada, atau current statement |
| Ctrl+Shift+Enter | Run whole script (review jika diperlukan) |
| Ctrl+F | Find |
| Ctrl+H | Replace |
| Ctrl+Shift+F | Format SQL setelah P1 |
| Ctrl+Space | Autocomplete setelah P1 |
| Ctrl+W | Close active tab |
| Ctrl+Tab | Next tab |
| F5 | Refresh selected object/table bila context cocok |
| Esc | Close modal/menu; tidak melakukan implicit destructive action |

Cancel query punya shortcut terpisah yang eksplisit (mis. Ctrl+Break bila tersedia, configurable). Hindari konflik shortcut WebView/OS. User dapat membaca shortcut di menu. Table editor dan SQL editor tidak boleh berebut Ctrl+Enter.

### 6.5 Accessibility dan desktop behavior

- Focus visible, tab order logis, accessible names/icon tooltips, alert announcements, keyboard navigation.
- Minimum supported viewport 1024×768; desain target 1280×800 ke atas; high-DPI scaling Windows/Linux.
- Panel resize dengan pointer dan reset layout via menu; window restore ke monitor yang valid.
- Context menu keyboard (Shift+F10 bila platform mendukung) dan escape dismissal.
- Status bukan hanya warna; gunakan teks/icon.
- Tidak ada control dekoratif atau tombol dummy yang tampak bekerja. Fitur yang belum tersedia disembunyikan atau disabled dengan alasan.

---

## 7. Technical architecture

### 7.1 Technology stack

| Layer | Pilihan |
| --- | --- |
| Desktop runtime | Wails stable yang lolos proof of concept |
| Backend | Go stable yang kompatibel dengan semua dependency |
| Frontend | React + TypeScript strict + Vite |
| Styling | Tailwind CSS, komponen headless/shadcn/ui sesuai kebutuhan |
| SQL editor | CodeMirror 6, dialect-aware extensions; no CDN |
| Data grid | TanStack Table + TanStack Virtual |
| UI state | Zustand atau state store minimal; server/adapter cache di Go |
| DB API | Go database/sql, github.com/go-sql-driver/mysql, github.com/microsoft/go-mssqldb |
| SSH | golang.org/x/crypto/ssh dengan verified host key; library audit |
| Local persistence | SQLite driver yang tervalidasi (pure Go preferred untuk packaging) |
| Credential store | OS keyring: Windows Credential Manager / Linux Secret Service; secure fallback = tidak menyimpan password |
| Serialization | Typed lightweight DTO, chunked messages, explicit data kinds |
| Test | Go testing, Vitest, React Testing Library, integration DB fixtures, optional Playwright untuk browser UI |
| CI/release | GitHub Actions atau CI setara Windows/Linux; reproducible versioned builds |

Version dependency harus dipilih setelah PoC dan dipin di go.mod/go.sum/package lock. Jangan gunakan ODBC sebagai requirement inti Go driver. Jangan memaksa semua database ke ORM; metadata discovery, arbitrary query, dan engine-specific DDL memerlukan kontrol SQL langsung.

### 7.2 System overview

```mermaid
flowchart LR
  UI[React Desktop UI] <-->|Typed bindings and events| APP[Wails Host / App Facade]
  APP --> CON[Connection and Session Manager]
  APP --> META[Metadata Service]
  APP --> EXEC[Execution Service]
  APP --> DATA[Table Data Service]
  APP --> FILE[SQL File and Import Export Service]
  APP --> PREF[Preferences and Workspace]
  CON --> ADAPTER[Dialect Adapter Interface]
  META --> ADAPTER
  EXEC --> ADAPTER
  DATA --> ADAPTER
  FILE --> EXEC
  ADAPTER --> MYSQL[MySQL / MariaDB Driver]
  ADAPTER --> MSSQL[SQL Server Driver]
  MYSQL --> DB1[(MySQL / MariaDB)]
  MSSQL --> DB2[(SQL Server)]
  PREF --> LOCAL[(Local SQLite)]
  CON --> KEY[OS Credential Store]
```

Tidak perlu local HTTP server terpisah yang mendengarkan jaringan. Semua desktop UI assets bundled, native bridge menggunakan binding yang terbatas. DB credentials hanya dikelola backend; secret tidak dikembalikan pada DTO profil biasa.

### 7.3 Proposed repository

```text
querykit/
├── README.md
├── PRD.md
├── AGENTS.md
├── go.mod
├── go.sum
├── main.go
├── app.go                     # Wails entrypoint / facade
├── internal/
│   ├── domain/                # models, value kinds, errors, capabilities
│   ├── adapter/
│   │   ├── adapter.go         # common interfaces
│   │   ├── mysql/             # MySQL + MariaDB distinctions
│   │   └── mssql/             # T-SQL behavior
│   ├── connection/            # connection manager, pool, TLS, SSH
│   ├── session/               # pinned sessions and transactions
│   ├── metadata/              # cached catalogs and object definitions
│   ├── execution/             # jobs, cancel, batching, streaming
│   ├── sqlscript/             # tokenizer, batch parser, file script reader
│   ├── tabledata/             # page, filter, edit plan, row identity
│   ├── ddl/                   # dialect DDL generators
│   ├── transfer/              # import/export
│   ├── workspace/             # settings, history, recovery, migrations
│   ├── credentials/           # OS secure storage abstraction
│   └── logging/               # sanitized local logs
├── frontend/
│   ├── src/
│   │   ├── app/
│   │   ├── features/
│   │   │   ├── connections/
│   │   │   ├── explorer/
│   │   │   ├── sql-editor/
│   │   │   ├── results/
│   │   │   ├── table-viewer/
│   │   │   ├── table-designer/
│   │   │   ├── import-export/
│   │   │   └── settings/
│   │   ├── components/
│   │   ├── stores/
│   │   ├── bindings/          # wrapper of generated Wails bindings
│   │   ├── hooks/
│   │   ├── types/
│   │   └── styles/
│   ├── package.json
│   └── package-lock.json
├── tests/
│   ├── fixtures/
│   ├── integration/
│   └── benchmark/
├── docs/
│   ├── architecture.md
│   ├── supported-databases.md
│   ├── security.md
│   ├── user-guide.md
│   ├── testing.md
│   ├── benchmarks.md
│   └── decisions/
└── .github/workflows/
```

Sesuaikan entrypoint/build config dengan generator Wails versi terpilih. Hindari file raksasa, shared global mutable state, siklus dependency, logic SQL di React, dan coupling adapter langsung ke UI.

### 7.4 Adapter contract (konseptual)

```go
type Adapter interface {
    Engine() Engine
    Connect(ctx context.Context, cfg ConnectionConfig) (Connection, error)
    Capabilities(ctx context.Context, conn Connection) (Capabilities, error)
    Metadata(ctx context.Context, conn Connection, scope ObjectScope) (ObjectPage, error)
    Describe(ctx context.Context, conn Connection, object ObjectRef) (ObjectDefinition, error)
    Query(ctx context.Context, session Session, req QueryRequest) (ResultStream, error)
    BuildPageQuery(req PageRequest) (Statement, error)
    BuildEditPlan(req EditRequest) (EditPlan, error)
    BuildDDL(req DDLRequest) (DDLPlan, error)
    QuoteIdentifier(part string) (string, error)
}
```

Ini bukan source final; kontrak dapat dipecah menjadi interface kecil (Connector, CatalogReader, Dialect, Executor). Separation penting:
- Connection manager memegang pool/session lifecycle; SQL execution never shares transaction state antar tab tanpa opt-in eksplisit.
- Dialect mengatur placeholders, identifier quoting, type mapping, paging, metadata, DDL dan capability flags.
- UI menerima capability flags, bukan if/else engine yang tersebar.
- MySQL/MariaDB detection berdasarkan server version/capability; jangan mengandalkan brand label profil saja.
- Read-only ditopang credential least privilege; backend guard SQL membantu mencegah kesalahan namun bukan security boundary mutlak.

### 7.5 Bridge API proposal

| API | Responsibility |
| --- | --- |
| ListProfiles / UpsertProfile / DeleteProfile | CRUD connection metadata tanpa secret response |
| TestConnection / Connect / Disconnect | Connection lifecycle dan diagnostics |
| LoadChildren / DescribeObject / RefreshObject | Metadata navigation |
| StartQuery / CancelQuery / ReadResultPage / ReleaseResult | Job async dan bounded result consumption |
| BeginTransaction / CommitTransaction / RollbackTransaction | Pinned session transaction control |
| BrowseTable / PreviewEdits / ApplyEdits | Secure typed table operations |
| PreviewDDL / ExecuteDDL | Object changes with reviewed plan |
| OpenSQLFile / SaveSQLFile / StartSQLFileExecution | Native file operation dan script job |
| StartExport / StartImport / CancelJob | Asynchronous file transfer |
| GetSettings / UpdateSettings / GetHistory / ClearHistory | Local preferences |

Request menyertakan context ID, opaque job/result IDs dan options yang tervalidasi. Events hanya lifecycle/progress/ready; data chunks dibatasi (mis. target 100–500 rows atau 256 KiB–1 MiB per chunk, adaptive; large individual value lazy-loaded). Gunakan bounded queue/backpressure dan page pull; jangan broadcast full result setiap update. Release result setelah tab ditutup dan cancel job sesuai lifecycle. DTO version/typed errors, no raw secret. Semua ID diverifikasi terhadap session state. Mutation plan ID harus context-bound, short lived, dan stale metadata check jika diperlukan.

### 7.6 Local data model

| Entity | Data inti |
| --- | --- |
| connection_profiles | id, name, engine, host, port, database, auth mode, username, secure credential reference, environment, readonly, tls/ssh config non-secret |
| profile_folders | id, parent_id, name, sort_order |
| settings | key, typed value/version |
| query_history | id, profile_id, context, time, duration, status, optional SQL text if opted in |
| saved_queries | id, title, sql, dialect, folder, timestamps |
| workspace_tabs | tab_id, type, profile/object reference, file path, optional recovery reference, context |
| recent_files | path, timestamp |
| schema_migrations | version, applied_at |

Gunakan migration versioned, atomic settings writes, per-user app-data directory, permissions yang relevan. Password, raw credential, OAuth token, key passphrase hanya secure storage; private key files tidak disalin tanpa alasan. Jangan mempersist query results secara default. Jika temporary spool dibutuhkan: bounded size, restrictive permissions, visible behavior, cleanup setelah release/exit/crash recovery; prefer memory cap dan explicit export. File SQL user tidak dihapus saat reset settings.

### 7.7 Concurrency dan error contract

- Bounded connection pool per profile (default max 5, configurable), bounded concurrent jobs (default 2 per profile; queued dan cancelable). Session transaksi dedicated dihitung terhadap resource limits.
- Context cancellation dan timeout per operation; jangan melakukan DB call blocking pada UI thread.
- Race-safe registries, lock kecil; streaming backpressure dan memory budget global.
- Error categories: validation, authentication, network, timeout, TLS, permission, SQL syntax/server error, unsupported capability, cancelled, partial, unknown outcome, internal.
- Error payload: code, sanitized message, engine code/SQLSTATE bila ada, optional line/batch, retryable only if safe, job ID. Jangan menampilkan credential, full DSN, atau row content sensitif.
- Query/job token lifecycle cleanup saat disconnect/close; tidak meninggalkan SSH child processes atau stale result buffers.

---

## 8. Security, privacy, dan data safety

| ID | Requirement |
| --- | --- |
| SEC-01 | No account, analytics, telemetry, external API, or CDN required by core app. Tidak mengunggah query/database/file. |
| SEC-02 | Password/key passphrase hanya di secure credential store jika diizinkan pengguna; prefer re-prompt saat tidak tersedia. |
| SEC-03 | Default TLS encrypted+validated pada koneksi yang mendukung; custom CA. Legacy exceptions tidak otomatis, per-profile, explicit warning dan hanya jika disetujui; production policy dapat melarang exception. |
| SEC-04 | SSH host key verification; reject changed/unknown key kecuali tindakan trust yang jelas; jangan gunakan insecure host-key callback. |
| SEC-05 | Background queries yang dibuat UI menggunakan values parameterized dan validated identifiers. Raw user SQL memang dikirim sebagai SQL tetapi tunduk pada target context dan production guardrails. |
| SEC-06 | Profile production default read-only. Backend block known mutation/DDL/import/unsafe multi-statement, default-deny statement yang tidak dapat diklasifikasi aman pada mode ini. |
| SEC-07 | Read-only mode bukan pengganti database grants. Gunakan akun database read-only untuk jaminan, karena function/procedure/dialect/dynamic SQL dapat memiliki side effect. |
| SEC-08 | Unlock write production untuk sesi terbatas melalui explicit confirmation dan server/database identity; tidak persist unlock antar restart. Destructive actions tetap perlu review. |
| SEC-09 | Production context mismatch (tab vs current UI) menolak execute sampai user menyelesaikan ambiguities. |
| SEC-10 | Logging terstruktur lokal, redaction credential/DSN/parameter/raw data; history SQL opt-in, TTL configurable, clear history. |
| SEC-11 | React render escaped cell values and error text; tidak gunakan raw HTML untuk data DB. Content security policy sesuai Wails, bundled frontend, no arbitrary remote web content dalam bridge-enabled WebView. |
| SEC-12 | File accesses melalui explicit native dialogues/approved local paths. Validasi nama, extension, file sizes, symlink/path handling, atomic save. |
| SEC-13 | No persistent raw database result by default. Export menyadarkan user tujuan file dan sensitivitas; tidak mengirim otomatis ke pihak lain. |
| SEC-14 | Dependency lockfiles, vulnerability checks, license inventory, sanitized crash diagnostics, secure release artifact verification. |
| SEC-15 | Never auto-execute saved queries, reconnect writes, or silently re-run failed writes. Unknown-outcome warnings wajib. |

Threat model awal: credential theft dari file/settings, malicious DB content/SQL file, salah target production, stale write, unsafe TLS, injection pada generated SQL, uncontrolled resource usage, leaking sensitive rows melalui logs/history/export. Application-level safeguards mengurangi risiko operasional, tidak menjamin sandboxing against malicious SQL atau credential dengan izin tinggi.

Untuk penggunaan rumah sakit: uji hanya data sintetis atau teranonimisasi; hindari data rekam medis asli pada screenshot, fixture, log, dan AI coding tool. Deployment pada sistem kerja harus mengikuti kebijakan organisasi dan hak akses yang disetujui.

---

## 9. Non-functional requirements dan performance budget

### 9.1 Target measurable

Baseline rujukan proposal: Windows 11 x64 dan Ubuntu/Zorin-compatible x64, CPU kelas laptop 4-core/8-thread, RAM 8–16 GB, SSD, clean app profile, WebView telah terpasang. Ukur actual hardware, OS, driver, database, network, dan versi build. Angka adalah **engineering targets**, bukan klaim hasil.

| Metric | Target awal | Cara ukur |
| --- | --- | --- |
| Cold startup | P95 ≤ 2 detik pada baseline | Process launch → workspace interactive, 10+ runs dengan cold/warm dipisah |
| Idle memory | Target ≤ 150 MiB total process tree setelah stabil | OS metric resident/private yang dijelaskan, termasuk WebView children |
| Installer | Target ≤ 30 MiB bila dependency sistem tidak dibundling | Ukuran compressed artifact + installed size dilaporkan terpisah |
| Editor typing | P95 input→paint ≤ 50 ms pada file normal | Instrument UI pada fixture 100 KiB dan 1 MiB |
| Grid scroll | ≥ 50 FPS median, tidak ada stall panjang pada fixture representatif | 10.000 fetched rows virtualized dengan 20 columns, bukan seluruh DB |
| Metadata expand | P95 ≤ 100 ms dari cache; uncached dipisah RTT/server latency | Catalog fixture 1.000 tables; measure time-to-visible |
| First result visible | Target client processing overhead ≤ 250 ms terhadap first driver row untuk fixture normal | Instrument driver-first-row dan UI-first-paint; server latency dipisah |
| Cancel responsiveness | UI acknowledgement ≤ 250 ms; server cancellation dilaporkan aktual | Simulated long query pada test server |
| Large file | SQL file 100 MiB dapat diproses bertahap bila batch size within cap | Measure memory peak, progress, cancel, error location |
| Streaming export | 1.000.000 rows × fixture 10 cols tanpa unbounded memory | Track bytes/sec dan peak memory; verifikasi row count/hash |
| Stability | Tidak leak session/result/job pada repeated open/run/close | 100 siklus, check counters dan memory trend |

Jika target tidak tercapai, ukur bottleneck dan catat actual; jangan memalsukan benchmark atau mengurangi fungsi tersembunyi untuk memenuhi angka. Installer size bisa lebih besar jika OS dependency diperlukan; laporkan transparan.

### 9.2 Optimization requirements

- Lazy-load metadata, tabs berat, dan optional features.
- Page data server-side; keyset bila aman dan relevan; jangan memuat seluruh tabel.
- Virtualize grid rows dan columns; jangan create DOM row untuk semua result.
- Pull bounded chunks, reuse typed metadata, avoid huge JSON payload.
- Debounce search/autocomplete, cancel stale requests, incremental rendering.
- Batasi preview cell besar (mis. 4 KiB preview); full value melalui explicit viewer.
- Default result memory per job target 32 MiB, global buffered results target 128 MiB (configurable validated). Saat cap tercapai tampilkan partial/truncated, lanjut melalui export atau paging; jangan allocate tanpa batas.
- Default metadata cache TTL 5 menit + invalidation setelah DDL; cache per identity.
- Large file reads buffered, bounded statement/batch size, atomic writes; export streaming.
- Long-running operations assign job IDs, progress meaningful, cancellation, cleanup.
- Tidak polling berat saat idle; monitoring interval minimum/opt-in.
- Profile dulu sebelum concurrency tuning; jangan mengasumsikan Go selalu lebih cepat dari Java atau Rust.

### 9.3 Reliability dan portability

- User-facing error untuk permission denied, disconnected, timeout, malformed SQL, unsupported type, unavailable driver, canceled file operation.
- Handle server disconnect, connection reset, result truncation, partial batch execution, duplicate keys, disk full, and external file edits.
- No crash pada data NULL/type mismatch; unknown types safe display.
- Graceful shutdown: prompt unsaved files/transactions; cancel and cleanup jobs; persist safe preferences; no automatic commit.
- Supported OS-specific behavior ditest, termasuk clipboard, path separator, file dialogs, keyring, fonts, DPI dan packaging.

### 9.4 Benchmark against DBeaver

Gunakan versi DBeaver yang tercatat dan QueryKit release build, mesin/OS/DB/dataset/network sama, konfigurasi comparable (driver encryption, row cap/page size, fetch policy, cache state). Ukur secara terpisah cold start, warm start, idle RAM total proses, disk, browse table, open editor, first result, scroll, CSV export, dan cancel. Jangan membandingkan hasil 200 rows vs 1.000.000 rows atau start time berbeda definisinya. Minimal 10 runs per skenario; laporkan median dan P95, variance, exact configs, dan keterbatasan. Query execution server time bukan sepenuhnya performa client. Boleh lebih cepat pada beberapa skenario dan lebih lambat pada lainnya; tidak boleh mengklaim kemenangan universal.

---

## 10. Testing dan acceptance criteria

### 10.1 Test strategy

- Unit tests: identifier quoting, parameter builders, dialect paging, SQL lexer/parser, data conversion, null handling, redaction, profile validation, DDL generator, read-only classification, config migrations.
- Integration tests: database engine nyata melalui authorized disposable test server/container/VM; schema fixture dan seed deterministik; no production credentials.
- Frontend tests: editor/context binding, tabs, grid filtering, state transitions, job cancel, transaction indicators, modal/error/empty state, keyboard/focus.
- Desktop smoke tests: Windows/Linux real Wails binary, dialogs, keyring, clipboard, restore, connect and query, startup/shutdown.
- Security tests: secret leak checks, generated SQL injection tests, wrong target context, read-only bypass cases, TLS validation failures, hostile data rendering, export formula injection.
- Benchmarks: dataset fixtures, process measurements dan artifact size.
- CI tests blocking merge untuk unit/build dan integration yang tersedia; versi legacy privat tidak boleh digantikan mock sementara lalu ditandai tested.

### 10.2 Core acceptance cases

| Test ID | Related requirements | Pass condition |
| --- | --- | --- |
| AC-01 | CON-01–07 | Buat/test/simpan/connect ke MySQL dan SQL Server real; koneksi salah menampilkan sanitized error dan tidak crash |
| AC-02 | CON-05, SEC-02 | Restart dengan save password; secret tersedia hanya dari secure store. Tanpa keyring, pengguna diminta ulang; export tidak memuat secret |
| AC-03 | CON-06, SEC-03 | Cert valid sukses; invalid cert gagal tanpa silent bypass; warning/config legacy isolasi per profile |
| AC-04 | EXP-01–05 | Explorer lazy-load 1.000 objek, display MySQL vs SQL Server hierarchy benar, refresh memperbarui metadata |
| AC-05 | SQL-01–09 | Buka dua SQL tabs pada DB berbeda; run selection/current/script memakai context masing-masing, hasil dan error tampil |
| AC-06 | SQL-04, SQL-05 | Long query tidak block UI; cancel meminta penghentian dan actual outcome jelas |
| AC-07 | SQL-08, FIL-06 | SQL berisi semicolon dalam string/comment, T-SQL GO dan MySQL DELIMITER diproses benar; malformed boundary tidak dieksekusi ambigu |
| AC-08 | FIL-01–05 | Open/edit/save SQL offline, dirty close prompt, line endings/encoding preserved; external modification conflict tidak menimpa diam-diam |
| AC-09 | DAT-01–06 | Browse table besar dengan pagination/filter/sort, NULL berbeda dari empty, grid virtual dan indikator truncated akurat |
| AC-10 | DAT-07–13 | Edit row dengan composite key; preview dan apply benar; no-key table disabled; conflict/affected row mismatch tidak merusak banyak row |
| AC-11 | SQL-14 | Begin/edit/rollback mengembalikan original DML data; commit persist; dua tab tidak berbagi transaksi; close active TX meminta keputusan |
| AC-12 | DDL-03–08 | Create table/column/index/constraint pada masing-masing engine; preview valid, destructive operation confirm, tree refresh |
| AC-13 | IO-01–08 | CSV/JSON/Excel/SQL sesuai kemampuan: export row counts benar, NULL/Unicode/decimal/binary preserved sesuai format, import invalid row terdeteksi |
| AC-14 | IO-08, NFR | Export 1M rows dengan memory bounded, cancel cleanup; tidak memuat 1M rows ke React |
| AC-15 | SEC-06–09 | Production default readonly; known mutations dan uncertain SQL diblokir; write unlock explicit; UI tab context matching diverifikasi |
| AC-16 | WSP-01–05 | Theme/layout/tab restore bekerja, tidak auto reconnect dengan replay query; history/recovery can be disabled |
| AC-17 | SQL-10 | Stored procedure / batch dengan >1 result set dapat dibuka terpisah, messages urut, tanpa data overwrite |
| AC-18 | DAT-01, 10 | BIGINT >2^53, DECIMAL presisi tinggi, TEXT/NTEXT, duplicate column alias, DATETIME2, binary dan Unicode tidak corrupt/round silently |
| AC-19 | CON-08, SQL-04 | Connection loss saat write menampilkan unknown outcome; tidak mengulangi query |
| AC-20 | Platform, ADM | Native Windows/Linux build opens, connects, reads/writes fixture, closes safely; ERD/monitoring hanya fitur yang didukung |
| AC-21 | CON-09 | SSH known host verified; changed host rejected, tunnel stops cleanly on disconnect |
| AC-22 | SEC-10–14 | Logs/profile/history/export metadata tidak bocorkan secret; malicious DB HTML dirender sebagai text; privacy options tersedia |
| AC-23 | Performance | Benchmark documented dengan target vs actual, memory cap dan responsiveness diuji; klaim komparatif berbasis data |

### 10.3 Dataset fixtures

- Small: 100–1.000 row customer/order dummy.
- Medium: 100.000 row, beberapa schema/tabel/index.
- Large: ≥1.000.000 row streaming benchmark, bukan data pasien nyata.
- Types: null/empty, max BIGINT, DECIMAL(38,...) bila engine support, unicode multibahasa, TEXT/NTEXT, date/time, BLOB/VARBINARY, composite keys.
- SQL files: UTF-8/BOM/UTF-16, CRLF/LF, single/multi-batch, GO in comments/strings, DELIMITER routine, malformed quote, large file.
- Failure: network timeout, invalid TLS cert, permission denied, deadlock/constraint failure, connection dropped during write, disk full via fixture/simulation.

---

## 11. Roadmap implementation

Durasi sengaja tidak dikunci karena tergantung hasil proof of concept, dependency, dan akses authorized database. Kerjakan bertahap dengan vertical slices nyata.

### Phase 0 — Foundation and proof of concept

- [ ] Verifikasi Wails build/runtime pada Windows dan Linux target.
- [ ] Pin versi Go, Wails, drivers, Node, frontend toolkit.
- [ ] CLI integration PoC MySQL/MariaDB/SQL Server 2014/2022.
- [ ] Compatibility, TLS, type fidelity, cancel, transaction dan session behavior test.
- [ ] Architecture decision record (ADR), skeleton, lint/test, CI.
- [ ] Local fixture seeding dan test script.

**Exit gate:** build desktop minimal dan koneksi nyata MySQL/SQL Server modern berhasil; hasil legacy didokumentasikan, tidak dipalsukan. Jika SQL Server 2014 belum tervalidasi, catat gap dan jangan mengiklankan compatibility.

### Phase 1 — Desktop shell + connection module

- [ ] Flat responsive desktop shell, theme, menu, workspace, explorer placeholder yang jelas.
- [ ] Connection CRUD, encrypted secret storage, connection test/status, profile safety.
- [ ] Typed bindings, local migrations, sanitized errors, pool lifecycle.

**Exit gate:** user bisa menyimpan dua profil dan koneksi, restart, reconnect, serta disconnect tanpa leak. Tidak ada mock connection yang disajikan sebagai connection sukses.

### Phase 2 — Explorer + SQL workspace

- [ ] Lazy metadata tree, object discovery, structure and DDL view.
- [ ] SQL editor, multiple tabs, file open/save, context selector.
- [ ] Async execution, cancel, result page/grid, affected rows/messages, history.
- [ ] Batch tokenizer test dan dense virtual grid.

**Exit gate:** end-to-end connect → explore → open SQL → run → result → save works pada dua engine.

### Phase 3 — Data tools dan MVP release candidate

- [ ] Browse server-side paging, sort/filter, cap/refresh, copy.
- [ ] CSV export minimal streaming.
- [ ] Read-only production guard, error/failure handling, resource budgets.
- [ ] P0 test matrix, basic installer/package, docs, smoke tests.

**Exit gate:** semua P0 lulus dan MVP dapat digunakan sehari-hari untuk read/query tanpa fitur palsu.

### Phase 4 — Full editing + transaction

- [ ] Inline insert/update/delete, pending changes, row identity, concurrency, preview.
- [ ] Session pinned, commit/rollback, multi-result, autocomplete/format.
- [ ] Table designer dan engine-native DDL.
- [ ] AC-10, AC-11, AC-12, AC-17, AC-18 validated.

### Phase 5 — File operations + professional tooling

- [ ] Large SQL file execution/preview, import/export CSV/JSON/Excel/SQL.
- [ ] SSH tunnel, advanced auth capabilities, command palette, preferences/recovery.
- [ ] ERD and read-only server monitor, documented restrictions.
- [ ] Performance profiling and fixes; compare DBeaver benchmark.

### Phase 6 — Version 1.0 release

- [ ] All agreed P0/P1 acceptance tests verified or explicit scope exception approved.
- [ ] Build and test Windows/Linux artifacts; dependency instructions, installer, checksums.
- [ ] Release notes, user guide, compatibility matrix, privacy/security docs.
- [ ] No blocker defects, known limitations listed; reproducible build commands.

### Phase 7 — Post-1.0

- [ ] Schema compare with reviewed migration generation.
- [ ] Cross-database data transfer and type mappings.
- [ ] Native backup/restore tools where appropriate.
- [ ] Extended engine/platform support only if product demand supports it.

---

## 12. Product metrics (tanpa telemetry wajib)

- Waktu dari first launch hingga koneksi pertama berhasil.
- Waktu dari klik table hingga rows terlihat dan UI dapat digunakan.
- Rasio unit/integration/acceptance tests lulus.
- Startup time, memory footprint, file size, export throughput, crash-free test runs.
- Jumlah supported database/version combinations yang benar-benar diuji.
- Zero known critical data corruption/security bugs sebelum release.
- Feedback usability dari pengujian manual developer (task completion tanpa bantuan).

Data produk berasal dari benchmark lokal, test records, dan feedback sukarela. Jangan mengirim measurement ke server otomatis.

---

## 13. Risks dan mitigations

| Risiko | Dampak | Mitigasi |
| --- | --- | --- |
| SQL Server 2014/legacy TLS gagal | Tidak memenuhi kebutuhan pengguna | Phase 0 real-world PoC, per-profile config aman, support matrix transparan |
| Driver berubah/versi lama tidak didukung | Regression compatibility | Pin reproducible versions, adapter isolation, audit, integration checks |
| UI bridge transfer terlalu besar | Freeze dan memory blowup | Bounded pull pages/chunks, virtual grid, lazy cells, benchmark |
| SQL script parsing faulty | Eksekusi statement salah | Dialect-aware parser, golden fixtures, fail on ambiguity, no naive split |
| Salah target production | Data loss | Immutable context, default read-only, least privilege, confirmation, no auto-repeat |
| Type conversion lossy | Silent data corruption | Typed value envelopes, JS numeric precision avoidance, roundtrip tests |
| No-key table update | Banyak row termodifikasi | Read-only default, verified identity, affected-row guard, transaction |
| DDL non-transactional/partial | Struktur berubah sebagian | Preview, warning, step results, invalidate metadata, no false rollback promise |
| SSH/TLS key handling unsafe | MITM/secret leakage | Verified certificates, host keys, keyring, redaction |
| Wails dependency berbeda antar distro | Install gagal | Native OS CI, documented prerequisites, tested distribution matrix |
| Scope creep menuju replika DBeaver | MVP tidak selesai | P0/P1/P2 scope gates, build vertical slices |
| Benchmark bias | Klaim produk menyesatkan | Apples-to-apples method, actual results and limitations |
| Sensitive data keluar lewat history/export | Privacy risk | Opt-in raw SQL history, data local only, sanitized artifacts dan synthetic fixtures |

---

## 14. Definition of Done

Requirement dianggap Done hanya ketika:

1. Fungsi berjalan end-to-end dengan backend nyata dan database fixture jika relevan.
2. Acceptance criteria dan test terkait lulus; failure state/cancel/loading/empty state tersedia.
3. Security dan data integrity guardrails dipenuhi, termasuk context binding dan data type conversion.
4. Tidak ada hardcoded mock, fake success, dummy button, atau local fixture yang disalahartikan sebagai server real.
5. Go code diformat, race-sensitive code diuji, frontend TypeScript strict typecheck, lint, dan build lulus.
6. UI mengikuti visual direction original, keyboard dapat digunakan, dan layout native desktop diuji.
7. Dokumentasi, capability flags, known limitations, dan changelog diperbarui.
8. Tidak ada credentials/data produksi di source, fixtures, screenshot, logs, atau test reports.
9. Performa sesuai budget atau gap didokumentasikan dan disetujui sebelum release.
10. CI terkait dan OS smoke test berhasil; artifact yang diserahkan benar-benar dapat dijalankan.

### 14.1 Release checklist

- [ ] P0/P1 scope reviewed; P2 not accidentally promised.
- [ ] Current build status and actual compatibility matrix published.
- [ ] Installer/paket Windows dan Linux tested on clean supported environments.
- [ ] Checksums, version, license inventory, dependency requirements available.
- [ ] User guide, security defaults, privacy/history settings, known limitations available.
- [ ] No unresolved critical/high data-loss/security issue; no sensitive fixtures.
- [ ] Benchmark report with actual vs target and comparable DBeaver test method.

---

## 15. Instructions for Claude Code / AI coding agent

Dokumen ini merupakan sumber requirement utama untuk development. Agent harus mengikuti urutan fase, bukan membuat semua modul sekaligus tanpa validasi.

### Working rules

- Baca PRD lalu inspeksi repository dan semua instruksi scope seperti AGENTS.md atau CLAUDE.md.
- Mulai Phase 0: buat ADR, versi dependency yang dipin, minimal shell, database PoC, test fixtures dan build instructions.
- Gunakan dependency stabil dan kompatibel yang diverifikasi dari dokumentasi resmi. Jangan menebak API Wails/driver atau versi support.
- Jangan membuat seluruh aplikasi sebagai mock. Mock hanya untuk unit/UI test dan diberi label; feature status harus mencerminkan real behavior.
- Bangun vertical slices: frontend ↔ typed bridge ↔ service ↔ adapter ↔ database test.
- Integrasikan MySQL/MariaDB dan SQL Server melalui adapter interface dari awal; hindari implementasi MySQL-only yang kemudian di-hardcode di seluruh UI.
- Selalu gunakan safe defaults dan no-telemetry; jangan menghubungkan agent ke database produksi atau hardware pengguna tanpa izin eksplisit. Gunakan data dummy.
- Tidak mengubah system-wide TLS atau menjalankan perintah destructive pada server nyata untuk mengejar compatibility.
- Pemilihan library baru memerlukan alasan ukuran, kompatibilitas, maintenance, vulnerability/licensing dan integration. Jangan menambah dependency untuk hal trivial.
- Buat test sebelum mengklaim feature selesai. Jangan menyatakan support OS/engine versi yang belum pernah dites.
- Jangan bypass compile/typecheck/test, hide warnings yang relevan, atau mengganti assertion agar bug tampak lulus.
- Jika dependency/network/OS/database fixture tidak tersedia, dokumentasikan blocker dan lanjutkan yang aman; jangan mengarang hasil.
- Gunakan commit kecil terfokus jika repo Git tersedia dan commit diizinkan; jangan overwrite perubahan user.
- Update docs/decisions/ untuk keputusan arsitektur yang menyimpang dari PRD. Perubahan scope material memerlukan approval product owner.
- Setelah setiap phase, berikan ringkasan: implemented, tests executed/results, measured performance, known limitations, next phase.

### Suggested first prompt

```text
Read PRD.md in full and treat it as the product requirements source of truth.
Build QueryKit as an original, modern, lightweight cross-platform database
client using Go + Wails + React + TypeScript. Focus only on MySQL/MariaDB
and Microsoft SQL Server initially.

Start with Phase 0. Do not build fake UI features or claim unsupported
database versions. Inspect the existing repository and toolchain, pin
compatible stable dependencies, create the architecture decision records,
a minimal desktop shell, and real connection proof-of-concept with
synthetic test data for MySQL and SQL Server. Add dialect adapters,
secure connection defaults, and tests from the beginning.

Validate database metadata, type fidelity, cancellation, TLS behavior,
and transaction/session affinity before expanding the UI. Keep credentials
out of logs and source files; never access production databases for tests.

Work milestone by milestone. Implement P0 first, show exact verification
results, document blockers and compatibility gaps, and update the
requirements traceability checklist. Proceed to P1 only after the MVP
is stable. Optimize based on measured performance instead of making
unverified claims against DBeaver.
```

---

## 16. Decisions and open questions

| Decision | Current proposal | Status |
| --- | --- | --- |
| Product name | QueryKit | Temporary, confirm naming/trademark before public launch |
| Core stack | Go + Wails + React + TypeScript | Agreed direction; version chosen in PoC |
| Supported engines | MySQL, MariaDB, SQL Server | MySQL/SQL Server requested; MariaDB included due related protocol and user workflow |
| Minimum Linux | Ubuntu 22.04/24.04 class, including suitable Zorin OS | Validate GTK/WebKit/Wails compatibility |
| Legacy support | SQL Server 2014, MySQL 5.7 targets | Open until tested; no insecure global workaround |
| Initial UI language | English, i18n ready | Proposal |
| Settings storage | SQLite + OS keyring | Proposed; validate packaging |
| Pricing/licensing | No subscription/account in v1; license for public distribution TBD | Open |
| Advanced tooling | ERD and monitor P1; schema compare/transfer P2 | Proposal based on focus and maintainability |
| Performance | Targets in section 9, no benchmark claims yet | Pending measured results |

**Outcome:** QueryKit v1.0 should be a genuinely usable desktop database client for everyday development, with real connectivity, robust SQL and file workflows, table management, secure operation, clear compatibility boundaries, and measurable efficiency. Product success requires delivering these outcomes—not merely an attractive interface.

**End of PRD.**
