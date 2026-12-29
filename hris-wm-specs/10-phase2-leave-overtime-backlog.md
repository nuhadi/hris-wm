# Phase 2: Leave Management & Overtime — Backlog, Acceptance Criteria & Test Cases

> **Status:** Draft untuk Referensi Sprint / Implementasi Phase 2  
> **Sumber Referensi Prototype:** `WM_Center_People_Space_Debt.html` (Title: *WM Center People Space V131 | Phase 2*, baris 4368–4399, 5187–5272, 7742–8069)  
> **Tanggal Dibuat:** 2026-12-29

---

## 1. Perbedaan Penting vs Prototype (Decision Log)

Bagian ini menjadi acuan utama ketika terjadi perbedaan antara prototype HTML dengan kebutuhan implementasi Phase 2:

| Area | Di Prototype (`V131`) | Keputusan Implementasi Phase 2 |
|---|---|---|
| **Overtime → Leave Conversion Workflow** | Masuk status `Pending HR`, menunggu HR Approve/Reject | **Tanpa approval (Direct / Auto-Approved).** Saat karyawan submit (ketika policy aktif & valid), transaksi langsung selesai dan saldo `CL` langsung bertambah |
| **Tab HR `Conversion Requests`** | Ada tab `Conversion Requests` di halaman Overtime Management HR | **Dihapus.** Tab Management Overtime hanya menampilkan: `Overtime Requests` dan `Compensation Policy` |
| **Cancel Conversion** | Bisa di-cancel selama status `Pending HR` | **Tidak berlaku** (langsung efektif saat submit; koreksi dilakukan HR melalui manual adjustment di `Employee Balance` Leave) |
| **Notifikasi Conversion** | Notifikasi review ke HR, lalu notifikasi keputusan ke karyawan | Tidak ada notifikasi approval ke HR. Cukup dicatat di **Audit Trail** dan **Balance History (`CL`)** |
| **Overtime Approval Workflow** | Single-step langsung ke `Pending HR` (legacy `Pending Manager` otomatis dimigrasi ke `Pending HR`) | **Tetap single-step HR.** Line Manager tidak mereview Overtime |
| **RBAC `manager` pada Overtime** | Seeding `wm-p2-rbac-v1` (baris 5270) memberi `overtime.manage` ke `manager`, tetapi logic `manage()`/`reviewAllowed()` membatasi hanya `fullHR()` | **Selaraskan di implementasi:** role `manager` tidak perlu permission `overtime.manage` |

---

## 2. Role & Permission Matrix (Ringkas)

| Module ID | Action | Employee | Line Manager | HR Staff | Superadmin | Catatan |
|---|---|:---:|:---:|:---:|:---:|---|
| `leave.self` | `view`, `submit` | ✅ | ✅ | ✅ | ❌* | Lihat saldo, ajukan & batalkan cuti sendiri (`*` jika akun system-managed tanpa profil karyawan) |
| `leave.manage` | `view`, `review` | ❌ | ✅ (bawahan langsung) | ✅ (`Pending HR`) | ✅ | Tidak boleh self-approve; akses management di desktop |
| `leave.manage` | `configure`, `adjust` | ❌ | ❌ | ✅ | ✅ | Kelola policy cuti, jalankan renewal, manual quota adjustment |
| `overtime.self` | `view`, `submit` | ✅ | ✅ | ✅ | ❌* | Lihat riwayat & saldo OT, ajukan/cancel OT, langsung konversi ke `CL` jika policy ON |
| `overtime.manage` | `view`, `review` | ❌ | ❌ | ✅ (`Pending HR`) | ✅ | Hanya untuk **Overtime Requests** (tidak ada tab/review Conversion Requests) |
| `overtime.manage` | `configure` | ❌ | ❌ | ✅ | ✅ | Kelola tarif lembur & kebijakan konversi (`enabled/disabled`, rasio, step, validity) |

> **Catatan viewport di prototype:** Akses halaman management (`leave.manage`, `overtime.manage`) dibatasi ke viewport desktop (`min-width: 761px`). Pastikan keputusan ini dikonfirmasi jika tim membutuhkan approval di mobile web.

---

## 3. Default Configuration / Seed Data (Ilustratif)

