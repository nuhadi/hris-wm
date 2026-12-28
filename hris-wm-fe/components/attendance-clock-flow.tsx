"use client";

import { useEffect, useRef, useState } from "react";
import jsQR from "jsqr";
import { api } from "@/lib/api";
import { useToast } from "@/components/toast";
import { AttendanceSelfieCapture } from "@/components/attendance-selfie-capture";

export type ClockPreview = {
  type: "IN" | "OUT";
  qrValue: string;
  latitude: number;
  longitude: number;
  accuracyM: number;
  branchId: string;
  branchName: string;
  workDate: string;
  shiftStart: string;
  shiftEnd: string;
  distanceM: number;
  radiusM: number;
  locationValid: boolean;
  wifiRequired?: boolean;
  wifiValid?: boolean;
  selfieRequired?: boolean;
  clientIp?: string;
  eligible: boolean;
  clockInAt?: string | null;
  message: string;
};

type SuccessRecord = {
  type: "IN" | "OUT";
  timeWIB: string;
  workDate: string;
  branchName: string;
  distanceM: number;
  radiusM: number;
};

function getBarcodeDetector() {
  return (
    window as unknown as {
      BarcodeDetector?: new (options: { formats: string[] }) => {
        detect: (source: ImageBitmapSource) => Promise<{ rawValue: string }[]>;
      };
    }
  ).BarcodeDetector;
}

async function decodeQrSource(
  source: HTMLVideoElement | ImageBitmap,
  width: number,
  height: number,
  canvas: HTMLCanvasElement,
  detector?: { detect: (target: ImageBitmapSource) => Promise<{ rawValue: string }[]> },
  inversionAttempts: "dontInvert" | "attemptBoth" = "dontInvert",
): Promise<string> {
  if (detector) {
    try {
      const found = await detector.detect(source);
      if (found[0]?.rawValue) return found[0].rawValue;
    } catch {
      // Fall back to jsQR when native BarcodeDetector rejects or is unsupported.
    }
  }
  if (!width || !height) return "";
  const scale = Math.min(1, 1280 / Math.max(width, height));
  canvas.width = Math.max(1, Math.round(width * scale));
  canvas.height = Math.max(1, Math.round(height * scale));
  const context = canvas.getContext("2d", { willReadFrequently: true });
  if (!context) return "";
  context.drawImage(source, 0, 0, canvas.width, canvas.height);
  const frame = context.getImageData(0, 0, canvas.width, canvas.height);
  return jsQR(frame.data, frame.width, frame.height, { inversionAttempts })?.data ?? "";
}

