# Sistem Bantuan Biaya Sekolah

Aplikasi untuk memutuskan siswa mana yang menerima bantuan biaya sekolah. Keluarga mengisi data dan mengirim bukti dari HP. Petugas penilai memeriksa, mengunjungi rumah, dan mengusulkan hasil. Penyetuju yang ditunjuk sekolah menyetujuinya. Sistem hanya memutuskan **diterima atau tidak**, bukan besar bantuan.

> **Status per 19 Desember 2026:** fase 1 sudah dibangun dan berjalan dengan data contoh: server Go, aplikasi web (keluarga dan petugas), 10 skrip basis data, data contoh, image Docker, dan tes dasar. Yang belum: tes alur di peramban, tes semua rute untuk semua peran, kerangka luring, file peta, pekerjaan penghapusan data, dan latihan pemulihan di server sekolah. Rinciannya ada di [Rencana pengembangan](docs/development-plan.md#what-is-built-19-december-2026).

| Dokumen | Isi |
| --- | --- |
| [docs/togaf-architecture.md](docs/togaf-architecture.md) | Desain lengkap dan alasan di balik setiap keputusan |
| [docs/development-plan.md](docs/development-plan.md) | Yang dibangun di fase 1, per milestone, dan celah yang harus ditutup lebih dulu |
| [docs/module-design.md](docs/module-design.md) | Fungsi, rute, event, layar, dan tes tiap modul |
| [docs/erd.md](docs/erd.md), [docs/database-schema.md](docs/database-schema.md) | 42 tabel dan skrip PostgreSQL yang sudah diuji |
| [docs/consent.md](docs/consent.md) | Teks persetujuan orang tua atau wali, versi 2027-01-v1 |
| [server/seed/README.md](server/seed/README.md) | Data contoh pengganti data dari sekolah |
| [Desain layar](https://claude.ai/code/artifact/a95eefc5-f123-4565-a3e4-420fd37fa073) | 24 layar untuk keluarga dan petugas (pribadi; minta akses ke pemiliknya) |

## 1. Pemahaman terhadap permasalahan

Sekarang prosesnya berjalan di kertas dan Excel:

- Siswa menyerahkan formulir kertas dan SKTM. Berkas yang kurang baru ketahuan belakangan.
- Operator mengetik ulang setiap siswa ke Excel. Lambat, dan rawan salah ketik.
- Setiap petugas menilai dengan caranya sendiri, sehingga hasilnya tidak konsisten.
- Daftar kunjungan rumah disusun tanpa alasan urutan yang terlihat.
- Keluarga tidak tahu sampai mana pengajuannya.
- Salinan Excel berbeda-beda, dan tidak terlihat siapa mengubah apa.

Akibatnya, sekolah sulit menunjukkan **mengapa** seorang siswa diterima atau ditolak, dan bantuan bisa jatuh ke keluarga yang salah atau melewatkan keluarga yang berhak.

**Tujuan utama: bantuan sampai kepada siswa yang tepat.** Ukurannya ada dua dan dihitung tiap periode: bantuan yang salah sasaran, dan siswa berhak yang terlewat. Sasaran pendukungnya: tidak ada ketik ulang, skor yang konsisten, siklus yang lebih pendek, setiap keputusan bisa ditelusuri, dan data keluarga terlindungi.

Ada batasan yang membentuk solusi:

- Datanya tentang anak dan keuangan keluarga, yang termasuk data pribadi spesifik menurut UU 27/2022. Perlu persetujuan orang tua, dan keputusan tidak boleh diambil oleh mesin saja.
- Keluarga memakai HP murah, sering dengan sinyal lemah, dan tidak semua terbiasa dengan formulir daring.
- Sekolah punya satu server dan sedikit tenaga TI.
- NIK sering salah ketik (misalnya NIK orang tua) atau tidak diketahui, sehingga identitas tidak bisa bergantung pada NIK saja.

## 2. Pendekatan penyelesaian masalah

**Satu aplikasi web, satu basis data, dari formulir sampai hasil yang ditandatangani.** Excel boleh masuk (daftar siswa, hasil tahun lalu), dan hanya keluar di dua tempat: halaman hasil dan formulir kunjungan rumah. Langkah di antaranya dikerjakan di sistem, sehingga aturan dan riwayatnya tidak bisa dilewati.

Alurnya:

1. **Keluarga mengisi sendiri dari HP**: data anak, anggota keluarga dan penghasilannya, status rumah, letak rumah, foto rumah (luar dan dalam), SKTM jika ada, dan persetujuan. Satu pertanyaan per layar, dengan huruf besar, dan draf tersimpan di server.
2. **Sistem memeriksa kelengkapan dan menghitung skor** dari rumus berversi. Penghasilan orang tua per anggota keluarga dibanding garis kemiskinan diberi bobot paling besar.
3. **Petugas bekerja dari satu antrean**: memastikan identitas dari beberapa petunjuk sekaligus (NIS, nama, NIK, nomor KK), memeriksa bukti, meminta perbaikan, atau meneruskan ke kunjungan rumah.
4. **Kunjungan rumah** diisi di situs, atau lewat formulir Excel yang diunggah kembali. Isi Excel tidak pernah dipercaya begitu saja: setiap baris diperiksa dan dicentang oleh petugas sebelum dikirim, lalu diperiksa lagi oleh server dan basis data.
5. **Usulan hasil disetujui** oleh penyetuju yang ditunjuk dalam alur persetujuan. Penyesuaian skor, rumus baru, dan pembukaan kembali pengajuan juga harus disetujui.
6. **Halaman hasil** menghasilkan satu file Excel dengan isi minimum: NIS, nama, kelas, hasil, alasan, dan tanggal.

Prinsip yang dipegang:

- **Sistem merekomendasikan, manusia memutuskan.** Tidak ada siswa yang ditolak oleh skor saja.
- **Aturan adalah data.** Bobot, batas, jenis bukti, pertanyaan kunjungan, dan penyetuju adalah pengaturan, bukan kode.
- **Yang asli tidak pernah diubah.** Foto, jawaban formulir, posisi GPS, dan hasil pemeriksaan hanya ditambah, tidak ditimpa.
- **Basis data ikut menjaga aturan.** Aturan penting (satu pengajuan terbuka per siswa, satu NIK per periode, keputusan harus disetujui, pemisahan antarsekolah) ditegakkan oleh PostgreSQL, bukan hanya oleh kode.

## 3. Asumsi dan keputusan teknis beserta alasannya

### Keputusan teknis

| Keputusan | Alasan |
| --- | --- |
| Satu aplikasi modular (Go, Echo, sqlx), bukan microservices | Satu sekolah tidak butuh beban operasi banyak layanan. Modul tetap terpisah (panggilan hanya ke bawah, berita ke atas lewat event), jadi bisa dipisah nanti |
| PostgreSQL 16 dengan PostGIS, bukan MongoDB | Basis data bisa menolak keputusan tanpa persetujuan dan menjaga sekolah tetap terpisah. Dalam uji, laporan per desa 16 kali lebih cepat dibanding satu dokumen per pengajuan |
| Row-level security, dan `school_id` di awal setiap kunci | Banyak sekolah bisa berbagi satu basis data tanpa bocor, dan tabel besar bisa dibagi per sekolah nanti tanpa mengganti kunci |
| UUID v4 untuk setiap kunci | Data dari server berbeda bisa digabung, dan HP bisa membuat catatan sendiri |
| NIK disandikan (AES-256-GCM) dengan hash berkunci (HMAC) di sampingnya; nomor KK hanya hash berkunci | Sekolah bisa membaca NIK kembali bila perlu, NIK ganda bisa ditemukan tanpa membuka apa pun, dan cadangan yang dicuri tidak membuka NIK. Kunci induk ada di file, tidak pernah di basis data |
| Indeks unik untuk satu NIK per periode, bukan Bloom filter | Jawabannya pasti, dan dua kiriman pada saat yang sama tetap ditolak salah satunya |
| Hak akses berupa baris (peran, hak, jangkauan), bukan nama peran di kode | Peran baru tinggal menambah baris. Kode selalu meminta hak, misalnya `CASE_CHECK` |
| File hanya lewat server Go, tanpa tautan langsung ke penyimpanan | Setiap akses diperiksa haknya dan dicatat. Alamat yang tersalin tidak membuka apa pun |
| SeaweedFS lewat protokol S3, bukan MinIO | Server gratis MinIO diarsipkan pada April 2026. Karena memakai S3, penyimpanan bisa diganti lewat pengaturan |
| River untuk pekerjaan latar, disimpan di PostgreSQL | Tidak perlu server antrean tambahan |
| React PWA dengan TypeScript dan Vite; tipe API dibuat dari OpenAPI | Bisa dipasang dari peramban di HP murah, dan tipe server serta aplikasi tidak bisa berbeda |
| Excel dibaca di peramban, bukan di server | File yang berbahaya tidak pernah sampai ke server; yang dikirim hanya data yang sudah dicentang |
| Docker Compose di server sekolah dulu, cloud nanti | Satu perintah untuk menjalankan, dan data sudah siap dipindah tanpa perubahan |

### Asumsi

- Sekitar 1.000 siswa dan 500 pengajuan per periode; satu server (4 core, 8 GB, SSD 1 TB) cukup.
- Rumus awal memakai enam kriteria dengan bobot 40/15/15/15/10/5 dan garis kemiskinan nasional Maret 2026 (Rp669.235 per orang per bulan). Sekolah menyesuaikannya setelah membandingkan dengan hasil tahun lalu. Contoh acuan menghasilkan skor **83,75**.
- SKTM tidak wajib dan tidak mengurangi skor (asumsi tidak semua keluarga telah mendaftar SKTM). Hanya foto rumah (luar dan dalam), letak rumah, dan persetujuan yang wajib.
- Fase 1 butuh koneksi internet, dan draf disimpan di server. Untuk kunjungan tanpa sinyal tersedia formulir Excel.
- Persetujuan diberikan orang tua atau wali di HP anak, dengan nama dan hubungannya. Cara ini masih perlu dikonfirmasi sekolah.
- Data contoh dipakai sampai data asli dari sekolah tersedia. Setiap data asli masuk lewat layar atau perintah yang sama dengan pemeriksaan yang sama, sehingga tidak perlu mengubah kode. Lihat [server/seed/README.md](server/seed/README.md).

## 4. Cara menjalankan aplikasi

Kebutuhan: Docker (dengan Compose), Go 1.27, Node.js 24 dan PowerShell (atau `scripts/dev.sh` di macOS dan Linux, dengan tugas yang sama). Python 3 dengan `openpyxl` hanya untuk membuat ulang data contoh.

### Menjalankan server dengan data contoh (bisa sekarang)

```powershell
.\scripts\dev.ps1 setup        # .env dengan kata sandi acak, kunci induk pengembangan
.\scripts\seed-local.ps1       # basis data bersih, migrasi, lalu isi data contoh (dua sekolah)
```

Skrip kedua menyalakan `db` (PostgreSQL dan PostGIS) dan `files` (SeaweedFS) di Docker, menerapkan 10 skrip basis data, lalu mengisi data contoh lewat layanan yang sama dengan yang dipakai aplikasi. Hasilnya dicetak per kasus, termasuk penolakan yang diharapkan (NIK ganda, foto rumah ke-11, foto dalam rumah kurang, peran ketiga). Kata sandi akun contoh: `contoh-sandi-2027`.

Jika port 5432 diblokir di Windows, tambahkan `AID_DB_PORT=55432` ke `.env`.

### Tugas lain

| Tugas | Perintah |
| --- | --- |
| Menyalakan basis data dan penyimpanan file | `.\scripts\dev.ps1 up` |
| Menerapkan skrip basis data | `.\scripts\dev.ps1 migrate` |
| Menjalankan server / aplikasi di mesin ini | `.\scripts\dev.ps1 server` / `.\scripts\dev.ps1 web` |
| Membuat ulang file OpenAPI dan tipe aplikasi | `.\scripts\dev.ps1 spec` |
| Memeriksa format, `go vet`, build, dan file OpenAPI | `.\scripts\dev.ps1 check` |
| Tes | `cd server && go test ./...` dan `cd web && npm test` |
| Tes dari ujung ke ujung (Playwright, setelah `stack` dan `seed`) | `.\scripts\dev.ps1 e2e` |
| Uji pemulihan cadangan (dump, pulihkan ke salinan, bandingkan jumlah baris) | `.\scripts\dev.ps1 drill` |
| Menjalankan image seperti di server sekolah (http) | `.\scripts\dev.ps1 stack` |
| Menjalankan di server sekolah | `docker compose --profile school up -d` |

Menjalankan di mesin ini: `.\scripts\server-local.ps1 serve` (server di http://localhost:8090, dan menyajikan `web/dist` bila sudah dibangun dengan `cd web && npm run build`). Untuk pengembangan aplikasi: `.\scripts\dev.ps1 web` (http://localhost:5173, meneruskan /api ke server). Akun contoh: petugas `budi.santoso` di /petugas; siswa dengan NIS `990259` di halaman utama; kata sandi `contoh-sandi-2027`. Server menolak mulai bila rute dan file OpenAPI berbeda.

Layanan di `compose.yaml`: `db` dan `files` (selalu), `migrate` dan `server` (profil `stack` dan `school`), `proxy` (Caddy dengan HTTPS) dan `backup` (hanya `school`). Perintah `seed` menolak berjalan dengan profil `school` dan pada basis data yang sudah berisi sekolah, sehingga akun contoh tidak pernah ada di server sekolah. Kata sandi ada di `.env` dan kunci induk di `secrets/master.key`; keduanya tidak pernah di-commit.

Saat pertama kali berjalan tanpa sekolah, server mencetak kode sekali pakai di konsolnya (berlaku 24 jam). Petugas pertama memakai kode itu di halaman pendaftaran sekolah untuk membuat sekolah, kunci sandinya, dan akunnya sendiri.

Membuat ulang file data contoh (hasil selalu sama untuk seed 2027):

```bash
python -m pip install openpyxl
python server/seed/generate_fixtures.py server/seed/data
```

Desain layar dapat dibuka lewat tautan di tabel dokumen di atas.
## 5. Keterbatasan solusi dan potensi pengembangan

### Keterbatasan

- **Aplikasi web, tes, dan tipe rute untuk file OpenAPI belum dibuat.** Server sudah berjalan lewat data contoh, tetapi belum diuji dengan tes otomatis dan belum dijalankan lewat HTTP.
- **Beberapa celah desain belum ditutup**: tempat teks persetujuan dan pilihan tambahannya, zona waktu dan nomor telepon sekolah, rahasia faktor kedua untuk staf, sesi masuk, cara siswa masuk pertama kali, batas percobaan, riwayat unduhan dan perubahan pengaturan, kode galat dari trigger, serta pekerjaan River per sekolah. Rinciannya ada di [Rencana pengembangan](docs/development-plan.md#gaps-to-close-before-the-first-migration).
- **Butuh koneksi**: formulir belum bisa diisi tanpa sinyal.
- Format HEIC dari iPhone dan unggahan yang terputus belum didukung.
- Jarak ke sekolah diukur sebagai garis lurus, bukan jarak jalan.
- Hanya dua peran (Pemohon dan Petugas penilai). Petugas penilai juga mengatur pengguna dan penyetuju, jadi peran ini sebaiknya diberikan kepada sedikit orang.
- Sekolah dengan satu petugas harus mengizinkan orang menyetujui usulannya sendiri, sehingga pemeriksaan kedua hilang.
- Ketepatan sasaran hanya terlihat jika ada kunjungan rumah. Kunjungan acak ke sekitar 10 keluarga berskor rendah tetap diperlukan.
- Server sekolah bergantung pada listrik, internet, dan satu orang yang merawatnya. Kehilangan kunci induk berarti kehilangan semua NIK.
- Batas desa sering tidak pasti (baru 16,77% desa yang batasnya ditetapkan resmi), sehingga pemeriksaan letak rumah hanya memberi petunjuk.

### Potensi pengembangan

| Rilis | Pengembangan |
| --- | --- |
| 2 | Mengisi formulir dan kunjungan tanpa sinyal; unggahan yang dilanjutkan; pemberitahuan lewat email atau WhatsApp; tampilan satelit Google; jarak jalan; rencana kunjungan di peta; editor rumus dengan pratinjau; alur persetujuan bertingkat; peran tambahan, misalnya kepala sekolah yang hanya membaca; aplikasi keluarga di Firebase Hosting |
| 3 | Grafik perkembangan rumah tangga dan wilayah dari tahun ke tahun; peta kebutuhan per desa; saran dari kasus serupa di masa lalu, hanya ditampilkan jika terbukti lebih baik dari rumus saja |
| Nanti | Pemeriksaan foto dan SKTM otomatis, mulai sebagai bantuan di samping petugas; banyak sekolah di cloud, dengan tabel dibagi per sekolah; analitik dengan Python |
