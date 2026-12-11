"use client";

import { useCallback, useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { ArrowRight, CalendarDays, Clock3, ListChecks, Maximize } from "lucide-react";
import { api, ConfirmDialog, EmptyState, Feedback, jakarta, LoadingState, PageHeading, useOnline } from "../ui";

type Exam = {
  id: string; title: string; subject_name: string; status: string; starts_at: string; ends_at: string;
  duration_minutes: number; attempts_used: number; max_attempts: number; can_start: boolean;
  require_fullscreen: boolean; active_attempt_id: string | null;
};

const groups = {
  progress: "Sedang dikerjakan",
  available: "Tersedia sekarang",
  upcoming: "Akan datang",
  finished: "Selesai dan tidak tersedia",
};

function category(exam: Exam): keyof typeof groups {
  if (exam.active_attempt_id) return "progress";
  if (exam.can_start) return "available";
  if (exam.status === "scheduled" && Date.parse(exam.starts_at) > Date.now()) return "upcoming";
  return "finished";
}

export default function StudentExamsPage() {
  const router = useRouter();
  const online = useOnline();
  const [items, setItems] = useState<Exam[] | null>(null);
  const [selected, setSelected] = useState<Exam | null>(null);
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");
  const [actionError, setActionError] = useState("");

  const refresh = useCallback(async (signal?: AbortSignal) => {
    setError("");
    try {
      const response = await fetch(api + "/student/exams", { credentials: "include", cache: "no-store", signal });
      if (response.status === 401) return router.replace("/login");
      const payload = await response.json();
      if (!response.ok) throw new Error(payload.error?.message ?? "Jadwal ujian tidak dapat dimuat.");
      if (!signal?.aborted) setItems(payload.data ?? []);
    } catch (cause) {
      if (!signal?.aborted) setError(cause instanceof Error && !(cause instanceof TypeError) ? cause.message : "Jadwal belum dapat dimuat. Periksa koneksi Anda.");
    }
  }, [router]);

  useEffect(() => {
    const controller = new AbortController();
    void refresh(controller.signal);
    const interval = window.setInterval(() => void refresh(controller.signal), 60_000);
    return () => { controller.abort(); window.clearInterval(interval); };
  }, [refresh]);

  async function open(exam: Exam) {
    setBusy(exam.id);
    setActionError("");
    try {
      if (exam.require_fullscreen && !document.fullscreenElement) {
        try {
          if (!document.fullscreenEnabled) throw new Error();
          await document.documentElement.requestFullscreen();
        } catch {
          throw new Error("Layar penuh diperlukan. Gunakan peramban yang mendukung layar penuh, lalu coba lagi.");
        }
      }
      if (exam.active_attempt_id) {
        router.push("/attempts/" + exam.active_attempt_id);
        return;
      }
      const response = await fetch(api + "/exams/" + exam.id + "/attempts", {
        method: "POST", credentials: "include", headers: { "X-CSRF-Token": sessionStorage.getItem("cbt-csrf") ?? "" },
      });
      if (response.status === 401) return router.replace("/login");
      const payload = await response.json();
      if (!response.ok) throw new Error(payload.error?.message ?? "Ujian tidak dapat dimulai.");
      router.push("/attempts/" + payload.data.id);
    } catch (cause) {
      setActionError(cause instanceof Error && !(cause instanceof TypeError) ? cause.message : "Koneksi ke server terputus. Coba lagi.");
      setBusy("");
      void refresh();
    }
  }

  return <div className="student-page">
    <PageHeading title="Ujian saya" description="Lihat jadwal dan lanjutkan ujian yang sedang dikerjakan.">
      <button className="secondary" type="button" onClick={() => void refresh()} disabled={!online}>Muat ulang jadwal</button>
    </PageHeading>
    {error && <Feedback>{error} <button className="text-button" type="button" onClick={() => void refresh()} disabled={!online}>Coba lagi</button></Feedback>}
    {!items && !error && <LoadingState label="Memuat jadwal ujian…" />}
    {items?.length === 0 && <EmptyState title="Belum ada ujian" description="Jadwal akan tampil setelah sekolah menetapkan ujian untuk Anda." />}
    {items && (Object.keys(groups) as (keyof typeof groups)[]).map(group => {
      const exams = items.filter(exam => category(exam) === group);
      return exams.length > 0 && <section key={group} className="student-exam-group" aria-label={groups[group]}>
        <h2>{groups[group]}</h2>
        <div className="student-exam-list">{exams.map(exam => {
          const badge = group !== "finished" ? groups[group] : exam.status === "cancelled" ? "Dibatalkan" : exam.attempts_used ? "Selesai" : "Ditutup";
          return <article className={"exam-card exam-card-" + group} key={exam.id}>
            <div className="exam-card-info">
              <div className="exam-card-caption"><span>{exam.subject_name}</span><span className={"badge badge-" + group}>{badge}</span></div>
              <h3>{exam.title}</h3>
              <ul className="exam-card-meta">
                <li><CalendarDays size={16} aria-hidden="true" /><span>{jakarta(exam.starts_at)} WIB <span className="exam-date-until">s.d. {jakarta(exam.ends_at)} WIB</span></span></li>
                <li><Clock3 size={16} aria-hidden="true" />{exam.duration_minutes} menit</li>
                <li><ListChecks size={16} aria-hidden="true" />{exam.attempts_used} dari {exam.max_attempts} percobaan digunakan</li>
              </ul>
            </div>
            {(group === "progress" || group === "available") && <button className="primary" type="button" onClick={() => { setSelected(exam); setActionError(""); }} disabled={Boolean(busy) || !online}>
              {group === "progress" ? "Lanjutkan ujian" : exam.attempts_used ? "Mulai percobaan baru" : "Mulai ujian"} <ArrowRight size={17} aria-hidden="true" />
            </button>}
          </article>;
        })}</div>
      </section>;
    })}
    <ConfirmDialog title={selected?.active_attempt_id ? "Lanjutkan ujian" : "Mulai ujian"} open={Boolean(selected)}
      onClose={() => { if (!busy) setSelected(null); }}
      footer={<><button type="button" className="secondary" onClick={() => setSelected(null)} disabled={Boolean(busy)}>Batal</button>
        <button type="button" className="primary" disabled={Boolean(busy) || !online} onClick={() => selected && void open(selected)}>
          {busy ? "Membuka ujian…" : selected?.active_attempt_id ? "Lanjutkan" : "Mulai sekarang"}
        </button></>}>
      {selected && <><p><strong>{selected.title}</strong></p>
        <p>{selected.active_attempt_id ? "Penghitung waktu tetap berjalan. Jawaban yang diterima server akan ditampilkan kembali." : "Waktu mulai dihitung setelah ujian dibuka. Siapkan koneksi yang stabil dan pastikan Anda siap mengerjakan."}</p>
        {selected.require_fullscreen && <p className="inline-note"><Maximize size={16} aria-hidden="true" /> Ujian ini memerlukan layar penuh.</p>}
        {actionError && <Feedback>{actionError}</Feedback>}
      </>}
    </ConfirmDialog>
  </div>;
}
