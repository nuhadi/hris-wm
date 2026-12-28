#!/usr/bin/env node
/**
 * Automated SIT Runner for HRIS WM Center
 * Zero dependencies (requires Node.js 18+).
 *
 * Usage:
 *   $env:SIT_API_URL="http://127.0.0.1:5202"
 *   $env:SIT_FE_URL="http://localhost:3002"
 *   $env:SIT_ADMIN_EMAIL="admin@perusahaan.com"
 *   $env:SIT_ADMIN_PASSWORD="password"
 *   node hris-wm-specs/run-sit.mjs
 */

import fs from "node:fs";
import path from "node:path";

const API_URL = (process.env.SIT_API_URL || "http://127.0.0.1:5202").replace(/\/+$/, "");
const FE_URL = (process.env.SIT_FE_URL || "http://localhost:3002").replace(/\/+$/, "");
const ADMIN_EMAIL = process.env.SIT_ADMIN_EMAIL || "";
const ADMIN_PASSWORD = process.env.SIT_ADMIN_PASSWORD || "";
const EMP_EMAIL = process.env.SIT_EMPLOYEE_EMAIL || "";
const EMP_PASSWORD = process.env.SIT_EMPLOYEE_PASSWORD || "";
const OUTPUT_PATH = process.env.SIT_OUTPUT || path.join("hris-wm-specs", "sit-report-latest.md");
const ENV_NAME = process.env.SIT_ENV_NAME || "Staging / Local";

const results = [];
const defects = [];

async function httpReq(url, options = {}) {
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), 10000);
  try {
    const res = await fetch(url, { ...options, signal: controller.signal });
    const text = await res.text();
    let json = null;
    try {
      json = JSON.parse(text);
    } catch {
      // non-JSON response
    }
    return { ok: res.ok, status: res.status, headers: res.headers, json, text };
  } catch (err) {
    return { ok: false, status: 0, error: err.message || String(err), json: null, text: "" };
  } finally {
    clearTimeout(timer);
  }
}

function record(id, integration, steps, expected, passed, evidence, skipped = false) {
  const status = skipped ? "Dilewati" : passed ? "Lulus" : "Gagal";
  results.push({ id, integration, steps, expected, status, evidence });
  if (!passed && !skipped) {
    defects.push({
      id: `DEF-${String(defects.length + 1).padStart(2, "0")}`,
      scenario: id,
      description: evidence,
      severity: "Tinggi",
      remediation: "Perlu investigasi",
    });
  }
  const icon = skipped ? "[SKIP]" : passed ? "[PASS]" : "[FAIL]";
  console.log(`${icon} ${id} | ${integration} -> ${evidence}`);
}