### 3.1 Leave Policies
| Code | Name | Default Quota | Eligibility | Renewal | Paid | Attachment | Unit | Carry Over |
|---|---|---:|---|---|---|---|---|---|
| `AL` | Annual Leave | 12 hari | 12 bulan | `Anniversary` | Paid | Optional | `quota` | No (`false`) |
| `SL` | Sick Leave | 0 | 0 bulan | `Never` | Paid | **Required** | `unlimited` | No |
| `UL` | Unpaid Leave | 0 | 0 bulan | `Never` | Unpaid | Optional | `unlimited` | No |
| `CL` | Compensatory Leave | 0 | 0 bulan | `Never` | Paid | Optional | `quota` | No |

### 3.2 Overtime Pay Rates
| Effective Date | Default / All Employees | Cleaning Service (Job Position) | Catatan |
|---|---:|---:|---|
| `2000-01-01` | Rp 40.000 / jam | Rp 20.000 / jam | Match case-insensitive & trimmed `cleaning service` |

### 3.3 Overtime Conversion Policy
| Parameter | Default |
|---|---|
| `enabled` | `false` (OFF) |
| `minutesPerDay` | `480` menit (8 jam = 1 hari `CL`) |
| `step` | `0.5` (kelipatan setengah hari) |
| `validMonths` | `12` bulan |

---

## 4. Product Backlog & Acceptance Criteria

### A. Modul Leave Management (`p2-leave`)

| ID | User Story | Role | Priority | Status |
|---|---|---|---|---|
| **LV-01** | Sebagai Employee, saya ingin melihat saldo cuti per tipe beserta riwayat mutasi (Balance History) agar tahu sisa kuota yang bisa dipakai. | Employee | High | To Do |
| **LV-02** | Sebagai Employee, saya ingin mengajukan cuti (Full Day / Half Day) dengan preview hari kerja otomatis dan upload dokumen pendukung. | Employee | High | To Do |
| **LV-03** | Sebagai Employee, saya ingin membatalkan pengajuan cuti yang masih berstatus Pending agar reservasi saldo dilepas kembali. | Employee | Medium | To Do |
| **LV-04** | Sebagai Line Manager / HR, saya ingin meninjau (Approve / Reject) pengajuan cuti sesuai scope saya dengan catatan review wajib. | Manager, HR | High | To Do |
| **LV-05** | Sebagai HR, saya ingin mengelola master tipe & kebijakan cuti (quota, eligibility, renewal, carry over, paid/unpaid, attachment). | HR / Admin | High | To Do |
| **LV-06** | Sebagai HR, saya ingin melihat saldo semua karyawan, menjalankan renewal otomatis/manual, dan melakukan penyesuaian kuota manual (add/reduce). | HR / Admin | Medium | To Do |
| **LV-07** | Sebagai Sistem, saya harus mengintegrasikan cuti yang disetujui ke laporan Attendance tanpa mengubah roster shift yang dipublish. | System | High | To Do |

#### Acceptance Criteria — Leave Management

- **LV-01 — Saldo & Balance History**
  - Menampilkan kartu saldo untuk setiap policy berstatus `Active`.
  - Jika belum memenuhi masa kerja (`eligibility`), kartu menampilkan `—` dan tanggal mulai eligible.
  - Untuk tipe `quota`, menampilkan rincian: `granted`, `used`, `pending` (reservasi sementara), dan `available = max(0, availableRaw - pending)`.
  - Untuk tipe `unlimited`, menampilkan label `No quota` beserta info `Paid` / `Unpaid`.
  - Balance History diurutkan terbaru ke lama: `Date`, `Leave type`, `Transaction`, `Days`, `Valid until`, `Reason / Actor`.

- **LV-02 — Pengajuan Cuti**
  - Dropdown tipe cuti hanya menampilkan policy `Active`.
  - Mendukung durasi `Full Day` atau `Half Day (single date)`.
  - Tanggal mulai & selesai wajib `>= today` dan rentang `< 367` hari.
  - Karyawan wajib eligible di tanggal mulai dan tanggal selesai (`status !== Inactive`, sudah join, belum resign, tenure >= `months`).
  - Membaca published shift: hari `OFF` tidak dihitung sebagai hari cuti; jika ada hari yang shift-nya belum dipublish, submit ditolak.
  - `Half Day` hanya valid untuk 1 tanggal (`start === end`) dan harus merupakan 1 hari kerja.
  - Tidak boleh overlap dengan request cuti existing yang statusnya bukan `Rejected` atau `Cancelled`.
  - Untuk tipe `quota`: tidak boleh melintasi tanggal renewal siklus saldo (`end >= cycle.expiry`) dan `available >= days`.
  - Alasan wajib diisi; dokumen pendukung (`.pdf`, `.jpg`, `.jpeg`, `.png`, maks 2 MB) wajib jika `policy.attachment === true`.
  - Routing status awal: `Pending Manager` jika memiliki manager aktif (bukan diri sendiri), selain itu langsung `Pending HR`.
  - Request `Pending` langsung menahan `pending` saldo (belum memotong ledger).

