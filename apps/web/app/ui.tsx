"use client";

import { useEffect, useRef, useState, type ReactNode } from "react";
import Link from "next/link";
import { AlertCircle, BookOpenCheck, CircleCheck, Inbox, WifiOff } from "lucide-react";

export const api = process.env.NEXT_PUBLIC_API_URL ?? "/api/v1";
export const roleLabels: Record<string, string> = {
  student: "Siswa", teacher: "Guru", supervisor: "Pengawas", admin: "Admin", super_admin: "Super admin",
};
export const examLabels: Record<string, string> = {
  draft: "Draf", scheduled: "Terjadwal", active: "Berlangsung", ended: "Berakhir", cancelled: "Dibatalkan", archived: "Diarsipkan",
};
export const attemptLabels: Record<string, string> = {
  in_progress: "Sedang dikerjakan", submitted: "Terkirim", expired: "Waktu habis", graded: "Sudah dinilai",
};

export function jakarta(value: string, dateStyle: "full" | "long" | "medium" | "short" = "medium") {
  return new Intl.DateTimeFormat("id-ID", { dateStyle, timeStyle: "short", timeZone: "Asia/Jakarta" }).format(new Date(value));
}

export function Brand({ href = "/", compact = false }: { href?: string; compact?: boolean }) {
  const logo = <><span className="brand-mark"><BookOpenCheck size={20} aria-hidden="true" /></span>{!compact && <span>ruang<span className="brand-accent">ujian</span></span>}</>;
  return href ? <Link className="brand" href={href} aria-label="Ruang Ujian">{logo}</Link> : <span className="brand">{logo}</span>;
}

export function PageHeading({ title, description, children }: { title: string; description?: string; children?: ReactNode }) {
  return <header className="page-heading"><div><h1>{title}</h1>{description && <p>{description}</p>}</div>{children}</header>;
}

export function EmptyState({ title, description, children }: { title: string; description?: string; children?: ReactNode }) {
  return <section className="state-card"><span className="feature-icon"><Inbox size={21} aria-hidden="true" /></span><h2>{title}</h2>{description && <p>{description}</p>}{children}</section>;
}

export function LoadingState({ label = "Memuat data…" }: { label?: string }) {
  return <div className="state-card loading-state" role="status"><span>{label}</span><div className="skeleton" aria-hidden="true" /><div className="skeleton" aria-hidden="true" /></div>;
}

export function Feedback({ children, kind = "error" }: { children: ReactNode; kind?: "error" | "success" | "offline" | "warning" }) {
  const Icon = kind === "success" ? CircleCheck : kind === "offline" ? WifiOff : AlertCircle;
  return <div className={`feedback feedback-${kind}`} role={kind === "error" ? "alert" : "status"}><Icon size={18} aria-hidden="true" /><div>{children}</div></div>;
}

export function useOnline() {
  const [online, setOnline] = useState(true);
  useEffect(() => {
    const sync = () => setOnline(navigator.onLine);
    sync();
    window.addEventListener("online", sync);
    window.addEventListener("offline", sync);
    return () => {
      window.removeEventListener("online", sync);
      window.removeEventListener("offline", sync);
    };
  }, []);
  return online;
}

export function ConfirmDialog({ title, open, onClose, children, footer }: { title: string; open: boolean; onClose: () => void; children: ReactNode; footer: ReactNode }) {
  const dialog = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    const element = dialog.current;
    if (open && element && !element.open) element.showModal();
    if (!open && element?.open) element.close();
  }, [open]);
  return <dialog className="confirm-dialog" ref={dialog} aria-label={title} onCancel={event => { event.preventDefault(); onClose(); }}>
    <h2>{title}</h2><div className="dialog-body">{children}</div><div className="dialog-actions">{footer}</div>
  </dialog>;
}

type DataOptions = RequestInit & { json?: unknown };

export async function access<T = unknown>(path: string, { json, ...init }: DataOptions = {}): Promise<T> {
  const headers = new Headers(init.headers);
  if (json !== undefined) headers.set("Content-Type", "application/json");
  if (init.method && init.method !== "GET") headers.set("X-CSRF-Token", sessionStorage.getItem("cbt-csrf") ?? "");
  let response: Response;
  try {
    response = await fetch(api + path, { ...init, credentials: "include", headers, body: json === undefined ? init.body : JSON.stringify(json) });
  } catch (cause) {
    if (init.signal?.aborted) throw cause;
    throw new Error("Koneksi ke server gagal. Periksa koneksi lalu coba lagi.");
  }
  const payload = response.status === 204 ? null : await response.json().catch(() => null);
  if (!response.ok) throw new Error(payload?.error?.message ?? "Permintaan belum berhasil. Coba lagi.");
  return payload?.data;
}
