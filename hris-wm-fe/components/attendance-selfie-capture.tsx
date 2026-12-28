"use client";

import { useEffect, useRef, useState } from "react";

export function AttendanceSelfieCapture({
  branchName,
  actionType,
  latitude,
  longitude,
  accuracyM,
  busy,
  error,
  capturedUrl,
  hasBlob,
  onCapture,
  onConfirm,
}: {
  branchName: string;
  actionType: "IN" | "OUT";
  latitude?: number;
  longitude?: number;
  accuracyM?: number;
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
      setCamError("Camera is not available in this browser.");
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
      setCamError((cause as Error).message || "Camera permission denied.");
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
    // Center-crop to match .a77-camera aspect ratio (1 : 1.05) so preview never crops the watermark.
    const targetRatio = 1 / 1.05;
    const vw = video.videoWidth;
    const vh = video.videoHeight;
    let sx = 0;
    let sy = 0;
    let sw = vw;
    let sh = vh;
    if (vw / vh > targetRatio) {
      sw = Math.round(vh * targetRatio);
      sx = Math.round((vw - sw) / 2);
    } else {
      sh = Math.round(vw / targetRatio);
      sy = Math.round((vh - sh) / 2);
    }
    const outW = 720;
    const outH = Math.round(outW / targetRatio);
    const canvas = document.createElement("canvas");
    canvas.width = outW;
    canvas.height = outH;
    const ctx = canvas.getContext("2d");
    if (!ctx) return;
    if (facingMode === "user") {
      ctx.save();
      ctx.translate(canvas.width, 0);
      ctx.scale(-1, 1);
      ctx.drawImage(video, sx, sy, sw, sh, 0, 0, outW, outH);
      ctx.restore();
    } else {
      ctx.drawImage(video, sx, sy, sw, sh, 0, 0, outW, outH);
    }

    // Stamp timestamp & location watermark (not mirrored).
    const nowLabel =
      new Intl.DateTimeFormat("en-GB", {
        timeZone: "Asia/Jakarta",
        day: "2-digit",
        month: "short",
        year: "numeric",
        hour: "2-digit",
        minute: "2-digit",
        second: "2-digit",
        hourCycle: "h23",
      }).format(new Date()) + " WIB";
    const coordsLabel =
      typeof latitude === "number" && typeof longitude === "number"
        ? `${latitude.toFixed(6)}, ${longitude.toFixed(6)}${typeof accuracyM === "number" ? ` (±${Math.round(accuracyM)} m)` : ""}`
        : "GPS unavailable";
    const line1 = `${actionType === "IN" ? "Clock In" : "Clock Out"} · ${branchName}`;
    const pad = Math.round(outW * 0.035);
    const fontSize = Math.round(outW * 0.033);
    const lineHeight = Math.round(fontSize * 1.38);
    const barHeight = lineHeight * 3 + pad * 1.4;

    const grad = ctx.createLinearGradient(0, canvas.height - barHeight - 24, 0, canvas.height);
    grad.addColorStop(0, "rgba(0,0,0,0)");
    grad.addColorStop(0.4, "rgba(0,0,0,0.58)");
    grad.addColorStop(1, "rgba(0,0,0,0.78)");
    ctx.fillStyle = grad;
    ctx.fillRect(0, canvas.height - barHeight - 24, canvas.width, barHeight + 24);

    ctx.textBaseline = "bottom";
    ctx.shadowColor = "rgba(0,0,0,0.6)";
    ctx.shadowBlur = 4;
    ctx.fillStyle = "#ffffff";
    ctx.font = `600 ${fontSize}px system-ui, -apple-system, sans-serif`;
    ctx.fillText(line1, pad, canvas.height - pad - lineHeight * 2);
    ctx.font = `500 ${Math.round(fontSize * 0.92)}px system-ui, -apple-system, sans-serif`;
    ctx.fillText(nowLabel, pad, canvas.height - pad - lineHeight);
    ctx.fillStyle = "rgba(255,255,255,0.9)";
    ctx.fillText(coordsLabel, pad, canvas.height - pad);
    ctx.shadowBlur = 0;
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
      <h2>{capturedUrl ? "Selfie Preview" : "Take a Selfie"}</h2>
      <p>{branchName} · {capturedUrl ? "Review your photo before confirming." : "Center your face inside the camera frame."}</p>

      <div className="a77-camera">
        {capturedUrl ? (
          <img
            src={capturedUrl}
            alt="Attendance selfie preview"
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
                <span>{camError || "Opening camera…"}</span>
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
              {busy ? "Submitting…" : `Confirm ${actionType === "IN" ? "Clock In" : "Clock Out"}`}
            </button>
            <button type="button" className="a77-camera-retry" disabled={busy} onClick={retake}>
              Retake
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
              Take Photo
            </button>
            <button
              type="button"
              className="a77-camera-retry"
              disabled={starting}
              onClick={() => setFacingMode((prev) => (prev === "user" ? "environment" : "user"))}
            >
              Flip Camera ({facingMode === "user" ? "Front" : "Back"})
            </button>
          </>
        )}
      </div>
    </div>
  );
}
