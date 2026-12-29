"use client";

import { FormEvent, useCallback, useEffect, useMemo, useState } from "react";
import { LoadingState } from "@/components/admin-ui";
import { useToast } from "@/components/toast";
import { api, type User } from "@/lib/api";
import "../leave/leave.css";
import "./overtime.css";

type RangeRow = { id: number; start: string; end: string; day: 0 | 1 };

type ShiftDayRef = { offset: number; date: string; status: string; labels: string[]; manual: boolean };
type ShiftSnapshot = { status: string; labels: string[]; manual: boolean; days?: ShiftDayRef[] };
type DateSubtotal = { date: string; minutes: number };
type RateSnapshot = { position: string; rate: number; effective: string; category: string };

type OTCalc = {
  shift: ShiftSnapshot;
  minutes: number;
  inputMinutes: number;
  excluded: number;
  before: number;
  after: number;
  other: number;
  byDate: DateSubtotal[];
  error: string;
  conflicts: number[];
};

type OTEvent = { id: string; action: string; reason: string; actorName: string; createdAt: string };

type OTRequest = {
  id: string;
  employeeId: string;
  userId: string;
  employeeCode: string;
  employeeName: string;
  branchName: string;
  workDate: string;
  startTime: string;
  endTime: string;
  ranges: [string, string][];
  timelineRanges: [number, number][];
  byDate: DateSubtotal[];
  shiftSnapshot: ShiftSnapshot;
  breakdownBefore: number;
  breakdownAfter: number;
  breakdownOther: number;
  breakdownExcluded: number;
  minutes: number;
  approvedMinutes?: number;
  requestedCompensation: "Payable" | "Convertible";
  disposition: string;
  rateSnapshot?: RateSnapshot;
  payableAmount?: number;
  reason: string;
  attachmentName?: string;
  hasAttachment: boolean;
  status: string;
  canReview: boolean;
  canCancel: boolean;
  createdAt: string;
  events?: OTEvent[];
};

type OTConversion = {
  id: string;
  quantity: number;
  minutes: number;
  days: number;
  rateMinutesPerDay: number;
  validMonths: number;
  reason: string;
  status: string;
  createdAt: string;
};

type OTConversionPolicy = { enabled: boolean; minutesPerDay: number; step: number; validMonths: number };
type OTRatePolicy = { id: string; effectiveDate: string; standardRate: number; cleaningRate: number; reason: string; actorName: string };
type OTSummary = {
  employee?: { fullName?: string; branchName?: string };
  requestedCount: number;
  approvedMinutes: number;
  convertibleMinutes: number;
  pendingCount: number;
  clAvailable: number;
  conversionPolicy: OTConversionPolicy;
};

type TabKey = "mine" | "conversions" | "requests" | "policy";

function todayISO() {
  return new Date().toLocaleDateString("sv-SE", { timeZone: "Asia/Jakarta" });
}

function fmt(n: number) {
  return Number(n || 0).toLocaleString("id-ID", { maximumFractionDigits: 2 });
}

function money(n: number) {
  return `Rp ${Number(n || 0).toLocaleString("id-ID")}`;
}

function otDuration(n: number) {
  const h = Math.floor(n / 60);
  const m = n % 60;
  return `${h ? `${h}h ` : ""}${m}m (${n} min)`;
}

function compLabel(x: string) {
  if (x === "Payable") return "Overtime Pay";
  if (x === "Convertible") return "Convert to Leave";
  return "Not selected";
}