export function useAttendanceClockFlow(onSuccess?: () => Promise<void> | void) {
  const toast = useToast();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [scanning, setScanning] = useState(false);
  const [clockFlow, setClockFlow] = useState<null | "scan" | "verify" | "selfie" | "success">(null);
  const [clockActionType, setClockActionType] = useState<"IN" | "OUT">("IN");
  const [scanMessage, setScanMessage] = useState("");
  const [successRecord, setSuccessRecord] = useState<SuccessRecord | null>(null);
  const [clockPreview, setClockPreview] = useState<ClockPreview | null>(null);
  const [selfieBlob, setSelfieBlob] = useState<Blob | null>(null);
  const [selfieUrl, setSelfieUrl] = useState<string | null>(null);
  const videoRef = useRef<HTMLVideoElement | null>(null);
  const streamRef = useRef<MediaStream | null>(null);
  const clockKeys = useRef<Record<string, string>>({});

  function stopScan() {
    streamRef.current?.getTracks().forEach((track) => track.stop());
    streamRef.current = null;
    setScanning(false);
  }

  useEffect(() => () => streamRef.current?.getTracks().forEach((track) => track.stop()), []);

  async function previewScannedQr(scannedQr: string, actionType: "IN" | "OUT") {
    const trimmed = scannedQr.trim();
    if (!trimmed) {
      const msg = "Scan QR cabang terlebih dahulu.";
      setError(msg);
      toast(msg, "error");
      return;
    }
    if (!trimmed.startsWith("WMATT:") && !trimmed.startsWith("WMATT-D:")) {
      const msg = "QR tidak dikenali. Pastikan memindai QR presensi cabang yang valid.";
      setError(msg);
      setClockPreview(null);
      setClockFlow("verify");
      return;
    }
    if (!navigator.geolocation) {
      const msg = "GPS tidak tersedia di perangkat ini.";
      setError(msg);
      setClockPreview(null);
      setClockFlow("verify");
      return;
    }
    setClockActionType(actionType);
    setClockPreview(null);
    setSelfieBlob(null);
    if (selfieUrl) { URL.revokeObjectURL(selfieUrl); setSelfieUrl(null); }
    setClockFlow("verify");
    setBusy(true);
    setError("");
    navigator.geolocation.getCurrentPosition(
      async (position) => {
        try {
          const preview = await api<Omit<ClockPreview, "type" | "qrValue" | "latitude" | "longitude" | "accuracyM">>(
            "attendance/clock/preview",
            "POST",
            {
              type: actionType,
              qrValue: trimmed,
              latitude: position.coords.latitude,
              longitude: position.coords.longitude,
              accuracyM: position.coords.accuracy,
            },
          );
          setClockPreview({
            ...preview,
            type: actionType,
            qrValue: trimmed,
            latitude: position.coords.latitude,
            longitude: position.coords.longitude,
            accuracyM: position.coords.accuracy,
          });
        } catch (cause) {
          setClockPreview(null);
          setError((cause as Error).message);
        } finally {
          setBusy(false);
        }
      },
      (cause) => {
        setError(`Gagal mengambil lokasi: ${cause.message}`);
        setBusy(false);
      },
      { enableHighAccuracy: true, timeout: 15000, maximumAge: 0 },
    );
  }

  async function startScan(actionType: "IN" | "OUT") {
    setClockActionType(actionType);
    setClockFlow("scan");
    setError("");
    setClockPreview(null);
    setScanMessage("Memulai kamera…");
    if (!navigator.mediaDevices?.getUserMedia) {
      setScanMessage("Kamera tidak tersedia di browser ini. Gunakan perangkat dengan kamera dan akses HTTPS/localhost.");
      return;
    }
    setScanning(true);
    try {
      const stream = await navigator.mediaDevices.getUserMedia({
        video: { facingMode: "environment" },
        audio: false,
      });
      streamRef.current = stream;
      await new Promise((resolve) => setTimeout(resolve, 50));
      const video = videoRef.current;
      if (!video) {
        stopScan();
        return;
      }
      video.srcObject = stream;
      await video.play();
      setScanMessage("Arahkan kamera ke QR branch.");
      const Detector = getBarcodeDetector();
      const detector = Detector ? new Detector({ formats: ["qr_code"] }) : undefined;
      const canvas = document.createElement("canvas");
      while (streamRef.current === stream) {
        const raw = await decodeQrSource(video, video.videoWidth, video.videoHeight, canvas, detector, "dontInvert");
        if (raw) {
          stopScan();
          await previewScannedQr(raw, actionType);
          break;
        }
        await new Promise((resolve) => setTimeout(resolve, 350));
      }
    } catch (cause) {
      stopScan();
      setScanMessage((cause as Error).message || "Kamera tidak tersedia.");
    }
  }

  async function confirmClock() {
    if (!clockPreview) return;
    setBusy(true);
    setError("");
    try {
      const key = `${clockPreview.workDate}-${clockPreview.type}`;
      clockKeys.current[key] ??= crypto.randomUUID();
      const payloadObj = {
        type: clockPreview.type,
        qrValue: clockPreview.qrValue,
        latitude: clockPreview.latitude,
        longitude: clockPreview.longitude,
        accuracyM: clockPreview.accuracyM,
        requestKey: clockKeys.current[key],
      };
      let body: unknown = payloadObj;
      if (selfieBlob) {
        const fd = new FormData();
        fd.append("payload", JSON.stringify(payloadObj));
        fd.append("selfie", selfieBlob, "selfie.jpg");
        body = fd;
      }
      const result = await api<{ late?: boolean; earlyOut?: boolean }>("attendance/clock", "POST", body);
      delete clockKeys.current[key];
      const suffix =
        clockPreview.type === "IN" && result?.late
          ? " (Terlambat)"
          : clockPreview.type === "OUT" && result?.earlyOut
            ? " (Pulang awal)"
            : "";
      toast(`Clock ${clockPreview.type === "IN" ? "In" : "Out"} berhasil${suffix}.`, "success");
      const nowWIB = new Intl.DateTimeFormat("id-ID", {
        timeZone: "Asia/Jakarta",
        hour: "2-digit",
        minute: "2-digit",
        second: "2-digit",
        hourCycle: "h23",
      }).format(new Date());
      setSuccessRecord({
        type: clockPreview.type,
        timeWIB: nowWIB,
        workDate: clockPreview.workDate,
        branchName: clockPreview.branchName,
        distanceM: clockPreview.distanceM,
        radiusM: clockPreview.radiusM,
      });
      setClockFlow("success");
      setClockPreview(null);
      setSelfieBlob(null);
      if (selfieUrl) { URL.revokeObjectURL(selfieUrl); setSelfieUrl(null); }
      await onSuccess?.();
    } catch (cause) {
      const msg = (cause as Error).message;
      setError(msg);
      toast(msg, "error");
    } finally {
      setBusy(false);
    }
  }

  return {
    busy,
    error,
    scanning,
    clockFlow,
    clockActionType,
    scanMessage,
    successRecord,
    clockPreview,
    selfieBlob,
    selfieUrl,
    setSelfieBlob,
    setSelfieUrl,
    videoRef,
    startScan,
    stopScan,
    confirmClock,
    setClockFlow,
    setClockPreview,
    setError,
  };
}

