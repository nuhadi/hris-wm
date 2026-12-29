# Phase 2 (Leave & Overtime) — Daftar Celah & Kejanggalan Prototype untuk Konfirmasi PM

> **Tujuan:** Daftar temuan kejanggalan, inkonsistensi, dan aturan bisnis abu-abu dari prototype `WM_Center_People_Space_Debt.html` (**V131 | Phase 2**) yang perlu dikonfirmasi Product Manager / HR / Legal sebelum finalisasi UAT dan go-live.  
> **Tanggal:** 2026-12-29

---

## Ringkasan Cepat

| ID | Modul | Isu Utama | Prioritas | Status |
|---|---|---|---|---|
| **GAP-01** | Leave | HR bisa `Manual Adjustment` sebelum masa kerja 12 bulan, tapi kartu UI menampilkan `—` dan pengajuan cuti ditolak | High | Pending |
| **GAP-02** | Leave | Routing `Pending Manager` hanya cek `manager_id` aktif, tidak cek apakah manager punya role `line_manager` (risiko nyangkut) | High | Pending |
| **GAP-03** | Leave | HR Staff tidak bisa override/review pengajuan yang masih berstatus `Pending Manager` | Medium | Pending |
| **GAP-04** | Leave | Karyawan dengan `join_date` kosong (`NULL`) tidak akan pernah dapat kuota `AL` saat `Run Renewal` | High | Pending |
| **GAP-05** | Leave | Validasi tanggal `start_date >= today` melarang pengajuan cuti backdate (termasuk `Sick Leave`) | Medium | Pending |
| **GAP-06** | Leave | Belum ada integrasi kalender hari libur nasional (hari libur tetap dihitung hari kerja jika shift bukan `OFF`) | High | Pending |
| **GAP-07** | Leave | Aturan `carry_over`, prorata, dan cutoff renewal `AL` masih ilustratif & belum dikonfirmasi HR | Medium | Pending |
| **GAP-08** | Overtime | Role `line_manager` diberi `overtime.manage` di seeding RBAC prototype, padahal alur V128+ single-step HR | Medium | Pending |
| **GAP-09** | Overtime | Conversion Request di prototype pakai approval HR; keputusan baru langsung tanpa approval & tab HR dihapus | High | Confirmed |
| **GAP-10** | Overtime | Karena Direct Conversion tidak bisa di-cancel karyawan, perlu SOP koreksi jika salah input quantity | Medium | Pending |
| **GAP-11** | Overtime | Tarif lembur (`Rp 40.000/jam` Default & `Rp 20.000/jam` Cleaning Service) serta legalitas konversi cuti belum final | High | Pending |
| **GAP-12** | Umum | Halaman management (`leave.manage`, `overtime.manage`) di prototype dikunci hanya untuk viewport desktop (`>= 761px`) | Medium | Pending |
| **GAP-13** | Overtime | Opsi `Convert to Leave` tetap bisa dipilih saat submit meski `conversion.enabled === false`, baru gagal saat HR approve | Medium | Pending |
| **GAP-14** | Overtime | Kategori tarif `Cleaning Service` hanya mengandalkan exact text match `employee.position` (rawan typo / salah tarif) | High | Pending |
| **GAP-15** | Overtime | Tidak ada batas maksimal backdate pengajuan lembur (selama `date <= today`) | Medium | Pending |

---

## Detail Temuan & Opsi Keputusan

### GAP-01 — `Manual Adjustment` vs Eligibility `AL` (12 bulan)
- **Modul:** Leave Management
- **Di Prototype:** `saveAdjust()` mengizinkan HR menambah kuota `AL` (mis. `+12`) untuk karyawan yang masa kerjanya belum 12 bulan. Hasilnya muncul di `Balance History`, tetapi kartu saldo menyembunyikannya dengan tanda `—` (`Eligible YYYY-MM-DD`, baris 7833) dan `saveLeave()` menolak pengajuan cuti sebelum tanggal eligible.
- **Dampak / Kejanggalan:** Secara UX membingungkan HR & karyawan — saldo tertulis `+12` di riwayat tapi tidak terlihat di kartu (sudah kami tambahkan fallback tampilan di FE) dan tetap tidak bisa dipakai mengajukan cuti.
- **Opsi Keputusan:**
  - **A (Strict Eligibility):** Blokir `Manual Adjustment` di BE untuk policy yang belum eligible.
  - **B (HR Override):** Izinkan `Manual Adjustment` dan izinkan karyawan mengajukan cuti jika punya saldo manual (`available >= days`) meski belum 12 bulan.
