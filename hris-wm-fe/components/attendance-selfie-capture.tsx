"use client";

import { useEffect, useRef, useState } from "react";

export function AttendanceSelfieCapture({
  branchName,
  actionType,
  busy,
  error,
  capturedUrl,
  hasBlob,
  onCapture,
  onConfirm,
}: {
  branchName: string;
  actionType: "IN" | "OUT";
  busy: boolean;
  error: string;
  capturedUrl: string | null;
  hasBlob: boolean;
  onCapture: (blob: Blob | null, previewUrl: string | null) => void;
  onConfirm: () => void;
}) {
  const videoRef = useRef<HTMLVideoElement | null>(null);
  const streamRef = useRef<MediaStream | null>(null);
  const [facingMode, setFacingMode] = useState<"user" | "environment">("user");
  const [camError, setCamError] = useState("");
  const [starting, setStarting] = useState(false);

  function stopCamera() {
    streamRef.current?.getTracks().forEach((t) => t.stop());
    streamRef.current = null;
  }

  async function startCamera(mode: "user" | "environment") {
    stopCamera();
    setCamError("");
    if (!navigator.mediaDevices?.getUserMedia) {
      setCamError("Kamera tidak tersedia di browser ini.");
      return;
    }
    setStarting(true);
    try {
      const stream = await navigator.mediaDevices.getUserMedia({
        video: { facingMode: mode },
        audio: false,
      });
      streamRef.current = stream;
      if (videoRef.current) {
        videoRef.current.srcObject = stream;
        await videoRef.current.play().catch(() => {});
      }
    } catch (cause) {
      setCamError((cause as Error).message || "Izin kamera ditolak.");
    } finally {
      setStarting(false);
    }
  }

  useEffect(() => {
    if (!capturedUrl) {
      void startCamera(facingMode);
    } else {
      stopCamera();
    }
    return () => stopCamera();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [capturedUrl, facingMode]);

  function takePhoto() {
    const video = videoRef.current;
    if (!video || !video.videoWidth || !video.videoHeight) return;
    const scale = Math.min(1, 720 / video.videoWidth);
    const canvas = document.createElement("canvas");
    canvas.width = Math.round(video.videoWidth * scale);
    canvas.height = Math.round(video.videoHeight * scale);
    const ctx = canvas.getContext("2d");
    if (!ctx) return;
    if (facingMode === "user") {
      ctx.translate(canvas.width, 0);
      ctx.scale(-1, 1);
    }
    ctx.drawImage(video, 0, 0, canvas.width, canvas.height);
    canvas.toBlob(
      (blob) => {
        if (!blob) return;
        const url = URL.createObjectURL(blob);
        stopCamera();
        onCapture(blob, url);
      },
      "image/jpeg",
      0.85,
    );
  }

  function retake() {
    if (capturedUrl) URL.revokeObjectURL(capturedUrl);
    onCapture(null, null);
  }

  return (
    <div className="a77-scanner-body">
      <h2>{capturedUrl ? "Preview Foto Selfie" : "Ambil Foto Selfie"}</h2>
      <p>{branchName} · {capturedUrl ? "Periksa hasil foto sebelum konfirmasi." : "Posisikan wajah di dalam bingkai kamera."}</p>

      <div className="a77-camera">
        {capturedUrl ? (
          <img
            src={capturedUrl}
            alt="Preview selfie presensi"
            style={{ width: "100%", height: "100%", objectFit: "cover", display: "block" }}
          />
        ) : (
          <>
            <video
              ref={videoRef}
              playsInline
              muted
              autoPlay
              style={{
                width: "100%",
                height: "100%",
                objectFit: "cover",
                transform: facingMode === "user" ? "scaleX(-1)" : undefined,
              }}
            />
            {(starting || camError) && (
              <div className="a77-camera-placeholder">
                <span>{camError || "Membuka kamera…"}</span>
              </div>
            )}
          </>
        )}
      </div>

      {(camError || error) && (
        <div className="a77-error" role="alert" style={{ marginTop: 12 }}>
          {error || camError}
        </div>
      )}

      <div className="a77-camera-actions" style={{ display: "grid", gap: 10, width: "100%", maxWidth: 320, margin: "14px auto 0" }}>
        {capturedUrl ? (
          <>
            <button
              type="button"
              className="btn primary a77-main-btn"
              disabled={busy || !hasBlob}
              onClick={onConfirm}
            >
              {busy ? "Mengirim…" : `Confirm ${actionType === "IN" ? "Clock In" : "Clock Out"}`}
            </button>
            <button type="button" className="a77-camera-retry" disabled={busy} onClick={retake}>
              Foto Ulang
            </button>
          </>
        ) : (
          <>
            <button
              type="button"
              className="btn primary a77-main-btn"
              disabled={starting || !!camError}
              onClick={takePhoto}
            >
              Ambil Foto
            </button>
            <button
              type="button"
              className="a77-camera-retry"
              disabled={starting}
              onClick={() => setFacingMode((prev) => (prev === "user" ? "environment" : "user"))}
            >
              Balik Kamera ({facingMode === "user" ? "Depan" : "Belakang"})
            </button>
          </>
        )}
      </div>
    </div>
  );
}