- **LV-03 — Pembatalan Cuti**
  - Hanya pemilik request dengan status `Pending*` yang dapat membatalkan.
  - Alasan pembatalan wajib diisi.
  - Status berubah menjadi `Cancelled`, tercatat di activity history, dan reservasi saldo `pending` langsung dilepas.

- **LV-04 — Approval Cuti (2-Step)**
  - Line Manager hanya melihat dan mereview bawahan langsung (`manager === own().id`) pada status `Pending Manager`.
  - HR mereview semua request pada status `Pending HR` (Superadmin juga dapat mereview `Pending Manager`).
  - Tidak seorang pun dapat mereview pengajuannya sendiri.
  - Catatan review wajib diisi.
  - Saat HR approve: sistem memvalidasi ulang eligibility, kesesuaian daftar hari kerja roster (`d.work` sama dengan saat submit), dan kecukupan saldo. Jika valid dan tipe `quota`, ledger `Leave Used` (`-days`) ditambahkan.
  - Mengirim notifikasi ke manager/HR saat submit dan ke karyawan saat keputusan tercatat.

- **LV-05 — Konfigurasi Kebijakan Cuti**
  - Kode cuti unik format `^[A-Z0-9_-]{1,15}$` (read-only saat edit), nama wajib, quota `>= 0` kelipatan `0.5`, eligibility integer `0–120` bulan.
  - Jika mode `Fixed Date`, field `MM-DD` wajib tanggal valid.
  - Opsi `First grant`: `At eligibility`, `Next renewal`, atau `Prorated` (pembulatan ke atas kelipatan `0.5` hari).
  - Perubahan policy bersifat prospektif (tidak mengubah grant/ledger yang sudah ada).

- **LV-06 — Saldo Karyawan, Renewal & Adjustment**
  - Renewal otomatis/manual idempotent dengan kunci unik `employeeId|policyId|periodStart` (tidak membuat grant duplikat).
  - Pada import awal hanya siklus berjalan yang dimaterialisasi (tidak retro-create historis).
  - Manual adjustment (HR only): tambah/kurang kelipatan `0.5` hari, effective date wajib, expiry date opsional (`>= effective`), alasan wajib, dan pengurangan tidak boleh melebihi saldo tersedia.

- **LV-07 — Integrasi Attendance**
  - Cuti yang disetujui tidak mengubah roster shift yang dipublish.
  - Pada laporan kehadiran: hari cuti tanpa clock-in diberi flag `Approved Leave` / `Unpaid Leave` / `Half-day Leave` (menghapus `Absent` untuk full-day); jika ada clock-in di hari cuti, ditambahkan flag `Leave / Attendance Conflict`.

---

### B. Modul Overtime (`p2-overtime`)

| ID | User Story | Role | Priority | Status |
|---|---|---|---|---|
| **OT-01** | Sebagai Employee, saya ingin melihat ringkasan, riwayat lembur, dan saldo menit lembur yang bisa dikonversi ke cuti. | Employee | High | To Do |
| **OT-02** | Sebagai Employee, saya ingin mengajukan lembur dengan 1–12 rentang waktu (termasuk lintas tengah malam) yang otomatis memotong jam shift reguler. | Employee | High | To Do |
| **OT-03** | Sebagai Employee, saya ingin membatalkan pengajuan lembur yang masih berstatus `Pending HR`. | Employee | Medium | To Do |
| **OT-04** | Sebagai HR, saya ingin memverifikasi (Approve / Reject) pengajuan lembur, menentukan menit disetujui, dan melihat kalkulasi upah lembur berdasarkan snapshot tarif. | HR / Admin | High | To Do |
| **OT-05** | Sebagai Employee, saya ingin langsung mengonversi saldo lembur `Convertible` yang sudah disetujui menjadi Compensatory Leave (`CL`) **tanpa approval HR** saat kebijakan konversi aktif. | Employee | Medium | To Do |
| ~~**OT-06**~~ | ~~*Review (Approve/Reject) Conversion Request oleh HR & tab `Conversion Requests`.*~~ | — | — | **Removed (Out of Scope)** |
| **OT-07** | Sebagai HR, saya ingin mengatur tarif lembur per jam (`Default` & `Cleaning Service`) berdasarkan effective date serta kebijakan konversi lembur ke cuti. | HR / Admin | High | To Do |