- **Rekomendasi Dev:** **Opsi B** (lebih fleksibel untuk kasus karyawan baru / kesepakatan khusus offering letter).
- **Keputusan PM:** `[ ] Opsi A   [ ] Opsi B   Catatan: _______________`

---

### GAP-02 — `manager_id` Tanpa Role `line_manager`
- **Modul:** Leave Management
- **Di Prototype:** Routing status awal `Pending Manager` hanya mengecek `manager_id` ada, aktif, dan bukan diri sendiri (baris 7829). Untuk melihat tab `Leave Approvals` & klik `Review`, user wajib punya role `line_manager` (`leave.manage.view` + `leave.manage.review`).
- **Dampak / Kejanggalan:** Jika `manager_id` mengarah ke karyawan yang belum diberi role `line_manager`, pengajuan akan masuk `Pending Manager` tetapi manager tersebut tidak bisa melihat/mereview-nya (nyangkut).
- **Opsi Keputusan:**
  - **A (Strict):** Tetap masuk `Pending Manager`; admin harus assign role `line_manager`.
  - **B (Fallback ke HR):** Saat submit, jika direct manager tidak punya permission `leave.manage.review`, otomatis route ke `Pending HR`.
- **Rekomendasi Dev:** **Opsi B** agar pengajuan tidak pernah macet di antrian.
- **Keputusan PM:** `[ ] Opsi A   [ ] Opsi B   Catatan: _______________`

---

### GAP-03 — HR Tidak Bisa Override `Pending Manager`
- **Modul:** Leave Management
- **Di Prototype:** `reviewAllowed()` (baris 7830) hanya mengizinkan direct manager atau Superadmin untuk mereview status `Pending Manager`. HR Staff hanya bisa melihat tanpa tombol `Review`.
- **Dampak / Kejanggalan:** Jika direct manager sedang cuti panjang / tidak responsif, HR tidak bisa membantu menyelesaikan approval tanpa bantuan Superadmin.
- **Opsi Keputusan:**
  - **A:** Pertahankan strict (hanya direct manager & Superadmin).
  - **B:** Izinkan HR Staff melakukan override approval/reject `Pending Manager` dengan alasan wajib yang tercatat di audit trail.
- **Rekomendasi Dev:** **Opsi B** untuk kelancaran operasional.
- **Keputusan PM:** `[ ] Opsi A   [ ] Opsi B   Catatan: _______________`

---

### GAP-04 — Karyawan dengan `join_date` Kosong (`NULL`)
- **Modul:** Leave Management
- **Di Prototype:** `AL` membutuhkan `eligibility_months = 12` dari `join_date`. Jika `join_date` kosong, `Run Renewal` melewati karyawan tersebut dan mengembalikan `0 new grant(s)`.
- **Dampak:** Banyak akun eksisting/QA bisa terlihat tidak mendapat `AL` padahal tidak ada error yang menjelaskan penyebabnya.
- **Opsi Keputusan:**
  - **A:** Wajibkan `join_date` di Employee Directory untuk semua karyawan aktif sebelum renewal.
  - **B:** Di UI `Employee Balance` / hasil `Run Renewal`, tampilkan ringkasan karyawan yang dilewati karena `join_date` kosong atau belum eligible.
- **Rekomendasi Dev:** **A + B** (validasi data + pesan informatif saat `Run Renewal`).
- **Keputusan PM:** `[ ] Setuju   [ ] Lainnya: _______________`

---

### GAP-05 — Tidak Bisa Ajukan Cuti Backdate (Termasuk `Sick Leave`)
- **Modul:** Leave Management
- **Di Prototype:** `saveLeave()` menolak `start_date < today` untuk **semua** tipe cuti.
- **Dampak / Kejanggalan:** Karyawan yang sakit mendadak hari kemarin dan baru bisa upload surat dokter hari ini tidak bisa mengajukan `Sick Leave` untuk tanggal kemarin (harus lewat Attendance Correction atau manual adjustment).
- **Opsi Keputusan:**
  - **A:** Tetap blokir backdate untuk semua tipe cuti.
  - **B:** Izinkan backdate khusus tipe tertentu (mis. `SL` maksimal H+3 / H+7 hari kerja) dengan dokumen wajib.
