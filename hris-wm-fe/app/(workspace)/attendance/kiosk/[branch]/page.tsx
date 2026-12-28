"use client";

import { use, useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { api } from "@/lib/api";
import { QRGraphic } from "@/components/attendance-qr";

type KioskQR = {
  branchId: string;
  branchName: string;
  qrValue: string;
  expiresInSeconds: number;
  intervalSeconds: number;
  requireDynamicQr: boolean;
};

export default function AttendanceKioskPage({ params }: { params: Promise<{ branch: string }> }) {
  const { branch } = use(params);
  const [data, setData] = useState<KioskQR | null>(null);
  const [secondsLeft, setSecondsLeft] = useState(0);
  const [error, setError] = useState("");

  const fetchQR = useCallback(async () => {
    try {
      const res = await api<KioskQR>(`attendance/locations/${encodeURIComponent(branch)}/qr-kiosk`);
      setData(res);
      setSecondsLeft(res.expiresInSeconds);
      setError("");
    } catch (cause) {
      setError((cause as Error).message);
    }
  }, [branch]);

  useEffect(() => {
    void fetchQR();
  }, [fetchQR]);

  useEffect(() => {
    const timer = window.setInterval(() => {
      setSecondsLeft((prev) => {
        if (prev <= 1) {
          void fetchQR();
          return 0;
        }
        return prev - 1;
      });
    }, 1000);
    return () => window.clearInterval(timer);
  }, [fetchQR]);

  return (
    <main className="ps-page" style={{ maxWidth: 520, margin: "24px auto", textAlign: "center" }}>
      <section className="panel" style={{ padding: 28, display: "grid", gap: 16, justifyItems: "center" }}>
        <div>
          <p className="eyebrow" style={{ margin: 0 }}>ATTENDANCE QR KIOSK</p>
          <h1 style={{ margin: "6px 0 4px" }}>{data?.branchName ?? "Memuat Cabang..."}</h1>
          <p className="muted" style={{ margin: 0 }}>
            {data?.requireDynamicQr ? "Mode QR Dinamis aktif — berganti otomatis setiap 30 detik." : "Mode QR Dinamis (tampilan Kiosk)."}
          </p>
        </div>

        {error && <div className="a77-error" role="alert">{error}</div>}

        {data?.qrValue && (
          <div style={{ padding: 16, background: "#fff", borderRadius: 16, border: "1px solid var(--line)", width: 312 }}>
            <QRGraphic value={data.qrValue} />
          </div>
        )}

        {data && (
          <div style={{ width: "100%", maxWidth: 280 }}>
            <div style={{ display: "flex", justifyContent: "space-between", fontSize: 13, marginBottom: 6 }}>
              <span className="muted">Refresh otomatis</span>
              <strong>{secondsLeft} detik</strong>
            </div>
            <div style={{ height: 6, borderRadius: 999, background: "#e5ecf6", overflow: "hidden" }}>
              <div
                style={{
                  height: "100%",
                  width: `${Math.min(100, Math.max(0, (secondsLeft / Math.max(1, data.intervalSeconds)) * 100))}%`,
                  background: "#2f5597",
                  transition: "width 0.4s linear",
                }}
              />
            </div>
          </div>
        )}

        <div style={{ display: "flex", gap: 10 }}>
          <button type="button" className="btn" onClick={() => void fetchQR()}>Refresh Sekarang</button>
          <Link href="/attendance" className="btn">Kembali ke Attendance</Link>
        </div>
      </section>
    </main>
  );
}
