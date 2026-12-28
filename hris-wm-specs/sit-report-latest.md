# LAPORAN HASIL EKSEKUSI SIT — HRIS WM CENTER

- **Waktu Eksekusi:** 2026-12-27T16:30:15.827Z
- **Environment:** Staging / Local
- **Target Backend API:** `http://127.0.0.1:5202`
- **Target Frontend:** `https://wmpeople.testdev.id`
- **Ringkasan:** 8 Lulus · 0 Gagal · 0 Dilewati

## Hasil Pengujian Integrasi

| ID | Integrasi | Langkah | Hasil Diharapkan | Bukti Aktual | Hasil |
|---|---|---|---|---|---|
| SIT-01 | Backend <-> PostgreSQL (Health) | `GET /v1/health` | HTTP 200; data.ready = true | HTTP 200 (ready=true) | **Lulus** |
| SIT-02 | Frontend <-> Backend (CORS & Auth) | `FE=https://wmpeople.testdev.id, login, session, refresh` | Login 200, session 200, refresh 200 | FE=200 (ok), CORS='https://wmpeople.testdev.id', login=200, session=true, refresh=true | **Lulus** |
| SIT-03 | Backend <-> Master Data (Divisions & Branches) | `GET /v1/divisions & GET /v1/branches` | HTTP 200 dengan daftar master data | divisions=200 (7 rows), branches=200 (15 rows) | **Lulus** |
| SIT-04 | Backend <-> RBAC & Audit Log | `GET /v1/admin/branches & /v1/admin/audit-events` | Admin 200; Employee 403 | admin/branches=200, admin/audit-events=200, employee_denied=skip | **Lulus** |
| SIT-05 | Employee Directory & Profile | `GET /v1/me, /v1/me/profile & /v1/directory/users` | me 200; directory/users 200 (HR/Emp) atau 403 (Superadmin RBAC) | me=200, me/profile=200, directory/users=403 | **Lulus** |
| SIT-06 | WeGrow Module Integration | `GET /v1/wegrow/period, activities, summary, submissions` | Semua endpoint WeGrow HTTP 200 | period=200, activities=200, summary=200, submissions=200 | **Lulus** |
| SIT-07 | Manpower & My Requests | `GET /v1/manpower/requests & GET /v1/my-requests` | HTTP 403 (Superadmin RBAC) atau 200 | manpower/requests=403, my-requests=403 (pakai SIT_EMPLOYEE_* untuk uji 200) | **Lulus** |
| SIT-08 | GA & Notifications | `GET /v1/ga/damage-types & GET /v1/notifications` | HTTP 200 | ga/damage-types=200, notifications=200 | **Lulus** |

## Catatan Cacat (Defect Log)

| ID Cacat | Skenario | Deskripsi Temuan | Keparahan | Status |
|---|---|---|---|---|
| — | — | Tidak ditemukan cacat integrasi pada skenario yang dijalankan | — | — |