- **Rekomendasi Dev:** **Opsi B** untuk `Sick Leave`.
- **Keputusan PM:** `[ ] Opsi A   [ ] Opsi B   Catatan: _______________`

---

### GAP-06 — Hari Libur Nasional Belum Terintegrasi
- **Modul:** Leave Management
- **Di Prototype:** Penghitungan hari kerja hanya membaca `attendance_effective_shifts` (`is_off`). Jika tanggal merah nasional tetap terjadwal shift kerja (bukan `OFF`), cuti akan tetap memotong saldo pada hari tersebut.
- **Opsi Keputusan:**
  - **A:** Andalkan HR untuk men-set `OFF` manual di Shift Management pada setiap tanggal merah.
  - **B:** Tambahkan master tabel `company_holidays` agar otomatis dikecualikan dari hitungan hari cuti.
- **Rekomendasi Dev:** **Opsi A** untuk rilis awal Phase 2, **Opsi B** sebagai enhancement lanjutan.
- **Keputusan PM:** `[ ] Opsi A   [ ] Opsi B   Catatan: _______________`

---

### GAP-07 — Konfirmasi Final Kebijakan Cuti (`AL`, `SL`, `UL`, `CL`)
- **Modul:** Leave Management
- **Di Prototype:** Terdapat catatan eksplisit bahwa policy default (`AL`: 12 hari, 12 bulan, `Anniversary`, `carry_over = false`) bersifat ilustratif.
- **Yang Perlu Dikonfirmasi HR:**
  - Apakah `AL` dihitung per `Anniversary` karyawan atau `Fixed Date` (1 Jan)?
  - Apakah sisa saldo `AL` hangus di akhir siklus atau boleh `carry_over` (maks berapa hari / expired kapan)?
  - Apakah ada batasan maksimal hari untuk `Sick Leave` sebelum butuh surat dokter?
- **Keputusan PM/HR:** `_______________`

---

### GAP-08 — Inkonsistensi RBAC `line_manager` pada Overtime
- **Modul:** Overtime
- **Di Prototype:** Seeding RBAC (`wm-p2-rbac-v1`, baris 5270) memberikan `overtime.manage` ke role `manager`, tetapi logic `manage()` & `reviewAllowed()` (baris 7777 & 7830) membatasi hanya `fullHR()`.
- **Rekomendasi Dev:** Hapus permission `overtime.manage` dari role `line_manager` agar RBAC sinkron dengan alur single-step HR.
- **Keputusan PM:** `[ ] Setuju   [ ] Lainnya: _______________`

---

### GAP-09 — Direct Conversion Tanpa Approval HR *(Sudah Dikonfirmasi)*
- **Modul:** Overtime
- **Di Prototype:** Conversion Request masuk `Pending HR` dan ada tab `Conversion Requests` di HR.
- **Keputusan Final (2026-12-29):** Conversion Request **langsung dieksekusi tanpa approval HR** (auto-approved, saldo `CL` langsung bertambah saat submit). Tab `Conversion Requests` di halaman HR **dihapus**.
- **Status:** ✅ Confirmed (sudah dicatat di `10-phase2-leave-overtime-backlog.md`).

---

### GAP-10 — SOP Koreksi Jika Salah Input Direct Conversion
- **Modul:** Overtime
- **Kejanggalan / Risiko:** Karena konversi langsung selesai tanpa approval HR dan tidak dapat di-cancel oleh karyawan, perlu kejelasan cara koreksi jika karyawan salah pilih jumlah konversi.
- **Opsi Keputusan:**
  - Koreksi dilakukan HR melalui `Manual Adjustment` di tab `Employee Balance` (Leave) + penyesuaian catatan Audit Trail.
  - *(Atau)* HR diberi tombol `Void / Reverse Conversion` di modul Overtime.
- **Keputusan PM:** `_______________`

---