#### Acceptance Criteria — Overtime

- **OT-01 — Dashboard & Riwayat**
  - Mode **Personal** (`My Overtime`, `Conversions`) menampilkan metrik: total request, approved minutes, convertible balance (approved convertible minus total menit konversi yang sudah berhasil), dan pending.
  - Mode **Management** hanya tampil untuk HR/Superadmin di desktop dan **hanya berisi 2 tab**: `Overtime Requests` dan `Compensation Policy` *(tanpa tab `Conversion Requests`)*.

- **OT-02 — Pengajuan Lembur**
  - Tanggal lembur valid dan `<= today`.
  - Karyawan eligible pada setiap tanggal terdampak (termasuk `+1 day` jika lintas tengah malam).
  - Mendukung 1 hingga 12 rentang waktu (`+ Add Time`); range tambahan dapat memilih `Selected date` atau `Next day (+1)`.
  - Jika `end < start`, otomatis dianggap lintas hari (`+1 day`). `start === end` ditolak.
  - Tidak boleh overlap antar range dalam satu form maupun dengan request lembur existing (selain `Rejected` / `Cancelled`) dibandingkan secara timestamp absolut.
  - Sistem mengambil referensi shift hari tersebut (termasuk sisa overnight shift hari sebelumnya) dan otomatis mengecualikan jam shift reguler. Jika `No shift assigned`, tetap boleh submit dengan flag `Manual verification required`.
  - Menampilkan breakdown: `Before shift`, `After shift`, `Other / unassigned`, `Regular shift excluded`, dan subtotal per tanggal jika lintas hari. Total menit lembur harus `> 0`.
  - Wajib memilih `Compensation type`: `Overtime Pay` (`Payable`) atau `Convert to Leave` (`Convertible`).
  - Alasan wajib dan **dokumen pendukung wajib** (`.pdf`, `.jpg`, `.jpeg`, `.png`, maks 2 MB).
  - Status awal langsung `Pending HR` (single-step) dengan `rateSnapshot` dikunci sesuai posisi (`Cleaning Service` vs `Default`) dan effective date.

- **OT-03 — Pembatalan Lembur**
  - Hanya pemilik request dengan status `Pending HR` yang dapat membatalkan pengajuan **lembur** dengan alasan wajib.
  - *(Konversi tidak dapat dibatalkan oleh karyawan karena langsung efektif saat submit.)*

- **OT-04 — Review Lembur oleh HR**
  - Hanya HR/Superadmin (bukan pemilik request) pada status `Pending HR` yang dapat mereview.
  - Saat Approve: `approvedMinutes` wajib bilangan bulat `1` s.d. `requestedMinutes`.
  - Untuk `Payable`: `payableAmount = Math.round(approvedMinutes * rateSnapshot.rate / 60)` dan masuk sebagai input ke Payroll Draft.
  - Untuk `Convertible`: `payableAmount = 0`; jika `conversion.enabled === false`, sistem menolak approval (harus reject atau aktifkan policy terlebih dahulu).
  - Catatan review wajib diisi; status tercatat di activity history dan mengirim notifikasi ke karyawan.