export function AttendanceClockOverlay({
  flow,
  doneLabel = "Back to Attendance",
  onDone,
}: {
  flow: ReturnType<typeof useAttendanceClockFlow>;
  doneLabel?: string;
  onDone?: () => void;
}) {
  const {
    busy,
    error,
    scanning,
    clockFlow,
    clockActionType,
    scanMessage,
    successRecord,
    clockPreview,
    selfieBlob,
    selfieUrl,
    setSelfieBlob,
    setSelfieUrl,
    videoRef,
    startScan,
    stopScan,
    confirmClock,
    setClockFlow,
    setClockPreview,
    setError,
  } = flow;

  if (!clockFlow) return null;

  return (
    <div className={`a77-overlay${clockFlow === "scan" ? " dark" : ""}`}>
      <section
        className="a77-flow"
        role="dialog"
        aria-modal="true"
        aria-label={
          clockFlow === "scan"
            ? "Scan QR Code"
            : clockFlow === "verify"
              ? "Attendance Verification"
              : clockFlow === "selfie"
                ? "Selfie Verification"
                : "Attendance Success"
        }
      >
        <header>
          <button
            type="button"
            className="a77-icon-btn"
            aria-label="Back"
            disabled={busy}
            onClick={() => {
              stopScan();
              if (clockFlow === "selfie") {
                setError("");
                setClockFlow("verify");
              } else if (clockFlow === "verify") {
                setClockPreview(null);
                setError("");
                setClockFlow("scan");
              } else {
                setClockFlow(null);
              }
            }}
          >
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
              <path d="m12 19-7-7 7-7m-7 7h15" />
            </svg>
          </button>
          <b>
            {clockFlow === "scan"
              ? "Scan QR Code"
              : clockFlow === "verify"
                ? "Attendance Verification"
                : clockFlow === "selfie"
                  ? "Selfie Verifikasi"
                  : "Attendance Success"}
          </b>
          <span />
        </header>

        {clockFlow === "scan" && (
          <div className="a77-scanner-body">
            <h2>{clockActionType === "IN" ? "Clock In Verification" : "Clock Out Verification"}</h2>
            <p>Posisikan QR branch di dalam bingkai.</p>
            <div className="a77-camera">
              <video ref={videoRef} playsInline muted hidden={!scanning} aria-label="Kamera pemindai QR" />
              {!scanning && (
                <div className="a77-camera-placeholder">
                  <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                    <path d="M8 3H3v5m13-5h5v5M3 16v5h5m13-5v5h-5M3 12h18" />
                  </svg>
                  <span>Camera preview</span>
                </div>
              )}
              <div className="a77-frame"><i /><i /><i /><i /><em /></div>
            </div>
            <p role="status">{scanMessage || "Arahkan kamera ke QR branch."}</p>
            <div className="a77-camera-actions">
              <button type="button" className="a77-camera-retry" onClick={() => void startScan(clockActionType)}>
                Enable / Retry Camera
              </button>
            </div>
          </div>
        )}

        {clockFlow === "verify" && (() => {
          const passed = !busy && !!clockPreview && clockPreview.locationValid && clockPreview.eligible;
          const errMsg = !busy ? (error || (clockPreview && !passed ? clockPreview.message : "")) : "";
          return (
            <div className="a77-result">
              <div className={`a77-result-icon ${busy ? "waiting" : passed ? "pass" : "fail"}`}>
                {busy ? (
                  <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                    <circle cx="12" cy="12" r="9" /><path d="M12 7v5l4 2" />
                  </svg>
                ) : passed ? (
                  <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                    <path d="m5 12 4 4L19 6" />
                  </svg>
                ) : (
                  <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                    <circle cx="12" cy="12" r="9" /><path d="M12 7v6m0 4h.01" />
                  </svg>
                )}
              </div>
              <h2>{busy ? "Verifying Location…" : passed ? "Verification Passed" : "Verification Failed"}</h2>
              <p>{busy ? "Sistem mengambil lokasi perangkat secara otomatis." : "QR and location verification"}</p>
              <div className="a77-ver-list">
                <div className="a77-ver-row">
                  <span className={clockPreview ? "a77-green" : "a77-muted"}>
                    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                      {clockPreview ? <path d="m5 12 4 4L19 6" /> : <><circle cx="12" cy="12" r="9" /><path d="M12 7v6m0 4h.01" /></>}
                    </svg>
                  </span>
                  <div><b>QR Code</b><small>{busy ? "Checking…" : clockPreview ? "Valid QR" : (errMsg || "QR tidak valid")}</small></div>
                </div>
                <div className="a77-ver-row">
                  <span className={clockPreview ? "a77-green" : "a77-muted"}>
                    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                      {clockPreview ? <path d="m5 12 4 4L19 6" /> : <><circle cx="12" cy="12" r="9" /><path d="M12 7v6m0 4h.01" /></>}
                    </svg>
                  </span>
                  <div><b>Branch</b><small>{clockPreview?.branchName || "—"}</small></div>
                </div>
                <div className="a77-ver-row">
                  <span className={clockPreview ? "a77-green" : "a77-muted"}>
                    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                      {clockPreview ? <path d="m5 12 4 4L19 6" /> : <><circle cx="12" cy="12" r="9" /><path d="M12 7v6m0 4h.01" /></>}
                    </svg>
                  </span>
                  <div>
                    <b>Current Location</b>
                    <small>
                      {busy
                        ? "Retrieving GPS…"
                        : clockPreview
                          ? `${clockPreview.distanceM} m from branch · GPS ±${Math.round(clockPreview.accuracyM)} m`
                          : "Location not verified"}
                    </small>
                  </div>
                </div>
                <div className="a77-ver-row">
                  <span className={clockPreview?.locationValid ? "a77-green" : "a77-muted"}>
                    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                      {clockPreview?.locationValid ? <path d="m5 12 4 4L19 6" /> : <><circle cx="12" cy="12" r="9" /><path d="M12 7v6m0 4h.01" /></>}
                    </svg>
                  </span>
                  <div>
                    <b>Geofence</b>
                    <small>
                      {busy
                        ? "Checking…"
                        : clockPreview
                          ? clockPreview.locationValid
                            ? `Within ${clockPreview.radiusM} m radius`
                            : `Outside ${clockPreview.radiusM} m radius`
                          : "Not verified"}
                    </small>
                  </div>
                </div>
                {clockPreview?.wifiRequired && (
                  <div className="a77-ver-row">
                    <span className={clockPreview.wifiValid ? "a77-green" : "a77-muted"}>
                      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                        {clockPreview.wifiValid ? <path d="m5 12 4 4L19 6" /> : <><circle cx="12" cy="12" r="9" /><path d="M12 7v6m0 4h.01" /></>}
                      </svg>
                    </span>
                    <div>
                      <b>Wi-Fi Kantor</b>
                      <small>{clockPreview.wifiValid ? "Terhubung ke IP Wi-Fi cabang" : `Bukan IP Wi-Fi kantor cabang${clockPreview.clientIp ? ` (${clockPreview.clientIp})` : ""}`}</small>
                    </div>
                  </div>
                )}
              </div>
              {errMsg && <div className="a77-error" role="alert">{errMsg}</div>}
              {busy ? (
                <button type="button" className="btn a77-main-btn" onClick={() => { setClockPreview(null); setError(""); setClockFlow("scan"); }}>
                  Cancel
                </button>
              ) : passed ? (
                clockPreview?.selfieRequired ? (
                  <button type="button" className="btn primary a77-main-btn" onClick={() => { setError(""); setClockFlow("selfie"); }}>
                    Lanjut Ambil Selfie
                  </button>
                ) : (
                  <button type="button" className="btn primary a77-main-btn" disabled={busy} onClick={() => void confirmClock()}>
                    Confirm {clockActionType === "IN" ? "Clock In" : "Clock Out"}
                  </button>
                )
              ) : (
                <button type="button" className="btn primary a77-main-btn" onClick={() => void startScan(clockActionType)}>
                  Try Again
                </button>
              )}
            </div>
          );
        })()}

        {clockFlow === "selfie" && clockPreview && (
          <div className="a77-verify" style={{ display: "grid", gap: 14 }}>
            <div className="a77-verify-head">
              <div className="a77-shield">
                <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                  <path d="M23 19a2 2 0 0 1-2 2H3a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h4l2-3h6l2 3h4a2 2 0 0 1 2 2z" />
                  <circle cx="12" cy="13" r="4" />
                </svg>
              </div>
              <h2>Ambil Foto Selfie</h2>
              <p>{clockPreview.branchName} · Pastikan wajah terlihat jelas di kamera.</p>
            </div>
            <AttendanceSelfieCapture
              capturedUrl={selfieUrl}
              onCapture={(blob, url) => {
                setSelfieBlob(blob);
                setSelfieUrl(url);
              }}
            />
            {error && <div className="a77-error" role="alert">{error}</div>}
            <button
              type="button"
              className="btn primary a77-main-btn"
              disabled={busy || !selfieBlob}
              onClick={() => void confirmClock()}
            >
              {busy ? "Mengirim…" : `Confirm ${clockActionType === "IN" ? "Clock In" : "Clock Out"}`}
            </button>
          </div>
        )}

        {clockFlow === "success" && successRecord && (
          <div className="a77-result">
            <div className="a77-result-icon pass">
              <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                <path d="m5 12 4 4L19 6" />
              </svg>
            </div>
            <h2>{successRecord.type === "IN" ? "Clock In Successful!" : "Clock Out Successful!"}</h2>
            <p>Presensi berhasil dicatat.</p>
            <strong className="a77-success-time">{successRecord.timeWIB}</strong>
            <p>{successRecord.workDate} · {successRecord.branchName}</p>
            <div className="a77-ver-list">
              <div className="a77-ver-row">
                <span className="a77-green">
                  <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><path d="m5 12 4 4L19 6" /></svg>
                </span>
                <div><b>QR Verification</b><small>Passed</small></div>
              </div>
              <div className="a77-ver-row">
                <span className="a77-green">
                  <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><path d="M20 10c0 6-8 11-8 11S4 16 4 10a8 8 0 0 1 16 0Z" /><circle cx="12" cy="10" r="2.5" /></svg>
                </span>
                <div><b>Location Verification</b><small>{successRecord.distanceM} m · Radius {successRecord.radiusM} m</small></div>
              </div>
            </div>
            <button
              type="button"
              className="btn primary a77-main-btn"
              onClick={() => {
                setClockFlow(null);
                onDone?.();
              }}
            >
              {doneLabel}
            </button>
          </div>
        )}
      </section>
    </div>
  );
}
