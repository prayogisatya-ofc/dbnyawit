package adapter

import "dbnyawit/internal/domain"

// Explain says in plain words what a server error means and what to try. It
// goes by the error number only, never by the text of the message. An unknown
// number gives an empty string: a wrong explanation is worse than none.
func Explain(d domain.Dialect, code int) string {
	if d == domain.DialectTSQL {
		return tsqlWords[code]
	}
	return mysqlWords[code]
}

// ExplainedCodes lists the numbers with an explanation, for the tests that
// compare them with the servers' own lists.
func ExplainedCodes(d domain.Dialect) []int {
	m := mysqlWords
	if d == domain.DialectTSQL {
		m = tsqlWords
	}
	out := make([]int, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

const (
	wLogin       = "User atau password-nya ditolak server. Cek lagi keduanya, termasuk huruf besar-kecilnya."
	wNoTable     = "Tabel atau view itu tidak ketemu. Cek ejaannya, dan pastikan database yang dipilih di atas editor sudah benar."
	wNoColumn    = "Ada nama kolom yang tidak dikenal. Cek ejaannya. Kalau maksudmu teks, pakai tanda kutip satu: 'begini'."
	wAmbiguous   = "Nama kolom itu ada di lebih dari satu tabel, jadi server bingung. Tulis lengkap dengan tabelnya, misalnya o.id."
	wSyntax      = "Ada yang salah tulis. Biasanya masalahnya tepat sebelum bagian yang disebut: koma kurang atau kelebihan, kurung belum ditutup, atau kata kunci salah eja."
	wDuplicate   = "Nilainya sudah dipakai baris lain, padahal kolom itu tidak boleh kembar. Pakai nilai lain, atau ubah baris yang sudah ada."
	wParent      = "Data ini masih dipakai tabel lain lewat foreign key. Hapus atau pindahkan dulu data yang memakainya."
	wNoParent    = "Nilainya mengacu ke data yang belum ada di tabel induk. Tambahkan dulu data induknya, atau pakai nilai yang sudah ada."
	wNotNull     = "Kolom itu wajib diisi, tapi nilainya kosong (NULL)."
	wTooLong     = "Isinya lebih panjang dari ukuran kolom. Pendekkan isinya, atau perbesar ukuran kolomnya."
	wRange       = "Angkanya terlalu besar atau terlalu kecil buat tipe kolom atau hitungan itu."
	wNoRight     = "User kamu tidak punya izin buat ini. Minta aksesnya ke admin database."
	wDeadlock    = "Dua proses saling menunggu, jadi server membatalkan salah satunya, dan kali ini punyamu. Transaksinya dibatalkan. Cek datanya, lalu jalankan lagi."
	wLockWait    = "Datanya lagi dikunci proses lain dan sudah ditunggu terlalu lama. Cari tahu siapa yang memakainya lewat Sesi server, lalu coba lagi."
	wCount       = "Jumlah nilai tidak sama dengan jumlah kolom. Hitung lagi isi VALUES dan daftar kolomnya."
	wGroup       = "Kalau pakai GROUP BY atau fungsi seperti COUNT dan SUM, tiap kolom lain di SELECT harus ikut masuk GROUP BY."
	wAggWhere    = "Fungsi seperti COUNT dan SUM tidak bisa dipakai di WHERE. Pindahkan syaratnya ke HAVING, setelah GROUP BY."
	wOneRow      = "Subquery-nya mengembalikan lebih dari satu baris, padahal di situ cuma boleh satu. Pakai IN, atau persempit syaratnya."
	wExists      = "Nama itu sudah dipakai. Pakai nama lain, atau hapus dulu yang lama kalau memang tidak dipakai."
	wNoDatabase  = "Database itu tidak ada, atau user kamu tidak boleh melihatnya. Cek ejaannya."
	wDate        = "Formatnya tidak cocok dengan tipe kolomnya. Tanggal paling aman ditulis begini: '2026-12-31'."
	wUnionCols   = "Semua SELECT yang digabung UNION harus punya jumlah kolom yang sama."
	wCheck       = "Nilainya melanggar aturan CHECK di tabel itu. Lihat aturannya di tab Struktur, bagian Check constraint."
	wFull        = "Ruang penyimpanan di server habis. Ini harus dibereskan admin servernya."
	wDivide      = "Ada pembagian dengan nol. Bungkus pembaginya dengan NULLIF(pembagi, 0), nanti hasilnya jadi NULL."
	wNoRoutine   = "Procedure atau function itu tidak ada. Cek ejaannya dan database yang dipilih."
	wArguments   = "Jumlah nilai yang dikirim ke procedure atau function tidak sesuai."
	wExpired     = "Password user ini sudah kedaluwarsa dan harus diganti dulu lewat admin atau alat bawaan servernya."
	wFKType      = "Tipe kolom foreign key harus sama persis dengan kolom yang diacu, termasuk ukuran dan tandanya."
	wFKKey       = "Kolom yang diacu foreign key harus primary key atau punya unique index."
	wTwice       = "Ada kolom yang disebut dua kali. Buang salah satunya."
	wReadOnly    = "Server atau databasenya lagi hanya baca, jadi tidak bisa menulis. Kalau ini server replika, tulislah ke server utamanya."
	wDropMissing = "Yang mau dihapus tidak ketemu, atau user kamu tidak boleh menghapusnya. Refresh dulu daftarnya."
	wBusy        = "Server lagi penuh: jumlah koneksinya sudah mentok. Tutup koneksi yang tidak dipakai, atau coba lagi sebentar lagi."
	wTooWide     = "Total ukuran kolom dalam satu baris kebesaran. Ganti sebagian kolom panjang jadi TEXT atau pecah tabelnya."
)

var mysqlWords = map[int]string{
	1007: wExists, 1050: wExists, 1061: wExists, 1304: wExists, 1359: wExists, 1826: wExists,
	1008: wNoDatabase, 1049: wNoDatabase,
	1022: wDuplicate, 1062: wDuplicate,
	1040: wBusy, 1203: wBusy, 1226: wBusy,
	1044: wNoRight, 1142: wNoRight, 1143: wNoRight, 1227: wNoRight, 1370: wNoRight, 1410: wNoRight,
	1045: wLogin, 1698: wLogin,
	1046: "Belum ada database yang dipilih. Pilih dulu di atas editor, atau tulis lengkap: nama_database.nama_tabel.",
	1048: wNotNull, 1364: "Ada kolom wajib yang tidak kamu isi, dan kolom itu tidak punya nilai default. Ikutkan kolomnya di INSERT.",
	1051: wNoTable, 1146: wNoTable,
	1109: "Ada tabel yang disebut tapi belum ada di FROM atau JOIN. Kalau tabelnya punya alias, pakai aliasnya.",
	1052: wAmbiguous,
	1054: wNoColumn,
	1055: wGroup, 1140: wGroup,
	1060: wTwice, 1110: wTwice,
	1064: wSyntax,
	1065: "Tidak ada perintah yang bisa dijalankan. Mungkin isinya cuma komentar.",
	1066: "Ada dua tabel dengan nama atau alias yang sama. Kasih alias yang beda.",
	1067: "Nilai default-nya tidak cocok dengan tipe kolomnya.",
	1068: "Tabelnya sudah punya primary key, dan cuma boleh satu.",
	1071: "Kolom yang diindex terlalu panjang. Kecilkan ukurannya, atau index sebagian awalnya saja: kolom(100).",
	1072: "Kolom yang mau diindex tidak ada di tabelnya.",
	1075: "Kolom AUTO_INCREMENT cuma boleh satu, dan harus jadi key.",
	1091: wDropMissing, 1360: wDropMissing,
	1093: "MySQL tidak mau mengubah tabel yang sekaligus dibaca di subquery. Bungkus subquery-nya sekali lagi: (SELECT … FROM (SELECT …) AS x).",
	1111: wAggWhere,
	1114: wFull,
	1118: wTooWide,
	1129: "Komputermu diblokir server karena terlalu sering gagal nyambung. Admin perlu menjalankan FLUSH HOSTS.",
	1130: "Server tidak mengizinkan koneksi dari alamat komputermu. Minta admin membukanya.",
	1136: wCount,
	1138: wNotNull,
	1139: "Pola REGEXP-nya salah tulis.",
	1153: "Perintahnya terlalu besar buat server. Pecah jadi beberapa bagian, atau minta admin menaikkan max_allowed_packet.",
	1170: "Kolom TEXT atau BLOB cuma bisa diindex kalau panjangnya disebut: kolom(100).",
	1171: "Kolom primary key tidak boleh NULL. Jadikan NOT NULL dulu.",
	1172: "SELECT … INTO cuma boleh menghasilkan satu baris. Persempit syaratnya atau tambah LIMIT 1.",
	1175: "Mode aman aktif: UPDATE dan DELETE harus pakai WHERE dengan kolom key.",
	1193: "Nama variabel sistem itu tidak ada di versi server ini.",
	1205: wLockWait,
	1213: wDeadlock,
	1215: "Foreign key tidak bisa dibuat. Pastikan tabel induknya ada, tipe kolomnya sama persis, dan kolom yang diacu punya index.",
	1216: wNoParent, 1452: wNoParent,
	1217: wParent, 1451: wParent,
	1221: "Susunan perintahnya tidak boleh begitu, misalnya ORDER BY sebelum UNION. Coba taruh bagian itu di dalam kurung.",
	1222: wUnionCols,
	1235: "Versi server ini belum mendukung perintah itu.",
	1241: "Subquery di situ cuma boleh mengembalikan satu kolom.",
	1242: wOneRow,
	1248: "Subquery di FROM wajib punya nama. Tambahkan alias di belakangnya: (SELECT …) AS x.",
	1264: wRange, 1690: wRange,
	1265: "Nilainya tidak pas dengan tipe kolomnya, jadi bakal terpotong. Buat kolom ENUM, cek daftar pilihannya.",
	1267: "Dua teks yang dibandingkan punya collation yang beda. Samakan dengan COLLATE di salah satunya.",
	1273: "Collation itu tidak dikenal server ini. Biasanya terjadi waktu memindahkan data dari server yang lebih baru.",
	1288: "View atau hasil gabungan itu tidak bisa diubah langsung. Ubah tabel aslinya.",
	1290: "Pengaturan server melarang perintah ini. Tanyakan ke adminnya.",
	1292: wDate, 1411: wDate, 1525: wDate,
	1305: wNoRoutine,
	1318: wArguments, 1582: wArguments,
	1356: "View itu rusak: tabel atau kolom yang dipakainya sudah tidak ada, atau pembuatnya kehilangan izin.",
	1365: wDivide,
	1366: "Nilainya tidak cocok dengan tipe kolomnya, misalnya huruf di kolom angka, atau emoji di kolom yang bukan utf8mb4.",
	1406: wTooLong,
	1418: "Server minta function ditandai DETERMINISTIC, NO SQL, atau READS SQL DATA. Tambahkan salah satunya.",
	1419: wNoRight,
	1422: "Di dalam function dan trigger tidak boleh ada perintah yang melakukan commit.",
	1442: "Trigger tidak boleh mengubah tabel yang memicunya.",
	1449: "Pembuat view, procedure, atau trigger ini sudah tidak ada di server. Buat ulang dengan DEFINER yang masih ada.",
	1553: "Index itu masih dipakai foreign key. Hapus foreign key-nya dulu.",
	1701: "TRUNCATE ditolak karena tabel ini diacu foreign key. Pakai DELETE, atau lepas foreign key-nya dulu.",
	1792: wReadOnly,
	1819: "Password-nya terlalu lemah menurut aturan server. Pakai yang lebih panjang, campur huruf, angka, dan simbol.",
	1820: wExpired, 1862: wExpired,
	1822: wFKKey,
	1824: "Tabel induk yang diacu foreign key belum ada. Buat dulu tabelnya.",
	1829: "Kolom itu masih dipakai foreign key. Hapus foreign key-nya dulu.",
	3024: "Query-nya melewati batas waktu, jadi dihentikan server. Persempit datanya atau tambah index.",
	3065: "Kalau pakai DISTINCT, kolom di ORDER BY harus ikut ditulis di SELECT.",
	3140: "Teksnya bukan JSON yang valid. Cek kurung, koma, dan tanda kutip duanya.",
	3141: "Teksnya bukan JSON yang valid. Cek kurung, koma, dan tanda kutip duanya.",
	3730: wParent,
	3780: wFKType,
	3819: wCheck,
	// MariaDB
	1969: "Query-nya melewati batas waktu, jadi dihentikan server. Persempit datanya atau tambah index.",
	4025: wCheck,
}

var tsqlWords = map[int]string{
	102: wSyntax, 156: wSyntax,
	105: "Ada tanda kutip yang belum ditutup. Kalau teksnya memang berisi kutip satu, tulis dobel: 'Jum''at'.",
	107: "Ada awalan tabel yang tidak ada di FROM atau JOIN. Kalau tabelnya punya alias, pakai aliasnya.",
	109: wCount, 110: wCount, 120: wCount, 121: wCount, 213: wCount,
	128:  "Di situ cuma boleh nilai tetap, bukan nama kolom. Kalau maksudmu teks, pakai tanda kutip satu: 'begini'.",
	130:  "Fungsi hitungan tidak bisa langsung ditumpuk atau berisi subquery. Hitung dulu di subquery, baru dihitung lagi di luar.",
	137:  "Variabelnya belum dibuat. Tulis DECLARE-nya, dan jalankan bersama perintah ini. Setelah GO, variabel hilang.",
	1087: "Variabel tabelnya belum dibuat. Tulis DECLARE-nya, dan jalankan bersama perintah ini.",
	145:  "Kalau pakai DISTINCT, kolom di ORDER BY harus ikut ditulis di SELECT.",
	147:  wAggWhere,
	201:  "Ada parameter wajib yang belum diisi waktu memanggil procedure.",
	205:  wUnionCols,
	206:  "Dua tipe data yang dipakai tidak bisa dicampur. Ubah salah satunya dengan CONVERT.",
	207:  wNoColumn,
	208:  wNoTable + " Kalau schema-nya bukan dbo, tulis schema-nya juga.",
	209:  wAmbiguous,
	217:  "Procedure atau trigger saling memanggil terlalu dalam. Biasanya ada yang memanggil dirinya sendiri terus.",
	220:  wRange, 232: wRange, 244: wRange, 248: wRange, 8115: wRange,
	229: wNoRight, 230: wNoRight, 262: wNoRight, 916: wNoRight,
	241: wDate, 242: wDate, 295: wDate,
	245:  "Ada teks yang tidak bisa dijadikan angka. Pakai TRY_CONVERT biar yang gagal jadi NULL, atau cari datanya yang bukan angka.",
	8114: "Ada teks yang tidak bisa dijadikan angka. Pakai TRY_CONVERT biar yang gagal jadi NULL, atau cari datanya yang bukan angka.",
	257:  "Tipenya harus diubah dengan sengaja. Bungkus nilainya dengan CONVERT.",
	264:  wTwice, 2705: wTwice, 4506: wTwice, 8156: wTwice,
	266: "Jumlah BEGIN TRANSACTION dan COMMIT di procedure tidak seimbang. Cek apakah masih ada transaksi yang terbuka.",
	273: "Kolom versi baris diisi server sendiri. Buang kolom itu dari INSERT.",
	306: "Kolom text, ntext, dan image tidak bisa dibandingkan atau diurutkan. Ubah dulu dengan CONVERT ke nvarchar(max).",
	313: wArguments, 8144: wArguments, 8146: wArguments,
	402:  "Dua tipe itu tidak bisa dipakai bersama operator tersebut. Ubah salah satunya dengan CONVERT.",
	512:  wOneRow,
	515:  wNotNull,
	530:  "Rekursinya melewati batas. Cek syarat berhentinya, atau tambah OPTION (MAXRECURSION …) kalau memang sedalam itu.",
	537:  "Panjang untuk LEFT atau SUBSTRING jadi minus. Biasanya karena CHARINDEX tidak menemukan apa-apa.",
	544:  "Nomor di kolom itu diisi otomatis oleh server. Buang kolomnya dari INSERT.",
	8101: "Nomor di kolom itu diisi otomatis oleh server. Buang kolomnya dari INSERT.",
	8102: "Nomor di kolom itu diisi otomatis oleh server dan tidak bisa diubah.",
	547:  "Datanya melanggar aturan antartabel atau aturan CHECK. Kalau lagi menghapus: masih ada data lain yang memakainya. Kalau lagi mengisi: data induknya belum ada, atau nilainya di luar aturan.",
	911:  wNoDatabase, 4060: wNoDatabase,
	1011: "Ada dua tabel dengan alias yang sama. Kasih alias yang beda.",
	1013: "Tabel yang sama dipakai dua kali tanpa alias. Kasih alias yang beda.",
	1033: "ORDER BY tidak boleh ada di dalam view atau subquery, kecuali bersama TOP. Pindahkan ke query paling luar.",
	1038: "Ada kolom tanpa nama, atau alias yang kosong. Kasih nama kolomnya dengan AS.",
	8155: "Ada kolom tanpa nama, atau alias yang kosong. Kasih nama kolomnya dengan AS.",
	1105: wFull, 9002: "Log transaksi di server penuh. Ini harus dibereskan admin servernya, biasanya dengan backup log.",
	701:  "Memori di server lagi habis. Coba lagi nanti, atau kecilkan query-nya.",
	8645: "Server terlalu lama menunggu memori kosong. Coba lagi nanti, atau kecilkan query-nya.",
	1205: wDeadlock,
	1222: wLockWait,
	1505: "Index unik tidak bisa dibuat karena datanya masih ada yang kembar. Bereskan dulu datanya.",
	1767: "Tabel induk yang diacu foreign key belum ada. Buat dulu tabelnya.",
	1769: "Kolom yang mau dijadikan foreign key tidak ada di tabelnya.",
	1776: wFKKey,
	1778: wFKType,
	1785: "Foreign key ini bikin jalur hapus berantai yang berputar. Pakai ON DELETE NO ACTION.",
	1801: wExists, 1913: wExists, 2714: wExists,
	1911: "Kolom yang mau diindex tidak ada di tabelnya.",
	2601: wDuplicate, 2627: wDuplicate,
	468:  "Dua teks yang dibandingkan punya collation yang beda. Tambahkan COLLATE DATABASE_DEFAULT di salah satunya.",
	2628: wTooLong, 8152: wTooLong,
	2715: "Tipe data itu tidak dikenal. Cek ejaannya.",
	2760: "Schema itu tidak ada, atau user kamu tidak boleh memakainya.",
	2812: "Procedure itu tidak ada. Kalau kamu tidak sedang memanggil procedure, kata pertama perintahnya mungkin salah tulis, misalnya SELEC.",
	3701: wDropMissing, 3728: wDropMissing, 4902: wDropMissing,
	3702: "Database-nya masih dipakai. Tutup dulu semua koneksi ke sana, termasuk tab di sini.",
	3723: "Index ini milik primary key atau unique constraint. Hapus constraint-nya, bukan index-nya.",
	3726: wParent,
	3902: "Tidak ada transaksi yang terbuka, jadi tidak ada yang perlu di-commit.",
	3903: "Tidak ada transaksi yang terbuka, jadi tidak ada yang perlu di-rollback.",
	3906: wReadOnly,
	3930: "Transaksinya sudah gagal dan cuma bisa di-rollback.",
	3960: "Datanya diubah proses lain waktu transaksimu berjalan, jadi transaksinya dibatalkan. Cek datanya, lalu jalankan lagi.",
	4104: "Nama itu tidak ketemu di FROM atau JOIN. Kalau tabelnya punya alias, pakai aliasnya.",
	4121: "Function itu tidak ketemu. Function buatan sendiri harus ditulis dengan schema-nya, misalnya dbo.nama_function().",
	4145: "Syaratnya belum lengkap. Tulis perbandingannya, misalnya aktif = 1, bukan cuma aktif.",
	4405: "View ini menggabungkan beberapa tabel, jadi tidak bisa diubah sekaligus. Ubah tabel aslinya.",
	4406: "Kolom di view itu hasil hitungan, jadi tidak bisa diubah. Ubah tabel aslinya.",
	4712: "TRUNCATE ditolak karena tabel ini diacu foreign key. Pakai DELETE, atau lepas foreign key-nya dulu.",
	4901: "Tabelnya sudah berisi data, jadi kolom baru harus boleh NULL atau punya default.",
	4922: "Kolom itu masih dipakai index, constraint, atau view. Lepas dulu yang memakainya.",
	5074: "Kolom itu masih dipakai index, constraint, atau view. Lepas dulu yang memakainya.",
	4924: "Kolom itu tidak ada di tabelnya. Refresh dulu daftarnya.",
	8111: "Kolom primary key tidak boleh NULL. Jadikan NOT NULL dulu.",
	8116: "Tipe data itu tidak bisa dipakai di fungsi tersebut. Ubah dulu dengan CONVERT.",
	8120: wGroup, 8127: wGroup,
	8134:  wDivide,
	8145:  "Procedure itu tidak punya parameter dengan nama tersebut.",
	8169:  "Teksnya bukan GUID yang valid. Bentuknya 8-4-4-4-12 karakter heksadesimal.",
	8672:  "Satu baris tujuan cocok dengan beberapa baris sumber di MERGE. Pastikan sumbernya tidak kembar.",
	13609: "Teksnya bukan JSON yang valid. Cek kurung, koma, dan tanda kutip duanya.",
	18452: "Server menolak cara masuk ini. DBNyawit cuma bisa memakai user dan password SQL Server, bukan akun Windows.",
	18456: wLogin,
	18470: "Akun ini dinonaktifkan. Minta admin mengaktifkannya.",
	18486: "Akun ini terkunci karena terlalu sering salah password. Minta admin membukanya.",
	18487: wExpired, 18488: wExpired,
}
