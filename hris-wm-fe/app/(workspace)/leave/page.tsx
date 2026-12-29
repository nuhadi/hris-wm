"use client";

import { FormEvent, useCallback, useEffect, useMemo, useState } from "react";
import { LoadingState } from "@/components/admin-ui";
import { useToast } from "@/components/toast";
import { api, type User } from "@/lib/api";
import "./leave.css";

type LeavePolicy = {
  code: string;
  name: string;
  unit: "quota" | "unlimited";
  defaultQuota: number;
  eligibilityMonths: number;
  renewalMode: "Anniversary" | "Fixed Date" | "Never";
  renewalMmdd: string;
  firstGrantPolicy: "At eligibility" | "Next renewal" | "Prorated";
  carryOver: boolean;
  paid: boolean;
  attachmentRequired: boolean;
  active: boolean;
};

type LeaveBalance = {
  policyCode: string;
  policyName: string;
  unit: "quota" | "unlimited";
  paid: boolean;
  attachmentRequired: boolean;
  eligible: boolean;
  eligibleDate?: string;
  granted: number;
  used: number;
  pending: number;
  available: number;
  expired: number;
};

type LeaveLedgerEntry = {
  id: string;
  employeeId: string;
  policyCode: string;
  policyName: string;
  txType: string;
  amount: number;
  effectiveDate: string;
  expiresAt?: string;
  reason: string;
  actorName: string;
  createdAt: string;
};

type LeaveRequestEvent = {
  id: string;
  action: string;
  reason: string;
  actorName: string;
  createdAt: string;
};

type LeaveRequest = {
  id: string;
  employeeId: string;
  userId: string;
  employeeCode: string;
  employeeName: string;
  branchName: string;
  policyCode: string;
  policyName: string;
  paid: boolean;
  startDate: string;
  endDate: string;
  workDates: string[];
  days: number;
  isHalfDay: boolean;
  reason: string;
  attachmentName?: string;
  hasAttachment: boolean;
  status: string;
  canReview: boolean;
  canCancel: boolean;
  createdAt: string;
  events?: LeaveRequestEvent[];
};

type LeaveEmployeeOption = {
  employeeId: string;
  employeeCode: string;
  fullName: string;
  branchName: string;
  employmentStatus: string;
  joinDate: string;
};

type LeavePreview = {
  workingDays: number;
  offDays: number;
  unknownDays: number;
  requestedDays: number;
  unit: "quota" | "unlimited";
  available: number;
};

type TabKey = "mine" | "requests" | "balances" | "policies";

function todayISO() {
  return new Date().toLocaleDateString("sv-SE", { timeZone: "Asia/Jakarta" });
}

function badgeClass(status: string) {
  if (status === "Approved" || status === "Active") return "p2-ok";
  if (status === "Rejected" || status === "Cancelled" || status === "Inactive") return "p2-bad";
  if (status.startsWith("Pending")) return "p2-warn";
  return "p2-info";
}

function fmt(n: number) {
  return Number(n || 0).toLocaleString("id-ID", { maximumFractionDigits: 2 });
}

function initials(name: string) {
  return (name || "?")
    .split(" ")
    .filter(Boolean)
    .map((w) => w[0])
    .slice(0, 2)
    .join("")
    .toUpperCase();
}

function subtractOneDay(isoDate: string) {
  const d = new Date(`${isoDate}T12:00:00Z`);
  if (Number.isNaN(d.getTime())) return isoDate;
  d.setUTCDate(d.getUTCDate() - 1);
  return d.toISOString().slice(0, 10);
}