- **OT-05 — Direct Conversion (Tanpa Approval HR)**
  - Tombol `+ Convert to Leave` hanya tampil jika `conversion.enabled === true`.
  - Sumber saldo hanya dari overtime `Approved` dengan `disposition === 'Convertible'` dikurangi total menit konversi yang sudah berhasil.
  - Input berupa `quantity` (jumlah konversi, bukan menit), min `step`, max `Math.floor(available / (minutesPerDay * step)) * step`, kelipatan `step`, alasan wajib.
  - Saat submit berhasil (dijalankan dalam **satu transaksi atomik**):
    - Record konversi langsung tersimpan dengan status `Approved` / `Completed` (tanpa antrian `Pending HR`).
    - Saldo convertible overtime langsung berkurang sebesar `quantity * minutesPerDay`.
    - Ledger `CL` (`Overtime Conversion`, `+quantity` hari, expiry `today + validMonths`) langsung ditambahkan (memerlukan policy `CL` berstatus `Active`).
    - Tidak mengirim notifikasi approval ke HR; dicatat di **Audit Trail** & **Balance History (`CL`)**.
    - Dilindungi dari double-submit / race condition (tidak boleh menghasilkan saldo negatif).

- **OT-07 — Konfigurasi Tarif & Conversion Policy**
  - **Pay Rates:** effective date `>= today` dan unik, tarif `Default` & `Cleaning Service` integer positif (`1` s.d. `1.000.000.000`), alasan wajib. Approved snapshot lama tidak berubah.
  - **Conversion Policy:** `enabled` (default `false`), `minutesPerDay` integer `1–1440`, `step` `0.5` atau `1`, `validMonths` integer `1–36`, serta `minutesPerDay * step` wajib bilangan bulat.

---

## 5. Test Cases (Positive & Negative)

### A. Leave Management

| ID | Tipe | Skenario | Langkah / Data Uji | Hasil yang Diharapkan |
|---|---|---|---|---|
| **TC-LV-01** | Positive | Ajukan Annual Leave (Full Day) valid | Karyawan eligible (`join` >= 12 bln), saldo 12 hari, pilih `AL` Full Day 2 hari kerja + alasan | Tersimpan status `Pending Manager` (atau `Pending HR` jika tanpa manager); saldo `pending` +2, `available` -2 |
| **TC-LV-02** | Positive | Ajukan Sick Leave dengan lampiran valid | Pilih `SL`, 1 hari kerja, alasan, upload PDF <= 2 MB | Request tersimpan; saldo `No quota` tidak berkurang |
| **TC-LV-03** | Positive | Ajukan Half Day di 1 hari kerja | Pilih `AL`, `Half Day`, `start === end` pada hari kerja | Preview & request tercatat `0.5` hari; saldo `pending` +0.5 |
| **TC-LV-04** | Positive | Rentang cuti mencakup hari OFF | Pilih `AL` Jumat–Senin (Sabtu–Minggu `OFF`) | Preview: Working days = `2`, Day off = `2`; saldo terpotong `2` hari |
| **TC-LV-05** | Positive | Approval 2-step & pemotongan ledger | Manager approve (`Pending Manager` → `Pending HR`), lalu HR approve | Status `Approved`, entry ledger `Leave Used` `-days` tercatat, notifikasi terkirim |
| **TC-LV-06** | Positive | Cancel request cuti Pending | Pemilik membatalkan request `Pending Manager` dengan alasan | Status `Cancelled`, reservasi saldo `pending` dilepas kembali |
| **TC-LV-07** | Positive | Manual adjustment & renewal idempotent | HR tambah `+2` hari, lalu jalankan `Run Renewal` dua kali | Adjustment tercatat di ledger; renewal kedua menghasilkan `0` grant duplikat |
| **TC-LV-08** | Positive | Deteksi konflik di Attendance | Cuti `Approved` pada tanggal T, namun tercatat clock-in di T | Flag laporan menampilkan `Leave / Attendance Conflict` |
| **TC-LV-09** | Negative | Submit cuti saat belum eligible | Karyawan baru (`join` < 12 bln) ajukan `AL` | Ditolak: `Check leave eligibility, dates and reason.` |
| **TC-LV-10** | Negative | Submit cuti di tanggal tanpa published shift | Pilih tanggal yang shift-nya belum dipublish | Ditolak: `Published shifts are missing for N day(s).` |
| **TC-LV-11** | Negative | Half Day > 1 tanggal / di hari OFF | Pilih `Half Day` dengan `start !== end` atau pada hari `OFF` | Ditolak: `Choose a scheduled workday; half day must be one day.` |
| **TC-LV-12** | Negative | Pengajuan cuti overlap | Ajukan cuti di tanggal yang sudah punya request `Pending`/`Approved` | Ditolak: `Overlaps an existing leave request.` |
| **TC-LV-13** | Negative | Saldo tidak cukup / lintas siklus renewal | Ajukan `AL` > `available` atau `end >= cycle.expiry` | Ditolak: `Insufficient credited balance or crosses renewal; split by cycle.` |
| **TC-LV-14** | Negative | Sick Leave tanpa dokumen / file > 2 MB / `.exe` | Submit `SL` tanpa file atau file > 2 MB / ekstensi tidak valid | Ditolak: `Supporting document is required.` / `Only PDF/JPG/PNG up to 2 MB.` |
| **TC-LV-15** | Negative | Self-approval atau salah scope | Karyawan/Manager coba approve request sendiri atau bawahan manager lain | Tombol `Review` tidak muncul / API menolak `Access denied` |
| **TC-LV-16** | Negative | Kurangi saldo manual > saldo tersedia | HR adjustment `-5` saat `available` = `3` | Ditolak: `Invalid adjustment or insufficient balance.` |
| **TC-LV-17** | Negative | Buat policy kode duplikat / format tanggal salah | Tambah policy kode `AL` atau Fixed Date `13-40` | Ditolak: `Invalid or duplicate leave policy.` |