### GAP-11 — Validasi Tarif Lembur & Legalitas Konversi Cuti
- **Modul:** Overtime
- **Di Prototype:** Tarif `Rp 40.000/jam` (Default) dan `Rp 20.000/jam` (Cleaning Service) diberi label *proposed rates (prototype)* dan fitur konversi default `OFF` menunggu sign-off HR/Legal.
- **Yang Perlu Dikonfirmasi HR/Finance/Legal:**
  - Nominal tarif lembur final per kategori posisi / jam.
  - Apakah `conversion.enabled` akan `ON` atau `OFF` saat go-live, serta rasio menit per hari (default `480` menit = 1 hari `CL`) & masa berlaku (default `12` bulan).
- **Keputusan PM/HR/Legal:** `_______________`

---

### GAP-12 — Pembatasan Viewport Desktop untuk Management
- **Modul:** Leave & Overtime
- **Di Prototype:** Halaman management (`leave.manage`, `overtime.manage`) hanya aktif di layar `min-width: 761px` (desktop).
- **Dampak:** Manager/HR yang mencoba approve cuti/lembur dari HP tidak akan melihat menu management.
- **Opsi Keputusan:**
  - **A:** Tetap desktop-only seperti prototype.
  - **B:** Izinkan approval di mobile web (responsive).
- **Rekomendasi Dev:** **Opsi B** (tampilan mobile Leave sudah responsif).
- **Keputusan PM:** `[ ] Opsi A   [ ] Opsi B   Catatan: _______________`

---

### GAP-13 — Opsi `Convert to Leave` Muncul Saat Policy Konversi `OFF`
- **Modul:** Overtime
- **Di Prototype:** Form `Request Overtime` (`otForm()`, baris 7938) tetap menampilkan pilihan `Convert to Leave` meskipun `conversion.enabled === false`. Karyawan bisa submit, tapi saat HR mencoba *Approve*, backend menolak (`Leave conversion is disabled pending HR/Legal policy validation...`).
- **Dampak / Kejanggalan:** Karyawan buang waktu mengajukan request yang pasti ditolak HR sampai policy diaktifkan.
- **Opsi Keputusan:**
  - **A:** Biarkan seperti prototype (HR yang menolak manual).
  - **B:** Sembunyikan / disable opsi `Convert to Leave` di form pengajuan ketika `conversion.enabled === false`.
- **Rekomendasi Dev:** **Opsi B**.
- **Keputusan PM:** `[ ] Opsi A   [ ] Opsi B   Catatan: _______________`

---

### GAP-14 — Tarif `Cleaning Service` Pakai String Matching `position`
- **Modul:** Overtime
- **Di Prototype:** Penentuan tarif `Rp 20.000/jam` vs `Rp 40.000/jam` dilakukan dengan membandingkan teks `position.trim().toLowerCase() === 'cleaning service'` (baris 7853).
- **Dampak / Risiko:** Karena `position` di Employee Directory berupa teks bebas, variasi seperti `"Cleaning Services"`, `"OB"`, atau `"CS"` akan otomatis dianggap `Default` (`Rp 40.000/jam`).
- **Opsi Keputusan:**
  - **A:** Tetap pakai exact match `Cleaning Service` (HR wajib menjaga penulisan posisi).
  - **B:** Tambahkan dropdown/flag kategori tarif lembur khusus di master karyawan (`overtime_rate_category`).
- **Rekomendasi Dev:** **Opsi B** untuk akurasi payroll.
- **Keputusan PM:** `[ ] Opsi A   [ ] Opsi B   Catatan: _______________`

---

### GAP-15 — Tidak Ada Batas Backdate Pengajuan Lembur
- **Modul:** Overtime
- **Di Prototype:** `otCalc()` (baris 7908) hanya menolak `date > today` tanpa batas bawah.
- **Dampak:** Karyawan bisa mengajukan lembur berbulan-bulan yang lalu (di luar cut-off payroll).
- **Opsi Keputusan:**
  - **A:** Tanpa batas backdate (hanya dibatasi review HR).
  - **B:** Batasi maksimal backdate (mis. H+7 / H+14 atau tidak boleh lebih lama dari cut-off payroll berjalan).
- **Rekomendasi Dev:** **Opsi B**.
- **Keputusan PM:** `[ ] Opsi A   [ ] Opsi B   Catatan: _______________`