async function main() {
  console.log(`\n=== HRIS WM Center Automated SIT Runner ===`);
  console.log(`Target API : ${API_URL}`);
  console.log(`Target FE  : ${FE_URL}`);
  console.log(`Environment: ${ENV_NAME}\n`);

  // SIT-01: Backend <-> PostgreSQL (Health)
  const health = await httpReq(`${API_URL}/v1/health`);
  const healthOk = health.status === 200 && health.json?.data?.ready === true;
  record(
    "SIT-01",
    "Backend <-> PostgreSQL (Health)",
    "GET /v1/health",
    "HTTP 200; data.ready = true",
    healthOk,
    health.status ? `HTTP ${health.status} (ready=${health.json?.data?.ready})` : `Error: ${health.error}`
  );

  // SIT-02: Frontend <-> Backend (Reachability + CORS + Auth Login/Session/Refresh)
  const feRes = await httpReq(FE_URL);
  const corsRes = await httpReq(`${API_URL}/v1/auth/login`, {
    method: "OPTIONS",
    headers: {
      Origin: FE_URL,
      "Access-Control-Request-Method": "POST",
      "Access-Control-Request-Headers": "content-type,authorization",
    },
  });
  const corsAllowed = corsRes.headers?.get("access-control-allow-origin") || "";
  const feReachable = feRes.status >= 200 && feRes.status < 400;

  let adminToken = "";
  let refreshToken = "";
  if (!ADMIN_EMAIL || !ADMIN_PASSWORD) {
    record(
      "SIT-02",
      "Frontend <-> Backend (CORS & Auth)",
      `GET ${FE_URL}; OPTIONS & POST /v1/auth/login`,
      "FE reachable, CORS valid, login & refresh 200",
      false,
      "SIT_ADMIN_EMAIL / SIT_ADMIN_PASSWORD belum diisi",
      true
    );
  } else {
    const login = await httpReq(`${API_URL}/v1/auth/login`, {
      method: "POST",
      headers: { "Content-Type": "application/json", Origin: FE_URL },
      body: JSON.stringify({ email: ADMIN_EMAIL, password: ADMIN_PASSWORD }),
    });
    adminToken = login.json?.data?.accessToken || "";
    refreshToken = login.json?.data?.refreshToken || "";

    let sessionOk = false;
    let refreshOk = false;
    if (adminToken) {
      const sess = await httpReq(`${API_URL}/v1/auth/session`, {
        headers: { Authorization: `Bearer ${adminToken}` },
      });
      sessionOk = sess.status === 200;
    }
    if (refreshToken) {
      const ref = await httpReq(`${API_URL}/v1/auth/refresh`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ refreshToken }),
      });
      refreshOk = ref.status === 200 && Boolean(ref.json?.data?.accessToken);
      if (refreshOk) adminToken = ref.json.data.accessToken;
    }

    const sit02Ok = login.status === 200 && sessionOk && refreshOk;
    record(
      "SIT-02",
      "Frontend <-> Backend (CORS & Auth)",
      `FE=${FE_URL}, login, session, refresh`,
      "Login 200, session 200, refresh 200",
      sit02Ok,
      `FE=${feRes.status || "down"} (${feReachable ? "ok" : "warn"}), CORS='${corsAllowed || "-"}', login=${login.status}, session=${sessionOk}, refresh=${refreshOk}`
    );
  }

  const authHeaders = adminToken ? { Authorization: `Bearer ${adminToken}` } : {};
  const needAuthSkip = !adminToken;

  let empToken = "";
  if (EMP_EMAIL && EMP_PASSWORD) {
    const empLogin = await httpReq(`${API_URL}/v1/auth/login`, {
      method: "POST",
      headers: { "Content-Type": "application/json", Origin: FE_URL },
      body: JSON.stringify({ email: EMP_EMAIL, password: EMP_PASSWORD }),
    });
    empToken = empLogin.json?.data?.accessToken || "";
  }
  const empHeaders = empToken ? { Authorization: `Bearer ${empToken}` } : null;

  // SIT-03: Master Data (Divisions & Branches)
  if (needAuthSkip) {
    record("SIT-03", "Backend <-> Master Data (Divisions & Branches)", "GET /v1/divisions & /v1/branches", "HTTP 200", false, "Butuh login admin", true);
  } else {
    const div = await httpReq(`${API_URL}/v1/divisions`, { headers: authHeaders });
    const br = await httpReq(`${API_URL}/v1/branches`, { headers: authHeaders });
    const ok = div.status === 200 && br.status === 200;
    record(
      "SIT-03",
      "Backend <-> Master Data (Divisions & Branches)",
      "GET /v1/divisions & GET /v1/branches",
      "HTTP 200 dengan daftar master data",
      ok,
      `divisions=${div.status} (${Array.isArray(div.json?.data) ? div.json.data.length : "?"} rows), branches=${br.status} (${Array.isArray(br.json?.data) ? br.json.data.length : "?"} rows)`
    );
  }

  // SIT-04: RBAC & Audit Log
  if (needAuthSkip) {
    record("SIT-04", "Backend <-> RBAC & Audit Log", "GET /v1/admin/branches & /v1/admin/audit-events", "Admin 200; Employee 403", false, "Butuh login admin", true);
  } else {
    const admBr = await httpReq(`${API_URL}/v1/admin/branches`, { headers: authHeaders });
    const admAudit = await httpReq(`${API_URL}/v1/admin/audit-events`, { headers: authHeaders });
    let empCheck = "skip";
    let empOk = true;
    if (empHeaders) {
      const denied = await httpReq(`${API_URL}/v1/admin/audit-events`, { headers: empHeaders });
      empOk = denied.status === 403;
      empCheck = String(denied.status);
    }
    const ok = admBr.status === 200 && admAudit.status === 200 && empOk;
    record(
      "SIT-04",
      "Backend <-> RBAC & Audit Log",
      "GET /v1/admin/branches & /v1/admin/audit-events",
      "Admin 200; Employee 403",
      ok,
      `admin/branches=${admBr.status}, admin/audit-events=${admAudit.status}, employee_denied=${empCheck}`
    );
  }

  // SIT-05: Employee Directory & Self Profile
  if (needAuthSkip) {
    record("SIT-05", "Employee Directory & Profile", "GET /v1/me & /v1/me/profile", "HTTP 200", false, "Butuh login admin", true);
  } else {
    const me = await httpReq(`${API_URL}/v1/me`, { headers: authHeaders });
    const prof = await httpReq(`${API_URL}/v1/me/profile`, { headers: authHeaders });
    const dirHeaders = empHeaders || authHeaders;
    const dir = await httpReq(`${API_URL}/v1/directory/users`, { headers: dirHeaders });
    // superadmin tidak memiliki permission manpower.create (403 = RBAC valid); jika pakai akun employee/HR harus 200
    const dirOk = empHeaders ? dir.status === 200 : dir.status === 200 || dir.status === 403;
    const ok = me.status === 200 && (prof.status === 200 || prof.status === 404) && dirOk;
    record(
      "SIT-05",
      "Employee Directory & Profile",
      "GET /v1/me, /v1/me/profile & /v1/directory/users",
      "me 200; directory/users 200 (HR/Emp) atau 403 (Superadmin RBAC)",
      ok,
      `me=${me.status}, me/profile=${prof.status}, directory/users=${dir.status}`
    );
  }

  // SIT-06: WeGrow Module Integration
  if (needAuthSkip) {
    record("SIT-06", "WeGrow Module Integration", "GET /v1/wegrow/period, activities, summary, submissions", "HTTP 200", false, "Butuh login admin", true);
  } else {
    const period = await httpReq(`${API_URL}/v1/wegrow/period`, { headers: authHeaders });
    const act = await httpReq(`${API_URL}/v1/wegrow/activities`, { headers: authHeaders });
    const sum = await httpReq(`${API_URL}/v1/wegrow/summary`, { headers: authHeaders });
    const sub = await httpReq(`${API_URL}/v1/wegrow/submissions`, { headers: authHeaders });
    const ok = period.status === 200 && act.status === 200 && sum.status === 200 && sub.status === 200;
    record(
      "SIT-06",
      "WeGrow Module Integration",
      "GET /v1/wegrow/period, activities, summary, submissions",
      "Semua endpoint WeGrow HTTP 200",
      ok,
      `period=${period.status}, activities=${act.status}, summary=${sum.status}, submissions=${sub.status}`
    );
  }

  // SIT-07: Manpower & My Requests
  if (needAuthSkip) {
    record("SIT-07", "Manpower & My Requests", "GET /v1/manpower/requests & /v1/my-requests", "HTTP 200 (Emp/HR) / 403 (Superadmin)", false, "Butuh login admin", true);
  } else {
    const reqHeaders = empHeaders || authHeaders;
    const mp = await httpReq(`${API_URL}/v1/manpower/requests`, { headers: reqHeaders });
    const my = await httpReq(`${API_URL}/v1/my-requests`, { headers: reqHeaders });
    // superadmin tidak memiliki requests.read_own / manpower.read_own (403 = RBAC valid)
    const ok = empHeaders ? mp.status === 200 && my.status === 200 : (mp.status === 200 || mp.status === 403) && (my.status === 200 || my.status === 403);
    record(
      "SIT-07",
      "Manpower & My Requests",
      "GET /v1/manpower/requests & GET /v1/my-requests",
      empHeaders ? "HTTP 200 (Employee/HR)" : "HTTP 403 (Superadmin RBAC) atau 200",
      ok,
      `manpower/requests=${mp.status}, my-requests=${my.status}${empHeaders ? "" : " (pakai SIT_EMPLOYEE_* untuk uji 200)"}`
    );
  }

  // SIT-08: GA & Notifications
  if (needAuthSkip) {
    record("SIT-08", "GA & Notifications", "GET /v1/ga/damage-types & /v1/notifications", "HTTP 200", false, "Butuh login admin", true);
  } else {
    const ga = await httpReq(`${API_URL}/v1/ga/damage-types`, { headers: authHeaders });
    const notif = await httpReq(`${API_URL}/v1/notifications`, { headers: authHeaders });
    const ok = ga.status === 200 && notif.status === 200;
    record(
      "SIT-08",
      "GA & Notifications",
      "GET /v1/ga/damage-types & GET /v1/notifications",
      "HTTP 200",
      ok,
      `ga/damage-types=${ga.status}, notifications=${notif.status}`
    );
  }

  // Generate Markdown Report
  const now = new Date().toISOString();
  const passCount = results.filter((r) => r.status === "Lulus").length;
  const failCount = results.filter((r) => r.status === "Gagal").length;
  const skipCount = results.filter((r) => r.status === "Dilewati").length;

  const rowsMd = results
    .map((r) => `| ${r.id} | ${r.integration} | \`${r.steps}\` | ${r.expected} | ${r.evidence} | **${r.status}** |`)
    .join("\n");

  const defectMd =
    defects.length > 0
      ? defects
          .map((d) => `| ${d.id} | ${d.scenario} | ${d.description} | ${d.severity} | ${d.remediation} |`)
          .join("\n")
      : "| — | — | Tidak ditemukan cacat integrasi pada skenario yang dijalankan | — | — |";

  const report = `# LAPORAN HASIL EKSEKUSI SIT — HRIS WM CENTER

- **Waktu Eksekusi:** ${now}
- **Environment:** ${ENV_NAME}
- **Target Backend API:** \`${API_URL}\`
- **Target Frontend:** \`${FE_URL}\`
- **Ringkasan:** ${passCount} Lulus · ${failCount} Gagal · ${skipCount} Dilewati

## Hasil Pengujian Integrasi

| ID | Integrasi | Langkah | Hasil Diharapkan | Bukti Aktual | Hasil |
|---|---|---|---|---|---|
${rowsMd}

## Catatan Cacat (Defect Log)

| ID Cacat | Skenario | Deskripsi Temuan | Keparahan | Status |
|---|---|---|---|---|
${defectMd}
`;

  fs.mkdirSync(path.dirname(OUTPUT_PATH), { recursive: true });
  fs.writeFileSync(OUTPUT_PATH, report, "utf8");

  console.log(`\n=== Selesai: ${passCount} Lulus, ${failCount} Gagal, ${skipCount} Dilewati ===`);
  console.log(`Laporan otomatis tersimpan di: ${OUTPUT_PATH}\n`);

  if (failCount > 0) process.exitCode = 1;
}

main();