### B. Overtime

| ID | Tipe | Skenario | Langkah / Data Uji | Hasil yang Diharapkan |
|---|---|---|---|---|
| **TC-OT-01** | Positive | Ajukan lembur di luar shift (`Overtime Pay`) | Shift `08:00–17:00`, input `17:00–20:00`, pilih `Overtime Pay`, alasan, lampiran valid | Kalkulasi `180 min`, `Regular shift excluded: 0 min`, status langsung `Pending HR`, `rateSnapshot` terkunci |
| **TC-OT-02** | Positive | Auto-exclude jam shift reguler | Shift `08:00–17:00`, input `15:00–19:00` | `Regular shift excluded: 120 min`, `Calculated overtime: 120 min` |
| **TC-OT-03** | Positive | Multi time-range & lintas hari (`+1 day`) | Range 1 `22:00–02:00`, Range 2 `Next day (+1)` `03:00–05:00` | Total terhitung benar lintas tanggal, tampil breakdown `Overtime by date` |
| **TC-OT-04** | Positive | Lembur tanpa shift assigned | Tanggal tidak punya shift, input `18:00–20:00` + lampiran | Tetap bisa submit; diberi flag `Manual verification required` |
| **TC-OT-05** | Positive | HR approve parsial (`Payable`) & cek tarif | Request `180 min`, rate Rp 40.000/jam, HR approve `120 min` | Status `Approved`, `payableAmount = Rp 80.000` |
| **TC-OT-06** | Positive | **Direct conversion** lembur ke `CL` | Policy enabled (`480 min/day`, step `0.5`), saldo convertible `480 min`, submit qty `0.5` + alasan | Status langsung `Approved`/`Completed`; saldo `CL` langsung `+0.5` hari (expiry `today + validMonths`); available convertible OT langsung turun `240 min`; tidak masuk antrian HR |
| **TC-OT-07** | Positive | Update tarif lembur dengan effective date baru | HR set rate `2027-01-01` Rp 45.000/jam (Default) & Rp 25.000/jam (Cleaning Service) | Rate baru tersimpan; request lama tetap memakai `rateSnapshot` sebelumnya |
| **TC-OT-08** | Negative | Submit lembur di tanggal masa depan | Pilih `date > today` | Ditolak: `Choose a valid overtime date.` |
| **TC-OT-09** | Negative | Seluruh range berada di dalam shift reguler | Shift `08:00–17:00`, input `09:00–12:00` | Error: `No overtime outside regular shift.` |
| **TC-OT-10** | Negative | Start time sama dengan End time | Input `18:00–18:00` | Error: `Start and end time must be different.` |
| **TC-OT-11** | Negative | Overlap antar range di satu form | Range 1 `17:00–20:00`, Range 2 `19:00–21:00` | Range ditandai merah, error `Time ranges must not overlap.` |
| **TC-OT-12** | Negative | Overlap dengan request lembur existing | Submit jam yang bersinggungan dengan OT `Pending HR`/`Approved` | Ditolak: `Overlapping overtime request.` |
| **TC-OT-13** | Negative | Submit tanpa lampiran / tanpa pilih compensation | Kosongkan dokumen pendukung atau biarkan `Select compensation type` | Ditolak: `Supporting document is required.` / `Select a compensation type.` |
| **TC-OT-14** | Negative | HR approve menit `0` atau `> requested` | Input `approvedMinutes = 0` atau `> requestedMinutes` | Ditolak: `Invalid approved duration or compensation policy.` |
| **TC-OT-15** | Negative | Approve lembur `Convertible` saat policy OFF | `conversion.enabled === false`, HR coba approve request `Convertible` | Ditolak: `Leave conversion is disabled pending HR/Legal policy validation...` |
| **TC-OT-16** | Negative | Konversi melebihi saldo atau salah kelipatan | Available `300 min`, input qty `1` atau `0.3` | Tombol submit disabled; pesan `Insufficient overtime balance` / `Invalid conversion quantity`; saldo OT & `CL` tidak berubah |
| **TC-OT-17** | Negative | Line Manager akses review Overtime | Login sebagai Line Manager di desktop | Tab Management Overtime tidak tampil; API menolak `Access denied` |
| **TC-OT-18** | Negative | Pay rate tanggal duplikat / masa lalu / non-integer | Effective date `< today` / sudah ada, atau rate `40000.5` | Ditolak: `Enter positive hourly rates, reason and a unique effective date today or later.` |
| **TC-OT-19** | Positive | Tab `Conversion Requests` tidak tampil di HR | Login sebagai HR/Superadmin di desktop, buka `Overtime` → `Management` | Hanya tampil `Overtime Requests` dan `Compensation Policy`; **tidak ada** tab `Conversion Requests` |
| **TC-OT-20** | Negative | Submit konversi saat policy `OFF` | `conversion.enabled === false`, coba submit (via UI / API) | Tombol `+ Convert to Leave` tidak muncul; API menolak (`Conversion disabled` / `Access denied`) |
| **TC-OT-21** | Negative | Double-submit / race condition konversi | Available `480 min`, submit qty `1` dua kali bersamaan | Hanya 1 transaksi berhasil; transaksi kedua ditolak karena saldo tidak mencukupi (saldo tidak pernah negatif) |
| **TC-OT-22** | Negative | Submit konversi tanpa alasan atau `CL` inactive | Kosongkan reason atau nonaktifkan policy `CL` | Ditolak; saldo OT tidak berkurang dan tidak ada entry ledger `CL` |

