"use client";

import { useEffect, useRef, useState } from "react";

export function AttendanceSelfieCapture({
  capturedUrl,
  onCapture,
}: {
  capturedUrl: string | null;
  onCapture: (blob: Blob | null, previewUrl: string | null) => void;
}) {
  const videoRef = useRef<HTMLVideoElement | null>(null);
  const streamRef = useRef<MediaStream | null>(null);
  const [camError, setCamError] = useState("");
  const [starting, setStarting] = useState(false);

  function stopCamera() {
    streamRef.current?.getTracks().forEach((t) => t.stop());
    streamRef.current = null;
  }

  async function startCamera() {
    stopCamera();
    setCamError("");
    if (!navigator.mediaDevices?.getUserMedia) {
      setCamError("Kamera tidak tersedia di browser ini.");
      return;
    }
    setStarting(true);
    try {
      const stream = await navigator.mediaDevices.getUserMedia({
        video: { facingMode: "user" },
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
      void startCamera();
    } else {
      stopCamera();
    }
    return () => stopCamera();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [capturedUrl]);

  function takePhoto() {
    const video = videoRef.current;
    if (!video || !video.videoWidth || !video.videoHeight) return;
    const scale = Math.min(1, 640 / video.videoWidth);
    const canvas = document.createElement("canvas");
    canvas.width = Math.round(video.videoWidth * scale);
    canvas.height = Math.round(video.videoHeight * scale);
    const ctx = canvas.getContext("2d");
    if (!ctx) return;
    ctx.drawImage(video, 0, 0, canvas.width, canvas.height);
    canvas.toBlob(
      (blob) => {
        if (!blob) return;
        const url = URL.createObjectURL(blob);
        stopCamera();
        onCapture(blob, url);
      },
      "image/jpeg",
      0.82,
    );
  }

  function retake() {
    if (capturedUrl) URL.revokeObjectURL(capturedUrl);
    onCapture(null, null);
  }

  return (
    <div style={{ border: "1px solid var(--line)", borderRadius: 12, padding: 12, display: "grid", gap: 10 }}>
      <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center" }}>
        <strong style={{ fontSize: 13 }}>Selfie Verifikasi (Wajib)</strong>
        {capturedUrl && (
          <button type="button" className="btn sm" onClick={retake}>Foto Ulang</button>
        )}
      </div>
      {camError && <div className="a77-error" role="alert">{camError}</div>}
      {capturedUrl ? (
        <img
          src={capturedUrl}
          alt="Hasil selfie presensi"
          style={{ width: "100%", maxHeight: 220, objectFit: "cover", borderRadius: 8 }}
        />
      ) : (
        <>
          <video
            ref={videoRef}
            playsInline
            muted
            autoPlay
            style={{ width: "100%", maxHeight: 220, objectFit: "cover", borderRadius: 8, background: "#0f172a" }}
          />
          <button type="button" className="btn" disabled={starting || !!camError} onClick={takePhoto}>
            {starting ? "Membuka Kamera..." : "Ambil Foto Selfie"}
          </button>
        </>
      )}
    </div>
  );
}