export default function LeavePage() {
  const toast = useToast();
  const [user, setUser] = useState<User | null>(null);
  const [tab, setTab] = useState<TabKey>("mine");
  const [loading, setLoading] = useState(true);
  const [tabLoading, setTabLoading] = useState(false);

  const [policies, setPolicies] = useState<LeavePolicy[]>([]);
  const [myEmployee, setMyEmployee] = useState<{ fullName?: string; branchName?: string } | null>(null);
  const [myBalances, setMyBalances] = useState<LeaveBalance[]>([]);
  const [myLedger, setMyLedger] = useState<LeaveLedgerEntry[]>([]);
  const [myRequests, setMyRequests] = useState<LeaveRequest[]>([]);
  const [managedRequests, setManagedRequests] = useState<LeaveRequest[]>([]);

  const [employees, setEmployees] = useState<LeaveEmployeeOption[]>([]);
  const [selectedEmpId, setSelectedEmpId] = useState("");
  const [empBalances, setEmpBalances] = useState<LeaveBalance[]>([]);
  const [empLedger, setEmpLedger] = useState<LeaveLedgerEntry[]>([]);

  const [showRequestModal, setShowRequestModal] = useState(false);
  const [reqPolicy, setReqPolicy] = useState("AL");
  const [reqHalfDay, setReqHalfDay] = useState(false);
  const [reqStart, setReqStart] = useState(todayISO());
  const [reqEnd, setReqEnd] = useState(todayISO());
  const [reqReason, setReqReason] = useState("");
  const [reqFile, setReqFile] = useState<File | null>(null);
  const [preview, setPreview] = useState<LeavePreview | null>(null);
  const [submitting, setSubmitting] = useState(false);

  const [detailReq, setDetailReq] = useState<LeaveRequest | null>(null);
  const [cancelReq, setCancelReq] = useState<LeaveRequest | null>(null);
  const [cancelReason, setCancelReason] = useState("");

  const [reviewReq, setReviewReq] = useState<LeaveRequest | null>(null);
  const [reviewDecision, setReviewDecision] = useState<"Approved" | "Rejected">("Approved");
  const [reviewNote, setReviewNote] = useState("");

  const [showAdjustModal, setShowAdjustModal] = useState(false);
  const [adjPolicy, setAdjPolicy] = useState("AL");
  const [adjDir, setAdjDir] = useState<"1" | "-1">("1");
  const [adjDays, setAdjDays] = useState("1");
  const [adjDate, setAdjDate] = useState(todayISO());
  const [adjExpiry, setAdjExpiry] = useState("");
  const [adjReason, setAdjReason] = useState("");

  const [editingPolicy, setEditingPolicy] = useState<LeavePolicy | null>(null);
  const [isNewPolicy, setIsNewPolicy] = useState(false);

  const perms = useMemo(() => new Set(user?.permissions ?? []), [user]);
  const roles = useMemo(() => new Set(user?.roles ?? []), [user]);
  const isFullHR = roles.has("hr_staff") || roles.has("hr") || roles.has("superadmin") || roles.has("admin");
  const canSelfView = perms.has("leave.self.view");
  const canSelfSubmit = perms.has("leave.self.submit");
  const canManageView = perms.has("leave.manage.view");
  const canConfigure = perms.has("leave.manage.configure");
  const canAdjust = perms.has("leave.manage.adjust");

  const availableTabs = useMemo(() => {
    const out: { key: TabKey; label: string }[] = [];
    if (canSelfView) out.push({ key: "mine", label: "My Leave" });
    if (canManageView) out.push({ key: "requests", label: "Leave Approvals" });
    if (canManageView && isFullHR) out.push({ key: "balances", label: "Employee Balance" });
    if (canConfigure) out.push({ key: "policies", label: "Leave Types & Policy" });
    return out;
  }, [canSelfView, canManageView, isFullHR, canConfigure]);

  const loadPolicies = useCallback(async (includeAll: boolean) => {
    const res = await api<{ items: LeavePolicy[] }>(`leave/policies${includeAll ? "?all=1" : ""}`);
    setPolicies(res.items ?? []);
  }, []);

  const loadMine = useCallback(async () => {
    const [bal, req] = await Promise.all([
      api<{ employee?: { fullName?: string; branchName?: string }; balances: LeaveBalance[]; ledger: LeaveLedgerEntry[] }>("leave/balances/me"),
      api<{ items: LeaveRequest[] }>("leave/requests/me"),
    ]);
    setMyEmployee(bal.employee ?? null);
    setMyBalances(bal.balances ?? []);
    setMyLedger(bal.ledger ?? []);
    setMyRequests(req.items ?? []);
  }, []);

  const loadManaged = useCallback(async () => {
    const res = await api<{ items: LeaveRequest[] }>("leave/requests");
    setManagedRequests(res.items ?? []);
  }, []);

  const loadEmployeeBalance = useCallback(async (empId: string) => {
    if (!empId) return;
    const res = await api<{ balances: LeaveBalance[]; ledger: LeaveLedgerEntry[] }>(
      `leave/balances?employeeId=${encodeURIComponent(empId)}`,
    );
    setEmpBalances(res.balances ?? []);
    setEmpLedger(res.ledger ?? []);
  }, []);

  useEffect(() => {
    let active = true;
    api<User>("auth/session")
      .then((u) => {
        if (!active) return;
        setUser(u);
        const p = new Set(u.permissions ?? []);
        if (!p.has("leave.self.view") && p.has("leave.manage.view")) setTab("requests");
        else if (!p.has("leave.self.view") && p.has("leave.manage.configure")) setTab("policies");
      })
      .catch((e) => {
        if (active) toast((e as Error).message || "Gagal memuat sesi.", "error");
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, [toast]);

  useEffect(() => {
    if (!user) return;
    let active = true;
    setTabLoading(true);
    loadPolicies(canConfigure || canManageView).catch(() => {});
    const done = () => {
      if (active) setTabLoading(false);
    };
    if (tab === "mine" && canSelfView) {
      loadMine()
        .catch((e) => { if (active) toast((e as Error).message, "error"); })
        .finally(done);
    } else if (tab === "requests" && canManageView) {
      loadManaged()
        .catch((e) => { if (active) toast((e as Error).message, "error"); })
        .finally(done);
    } else if (tab === "balances" && canManageView && isFullHR) {
      api<{ items: LeaveEmployeeOption[] }>("leave/employees")
        .then((res) => {
          if (!active) return;
          const list = res.items ?? [];
          setEmployees(list);
          setSelectedEmpId((prev) => (prev && list.some((x) => x.employeeId === prev) ? prev : list[0]?.employeeId ?? ""));
        })
        .catch((e) => { if (active) toast((e as Error).message, "error"); })
        .finally(done);
    } else if (tab === "policies" && canConfigure) {
      loadPolicies(true)
        .catch((e) => { if (active) toast((e as Error).message, "error"); })
        .finally(done);
    } else {
      done();
    }
    return () => {
      active = false;
    };
  }, [user, tab, canSelfView, canManageView, canConfigure, isFullHR, loadPolicies, loadMine, loadManaged, toast]);

  useEffect(() => {
    if (tab !== "balances" || !selectedEmpId || !canManageView || !isFullHR) return;
    let active = true;
    setTabLoading(true);
    loadEmployeeBalance(selectedEmpId)
      .catch((e) => { if (active) toast((e as Error).message, "error"); })
      .finally(() => { if (active) setTabLoading(false); });
    return () => {
      active = false;
    };
  }, [tab, selectedEmpId, canManageView, isFullHR, loadEmployeeBalance, toast]);

  useEffect(() => {
    if (!showRequestModal || !reqPolicy || !reqStart || !reqEnd) return;
    let active = true;
    api<LeavePreview>("leave/requests/preview", "POST", {
      policyCode: reqPolicy,
      startDate: reqStart,
      endDate: reqHalfDay ? reqStart : reqEnd,
      isHalfDay: reqHalfDay,
    })
      .then((res) => {
        if (active) setPreview(res);
      })
      .catch(() => {
        if (active) setPreview(null);
      });
    return () => {
      active = false;
    };
  }, [showRequestModal, reqPolicy, reqStart, reqEnd, reqHalfDay]);

  async function openDetail(id: string) {
    try {
      const d = await api<LeaveRequest>(`leave/requests/${id}`);
      setDetailReq(d);
    } catch (e) {
      toast((e as Error).message, "error");
    }
  }

  async function submitLeaveRequest(ev: FormEvent) {
    ev.preventDefault();
    setSubmitting(true);
    try {
      const fd = new FormData();
      fd.append("policyCode", reqPolicy);
      fd.append("startDate", reqStart);
      fd.append("endDate", reqHalfDay ? reqStart : reqEnd);
      fd.append("isHalfDay", String(reqHalfDay));
      fd.append("reason", reqReason);
      if (reqFile) fd.append("attachment", reqFile);
      await api("leave/requests", "POST", fd);
      setShowRequestModal(false);
      setReqReason("");
      setReqFile(null);
      toast("Leave request submitted", "success");
      await loadMine();
    } catch (e) {
      toast((e as Error).message, "error");
    } finally {
      setSubmitting(false);
    }
  }

  async function submitCancel(ev: FormEvent) {
    ev.preventDefault();
    if (!cancelReq) return;
    setSubmitting(true);
    try {
      await api(`leave/requests/${cancelReq.id}/cancel`, "POST", { reason: cancelReason });
      setCancelReq(null);
      setCancelReason("");
      toast("Cancelled", "success");
      await loadMine();
    } catch (e) {
      toast((e as Error).message, "error");
    } finally {
      setSubmitting(false);
    }
  }

  async function submitReview(ev: FormEvent) {
    ev.preventDefault();
    if (!reviewReq) return;
    setSubmitting(true);
    try {
      await api(`leave/requests/${reviewReq.id}/review`, "POST", {
        decision: reviewDecision,
        reason: reviewNote,
      });
      setReviewReq(null);
      setReviewNote("");
      toast("Decision recorded", "success");
      await loadManaged();
    } catch (e) {
      toast((e as Error).message, "error");
    } finally {
      setSubmitting(false);
    }
  }

  async function runRenewal() {
    try {
      const res = await api<{ created: number }>("leave/renew", "POST", {});
      toast(`${res.created} new grant(s); duplicates skipped`, "success");
      if (selectedEmpId) await loadEmployeeBalance(selectedEmpId);
    } catch (e) {
      toast((e as Error).message, "error");
    }
  }

  async function submitAdjustment(ev: FormEvent) {
    ev.preventDefault();
    if (!selectedEmpId) return;
    setSubmitting(true);
    try {
      await api("leave/adjustments", "POST", {
        employeeId: selectedEmpId,
        policyCode: adjPolicy,
        direction: Number(adjDir),
        days: Number(adjDays),
        effectiveDate: adjDate,
        expiryDate: adjExpiry,
        reason: adjReason,
      });
      setShowAdjustModal(false);
      setAdjReason("");
      toast("Leave balance updated", "success");
      await loadEmployeeBalance(selectedEmpId);
    } catch (e) {
      toast((e as Error).message, "error");
    } finally {
      setSubmitting(false);
    }
  }

  async function submitPolicy(ev: FormEvent) {
    ev.preventDefault();
    if (!editingPolicy) return;
    setSubmitting(true);
    try {
      if (isNewPolicy) {
        await api("leave/policies", "POST", editingPolicy);
      } else {
        await api(`leave/policies/${editingPolicy.code}`, "PATCH", editingPolicy);
      }
      setEditingPolicy(null);
      toast("Policy saved", "success");
      await loadPolicies(true);
    } catch (e) {
      toast((e as Error).message, "error");
    } finally {
      setSubmitting(false);
    }
  }

  function renderBalanceCards(balances: LeaveBalance[]) {
    return (
      <div className="p2-balance-grid">
        {balances.map((b) => {
          const hasBalance = b.unit === "quota" && (b.granted > 0 || b.available > 0 || b.used > 0 || b.pending > 0);
          return (
            <div key={b.policyCode} className="p2-balance">
              <div className="p2-label">{b.policyName}</div>
              <strong>
                {b.unit === "unlimited"
                  ? b.eligible ? "No quota" : "—"
                  : b.eligible || hasBalance
                    ? `${fmt(b.available)} d`
                    : "—"}
              </strong>
              <small>
                {b.unit === "unlimited"
                  ? !b.eligible
                    ? `Eligible ${b.eligibleDate || "when configured"}`
                    : b.paid ? "Paid · policy review" : "Unpaid"
                  : !b.eligible && !hasBalance
                    ? `Eligible ${b.eligibleDate || "when configured"}`
                    : `${fmt(b.granted)} credited · ${fmt(b.used)} used · ${fmt(b.pending)} pending${!b.eligible && b.eligibleDate ? ` · Eligible ${b.eligibleDate}` : ""}`}
              </small>
            </div>
          );
        })}
      </div>
    );
  }

  function renderLedgerTable(entries: LeaveLedgerEntry[]) {
    return (
      <section className="p2-card">
        <div className="p2-card-title">
          <h2>Balance History</h2>
        </div>
        <div className="p2-table">
          <table>
            <thead>
              <tr>
                <th>Date</th>
                <th>Leave type</th>
                <th>Transaction</th>
                <th>Days</th>
                <th>Valid until</th>
                <th>Reason / Actor</th>
              </tr>
            </thead>
            <tbody>
              {entries.length === 0 ? (
                <tr><td colSpan={6} className="p2-empty">No records yet</td></tr>
              ) : entries.map((x) => (
                <tr key={x.id}>
                  <td>{x.effectiveDate}</td>
                  <td>{x.policyName}</td>
                  <td>{x.txType}</td>
                  <td>{x.amount > 0 ? `+${fmt(x.amount)}` : fmt(x.amount)}</td>
                  <td>{x.expiresAt ? subtractOneDay(x.expiresAt) : "—"}</td>
                  <td>{x.reason} · {x.actorName}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </section>
    );
  }

  function renderRequestTable(rows: LeaveRequest[], admin: boolean) {
    return (
      <div className="p2-table">
        <table>
          <thead>
            <tr>
              {admin && <th>Employee</th>}
              <th>Request</th>
              <th>Leave type</th>
              <th>Dates</th>
              <th>Days</th>
              <th>Status</th>
              <th>Action</th>
            </tr>
          </thead>
          <tbody>
            {rows.length === 0 ? (
              <tr><td colSpan={admin ? 7 : 6} className="p2-empty">No records yet</td></tr>
            ) : rows.map((r) => (
              <tr key={r.id}>
                {admin && (
                  <td>
                    <div className="p2-employee">
                      <span className="p2-avatar">{initials(r.employeeName)}</span>
                      <div>
                        <b>{r.employeeName}</b>
                        <small>{r.employeeCode} · {r.branchName}</small>
                      </div>
                    </div>
                  </td>
                )}
                <td><span className="p2-id">{r.id}</span></td>
                <td>{r.policyName}</td>
                <td>{r.startDate} → {r.endDate}</td>
                <td>{fmt(r.days)}</td>
                <td><span className={`p2-badge ${badgeClass(r.status)}`}>{r.status}</span></td>
                <td>
                  <div className="p2-actions" style={{ justifyContent: "flex-start" }}>
                    <button type="button" className="p2-btn sm" onClick={() => openDetail(r.id)}>Detail</button>
                    {r.canReview && (
                      <button
                        type="button"
                        className="p2-btn sm primary"
                        onClick={() => { setReviewReq(r); setReviewDecision("Approved"); setReviewNote(""); }}
                      >
                        Review
                      </button>
                    )}
                    {r.canCancel && (
                      <button
                        type="button"
                        className="p2-btn sm danger"
                        onClick={() => { setCancelReq(r); setCancelReason(""); }}
                      >
                        Cancel
                      </button>
                    )}
                  </div>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    );
  }

  if (loading) {
    return <LoadingState label="Memuat Leave Management..." />;
  }

  const selectedEmp = employees.find((x) => x.employeeId === selectedEmpId);

  return (
    <section className="p2">
      <div className="p2-head">
        <div>
          <h1>Leave Management</h1>
          <p className="p2-sub">Manage leave requests, policy and entitlements in one place.</p>
        </div>
      </div>

      <div className="p2-tabs" role="tablist">
        {availableTabs.map((t) => (
          <button
            key={t.key}
            type="button"
            role="tab"
            aria-selected={tab === t.key}
            className={tab === t.key ? "active" : ""}
            onClick={() => setTab(t.key)}
          >
            {t.label}
          </button>
        ))}
      </div>

      {tabLoading && <LoadingState label="Memuat data cuti..." />}

      {!tabLoading && tab === "mine" && canSelfView && (
        <>
          {renderBalanceCards(myBalances)}
          <section className="p2-card">
            <div className="p2-card-title">
              <h2>My Leave Requests</h2>
              <div className="p2-actions">
                {canSelfSubmit && (
                  <button
                    type="button"
                    className="p2-btn primary"
                    onClick={() => {
                      const activeFirst = policies.find((p) => p.active)?.code || "AL";
                      setReqPolicy(activeFirst);
                      setReqHalfDay(false);
                      setReqStart(todayISO());
                      setReqEnd(todayISO());
                      setReqReason("");
                      setReqFile(null);
                      setShowRequestModal(true);
                    }}
                  >
                    + Request Leave
                  </button>
                )}
              </div>
            </div>
            {renderRequestTable(myRequests, false)}
          </section>
          {renderLedgerTable(myLedger)}
          <div className="p2-note">
            Leave is a separate request; Attendance Correction remains retrospective. Dates follow the published shift. Pending requests reserve balance but only approval consumes it.
          </div>
        </>
      )}

      {!tabLoading && tab === "requests" && canManageView && (
        <>
          <div className="p2-stats">
            <div className="p2-stat"><small>Requests</small><b className="num">{managedRequests.length}</b><span className="foot">Visible scope</span></div>
            <div className="p2-stat"><small>Pending</small><b className="num">{managedRequests.filter((r) => r.status.startsWith("Pending")).length}</b><span className="foot">Awaiting action</span></div>
            <div className="p2-stat"><small>Approved</small><b className="num">{managedRequests.filter((r) => r.status === "Approved").length}</b><span className="foot">Completed</span></div>
            <div className="p2-stat"><small>Rejected</small><b className="num">{managedRequests.filter((r) => r.status === "Rejected").length}</b><span className="foot">Not approved</span></div>
          </div>
          <section className="p2-card">
            <div className="p2-card-title">
              <h2>Leave Approvals</h2>
            </div>
            {renderRequestTable(managedRequests, true)}
          </section>
        </>
      )}

      {!tabLoading && tab === "balances" && canManageView && isFullHR && (
        <>
          <section className="p2-card">
            <div className="p2-card-title">
              <h2>Employee Leave Balance</h2>
              <div className="p2-actions">
                {canAdjust && (
                  <>
                    <button type="button" className="p2-btn" onClick={runRenewal}>Run Renewal</button>
                    <button
                      type="button"
                      className="p2-btn primary"
                      disabled={!selectedEmpId}
                      onClick={() => {
                        const quotaFirst = policies.find((p) => p.active && p.unit === "quota")?.code || "AL";
                        setAdjPolicy(quotaFirst);
                        setAdjDir("1");
                        setAdjDays("1");
                        setAdjDate(todayISO());
                        setAdjExpiry("");
                        setAdjReason("");
                        setShowAdjustModal(true);
                      }}
                    >
                      + Adjust Quota
                    </button>
                  </>
                )}
              </div>
            </div>
            <div className="p2-filters">
              <label>
                Employee
                <select value={selectedEmpId} onChange={(e) => setSelectedEmpId(e.target.value)}>
                  {employees.map((emp) => (
                    <option key={emp.employeeId} value={emp.employeeId}>
                      {emp.employeeCode} · {emp.fullName} · {emp.branchName}
                    </option>
                  ))}
                </select>
              </label>
            </div>
            {renderBalanceCards(empBalances)}
          </section>
          {renderLedgerTable(empLedger)}
        </>
      )}

      {!tabLoading && tab === "policies" && canConfigure && (
        <>
          <section className="p2-card">
            <div className="p2-card-title">
              <h2>Leave Types &amp; Policy</h2>
              <div className="p2-actions">
                <button
                  type="button"
                  className="p2-btn primary"
                  onClick={() => {
                    setIsNewPolicy(true);
                    setEditingPolicy({
                      code: "",
                      name: "",
                      unit: "quota",
                      defaultQuota: 0,
                      eligibilityMonths: 0,
                      renewalMode: "Never",
                      renewalMmdd: "01-01",
                      firstGrantPolicy: "At eligibility",
                      carryOver: false,
                      paid: true,
                      attachmentRequired: false,
                      active: true,
                    });
                  }}
                >
                  + Add Leave Type
                </button>
              </div>
            </div>
            <div className="p2-table">
              <table>
                <thead>
                  <tr>
                    <th>Type</th>
                    <th>Default quota</th>
                    <th>Eligibility</th>
                    <th>Renewal</th>
                    <th>First grant</th>
                    <th>Expiry</th>
                    <th>Paid</th>
                    <th>Attachment</th>
                    <th>Status</th>
                    <th>Action</th>
                  </tr>
                </thead>
                <tbody>
                  {policies.length === 0 ? (
                    <tr><td colSpan={10} className="p2-empty">No records yet</td></tr>
                  ) : policies.map((p) => (
                    <tr key={p.code}>
                      <td><b>{p.name}</b><div className="p2-id">{p.code}</div></td>
                      <td>{p.unit === "unlimited" ? "No quota" : `${fmt(p.defaultQuota)} days`}</td>
                      <td>{p.eligibilityMonths} months</td>
                      <td>{p.renewalMode === "Fixed Date" ? `Every ${p.renewalMmdd}` : p.renewalMode}</td>
                      <td>{p.firstGrantPolicy || "At eligibility"}</td>
                      <td>{p.carryOver ? "No expiry" : p.renewalMode === "Never" ? "Manual / grant expiry" : "Next renewal"}</td>
                      <td>{p.paid ? "Paid" : "Unpaid"}</td>
                      <td>{p.attachmentRequired ? "Required" : "Optional"}</td>
                      <td><span className={`p2-badge ${badgeClass(p.active ? "Active" : "Inactive")}`}>{p.active ? "Active" : "Inactive"}</span></td>
                      <td>
                        <button type="button" className="p2-btn sm" onClick={() => { setIsNewPolicy(false); setEditingPolicy({ ...p }); }}>
                          Edit
                        </button>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </section>
          <div className="p2-note">
            HR must confirm first eligibility, renewal, carry over, effective changes and holidays before production. Existing grants are not rewritten when policies change.
          </div>
        </>
      )}

      {showRequestModal && (
        <div className="p2-modal-bg">
          <div className="p2-modal" role="dialog" aria-modal="true" aria-label="Request Leave">
            <div className="p2-modal-head">
              <div>
                <h2>Request Leave</h2>
                <p>
                  {myEmployee?.fullName || user?.name}
                  {myEmployee?.branchName ? ` · ${myEmployee.branchName}` : ""}
                </p>
              </div>
              <button type="button" className="p2-close" aria-label="Close" onClick={() => setShowRequestModal(false)}>×</button>
            </div>
            <form onSubmit={submitLeaveRequest} style={{ display: "contents" }}>
              <div className="p2-modal-body">
                <div className="p2-form-grid">
                  <div className="p2-form-field">
                    <label>Leave type</label>
                    <select value={reqPolicy} onChange={(e) => setReqPolicy(e.target.value)} required>
                      {policies.filter((p) => p.active).map((p) => (
                        <option key={p.code} value={p.code}>{p.name}</option>
                      ))}
                    </select>
                  </div>
                  <div className="p2-form-field">
                    <label>Duration</label>
                    <select value={reqHalfDay ? "half" : "full"} onChange={(e) => setReqHalfDay(e.target.value === "half")}>
                      <option value="full">Full Day</option>
                      <option value="half">Half Day (single date)</option>
                    </select>
                  </div>
                  <div className="p2-form-field">
                    <label>Start date</label>
                    <input type="date" value={reqStart} min={todayISO()} onChange={(e) => setReqStart(e.target.value)} required />
                  </div>
                  <div className="p2-form-field">
                    <label>End date</label>
                    <input type="date" value={reqHalfDay ? reqStart : reqEnd} min={reqStart} disabled={reqHalfDay} onChange={(e) => setReqEnd(e.target.value)} required />
                  </div>
                  <div className="p2-form-field full">
                    <label>Reason</label>
                    <textarea value={reqReason} onChange={(e) => setReqReason(e.target.value)} required />
                  </div>
                  <div className="p2-form-field full">
                    <label>Supporting document</label>
                    <input type="file" accept=".pdf,.jpg,.jpeg,.png" onChange={(e) => setReqFile(e.target.files?.[0] ?? null)} />
                    <small>PDF/JPG/PNG, maximum 2 MB.</small>
                  </div>
                  {preview && (
                    <div className="p2-preview">
                      Working days: {preview.workingDays} · Day off: {preview.offDays} · Unpublished: {preview.unknownDays} · Requested: {fmt(preview.requestedDays)} day(s).{" "}
                      {preview.unit === "quota" ? `Available today: ${fmt(preview.available)} day(s).` : "No quota deduction."}
                    </div>
                  )}
                </div>
              </div>
              <div className="p2-modal-foot">
                <button type="button" className="p2-btn" onClick={() => setShowRequestModal(false)}>Cancel</button>
                <button type="submit" className="p2-btn primary" disabled={submitting}>Submit Request</button>
              </div>
            </form>
          </div>
        </div>
      )}

      {detailReq && (
        <div className="p2-modal-bg">
          <div className="p2-modal" role="dialog" aria-modal="true" aria-label="Leave Detail">
            <div className="p2-modal-head">
              <div><h2>Leave Detail</h2><p>{detailReq.id}</p></div>
              <button type="button" className="p2-close" aria-label="Close" onClick={() => setDetailReq(null)}>×</button>
            </div>
            <div className="p2-modal-body">
              <div className="p2-form-grid">
                <div className="p2-detailrow"><small>Employee</small><b>{detailReq.employeeName}</b></div>
                <div className="p2-detailrow"><small>Request</small><b>{detailReq.id}</b></div>
                <div className="p2-detailrow"><small>Status</small><b>{detailReq.status}</b></div>
                <div className="p2-detailrow"><small>Reason</small><b>{detailReq.reason}</b></div>
                <div className="p2-detailrow"><small>Leave type</small><b>{detailReq.policyName}</b></div>
                <div className="p2-detailrow"><small>Dates</small><b>{detailReq.startDate} → {detailReq.endDate}</b></div>
                <div className="p2-detailrow"><small>Working days</small><b>{fmt(detailReq.days)}</b></div>
                <div className="p2-detailrow"><small>Payroll impact</small><b>{detailReq.paid ? "Paid" : "Unpaid"}</b></div>
                {detailReq.hasAttachment && (
                  <div className="p2-form-field full">
                    <label>Supporting document</label>
                    <a className="p2-btn sm" style={{ width: "fit-content" }} href={`/api/hris/leave/requests/${detailReq.id}/attachment`} target="_blank" rel="noreferrer">
                      {detailReq.attachmentName || "Download"}
                    </a>
                  </div>
                )}
                <div className="p2-form-field full" style={{ marginTop: 6 }}>
                  <h3 style={{ fontSize: 15, margin: "0 0 4px" }}>Activity History</h3>
                  {(detailReq.events ?? []).map((ev) => (
                    <div key={ev.id} className="p2-detailrow">
                      <small>{ev.createdAt.slice(0, 16).replace("T", " ")} · {ev.actorName}</small>
                      <b>{ev.action}{ev.reason ? ` · ${ev.reason}` : ""}</b>
                    </div>
                  ))}
                </div>
              </div>
            </div>
            <div className="p2-modal-foot">
              <button type="button" className="p2-btn" onClick={() => setDetailReq(null)}>Close</button>
            </div>
          </div>
        </div>
      )}

      {cancelReq && (
        <div className="p2-modal-bg">
          <div className="p2-modal" role="dialog" aria-modal="true" aria-label="Cancel Request">
            <div className="p2-modal-head">
              <div><h2>Cancel Request</h2><p>Pending reservation will be released.</p></div>
              <button type="button" className="p2-close" aria-label="Close" onClick={() => setCancelReq(null)}>×</button>
            </div>
            <form onSubmit={submitCancel} style={{ display: "contents" }}>
              <div className="p2-modal-body">
                <div className="p2-form-grid">
                  <div className="p2-form-field full">
                    <label>Reason</label>
                    <textarea value={cancelReason} onChange={(e) => setCancelReason(e.target.value)} required />
                  </div>
                </div>
              </div>
              <div className="p2-modal-foot">
                <button type="button" className="p2-btn" onClick={() => setCancelReq(null)}>Cancel</button>
                <button type="submit" className="p2-btn primary" disabled={submitting}>Cancel Request</button>
              </div>
            </form>
          </div>
        </div>
      )}

      {reviewReq && (
        <div className="p2-modal-bg">
          <div className="p2-modal" role="dialog" aria-modal="true" aria-label="Review Leave">
            <div className="p2-modal-head">
              <div><h2>Review Leave</h2><p>{reviewReq.employeeName} · {reviewReq.id}</p></div>
              <button type="button" className="p2-close" aria-label="Close" onClick={() => setReviewReq(null)}>×</button>
            </div>
            <form onSubmit={submitReview} style={{ display: "contents" }}>
              <div className="p2-modal-body">
                <div className="p2-form-grid">
                  <div className="p2-form-field full">
                    <label>Request</label>
                    <input value={`${reviewReq.startDate} - ${reviewReq.endDate} · ${fmt(reviewReq.days)} days`} readOnly />
                  </div>
                  <div className="p2-form-field full">
                    <label>Decision</label>
                    <select value={reviewDecision} onChange={(e) => setReviewDecision(e.target.value as "Approved" | "Rejected")}>
                      <option value="Approved">Approve</option>
                      <option value="Rejected">Reject</option>
                    </select>
                  </div>
                  <div className="p2-form-field full">
                    <label>Review notes / reason</label>
                    <textarea value={reviewNote} onChange={(e) => setReviewNote(e.target.value)} required />
                  </div>
                </div>
              </div>
              <div className="p2-modal-foot">
                <button type="button" className="p2-btn" onClick={() => setReviewReq(null)}>Cancel</button>
                <button type="submit" className="p2-btn primary" disabled={submitting}>Save Decision</button>
              </div>
            </form>
          </div>
        </div>
      )}

      {showAdjustModal && (
        <div className="p2-modal-bg">
          <div className="p2-modal" role="dialog" aria-modal="true" aria-label="Manual Leave Adjustment">
            <div className="p2-modal-head">
              <div><h2>Manual Leave Adjustment</h2><p>{selectedEmp ? `${selectedEmp.fullName} · ${selectedEmp.employeeCode}` : ""}</p></div>
              <button type="button" className="p2-close" aria-label="Close" onClick={() => setShowAdjustModal(false)}>×</button>
            </div>
            <form onSubmit={submitAdjustment} style={{ display: "contents" }}>
              <div className="p2-modal-body">
                <div className="p2-form-grid">
                  <div className="p2-form-field">
                    <label>Leave type</label>
                    <select value={adjPolicy} onChange={(e) => setAdjPolicy(e.target.value)}>
                      {policies.filter((p) => p.active && p.unit === "quota").map((p) => (
                        <option key={p.code} value={p.code}>{p.name}</option>
                      ))}
                    </select>
                  </div>
                  <div className="p2-form-field">
                    <label>Adjustment</label>
                    <select value={adjDir} onChange={(e) => setAdjDir(e.target.value as "1" | "-1")}>
                      <option value="1">Add quota</option>
                      <option value="-1">Reduce quota</option>
                    </select>
                  </div>
                  <div className="p2-form-field">
                    <label>Days</label>
                    <input type="number" min="0.5" step="0.5" value={adjDays} onChange={(e) => setAdjDays(e.target.value)} required />
                  </div>
                  <div className="p2-form-field">
                    <label>Effective date</label>
                    <input type="date" value={adjDate} onChange={(e) => setAdjDate(e.target.value)} required />
                  </div>
                  <div className="p2-form-field full">
                    <label>Expiry date (optional, inclusive)</label>
                    <input type="date" value={adjExpiry} onChange={(e) => setAdjExpiry(e.target.value)} />
                  </div>
                  <div className="p2-form-field full">
                    <label>Reason</label>
                    <textarea value={adjReason} onChange={(e) => setAdjReason(e.target.value)} required />
                  </div>
                </div>
              </div>
              <div className="p2-modal-foot">
                <button type="button" className="p2-btn" onClick={() => setShowAdjustModal(false)}>Cancel</button>
                <button type="submit" className="p2-btn primary" disabled={submitting}>Save Adjustment</button>
              </div>
            </form>
          </div>
        </div>
      )}

      {editingPolicy && (
        <div className="p2-modal-bg">
          <div className="p2-modal" role="dialog" aria-modal="true" aria-label={isNewPolicy ? "Add Leave Type" : "Edit Leave Policy"}>
            <div className="p2-modal-head">
              <div>
                <h2>{isNewPolicy ? "Add Leave Type" : "Edit Leave Policy"}</h2>
                <p>Configuration applies prospectively; grant history stays intact.</p>
              </div>
              <button type="button" className="p2-close" aria-label="Close" onClick={() => setEditingPolicy(null)}>×</button>
            </div>
            <form onSubmit={submitPolicy} style={{ display: "contents" }}>
              <div className="p2-modal-body">
                <div className="p2-form-grid">
                  <div className="p2-form-field">
                    <label>Leave code</label>
                    <input value={editingPolicy.code} readOnly={!isNewPolicy} onChange={(e) => setEditingPolicy({ ...editingPolicy, code: e.target.value.toUpperCase() })} required />
                  </div>
                  <div className="p2-form-field">
                    <label>Leave name</label>
                    <input value={editingPolicy.name} onChange={(e) => setEditingPolicy({ ...editingPolicy, name: e.target.value })} required />
                  </div>
                  <div className="p2-form-field">
                    <label>Balance type</label>
                    <select value={editingPolicy.unit} onChange={(e) => setEditingPolicy({ ...editingPolicy, unit: e.target.value as "quota" | "unlimited" })}>
                      <option value="quota">Quota</option>
                      <option value="unlimited">No quota</option>
                    </select>
                  </div>
                  <div className="p2-form-field">
                    <label>Default quota (days)</label>
                    <input type="number" min="0" step="0.5" value={editingPolicy.defaultQuota} onChange={(e) => setEditingPolicy({ ...editingPolicy, defaultQuota: Number(e.target.value) })} />
                  </div>
                  <div className="p2-form-field">
                    <label>Eligibility after (months)</label>
                    <input type="number" min="0" max="120" step="1" value={editingPolicy.eligibilityMonths} onChange={(e) => setEditingPolicy({ ...editingPolicy, eligibilityMonths: Number(e.target.value) })} />
                  </div>
                  <div className="p2-form-field">
                    <label>Renewal</label>
                    <select value={editingPolicy.renewalMode} onChange={(e) => setEditingPolicy({ ...editingPolicy, renewalMode: e.target.value as LeavePolicy["renewalMode"] })}>
                      <option value="Anniversary">Employee anniversary / eligibility date</option>
                      <option value="Fixed Date">Fixed company date</option>
                      <option value="Never">No automatic renewal</option>
                    </select>
                  </div>
                  <div className="p2-form-field">
                    <label>Fixed renewal (MM-DD)</label>
                    <input placeholder="01-01" value={editingPolicy.renewalMmdd} onChange={(e) => setEditingPolicy({ ...editingPolicy, renewalMmdd: e.target.value })} />
                  </div>
                  <div className="p2-form-field">
                    <label>First grant (fixed-date renewal)</label>
                    <select value={editingPolicy.firstGrantPolicy} onChange={(e) => setEditingPolicy({ ...editingPolicy, firstGrantPolicy: e.target.value as LeavePolicy["firstGrantPolicy"] })}>
                      <option value="At eligibility">Full on eligibility date</option>
                      <option value="Next renewal">Wait until next renewal date</option>
                      <option value="Prorated">Pro-rate to next renewal (round up 0.5 day)</option>
                    </select>
                  </div>
                  <div className="p2-form-field">
                    <label>Carry over</label>
                    <select value={editingPolicy.carryOver ? "yes" : "no"} onChange={(e) => setEditingPolicy({ ...editingPolicy, carryOver: e.target.value === "yes" })}>
                      <option value="no">Expire at next renewal</option>
                      <option value="yes">Carry balance forward</option>
                    </select>
                  </div>
                  <div className="p2-form-field">
                    <label>Payroll impact</label>
                    <select value={editingPolicy.paid ? "yes" : "no"} onChange={(e) => setEditingPolicy({ ...editingPolicy, paid: e.target.value === "yes" })}>
                      <option value="yes">Paid leave</option>
                      <option value="no">Unpaid leave</option>
                    </select>
                  </div>
                  <div className="p2-form-field">
                    <label>Document</label>
                    <select value={editingPolicy.attachmentRequired ? "yes" : "no"} onChange={(e) => setEditingPolicy({ ...editingPolicy, attachmentRequired: e.target.value === "yes" })}>
                      <option value="no">Optional</option>
                      <option value="yes">Required</option>
                    </select>
                  </div>
                  <div className="p2-form-field">
                    <label>Status</label>
                    <select value={editingPolicy.active ? "yes" : "no"} onChange={(e) => setEditingPolicy({ ...editingPolicy, active: e.target.value === "yes" })}>
                      <option value="yes">Active</option>
                      <option value="no">Inactive</option>
                    </select>
                  </div>
                </div>
              </div>
              <div className="p2-modal-foot">
                <button type="button" className="p2-btn" onClick={() => setEditingPolicy(null)}>Cancel</button>
                <button type="submit" className="p2-btn primary" disabled={submitting}>Save Policy</button>
              </div>
            </form>
          </div>
        </div>
      )}
    </section>
  );
}