function badgeClass(status: string) {
  if (status === "Approved" || status === "Active") return "p2-ok";
  if (status === "Rejected" || status === "Cancelled" || status === "Inactive") return "p2-bad";
  if (status.startsWith("Pending")) return "p2-warn";
  return "p2-info";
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

export default function OvertimePage() {
  const toast = useToast();
  const [user, setUser] = useState<User | null>(null);
  const [tab, setTab] = useState<TabKey>("mine");
  const [loading, setLoading] = useState(true);
  const [tabLoading, setTabLoading] = useState(false);
  const [submitting, setSubmitting] = useState(false);

  const [summary, setSummary] = useState<OTSummary | null>(null);
  const [myRequests, setMyRequests] = useState<OTRequest[]>([]);
  const [myConversions, setMyConversions] = useState<OTConversion[]>([]);
  const [managedRequests, setManagedRequests] = useState<OTRequest[]>([]);
  const [convPolicy, setConvPolicy] = useState<OTConversionPolicy>({ enabled: false, minutesPerDay: 480, step: 0.5, validMonths: 12 });
  const [rates, setRates] = useState<OTRatePolicy[]>([]);

  const [showOTModal, setShowOTModal] = useState(false);
  const [otDate, setOtDate] = useState(todayISO());
  const [otRanges, setOtRanges] = useState<RangeRow[]>([{ id: 1, start: "", end: "", day: 0 }]);
  const [otSeq, setOtSeq] = useState(2);
  const [otComp, setOtComp] = useState<"" | "Payable" | "Convertible">("");
  const [otReason, setOtReason] = useState("");
  const [otFile, setOtFile] = useState<File | null>(null);
  const [otPreview, setOtPreview] = useState<OTCalc | null>(null);

  const [showConvModal, setShowConvModal] = useState(false);
  const [convQty, setConvQty] = useState("");
  const [convReason, setConvReason] = useState("");

  const [detailReq, setDetailReq] = useState<OTRequest | null>(null);
  const [cancelReq, setCancelReq] = useState<OTRequest | null>(null);
  const [cancelReason, setCancelReason] = useState("");

  const [reviewReq, setReviewReq] = useState<OTRequest | null>(null);
  const [reviewDecision, setReviewDecision] = useState<"Approved" | "Rejected">("Approved");
  const [reviewMinutes, setReviewMinutes] = useState("60");
  const [reviewNote, setReviewNote] = useState("");

  const [showConvPolicyModal, setShowConvPolicyModal] = useState(false);
  const [editConvPolicy, setEditConvPolicy] = useState<OTConversionPolicy>({ enabled: false, minutesPerDay: 480, step: 0.5, validMonths: 12 });

  const [showRateModal, setShowRateModal] = useState(false);
  const [rateEffective, setRateEffective] = useState(todayISO());
  const [rateStandard, setRateStandard] = useState("40000");
  const [rateCleaning, setRateCleaning] = useState("20000");
  const [rateReason, setRateReason] = useState("");

  const perms = useMemo(() => new Set(user?.permissions ?? []), [user]);
  const roles = useMemo(() => new Set(user?.roles ?? []), [user]);
  const isFullHR = roles.has("hr_staff") || roles.has("hr") || roles.has("superadmin") || roles.has("admin");
  const canSelfView = perms.has("overtime.self.view");
  const canSelfSubmit = perms.has("overtime.self.submit");
  const canManageView = isFullHR && perms.has("overtime.manage.view");
  const canConfigure = isFullHR && perms.has("overtime.manage.configure");

  const personalTabs = useMemo<{ key: TabKey; label: string }[]>(() => {
    if (!canSelfView) return [];
    return [
      { key: "mine", label: "My Overtime" },
      { key: "conversions", label: "Conversions" },
    ];
  }, [canSelfView]);

  const managementTabs = useMemo<{ key: TabKey; label: string }[]>(() => {
    const out: { key: TabKey; label: string }[] = [];
    if (canManageView) out.push({ key: "requests", label: "Overtime Requests" });
    if (canConfigure) out.push({ key: "policy", label: "Compensation Policy" });
    return out;
  }, [canManageView, canConfigure]);

  const isPersonalMode = personalTabs.some((t) => t.key === tab);
  const activeGroupTabs = isPersonalMode ? personalTabs : managementTabs;

  const loadMine = useCallback(async () => {
    const [sum, reqs, convs] = await Promise.all([
      api<OTSummary>("overtime/summary/me"),
      api<{ items: OTRequest[] }>("overtime/requests/me"),
      api<{ items: OTConversion[] }>("overtime/conversions/me"),
    ]);
    setSummary(sum);
    setConvPolicy(sum.conversionPolicy);
    setMyRequests(reqs.items ?? []);
    setMyConversions(convs.items ?? []);
  }, []);

  const loadManaged = useCallback(async () => {
    const res = await api<{ items: OTRequest[] }>("overtime/requests");
    setManagedRequests(res.items ?? []);
  }, []);

  const loadPolicy = useCallback(async () => {
    const res = await api<{ conversion: OTConversionPolicy; rates: OTRatePolicy[] }>("overtime/policy");
    setConvPolicy(res.conversion);
    setRates(res.rates ?? []);
  }, []);

  useEffect(() => {
    let active = true;
    api<User>("auth/session")
      .then((u) => {
        if (!active) return;
        setUser(u);
        const p = new Set(u.permissions ?? []);
        const r = new Set(u.roles ?? []);
        const hr = r.has("hr_staff") || r.has("hr") || r.has("superadmin") || r.has("admin");
        if (!p.has("overtime.self.view") && hr && p.has("overtime.manage.view")) setTab("requests");
        else if (!p.has("overtime.self.view") && hr && p.has("overtime.manage.configure")) setTab("policy");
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
    const done = () => {
      if (active) setTabLoading(false);
    };
    if ((tab === "mine" || tab === "conversions") && canSelfView) {
      loadMine()
        .catch((e) => { if (active) toast((e as Error).message, "error"); })
        .finally(done);
    } else if (tab === "requests" && canManageView) {
      loadManaged()
        .catch((e) => { if (active) toast((e as Error).message, "error"); })
        .finally(done);
    } else if (tab === "policy" && canConfigure) {
      loadPolicy()
        .catch((e) => { if (active) toast((e as Error).message, "error"); })
        .finally(done);
    } else {
      done();
    }
    return () => {
      active = false;
    };
  }, [user, tab, canSelfView, canManageView, canConfigure, loadMine, loadManaged, loadPolicy, toast]);

  useEffect(() => {
    if (!showOTModal || !otDate) return;
    let active = true;
    api<OTCalc>("overtime/requests/preview", "POST", {
      date: otDate,
      ranges: otRanges.map((r) => ({ start: r.start, end: r.end, day: r.day })),
    })
      .then((res) => {
        if (active) setOtPreview(res);
      })
      .catch(() => {
        if (active) setOtPreview(null);
      });
    return () => {
      active = false;
    };
  }, [showOTModal, otDate, otRanges]);

  const maxConvQty = useMemo(() => {
    const avail = summary?.convertibleMinutes ?? 0;
    const unit = convPolicy.minutesPerDay * convPolicy.step;
    if (unit <= 0) return 0;
    return Math.floor(avail / unit) * convPolicy.step;
  }, [summary, convPolicy]);

  const convQtyNum = Number(convQty);
  const convMinutes = Math.round(convQtyNum * convPolicy.minutesPerDay);
  const convValid =
    convPolicy.enabled &&
    maxConvQty >= convPolicy.step &&
    Number.isFinite(convQtyNum) &&
    convQtyNum >= convPolicy.step &&
    convQtyNum <= maxConvQty &&
    Math.abs(convQtyNum / convPolicy.step - Math.round(convQtyNum / convPolicy.step)) < 1e-6;

  async function openDetail(id: string) {
    try {
      const d = await api<OTRequest>(`overtime/requests/${id}`);
      setDetailReq(d);
    } catch (e) {
      toast((e as Error).message, "error");
    }
  }

  async function submitOT(ev: FormEvent) {
    ev.preventDefault();
    setSubmitting(true);
    try {
      const fd = new FormData();
      fd.append("date", otDate);
      fd.append("ranges", JSON.stringify(otRanges.map((r) => ({ start: r.start, end: r.end, day: r.day }))));
      fd.append("requestedCompensation", otComp);
      fd.append("reason", otReason);
      if (otFile) fd.append("attachment", otFile);
      await api("overtime/requests", "POST", fd);
      setShowOTModal(false);
      setOtReason("");
      setOtFile(null);
      toast("Overtime submitted", "success");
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
      await api(`overtime/requests/${cancelReq.id}/cancel`, "POST", { reason: cancelReason });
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
      await api(`overtime/requests/${reviewReq.id}/review`, "POST", {
        decision: reviewDecision,
        approvedMinutes: Number(reviewMinutes),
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

  async function submitDirectConversion(ev: FormEvent) {
    ev.preventDefault();
    setSubmitting(true);
    try {
      await api("overtime/conversions", "POST", {
        quantity: Number(convQty),
        reason: convReason,
      });
      setShowConvModal(false);
      setConvReason("");
      toast("Overtime converted to Compensatory Leave", "success");
      await loadMine();
    } catch (e) {
      toast((e as Error).message, "error");
    } finally {
      setSubmitting(false);
    }
  }

  async function submitConvPolicy(ev: FormEvent) {
    ev.preventDefault();
    setSubmitting(true);
    try {
      await api("overtime/policy/conversion", "PUT", editConvPolicy);
      setShowConvPolicyModal(false);
      toast("Policy saved", "success");
      await loadPolicy();
    } catch (e) {
      toast((e as Error).message, "error");
    } finally {
      setSubmitting(false);
    }
  }

  async function submitRatePolicy(ev: FormEvent) {
    ev.preventDefault();
    setSubmitting(true);
    try {
      await api("overtime/policy/rates", "POST", {
        effectiveDate: rateEffective,
        standardRate: Number(rateStandard),
        cleaningRate: Number(rateCleaning),
        reason: rateReason,
      });
      setShowRateModal(false);
      setRateReason("");
      toast("Pay rates saved", "success");
      await loadPolicy();
    } catch (e) {
      toast((e as Error).message, "error");
    } finally {
      setSubmitting(false);
    }
  }

  function renderOTTable(rows: OTRequest[], admin: boolean) {
    return (
      <div className="p2-table">
        <table>
          <thead>
            <tr>
              {admin && <th>Employee</th>}
              <th>Request</th>
              <th>Date</th>
              <th>Requested</th>
              <th>Approved</th>
              <th>Compensation</th>
              <th>Status</th>
              <th>Action</th>
            </tr>
          </thead>
          <tbody>
            {rows.length === 0 ? (
              <tr><td colSpan={admin ? 8 : 7} className="p2-empty">No records yet</td></tr>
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
                <td>{r.workDate}</td>
                <td>
                  {otDuration(r.minutes)}
                  {r.shiftSnapshot?.manual && <div className="p2-small">Manual shift verification</div>}
                </td>
                <td>
                  {r.approvedMinutes === undefined ? "—" : `${fmt(r.approvedMinutes)} min`}
                  {r.status === "Approved" && r.disposition === "Payable" && r.payableAmount !== undefined && (
                    <>
                      <div><b>{money(r.payableAmount)}</b></div>
                      {r.rateSnapshot && <div className="p2-small">{money(r.rateSnapshot.rate)}/hour</div>}
                    </>
                  )}
                </td>
                <td>{compLabel(r.requestedCompensation || r.disposition)}</td>
                <td><span className={`p2-badge ${badgeClass(r.status)}`}>{r.status}</span></td>
                <td>
                  <div className="p2-actions" style={{ justifyContent: "flex-start" }}>
                    <button type="button" className="p2-btn sm" onClick={() => openDetail(r.id)}>Detail</button>
                    {r.canReview && (
                      <button
                        type="button"
                        className="p2-btn sm primary"
                        onClick={() => {
                          setReviewReq(r);
                          setReviewDecision("Approved");
                          setReviewMinutes(String(r.minutes));
                          setReviewNote("");
                        }}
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

  if (loading) return <LoadingState label="Memuat Overtime..." />;

  const latestRate = rates[0];

  return (
    <section className="p2">
      <div className="p2-head">
        <div>
          <h1>Overtime</h1>
          <p className="p2-sub">Submit overtime, verify minutes and manage eligible compensation.</p>
        </div>
      </div>

      {managementTabs.length > 0 && (
        <nav className="p2-ot-groups" aria-label="Overtime mode">
          {personalTabs.length > 0 && (
            <button
              type="button"
              className={isPersonalMode ? "active" : ""}
              onClick={() => setTab(isPersonalMode ? tab : personalTabs[0].key)}
            >
              Personal
            </button>
          )}
          <button
            type="button"
            className={!isPersonalMode ? "active" : ""}
            onClick={() => setTab(!isPersonalMode ? tab : managementTabs[0].key)}
          >
            Management
          </button>
        </nav>
      )}

      <div className="p2-tabs" role="tablist">
        {activeGroupTabs.map((t) => (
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

      {tabLoading && <LoadingState label="Memuat data lembur..." />}

      {!tabLoading && tab === "mine" && canSelfView && (
        <>
          <div className="p2-stats">
            <div className="p2-stat"><small>Requested</small><b className="num">{summary?.requestedCount ?? 0}</b><span className="foot">All requests</span></div>
            <div className="p2-stat"><small>Approved minutes</small><b className="num">{fmt(summary?.approvedMinutes ?? 0)}</b><span className="foot">Verified duration</span></div>
            <div className="p2-stat"><small>Convertible balance</small><b className="num">{fmt(summary?.convertibleMinutes ?? 0)} min</b><span className="foot">Available to convert</span></div>
            <div className="p2-stat"><small>Pending</small><b className="num">{summary?.pendingCount ?? 0}</b><span className="foot">Awaiting HR approval</span></div>
          </div>
          <section className="p2-card">
            <div className="p2-card-title">
              <h2>My Overtime Requests</h2>
              <div className="p2-actions">
                {canSelfSubmit && (
                  <button
                    type="button"
                    className="p2-btn primary"
                    onClick={() => {
                      setOtDate(todayISO());
                      setOtRanges([{ id: 1, start: "", end: "", day: 0 }]);
                      setOtSeq(2);
                      setOtComp("");
                      setOtReason("");
                      setOtFile(null);
                      setShowOTModal(true);
                    }}
                  >
                    + Request Overtime
                  </button>
                )}
              </div>
            </div>
            {renderOTTable(myRequests, false)}
          </section>
        </>
      )}

      {!tabLoading && tab === "conversions" && canSelfView && (
        <>
          <div className="p2-stats">
            <div className="p2-stat"><small>Available overtime</small><b className="num">{fmt(summary?.convertibleMinutes ?? 0)} min</b><span className="foot">Approved convertible only</span></div>
            <div className="p2-stat"><small>Conversion rate</small><b className="num">{fmt(convPolicy.minutesPerDay)} min</b><span className="foot">Per 1 day</span></div>
            <div className="p2-stat"><small>Compensatory leave</small><b className="num">{fmt(summary?.clAvailable ?? 0)} d</b><span className="foot">Available leave credit</span></div>
            <div className="p2-stat"><small>Policy</small><b className="num">{convPolicy.enabled ? "Enabled" : "Off"}</b><span className="foot">HR configured</span></div>
          </div>
          <section className="p2-card">
            <div className="p2-card-title">
              <h2>My Conversions</h2>
              <div className="p2-actions">
                {canSelfSubmit && convPolicy.enabled && (
                  <button
                    type="button"
                    className="p2-btn primary"
                    onClick={() => {
                      const initial = maxConvQty >= 1 ? "1" : maxConvQty >= convPolicy.step ? String(convPolicy.step) : "";
                      setConvQty(initial);
                      setConvReason("");
                      setShowConvModal(true);
                    }}
                  >
                    + Convert to Leave
                  </button>
                )}
              </div>
            </div>
            <div className="p2-table">
              <table>
                <thead>
                  <tr>
                    <th>Conversion</th>
                    <th>Minutes converted</th>
                    <th>Leave credit</th>
                    <th>Status</th>
                    <th>Date</th>
                  </tr>
                </thead>
                <tbody>
                  {myConversions.length === 0 ? (
                    <tr><td colSpan={5} className="p2-empty">No records yet</td></tr>
                  ) : myConversions.map((c) => (
                    <tr key={c.id}>
                      <td><span className="p2-id">{c.id}</span></td>
                      <td>{fmt(c.minutes)} min</td>
                      <td>{fmt(c.days)} day(s)</td>
                      <td><span className={`p2-badge ${badgeClass(c.status)}`}>{c.status}</span></td>
                      <td>{c.createdAt.slice(0, 10)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </section>
          <div className="p2-note">
            Conversions apply immediately to your Compensatory Leave (CL) balance when the policy is enabled. No HR approval is required.
          </div>
        </>
      )}

      {!tabLoading && tab === "requests" && canManageView && (
        <>
          <section className="p2-card">
            <div className="p2-card-title">
              <h2>Overtime Request Inbox</h2>
            </div>
            {renderOTTable(managedRequests, true)}
          </section>
          <div className="p2-note">
            Single-step approval: HR verifies time, evidence and requested compensation. Direct conversions apply automatically and do not require HR approval.
          </div>
        </>
      )}

      {!tabLoading && tab === "policy" && canConfigure && (
        <>
          <section className="p2-card">
            <div className="p2-card-title">
              <h2>Overtime Compensation Policy</h2>
              <div className="p2-actions">
                <button
                  type="button"
                  className="p2-btn primary"
                  onClick={() => {
                    setEditConvPolicy({ ...convPolicy });
                    setShowConvPolicyModal(true);
                  }}
                >
                  Configure
                </button>
              </div>
            </div>
            <div className="p2-split"><span>Conversion</span><span className={`p2-badge ${badgeClass(convPolicy.enabled ? "Active" : "Inactive")}`}>{convPolicy.enabled ? "Active" : "Inactive"}</span></div>
            <div className="p2-split"><span>Minutes per leave day</span><b>{fmt(convPolicy.minutesPerDay)}</b></div>
            <div className="p2-split"><span>Minimum leave increment</span><b>{fmt(convPolicy.step)} days</b></div>
            <div className="p2-split"><span>Credit valid for</span><b>{convPolicy.validMonths} months</b></div>
            <div className="p2-note">Default OFF. Enable only for eligible compensatory time approved by HR/Legal; do not substitute mandatory overtime wages.</div>
          </section>

          <section className="p2-card">
            <div className="p2-card-title">
              <h2>Overtime Pay Rates</h2>
              <div className="p2-actions">
                <button
                  type="button"
                  className="p2-btn primary"
                  onClick={() => {
                    setRateEffective(todayISO());
                    setRateStandard(String(latestRate?.standardRate ?? 40000));
                    setRateCleaning(String(latestRate?.cleaningRate ?? 20000));
                    setRateReason("");
                    setShowRateModal(true);
                  }}
                >
                  Configure Pay Rates
                </button>
              </div>
            </div>
            {latestRate && (
              <>
                <div className="p2-split"><span>Default / all employees</span><b>{money(latestRate.standardRate)}/hour</b></div>
                <div className="p2-split"><span>Cleaning Service (Job Position)</span><b>{money(latestRate.cleaningRate)}/hour</b></div>
                <div className="p2-split"><span>Effective date</span><b>{latestRate.effectiveDate}</b></div>
              </>
            )}
            <div className="p2-table" style={{ marginTop: 14 }}>
              <table>
                <thead>
                  <tr>
                    <th>Effective date</th>
                    <th>Default rate</th>
                    <th>Cleaning Service</th>
                    <th>Reason</th>
                  </tr>
                </thead>
                <tbody>
                  {rates.map((r) => (
                    <tr key={r.id}>
                      <td>{r.effectiveDate}</td>
                      <td>{money(r.standardRate)}/hour</td>
                      <td>{money(r.cleaningRate)}/hour</td>
                      <td>{r.reason}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            <div className="p2-note">Proposed company policy. HR/Legal must validate lawful compensation before production. Changes apply by effective date; older approved rate snapshots are immutable.</div>
          </section>
        </>
      )}

      {showOTModal && (
        <div className="p2-modal-bg">
          <div className="p2-modal" role="dialog" aria-modal="true" aria-label="Request Overtime">
            <div className="p2-modal-head">
              <div>
                <h2>Request Overtime</h2>
                <p>
                  {summary?.employee?.fullName || user?.name}
                  {summary?.employee?.branchName ? ` · ${summary.employee.branchName}` : ""}
                </p>
              </div>
              <button type="button" className="p2-close" aria-label="Close" onClick={() => setShowOTModal(false)}>×</button>
            </div>
            <form onSubmit={submitOT} style={{ display: "contents" }}>
              <div className="p2-modal-body">
                <div className="p2-form-grid">
                  <div className="p2-form-field">
                    <label>Overtime date</label>
                    <input type="date" value={otDate} max={todayISO()} onChange={(e) => setOtDate(e.target.value)} required />
                  </div>
                  <div className="p2-ot-summary">
                    <small>SHIFT REFERENCE</small>
                    {otPreview?.shift?.days?.length
                      ? otPreview.shift.days.map((d) => (
                          <strong key={d.date}>{d.date} · {d.labels?.length ? d.labels.join(" · ") : d.status}</strong>
                        ))
                      : <strong>{otDate} · {otPreview?.shift?.labels?.length ? otPreview.shift.labels.join(" · ") : otPreview?.shift?.status || "—"}</strong>}
                    <span>
                      {otPreview?.shift?.manual
                        ? "Manual verification required. You can still submit."
                        : "Regular shift time is excluded automatically."}
                    </span>
                  </div>

                  <div className="p2-form-field full">
                    <label>Actual overtime time range(s)</label>
                    <div>
                      {otRanges.map((row, idx) => {
                        const conflict = otPreview?.conflicts?.includes(idx);
                        return (
                          <div key={row.id} className={`p2-ot-range${conflict ? " p2-ot-conflict" : ""}`}>
                            {idx > 0 && (
                              <div className="p2-ot-day">
                                <label>Start date</label>
                                <select
                                  value={row.day}
                                  onChange={(e) =>
                                    setOtRanges((curr) =>
                                      curr.map((x) => (x.id === row.id ? { ...x, day: Number(e.target.value) as 0 | 1 } : x)),
                                    )
                                  }
                                >
                                  <option value={0}>Selected date</option>
                                  <option value={1}>Next day (+1)</option>
                                </select>
                              </div>
                            )}
                            <div className="p2-form-field">
                              <label>Start time</label>
                              <input
                                type="time"
                                value={row.start}
                                required
                                onChange={(e) =>
                                  setOtRanges((curr) => curr.map((x) => (x.id === row.id ? { ...x, start: e.target.value } : x)))
                                }
                              />
                            </div>
                            <div className="p2-form-field">
                              <label>End time</label>
                              <input
                                type="time"
                                value={row.end}
                                required
                                onChange={(e) =>
                                  setOtRanges((curr) => curr.map((x) => (x.id === row.id ? { ...x, end: e.target.value } : x)))
                                }
                              />
                            </div>
                            {idx > 0 ? (
                              <button
                                type="button"
                                className="p2-btn sm"
                                onClick={() => setOtRanges((curr) => curr.filter((x) => x.id !== row.id))}
                              >
                                Remove
                              </button>
                            ) : (
                              <span className="p2-ot-spacer" />
                            )}
                            {conflict && <div className="p2-ot-rowinfo">Overlapping time</div>}
                          </div>
                        );
                      })}
                    </div>
                    <button
                      type="button"
                      className="p2-btn p2-ot-add"
                      onClick={() => {
                        if (otRanges.length >= 12) return toast("Maximum 12 time ranges per request.", "error");
                        setOtRanges((curr) => [...curr, { id: otSeq, start: "", end: "", day: 0 }]);
                        setOtSeq((n) => n + 1);
                      }}
                    >
                      + Add Time
                    </button>
                  </div>

                  <div className={`p2-ot-summary p2-form-field full${otPreview?.error && otPreview.error !== "Enter start and end time for every range." ? " p2-ot-invalid" : ""}`}>
                    <small>CALCULATED OVERTIME</small>
                    <strong>{!otPreview || otPreview.error ? "—" : otDuration(otPreview.minutes)}</strong>
                    {otPreview && otPreview.inputMinutes > 0 && (
                      <div className="p2-ot-breakdown">
                        <span>Before shift <b>{otPreview.before} min</b></span>
                        <span>After shift <b>{otPreview.after} min</b></span>
                        {otPreview.other > 0 && <span>Other / unassigned <b>{otPreview.other} min</b></span>}
                        <span>Regular shift excluded <b>{otPreview.excluded} min</b></span>
                      </div>
                    )}
                    {otPreview && otPreview.byDate?.length > 1 && (
                      <div className="p2-ot-breakdown">
                        {otPreview.byDate.map((v) => (
                          <span key={v.date}>{v.date} <b>{otDuration(v.minutes)}</b></span>
                        ))}
                      </div>
                    )}
                    <span>{otPreview?.error || "Read-only · Calculated from time ranges"}</span>
                  </div>

                  <div className="p2-form-field">
                    <label>Compensation type</label>
                    <select value={otComp} onChange={(e) => setOtComp(e.target.value as "" | "Payable" | "Convertible")} required>
                      <option value="">Select compensation type</option>
                      <option value="Convertible">Convert to Leave</option>
                      <option value="Payable">Overtime Pay</option>
                    </select>
                  </div>
                  <div className="p2-form-field" style={{ justifyContent: "center" }}>
                    <small>Overtime Pay is processed via payroll. Convert to Leave adds eligible hours for direct conversion after HR approval.</small>
                  </div>

                  <div className="p2-form-field full">
                    <label>Overtime reason</label>
                    <textarea value={otReason} onChange={(e) => setOtReason(e.target.value)} required />
                  </div>
                  <div className="p2-form-field full">
                    <label>Supporting document</label>
                    <input type="file" accept=".pdf,.jpg,.jpeg,.png" required onChange={(e) => setOtFile(e.target.files?.[0] ?? null)} />
                    <small>PDF/JPG/PNG, maximum 2 MB.</small>
                  </div>
                </div>
              </div>
              <div className="p2-modal-foot">
                <button type="button" className="p2-btn" onClick={() => setShowOTModal(false)}>Cancel</button>
                <button type="submit" className="p2-btn primary" disabled={submitting}>Submit Request</button>
              </div>
            </form>
          </div>
        </div>
      )}

      {showConvModal && (
        <div className="p2-modal-bg">
          <div className="p2-modal" role="dialog" aria-modal="true" aria-label="Convert Overtime to Leave">
            <div className="p2-modal-head">
              <div>
                <h2>Convert Overtime to Leave</h2>
                <p>
                  {summary?.employee?.fullName || user?.name}
                  {summary?.employee?.branchName ? ` · ${summary.employee.branchName}` : ""}
                </p>
              </div>
              <button type="button" className="p2-close" aria-label="Close" onClick={() => setShowConvModal(false)}>×</button>
            </div>
            <form onSubmit={submitDirectConversion} style={{ display: "contents" }}>
              <div className="p2-modal-body">
                <div className="p2-form-grid">
                  <div className="p2-ot-summary p2-form-field full">
                    <small>AVAILABLE OVERTIME</small>
                    <strong>{otDuration(summary?.convertibleMinutes ?? 0)}</strong>
                    <span>1 conversion = {fmt(convPolicy.minutesPerDay)} minutes = 1 day of Compensatory Leave</span>
                    <span>Maximum quantity: {fmt(maxConvQty)} · Increment: {fmt(convPolicy.step)}</span>
                  </div>
                  <div className="p2-form-field">
                    <label>Quantity</label>
                    <input
                      type="number"
                      min={convPolicy.step}
                      step={convPolicy.step}
                      max={maxConvQty}
                      value={convQty}
                      onChange={(e) => setConvQty(e.target.value)}
                      required
                    />
                  </div>
                  <div className="p2-form-field" style={{ justifyContent: "center" }}>
                    <small>Enter the number of conversions, not minutes. Applied immediately to Compensatory Leave without HR approval.</small>
                  </div>
                  <div className="p2-form-field full">
                    <label>Reason</label>
                    <textarea value={convReason} onChange={(e) => setConvReason(e.target.value)} required />
                  </div>
                  <div className="p2-preview">
                    {convValid
                      ? `${fmt(convQtyNum)} × ${fmt(convPolicy.minutesPerDay)} = ${fmt(convMinutes)} minutes → +${fmt(convQtyNum)} day(s) Compensatory Leave immediately. Remaining: ${fmt((summary?.convertibleMinutes ?? 0) - convMinutes)} minutes.`
                      : `Enter a valid quantity between ${fmt(convPolicy.step)} and ${fmt(maxConvQty)} in increments of ${fmt(convPolicy.step)}.`}
                  </div>
                </div>
              </div>
              <div className="p2-modal-foot">
                <button type="button" className="p2-btn" onClick={() => setShowConvModal(false)}>Cancel</button>
                <button type="submit" className="p2-btn primary" disabled={submitting || !convValid}>Convert Now</button>
              </div>
            </form>
          </div>
        </div>
      )}

      {detailReq && (
        <div className="p2-modal-bg">
          <div className="p2-modal" role="dialog" aria-modal="true" aria-label="Overtime Detail">
            <div className="p2-modal-head">
              <div><h2>Overtime Detail</h2><p>{detailReq.id}</p></div>
              <button type="button" className="p2-close" aria-label="Close" onClick={() => setDetailReq(null)}>×</button>
            </div>
            <div className="p2-modal-body">
              <div className="p2-form-grid">
                <div className="p2-detailrow"><small>Employee</small><b>{detailReq.employeeName}</b></div>
                <div className="p2-detailrow"><small>Request</small><b>{detailReq.id}</b></div>
                <div className="p2-detailrow"><small>Status</small><b>{detailReq.status}</b></div>
                <div className="p2-detailrow"><small>Reason</small><b>{detailReq.reason}</b></div>
                <div className="p2-detailrow"><small>Overtime date</small><b>{detailReq.workDate}</b></div>
                <div className="p2-detailrow"><small>Time range(s)</small><b>{(detailReq.ranges ?? []).map(([a, b]) => `${a} – ${b}`).join("; ")}</b></div>
                <div className="p2-detailrow"><small>Shift reference</small><b>{detailReq.shiftSnapshot?.labels?.join(" · ") || detailReq.shiftSnapshot?.status || "—"}</b></div>
                <div className="p2-detailrow"><small>Verification</small><b>{detailReq.shiftSnapshot?.manual ? "Manual verification required" : "Standard review"}</b></div>
                <div className="p2-detailrow"><small>Calculated duration</small><b>{otDuration(detailReq.minutes)}</b></div>
                <div className="p2-detailrow"><small>Approved minutes</small><b>{detailReq.approvedMinutes ?? "—"}</b></div>
                <div className="p2-detailrow"><small>Before / After shift</small><b>{detailReq.breakdownBefore} / {detailReq.breakdownAfter} min</b></div>
                <div className="p2-detailrow"><small>Regular shift excluded</small><b>{detailReq.breakdownExcluded} min</b></div>
                <div className="p2-detailrow"><small>Compensation requested</small><b>{compLabel(detailReq.requestedCompensation)}</b></div>
                <div className="p2-detailrow"><small>Compensation approved</small><b>{detailReq.status === "Approved" ? compLabel(detailReq.disposition) : "—"}</b></div>
                {detailReq.rateSnapshot && (
                  <div className="p2-detailrow"><small>Hourly rate</small><b>{money(detailReq.rateSnapshot.rate)}/hour</b></div>
                )}
                {detailReq.payableAmount !== undefined && (
                  <div className="p2-detailrow"><small>Approved overtime pay</small><b>{money(detailReq.payableAmount)}</b></div>
                )}
                {detailReq.hasAttachment && (
                  <div className="p2-form-field full">
                    <label>Supporting document</label>
                    <a className="p2-btn sm" style={{ width: "fit-content" }} href={`/api/hris/overtime/requests/${detailReq.id}/attachment`} target="_blank" rel="noreferrer">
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
              <div><h2>Cancel Request</h2><p>{cancelReq.id}</p></div>
              <button type="button" className="p2-close" aria-label="Close" onClick={() => setCancelReq(null)}>×</button>
            </div>
            <form onSubmit={submitCancel} style={{ display: "contents" }}>
              <div className="p2-modal-body">
                <div className="p2-form-field">
                  <label>Reason</label>
                  <textarea value={cancelReason} onChange={(e) => setCancelReason(e.target.value)} required />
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
          <div className="p2-modal" role="dialog" aria-modal="true" aria-label="Review Overtime">
            <div className="p2-modal-head">
              <div><h2>Review Overtime</h2><p>{reviewReq.employeeName} · {reviewReq.id}</p></div>
              <button type="button" className="p2-close" aria-label="Close" onClick={() => setReviewReq(null)}>×</button>
            </div>
            <form onSubmit={submitReview} style={{ display: "contents" }}>
              <div className="p2-modal-body">
                <div className="p2-form-grid">
                  <div className="p2-form-field full">
                    <label>Request</label>
                    <input value={`${reviewReq.workDate} · ${reviewReq.minutes} minutes · ${compLabel(reviewReq.requestedCompensation)}`} readOnly />
                  </div>
                  <div className="p2-form-field">
                    <label>Decision</label>
                    <select value={reviewDecision} onChange={(e) => setReviewDecision(e.target.value as "Approved" | "Rejected")}>
                      <option value="Approved">Approve</option>
                      <option value="Rejected">Reject</option>
                    </select>
                  </div>
                  <div className="p2-form-field">
                    <label>Approved minutes</label>
                    <input
                      type="number"
                      min={1}
                      max={reviewReq.minutes}
                      step={1}
                      value={reviewMinutes}
                      disabled={reviewDecision === "Rejected"}
                      onChange={(e) => setReviewMinutes(e.target.value)}
                      required={reviewDecision === "Approved"}
                    />
                  </div>
                  <div className="p2-ot-summary p2-form-field full">
                    <small>APPROVED COMPENSATION</small>
                    <strong>
                      {reviewReq.requestedCompensation === "Convertible"
                        ? convPolicy.enabled
                          ? `${otDuration(Number(reviewMinutes) || 0)} · Time credit (no payroll amount)`
                          : "Leave conversion not enabled; reject or enable policy first"
                        : reviewReq.rateSnapshot
                          ? `${money(Math.round((Number(reviewMinutes) || 0) * reviewReq.rateSnapshot.rate / 60))} · ${reviewMinutes} min × ${money(reviewReq.rateSnapshot.rate)}/hour`
                          : "—"}
                    </strong>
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

      {showConvPolicyModal && (
        <div className="p2-modal-bg">
          <div className="p2-modal" role="dialog" aria-modal="true" aria-label="Configure Conversion Policy">
            <div className="p2-modal-head">
              <div><h2>Configure Conversion Policy</h2><p>Illustrative conversion ratio; HR and Legal sign-off required.</p></div>
              <button type="button" className="p2-close" aria-label="Close" onClick={() => setShowConvPolicyModal(false)}>×</button>
            </div>
            <form onSubmit={submitConvPolicy} style={{ display: "contents" }}>
              <div className="p2-modal-body">
                <div className="p2-form-grid">
                  <div className="p2-form-field">
                    <label>Status</label>
                    <select
                      value={editConvPolicy.enabled ? "yes" : "no"}
                      onChange={(e) => setEditConvPolicy({ ...editConvPolicy, enabled: e.target.value === "yes" })}
                    >
                      <option value="no">Disabled</option>
                      <option value="yes">Enabled for eligible time only</option>
                    </select>
                  </div>
                  <div className="p2-form-field">
                    <label>Minutes = 1 day</label>
                    <input
                      type="number"
                      min={1}
                      max={1440}
                      step={1}
                      value={editConvPolicy.minutesPerDay}
                      onChange={(e) => setEditConvPolicy({ ...editConvPolicy, minutesPerDay: Number(e.target.value) })}
                      required
                    />
                  </div>
                  <div className="p2-form-field">
                    <label>Credit increment</label>
                    <select
                      value={String(editConvPolicy.step)}
                      onChange={(e) => setEditConvPolicy({ ...editConvPolicy, step: Number(e.target.value) })}
                    >
                      <option value="0.5">Half day</option>
                      <option value="1">Full day</option>
                    </select>
                  </div>
                  <div className="p2-form-field">
                    <label>Credit validity (months)</label>
                    <input
                      type="number"
                      min={1}
                      max={36}
                      step={1}
                      value={editConvPolicy.validMonths}
                      onChange={(e) => setEditConvPolicy({ ...editConvPolicy, validMonths: Number(e.target.value) })}
                      required
                    />
                  </div>
                </div>
              </div>
              <div className="p2-modal-foot">
                <button type="button" className="p2-btn" onClick={() => setShowConvPolicyModal(false)}>Cancel</button>
                <button type="submit" className="p2-btn primary" disabled={submitting}>Save Policy</button>
              </div>
            </form>
          </div>
        </div>
      )}

      {showRateModal && (
        <div className="p2-modal-bg">
          <div className="p2-modal" role="dialog" aria-modal="true" aria-label="Configure Overtime Pay Rates">
            <div className="p2-modal-head">
              <div><h2>Configure Overtime Pay Rates</h2><p>Effective-dated hourly rates in Rupiah. Existing requests retain rate snapshots.</p></div>
              <button type="button" className="p2-close" aria-label="Close" onClick={() => setShowRateModal(false)}>×</button>
            </div>
            <form onSubmit={submitRatePolicy} style={{ display: "contents" }}>
              <div className="p2-modal-body">
                <div className="p2-form-grid">
                  <div className="p2-form-field">
                    <label>Effective date</label>
                    <input type="date" min={todayISO()} value={rateEffective} onChange={(e) => setRateEffective(e.target.value)} required />
                  </div>
                  <div className="p2-form-field">
                    <label>Default rate (Rp/hour)</label>
                    <input type="number" min={1} step={1} value={rateStandard} onChange={(e) => setRateStandard(e.target.value)} required />
                  </div>
                  <div className="p2-form-field">
                    <label>Cleaning Service rate (Rp/hour)</label>
                    <input type="number" min={1} step={1} value={rateCleaning} onChange={(e) => setRateCleaning(e.target.value)} required />
                  </div>
                  <div className="p2-form-field full">
                    <label>Change reason</label>
                    <textarea value={rateReason} onChange={(e) => setRateReason(e.target.value)} required />
                  </div>
                </div>
              </div>
              <div className="p2-modal-foot">
                <button type="button" className="p2-btn" onClick={() => setShowRateModal(false)}>Cancel</button>
                <button type="submit" className="p2-btn primary" disabled={submitting}>Save Rates</button>
              </div>
            </form>
          </div>
        </div>
      )}
    </section>
  );
}
