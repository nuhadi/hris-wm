# DOKUMEN D-09 · DOKUMENTASI SYSTEM INTEGRATION TESTING (SIT)

| Metadata | Keterangan |
|---|---|
| **Nama Aplikasi** | HRIS — WM Center People Space CMS |
| **Versi Dokumen** | 1.0 (Draft) |
| **Tanggal** | *<DD-MM-YYYY>* |
| **Klasifikasi** | Terbatas |
| **Penyusun** | *<Nama Tim / QA / Engineering>* |

---

## Riwayat Revisi Dokumen

| Versi | Tanggal | Perubahan | Oleh |
|---|---|---|---|
| 1.0 | *<DD-MM-YYYY>* | Penyusunan awal: ruang lingkup, arsitektur integrasi, strategi, skenario rinci, dan hasil pengujian integrasi antarmodul serta sistem terkait HRIS WM Center. | *<Nama Penyusun>* |

---

## Daftar Isi

1. [Pendahuluan](#1-pendahuluan)
   - [1.1 Tujuan](#11-tujuan)
   - [1.2 Lingkungan dan Prasyarat](#12-lingkungan-dan-prasyarat)
2. [Arsitektur Integrasi](#2-arsitektur-integrasi)
3. [Strategi dan Pendekatan SIT](#3-strategi-dan-pendekatan-sit)
4. [Skenario dan Hasil Pengujian Integrasi](#4-skenario-dan-hasil-pengujian-integrasi)
5. [Integrasi dengan Sistem Terkait (Eksternal)](#5-integrasi-dengan-sistem-terkait-eksternal)
6. [Catatan Cacat (*Defect Log*)](#6-catatan-cacat-defect-log)
7. [Kesimpulan](#7-kesimpulan)

---

## 1. Pendahuluan

### 1.1 Tujuan

System Integration Testing (SIT) memverifikasi bahwa modul-modul **HRIS WM Center** (`hris-wm-fe` dan `hris-wm-be`) saling terhubung dan bekerja sebagai satu kesatuan, serta terintegrasi dengan sistem terkait (basis data PostgreSQL, penyimpanan objek MinIO/S3, server SMTP, serta worker latar belakang). SIT dilakukan pada lingkungan **Staging / Pre-Production** setelah pengujian unit/fungsional dan sebelum tahap User Acceptance Testing (UAT).

### 1.2 Lingkungan dan Prasyarat

- **Lingkungan Pengujian:** Staging / Pre-Production *(bukan Production)*.
- **Komponen Aktif:**
  - Frontend Next.js (`hris-wm-fe`) berjalan dan terhubung ke URL API Backend.
  - Backend Go/Gin (`hris-wm-be`) berjalan dan menjawab `GET /v1/health` = `200`.
  - PostgreSQL Staging sudah dimigrasi (`go run ./cmd/migrate up`) dan di-bootstrap (`go run ./cmd/bootstrap`).
  - Bucket MinIO/S3 khusus staging aktif dan kredensial terkonfigurasi (`MINIO_*`).
  - Server SMTP (atau SMTP sandbox/test) dengan STARTTLS aktif (`SMTP_*`).
- **Data Uji:** Akun uji per role (`superadmin`, `hr_staff`, `line_manager`, `employee`), minimal 1 data `branch`, data `divisions`, dan sampel data karyawan/CSV uji.
- **Pelaksanaan:** *<Tanggal Pelaksanaan>*

---

## 2. Arsitektur Integrasi

Frontend Next.js berkomunikasi dengan Backend REST API (`hris-wm-be` di port `5202`, prefix `/v1`) menggunakan otentikasi JWT dan kontrol akses berbasis peran (RBAC). Backend mengelola persistensi data ke PostgreSQL, penyimpanan lampiran/dokumen ke MinIO (termasuk *presigned URL*), pengiriman email aktivasi akun melalui SMTP (STARTTLS), serta menjalankan *background worker* dan *Server-Sent Events* (SSE) untuk notifikasi.

```mermaid
flowchart LR
    FE["Frontend Web<br/>(Next.js - hris-wm-fe)"] <-->|"REST API /v1 + JWT + SSE"| BE["Backend API<br/>(Go/Gin - hris-wm-be)"]
    BE <-->|"SQL / Transactions / Audit"| PG[("PostgreSQL<br/>Master, Transaksi & RBAC")]
    BE <-->|"S3 SDK / Presigned URL"| MINIO[("MinIO / S3<br/>Lampiran & Evidence")]
    BE -->|"STARTTLS :587"| SMTP["SMTP Server<br/>(Email Aktivasi Akun)"]
    BE --- WORKERS["Background Workers<br/>(Employee Transitions & Attendance Retention)"]
```

---

## 3. Strategi dan Pendekatan SIT

- **Pendekatan:** Pengujian integrasi berbasis skenario (*scenario-based integration testing*), menelusuri aliran data ujung-ke-ujung (*end-to-end*) antarmodul internal dan layanan eksternal.
- **Struktur Skenario:** Setiap skenario memiliki prasyarat, langkah eksekusi, hasil yang diharapkan, dan hasil aktual.
- **Bukti Pengujian:** Kode status HTTP API, *response payload*, jumlah baris/record di PostgreSQL, objek di bucket MinIO, log email SMTP, serta tangkapan layar UI / hasil Playwright & Postman.
- **Kriteria Lulus:** Seluruh skenario kritis berjalan tanpa kegagalan integrasi dan hasil aktual sesuai hasil yang diharapkan.

---

## 4. Skenario dan Hasil Pengujian Integrasi

> **Catatan Pengisian:** Jalankan setiap skenario di lingkungan Staging, lalu ubah kolom **Hasil** menjadi `Lulus` atau `Gagal` beserta catatan/bukti ringkasnya.

| ID | Integrasi | Prasyarat & Langkah | Hasil Diharapkan | Hasil |
|---|---|---|---|---|
| **SIT-01** | Backend ↔ PostgreSQL (Health & Master Data) | DB sudah `migrate up`; panggil `GET /v1/health`, `GET /v1/divisions`, dan `GET /v1/branches` (dengan token) | `200`; koneksi DB sehat dan data master terbaca | *<Belum Diuji>* |
| **SIT-02** | Frontend ↔ Backend (Auth, JWT & CORS) | FE & BE aktif dengan `CORS_ALLOWED_ORIGINS` sesuai; login via UI atau `POST /v1/auth/login`, cek `GET /v1/auth/session`, lalu `POST /v1/auth/refresh` | `200`; tidak ada error CORS, JWT valid, refresh token berhasil | *<Belum Diuji>* |
| **SIT-03** | Backend ↔ RBAC & Audit Log | Login dengan role berbeda (`employee`, `hr_staff`, `line_manager`, `superadmin`); akses endpoint admin mis. `GET /v1/admin/branches` dan `GET /v1/admin/audit-events` | Role non-berwenang ditolak (`403`); role berwenang `200` dan aktivitas tercatat di audit | *<Belum Diuji>* |
| **SIT-04** | Employee Directory → User Activation ↔ SMTP | Ada record karyawan aktif & belum terhubung user; buat user dari Employee Directory | Akun terbuat dengan status belum aktif; email aktivasi (password sementara) terkirim via SMTP STARTTLS; user dapat login & ganti password via `POST /v1/auth/change-password` | *<Belum Diuji>* |
| **SIT-05** | Employee Directory Import (CSV) ↔ PostgreSQL | Login HR/Superadmin; unggah file CSV karyawan valid melalui fitur import directory | Data karyawan masuk ke `employee_directory` sesuai jumlah baris valid pada CSV | *<Belum Diuji>* |
| **SIT-06** | GA / People Cases / WeGrow ↔ MinIO (Object Storage) | MinIO aktif; unggah lampiran pada GA Request (`GET /v1/ga/requests/:id/attachments/:attachmentId`), People Case, atau WeGrow Evidence (`POST /v1/wegrow/evidence`) | `200/201`; objek tersimpan di bucket MinIO dan file dapat diakses kembali | *<Belum Diuji>* |
| **SIT-07** | Attendance ↔ Roster & Shift ↔ PostgreSQL | Shift (`attendance_shift_types`) & periode absensi aktif; lakukan alur absensi & cek laporan absensi | Data absensi & jam kerja tersimpan dan tampil pada laporan absensi | *<Belum Diuji>* |
| **SIT-08** | Attendance ↔ WeGrow (Integrasi Antar-Modul) | Periode WeGrow & aktivitas sistem `wg-clock-in-streak` aktif; penuhi kondisi clock-in streak pada Attendance | Poin/submission WeGrow otomatis tercatat sesuai aturan `wegrow_rule_versions` | *<Belum Diuji>* |
| **SIT-09** | WeGrow Submission ↔ Approval Workflow | Karyawan buat submission (`POST /v1/wegrow/submissions`); atasan/HR panggil `approve` / `reject` / `request-revision` | Status submission berubah sesuai aksi; ringkasan `GET /v1/wegrow/summary` ikut terbarui | *<Belum Diuji>* |
| **SIT-10** | Manpower Request ↔ Approval & Recruitment | Buat draft & submit (`POST /v1/manpower/requests`, `/submit`); jalankan `/approval-actions` dan `/recruitment-actions` | Transisi status berjalan berurutan sesuai matriks workflow dan tampil di `GET /v1/my-requests` | *<Belum Diuji>* |
| **SIT-11** | Backend ↔ Notifikasi & SSE Stream | Buka stream `GET /v1/notifications/stream`; picu aksi approval/submission; panggil `POST /v1/notifications/:id/read` | Notifikasi real-time diterima di UI/stream dan status baca terbarui di DB | *<Belum Diuji>* |
| **SIT-12** | Background Workers (`Transitions` & `Retention`) | Server berjalan normal; siapkan data uji transisi karyawan / retensi absensi dan pantau log server | Worker `RunEmployeeTransitions` dan `RunAttendanceRetention` berjalan tanpa panic/error DB | *<Belum Diuji>* |

---

## 5. Integrasi dengan Sistem Terkait (Eksternal)

| Sistem Terkait | Mekanisme Integrasi | Status |
|---|---|---|
| **PostgreSQL** | Koneksi langsung `database/sql` + driver `lib/pq` via `DATABASE_URL` / `DB_*` (SSL sesuai env) | *<Aktif / Belum Diuji>* |
| **MinIO / S3 Object Storage** | SDK S3-compatible (`MINIO_ENDPOINT`, `MINIO_BUCKET`, `MINIO_PRESIGN_TTL`) untuk unggah & unduh lampiran | *<Aktif / Belum Diuji>* |
| **SMTP Server (Email)** | Pengiriman email aktivasi akun melalui `SMTP_HOST`:`SMTP_PORT` (STARTTLS wajib) | *<Aktif / Belum Diuji>* |
| **Browser / Playwright E2E** *(Opsional Bukti)* | Pengujian UI end-to-end pada `hris-wm-fe` (`e2e/` dan `tests/regression/`) | *<Aktif / Belum Diuji>* |

---

## 6. Catatan Cacat (*Defect Log*)

> Catat setiap kendala integrasi yang ditemukan selama pelaksanaan SIT pada tabel di bawah ini sebelum berlanjut ke UAT.

| ID Cacat | Skenario Terkait | Deskripsi Temuan | Tingkat Keparahan | Status & Remediasi |
|---|---|---|---|---|
| *Contoh: DEF-01* | *SIT-04* | *Email aktivasi gagal terkirim karena port SMTP belum mengizinkan STARTTLS* | *Tinggi* | *Selesai — konfigurasi SMTP diperbarui* |
| — | — | *Belum ada temuan dicatat* | — | — |

---

## 7. Kesimpulan

> *Isi bagian ini setelah seluruh skenario SIT-01 s/d SIT-12 selesai dieksekusi:*

Seluruh **12 skenario integrasi antarmodul dan integrasi dengan sistem terkait** pada **HRIS WM Center** dinyatakan **LULUS** *(atau sebutkan catatan jika ada penyesuaian)*. Sistem berfungsi sebagai satu kesatuan terintegrasi di lingkungan Staging dan siap melanjutkan ke tahap **UAT** serta persiapan rilis **Production** (sesuai prosedur fresh DB pada `DEPLOY.md`).
