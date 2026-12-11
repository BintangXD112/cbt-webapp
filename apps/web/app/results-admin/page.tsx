"use client";

import { useState } from "react";
import { Download, RefreshCw, Send } from "lucide-react";
import { usePortalUser } from "../portal";
import { access, api, attemptLabels, ConfirmDialog, EmptyState, examLabels, Feedback, jakarta, LoadingState, PageHeading } from "../ui";
import { useResource } from "../use-resource";

type Exam = { id: string; title: string; status: string; subject_name: string; result_visibility: string };
type Result = { attempt_id: string; student_name: string; status: string; score: number; max_score: number; percent: number; is_final: boolean; submitted_at: string | null };
const number = new Intl.NumberFormat("id-ID", { maximumFractionDigits: 1 });

export default function ResultsAdminPage() {
  const user = usePortalUser();
  const [examId, setExamId] = useState("");
  const [confirm, setConfirm] = useState(false);
  const [notice, setNotice] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const exams = useResource<Exam[]>("/exams");
  const exam = exams.data?.find(item => item.id === examId) ?? exams.data?.[0];
  const results = useResource<Result[]>(exam ? "/results/exams/" + exam.id : null);
  const items = results.data ?? [];
  const canExport = user?.roles.some(role => role === "admin" || role === "super_admin");

  async function publish() {
    if (!exam) return;
    setError(""); setNotice(""); setBusy(true);
    try {
      await access("/exams/" + exam.id + "/results/publish", { method: "POST" });
      setNotice("Hasil ujian sudah diterbitkan untuk siswa.");
      setConfirm(false);
      results.refresh();
    } catch (cause) { setError(cause instanceof Error ? cause.message : "Hasil belum dapat diterbitkan."); }
    finally { setBusy(false); }
  }

  async function exportCSV() {
    if (!exam) return;
    setError(""); setBusy(true);
    try {
      const response = await fetch(api + "/results/exams/" + exam.id + "/export.csv", { credentials: "include" });
      if (!response.ok) throw new Error("Berkas belum dapat diunduh.");
      const url = URL.createObjectURL(await response.blob());
      const link = document.createElement("a");
      link.href = url;
      link.download = "hasil-ujian.csv";
      link.click();
      window.setTimeout(() => URL.revokeObjectURL(url), 1000);
    } catch (cause) { setError(cause instanceof Error && !(cause instanceof TypeError) ? cause.message : "Ekspor belum berhasil. Periksa koneksi Anda."); }
    finally { setBusy(false); }
  }

  return <div className="staff-page">
    <PageHeading title="Hasil ujian" description="Periksa nilai peserta dan terbitkan hasil setelah ujian berakhir dan esai selesai dinilai." />
    {notice && <Feedback kind="success">{notice}</Feedback>}
    {error && !confirm && <Feedback>{error}</Feedback>}
    {exams.error && <Feedback>{exams.error} <button className="text-button" onClick={exams.refresh}>Coba lagi</button></Feedback>}
    {exams.loading && <LoadingState label="Memuat daftar ujian…" />}
    {!exams.error && !exams.loading && !exam && <EmptyState title="Belum ada ujian" description="Hasil akan tampil setelah sekolah menyelenggarakan ujian." />}
    {exam && <section className="manage-panel">
      <div className="result-admin-controls">
        <label>Ujian<select value={exam.id} disabled={busy} onChange={e => { setExamId(e.target.value); setError(""); setNotice(""); }}>
          {exams.data?.map(item => <option value={item.id} key={item.id}>{item.title} · {item.subject_name} · {examLabels[item.status] ?? item.status}</option>)}</select></label>
        <button className="secondary" disabled={busy || results.loading} onClick={results.refresh}><RefreshCw size={16} aria-hidden="true" /> Muat ulang</button>
        {canExport && <button className="secondary" disabled={busy || results.loading} onClick={() => void exportCSV()}><Download size={16} aria-hidden="true" /> Unduh CSV</button>}
        {exam.status === "ended" && exam.result_visibility !== "hidden" && <button className="primary" disabled={busy || results.loading} onClick={() => { setError(""); setConfirm(true); }}><Send size={16} aria-hidden="true" /> Terbitkan hasil</button>}
      </div>
      {exam.result_visibility === "hidden" && <Feedback kind="warning">Hasil ujian ini disembunyikan dari siswa.</Feedback>}
      {results.loading ? <LoadingState label="Memuat nilai peserta…" /> : results.error ? <Feedback>{results.error} <button className="text-button" onClick={results.refresh}>Coba lagi</button></Feedback> :
        items.length === 0 ? <EmptyState title="Belum ada hasil untuk ujian ini" /> :
        <div className="table-scroll" role="region" aria-label="Rekap nilai" tabIndex={0}><table className="data-table">
          <thead><tr><th scope="col">Siswa</th><th scope="col">Status</th><th scope="col">Nilai</th><th scope="col">Persentase</th><th scope="col">Waktu pengumpulan</th></tr></thead>
          <tbody>{items.map(item => <tr key={item.attempt_id}><td>{item.student_name}</td>
            <td>{attemptLabels[item.status] ?? item.status}{!item.is_final && <small className="table-sub">Menunggu penilaian</small>}</td>
            <td>{item.is_final ? number.format(item.score) + " / " + number.format(item.max_score) : "—"}</td>
            <td>{item.is_final ? number.format(item.percent) + "%" : "—"}</td>
            <td>{item.submitted_at ? jakarta(item.submitted_at) + " WIB" : "—"}</td>
          </tr>)}</tbody>
        </table></div>}
    </section>}
    <ConfirmDialog title="Terbitkan hasil ujian?" open={confirm} onClose={() => { if (!busy) setConfirm(false); }}
      footer={<><button className="secondary" disabled={busy} onClick={() => setConfirm(false)}>Batal</button>
        <button className="primary" disabled={busy} onClick={() => void publish()}>{busy ? "Menerbitkan…" : "Terbitkan hasil"}</button></>}>
      <p>Nilai “{exam?.title}” akan terlihat oleh siswa di halaman Hasil ujian.</p>{error && <Feedback>{error}</Feedback>}
    </ConfirmDialog>
  </div>;
}