---

## 6. Integrasi dengan MVP 1

| Modul MVP 1 | Dampak Phase 2 |
|---|---|
| **Employee Directory** | Employee ID, `joinDate`, `resignDate`, `status`, `manager`, dan `position` (untuk menentukan rate `Cleaning Service` vs `Default`) |
| **Shift Management** | Published shift menjadi acuan utama penghitungan hari kerja cuti & pengecualian jam shift reguler pada lembur; roster **tidak pernah** diubah otomatis oleh cuti |
| **Attendance** | Mempertahankan alur QR & Attendance Correction; cuti yang disetujui hanya mengubah klasifikasi laporan & memicu flag `Leave / Attendance Conflict` jika ada clock-in |
| **Notifications** | Menggunakan bell notifikasi existing untuk Leave (submit/review) dan Overtime (submit/review). Direct conversion tidak memicu notifikasi approval HR |
| **Audit Trail** | Mencatat seluruh aktivitas: submit/cancel/review cuti, perubahan policy, adjustment saldo, renewal, submit/cancel/review lembur, update tarif, dan transaksi direct conversion |

---

## 7. Open Questions Sebelum Produksi (HR / Finance / Legal)

1. **Kebijakan Cuti:** konfirmasi tanggal cut-off renewal, aturan carry-over, prorata karyawan baru, serta integrasi kalender hari libur nasional.
2. **Kebijakan Lembur & Konversi:** validasi legal atas tarif Rp 40.000/jam (Default) & Rp 20.000/jam (Cleaning Service) serta izin ketenagakerjaan sebelum mengaktifkan konversi lembur ke cuti (`conversion.enabled = true`).
3. **Akses Mobile untuk Approval:** pastikan apakah pembatasan halaman management hanya di desktop (`min-width: 761px`) tetap berlaku di produksi.
4. **Koreksi Direct Conversion:** karena konversi tidak melalui approval HR dan tidak bisa di-cancel oleh karyawan, konfirmasi SOP HR jika ada kesalahan input konversi oleh karyawan (default: HR melakukan manual adjustment di `Employee Balance`).
