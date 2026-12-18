# Consent text

The wording a parent or guardian agrees to before an application can be sent. It is shown in Indonesian, as everything a family sees. This is a **draft (version `2027-01-v1`)**. The school, and preferably someone who knows the data protection law (UU 27/2022), reviews it before the first real period opens. Until then, development and tests use it as written.

## How it is used

- The text is a setting of the school, stored with its version. Every `consent` row keeps the version the family saw, so a later change never rewrites what an earlier family agreed to.
- The phone shows the short version first, with a link to the full text. Both belong to the same version.
- There are two choices. The first is required to send the application. The second, longer use of photos for training automatic checks, is optional. Saying no changes nothing in the application or its score, and the form must say so.
- The parent or guardian types their name and picks their relation. The app fills in the date.
- Withdrawing consent before the decision stops the application (status WITHDRAWN). Consent can't be taken back for a decision that has already been made, but the retention periods below still apply.
- `[NAMA SEKOLAH]`, `[ALAMAT SEKOLAH]`, `[NOMOR TELEPON SEKOLAH]` and `[NAMA PETUGAS]` are filled in from the school's settings, never written into the code.

Needed in the schema (see [Development plan](development-plan.md), script 9): a table for consent texts with their versions, and a column on `consent` for the optional choice.

## Short version (shown first on the phone)

> **Persetujuan orang tua atau wali**
>
> Sebelum mengirim, kami perlu persetujuan Anda sebagai orang tua atau wali.
>
> - Data yang Anda isi, foto rumah, dan letak rumah hanya dipakai untuk menilai bantuan biaya sekolah.
> - Hanya petugas sekolah yang ditunjuk yang dapat melihatnya. Data tidak dijual dan tidak diberikan kepada pihak lain.
> - Petugas mungkin datang ke rumah Anda untuk memastikan data.
> - Foto, letak rumah, dan alamat dihapus 2 tahun setelah keputusan. Data lain dihapus setelah 5 tahun.
> - Anda boleh melihat, memperbaiki, atau menarik persetujuan ini dengan menghubungi sekolah.
>
> [Baca teks lengkap]
>
> ☐ **Saya setuju** data anak dan keluarga saya dipakai seperti di atas. *(wajib)*
>
> ☐ Saya juga mengizinkan foto rumah disimpan lebih lama untuk melatih pemeriksaan otomatis. Foto tetap tidak dibagikan ke luar sekolah. *(boleh tidak dicentang, tidak mengubah penilaian)*
>
> Nama orang tua atau wali: \_\_\_\_\_\_\_\_\_\_
> Hubungan dengan anak: Ayah / Ibu / Wali lainnya

## Full text

> **Persetujuan Penggunaan Data Pribadi untuk Pengajuan Bantuan Biaya Sekolah**
> Versi 2027-01-v1
>
> **1. Siapa yang mengelola data**
> Data dikelola oleh [NAMA SEKOLAH], [ALAMAT SEKOLAH]. Jika ada pertanyaan, hubungi [NOMOR TELEPON SEKOLAH] atau datang ke sekolah dan temui [NAMA PETUGAS].
>
> **2. Untuk apa data dipakai**
> Data dipakai untuk menilai apakah anak Anda menerima bantuan biaya sekolah, dan untuk memeriksa bahwa bantuan sampai kepada siswa yang tepat. Data juga dipakai, tanpa nama, alamat, atau letak rumah, untuk menghitung jumlah dan memperbaiki cara penilaian pada tahun-tahun berikutnya.
>
> **3. Data apa yang dikumpulkan**
> - Data anak: nama, nomor induk siswa, kelas, dan NIK.
> - Data keluarga: nama anggota keluarga, hubungan dengan anak, pekerjaan, penghasilan, dan siapa yang masih sekolah.
> - Nomor Kartu Keluarga. Nomor ini tidak disimpan utuh; sistem hanya menyimpan kode acak untuk mengenali saudara kandung.
> - Keadaan rumah: status rumah, foto bagian luar dan dalam rumah, serta surat yang Anda kirim, misalnya SKTM.
> - Letak rumah: alamat, titik di peta, dan lokasi HP saat foto diambil. Jika Anda menolak memberi lokasi HP, Anda tetap bisa menandai rumah di peta.
> - Hasil kunjungan rumah oleh petugas, jika ada.
>
> NIK disimpan dalam bentuk tersandi. Petugas hanya melihat 4 angka terakhir. NIK lengkap hanya dibuka jika perlu, dengan alasan yang dicatat.
>
> **4. Siapa yang dapat melihat data**
> Hanya petugas sekolah yang ditunjuk untuk program bantuan, dan penyetuju yang ditunjuk sekolah. Setiap kali petugas membuka data, hal itu dicatat. Data tidak dijual dan tidak diberikan kepada pihak lain. Peta letak rumah dimuat dari Google, baik di HP Anda saat menandai letak rumah maupun saat petugas memeriksanya. Google menerima bagian peta yang sedang dilihat dan alamat internet perangkat, tanpa nama, NIK, atau data lain.
>
> **5. Bagaimana keputusan dibuat**
> Sistem menghitung skor dari data yang Anda isi. Skor hanya membantu. Keputusan diambil oleh petugas sekolah dan disetujui oleh penyetuju. Tidak ada siswa yang ditolak oleh sistem saja. Jika anak Anda tidak diterima, Anda akan melihat alasannya dan boleh membicarakannya dengan sekolah.
>
> **6. Berapa lama data disimpan**
> - Foto, surat yang difoto, alamat, dan letak rumah: dihapus 2 tahun setelah keputusan.
> - Data lain: dihapus 5 tahun setelah keputusan.
> - Angka ringkasan tanpa nama dapat disimpan lebih lama untuk melihat perkembangan dari tahun ke tahun.
>
> **7. Hak Anda**
> Anda berhak melihat data yang Anda kirim, meminta perbaikan jika ada yang salah, dan menarik persetujuan ini. Menarik persetujuan sebelum keputusan berarti pengajuan dibatalkan. Untuk menggunakan hak ini, hubungi sekolah.
>
> **8. Pilihan tambahan: melatih pemeriksaan otomatis**
> Jika Anda mengizinkan, foto rumah boleh disimpan lebih lama dari 2 tahun untuk melatih sistem agar dapat memeriksa foto secara otomatis di masa depan. Foto tetap tidak dibagikan ke luar sekolah. Pilihan ini tidak wajib dan tidak mengubah penilaian anak Anda. Anda boleh membatalkannya kapan saja.
>
> **9. Pernyataan**
> Dengan mencentang kotak persetujuan, saya menyatakan bahwa saya adalah orang tua atau wali dari anak tersebut, bahwa data yang saya isi benar sejauh yang saya ketahui, dan bahwa saya setuju data dipakai seperti dijelaskan di atas.

## Points for the school to confirm

- Whether a parent agrees on the child's phone (as drafted) or signs a paper form that is uploaded. This is still an open decision in the architecture document.
- The retention periods of 2 and 5 years.
- Whether the analysis without names in point 2 also covers families from earlier years (needed for Suggestions from history).
- Who the named contact is.
