"use client";

import { useCallback, useEffect, useState, type FormEvent } from "react";
import Link from "next/link";
import { Plus, RefreshCw, Send, Users } from "lucide-react";
import { usePortalUser } from "../portal";
import { access, ConfirmDialog, EmptyState, examLabels, Feedback, jakarta, LoadingState, PageHeading } from "../ui";

type Subject = { id: string; name: string };
type Bank = { id: string; subject_id: string; name: string };
type Question = { id: string; content: { text: string }; points: number };
type Exam = { id: string; title: string; subject_name: string; status: string; starts_at: string | null; ends_at: string | null; duration_minutes: number };
type Student = { id: string; full_name: string; roles: string[]; is_active: boolean };
const splitIds = (value: FormDataEntryValue | null) => String(value ?? "").trim().split(/[\s,;]+/).filter(Boolean);
const asWib = (value: FormDataEntryValue | null) => new Date(String(value) + ":00+07:00");

export default function ExamsAdminPage() {
  const user = usePortalUser();
  const canListParticipants = user?.roles.some(role => role === "admin" || role === "super_admin");
  const [exams, setExams] = useState<Exam[] | null>(null);
  const [subjects, setSubjects] = useState<Subject[]>([]);
  const [banks, setBanks] = useState<Bank[]>([]);
  const [subject, setSubject] = useState("");
  const [bank, setBank] = useState("");
  const [questions, setQuestions] = useState<Question[] | null>(null);
  const [questionIds, setQuestionIds] = useState<string[]>([]);
  const [classes, setClasses] = useState<Subject[]>([]);
  const [students, setStudents] = useState<Student[]>([]);
  const [selected, setSelected] = useState<Exam | null>(null);
  const [publishing, setPublishing] = useState<Exam | null>(null);
  const [busy, setBusy] = useState(false);
  const [showDraft, setShowDraft] = useState(false);
  const [error, setError] = useState("");
  const [actionError, setActionError] = useState("");
  const [notice, setNotice] = useState("");

  const refresh = useCallback(async () => {
    setError("");
    try {
      const [examList, subjectList, bankList] = await Promise.all([
        access<Exam[]>("/exams"), access<Subject[]>("/subjects/"), access<Bank[]>("/question-banks/"),
      ]);
      setExams(examList ?? []);
      setSubjects(subjectList ?? []);
      setBanks(bankList ?? []);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Data ujian tidak dapat dimuat.");
    }
  }, []);
  useEffect(() => { void refresh(); }, [refresh]);
  useEffect(() => { if (window.location.hash === "#buat-draf") setShowDraft(true); }, []);

  useEffect(() => {
    if (!bank) return;
    const controller = new AbortController();
    access<Question[]>("/question-banks/" + bank + "/questions", { signal: controller.signal })
      .then(result => { if (!controller.signal.aborted) setQuestions(result ?? []); })
      .catch(cause => { if (!controller.signal.aborted) { setQuestions([]); setActionError(cause.message); } });
    return () => controller.abort();
  }, [bank]);

  useEffect(() => {
    if (!selected || !canListParticipants) return;
    const controller = new AbortController();
    Promise.all([
      access<Subject[]>("/classes/?limit=100", { signal: controller.signal }),
      access<Student[]>("/users/?limit=100", { signal: controller.signal }),
    ]).then(([classList, studentList]) => {
      if (controller.signal.aborted) return;
      setClasses(classList ?? []);
      setStudents((studentList ?? []).filter(item => item.is_active && item.roles?.includes("student")));
    }).catch(() => {
      if (!controller.signal.aborted) setActionError("Daftar peserta tidak dapat dimuat. Anda masih bisa memasukkan ID secara manual.");
    });
    return () => controller.abort();
  }, [canListParticipants, selected]);

  async function create(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = new FormData(event.currentTarget);
    const start = asWib(form.get("starts_at"));
    const end = asWib(form.get("ends_at"));
    setActionError("");
    if (!(end > start)) { setActionError("Waktu selesai harus sesudah waktu mulai."); return; }
    setBusy(true);
    try {
      await access("/exams", { method: "POST", json: {
        subject_id: subject, title: form.get("title"), starts_at: start.toISOString(), ends_at: end.toISOString(),
        duration_minutes: Number(form.get("duration_minutes")), max_attempts: Number(form.get("max_attempts")),
        result_visibility: form.get("result_visibility"), randomize_questions: form.has("randomize_questions"),
        randomize_options: form.has("randomize_options"), question_ids: questionIds,
      } });
      setNotice("Draf dibuat. Tetapkan peserta sebelum menerbitkannya.");
      setShowDraft(false);
      setSubject(""); setBank(""); setQuestionIds([]); setQuestions(null);
      await refresh();
    } catch (cause) { setActionError(cause instanceof Error ? cause.message : "Draf ujian tidak dapat dibuat."); }
    finally { setBusy(false); }
  }

  async function assign(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!selected) return;
    const form = new FormData(event.currentTarget);
    const student_ids = [...new Set([...form.getAll("selected_students"), ...splitIds(form.get("student_ids"))])];
    const class_ids = [...new Set([...form.getAll("selected_classes"), ...splitIds(form.get("class_ids"))])];
    if (!student_ids.length && !class_ids.length) { setActionError("Pilih minimal satu siswa atau kelas."); return; }
    setBusy(true);
    setActionError("");
    try {
      await access("/exams/" + selected.id + "/assignments", { method: "POST", json: { student_ids, class_ids } });
      setNotice("Peserta ditetapkan untuk “" + selected.title + "”.");
      setSelected(null);
    } catch (cause) { setActionError(cause instanceof Error ? cause.message : "Peserta belum dapat ditetapkan."); }
    finally { setBusy(false); }
  }

  async function publish() {
    if (!publishing) return;
    setBusy(true);
    setActionError("");
    try {
      await access("/exams/" + publishing.id + "/publish", { method: "POST" });
      setNotice("Ujian “" + publishing.title + "” sudah diterbitkan.");
      setPublishing(null);
      await refresh();
    } catch (cause) { setActionError(cause instanceof Error ? cause.message : "Ujian belum dapat diterbitkan."); }
    finally { setBusy(false); }
  }

  return <div className="staff-page">
    <PageHeading title="Pengelolaan ujian" description="Atur jadwal dan siapkan soal sebelum menetapkan peserta dan menerbitkan ujian.">
      <button className="primary" disabled={!exams} onClick={() => { setActionError(""); setShowDraft(value => !value); }} aria-expanded={showDraft} aria-controls="buat-draf">
        <Plus size={17} aria-hidden="true" /> {showDraft ? "Tutup formulir" : "Buat draf"}
      </button>
    </PageHeading>
    {error && <Feedback>{error} <button className="text-button" onClick={() => void refresh()}>Coba lagi</button></Feedback>}
    {notice && <Feedback kind="success">{notice}</Feedback>}
    {showDraft && <section className="manage-panel" id="buat-draf"><h2>Buat draf ujian</h2>
      {actionError && !selected && !publishing && <Feedback>{actionError}</Feedback>}
      {subjects.length === 0 && <p className="muted">Tambahkan <Link className="text-button" href="/manage">mata pelajaran</Link> untuk membuat ujian.</p>}
      <form className="manage-form form-two-col" onSubmit={create}>
        <label>Nama ujian<input name="title" maxLength={200} required /></label>
        <label>Mata pelajaran<select value={subject} required onChange={e => { setSubject(e.target.value); setBank(""); setQuestions(null); setQuestionIds([]); }}>
          <option value="">Pilih mata pelajaran</option>{subjects.map(item => <option key={item.id} value={item.id}>{item.name}</option>)}
        </select></label>
        <label>Mulai (WIB)<input name="starts_at" type="datetime-local" required /></label>
        <label>Selesai (WIB)<input name="ends_at" type="datetime-local" required /></label>
        <label>Durasi (menit)<input name="duration_minutes" type="number" min={1} max={600} defaultValue={60} required /></label>
        <label>Batas percobaan<input name="max_attempts" type="number" min={1} max={10} defaultValue={1} required /></label>
        <label>Visibilitas hasil<select name="result_visibility"><option value="after_publish">Setelah diterbitkan</option><option value="hidden">Tersembunyi</option><option value="immediate">Langsung setelah ujian</option></select></label>
        <label>Bank soal<select value={bank} disabled={!subject} onChange={e => { setBank(e.target.value); setQuestions(null); setActionError(""); }}>
          <option value="">Pilih bank soal</option>{banks.filter(item => item.subject_id === subject).map(item => <option key={item.id} value={item.id}>{item.name}</option>)}
        </select></label>
        <fieldset className="picker">
          <legend>Soal ujian · {questionIds.length} dipilih</legend>
          {!bank ? <p className="muted">Pilih bank untuk melihat soalnya.</p> : !questions ? <LoadingState label="Memuat soal…" /> :
            !questions.length ? <p className="muted">Belum ada soal di bank ini.</p> : questions.map(item => <label key={item.id} className="check-line">
              <input type="checkbox" checked={questionIds.includes(item.id)} onChange={e => setQuestionIds(ids => e.target.checked ? [...ids, item.id] : ids.filter(id => id !== item.id))} />
              <span>{item.content.text} · {item.points} poin</span>
            </label>)}
          {questionIds.length > 0 && <button className="text-button" type="button" onClick={() => setQuestionIds([])}>Hapus semua pilihan</button>}
        </fieldset>
        <label className="check-line"><input name="randomize_questions" type="checkbox" /> Acak urutan soal</label>
        <label className="check-line"><input name="randomize_options" type="checkbox" /> Acak urutan pilihan jawaban</label>
        <button className="primary login-submit" disabled={busy || !subjects.length}>{busy ? "Menyimpan…" : "Simpan draf"}</button>
      </form>
    </section>}
    {!exams && !error && <LoadingState label="Memuat daftar ujian…" />}
    {exams && <section className="manage-panel exam-admin-list">
      <div className="manage-title"><div><h2>Daftar ujian</h2><p>{exams.length} ujian</p></div>
        <button className="secondary" disabled={busy} onClick={() => void refresh()}><RefreshCw size={15} aria-hidden="true" /> Muat ulang</button></div>
      {exams.length === 0 && <EmptyState title="Belum ada ujian" description="Buat draf pertama untuk menyiapkan jadwal dan soal." />}
      {exams.map(exam => <article className="exam-admin-row" key={exam.id}>
        <div><span className="exam-subject">{exam.subject_name}</span> <span className="badge">{examLabels[exam.status] ?? exam.status}</span><h3>{exam.title}</h3>
          <small>{exam.starts_at && exam.ends_at ? jakarta(exam.starts_at) + " s.d. " + jakarta(exam.ends_at) + " WIB" : "Jadwal belum ditentukan"} · {exam.duration_minutes} menit</small></div>
        {exam.status === "draft" && <div className="exam-admin-actions">
          <button className="secondary" onClick={() => { setActionError(""); setSelected(exam); }}><Users size={15} aria-hidden="true" /> Tetapkan peserta</button>
          <button className="primary" onClick={() => { setActionError(""); setPublishing(exam); }}><Send size={15} aria-hidden="true" /> Terbitkan</button>
        </div>}
      </article>)}
    </section>}
    <ConfirmDialog title="Tetapkan peserta" open={Boolean(selected)} onClose={() => { if (!busy) setSelected(null); }}
      footer={<><button className="secondary" disabled={busy} onClick={() => setSelected(null)}>Batal</button><button type="submit" form="assign-participants" className="primary" disabled={busy}>{busy ? "Menyimpan…" : "Tetapkan"}</button></>}>
      {selected && <form className="manage-form" id="assign-participants" onSubmit={assign}>
        <p>{selected.title}</p>
        {actionError && <Feedback>{actionError}</Feedback>}
        {classes.length > 0 && <fieldset className="picker"><legend>Pilih kelas</legend>{classes.map(item => <label className="check-line" key={item.id}>
          <input name="selected_classes" type="checkbox" value={item.id} /> {item.name}</label>)}</fieldset>}
        {students.length > 0 && <fieldset className="picker"><legend>Pilih siswa</legend>{students.map(item => <label className="check-line" key={item.id}>
          <input name="selected_students" type="checkbox" value={item.id} /> {item.full_name}</label>)}</fieldset>}
        <details open={!canListParticipants || undefined}><summary>Masukkan ID peserta</summary>
          <p className="muted">Salin ID dari Data sekolah atau minta ID dari admin. Pisahkan beberapa ID dengan koma.</p>
          <label>ID siswa<input name="student_ids" /></label>
          <label>ID kelas<input name="class_ids" /></label>
        </details>
      </form>}
    </ConfirmDialog>
    <ConfirmDialog title="Terbitkan ujian?" open={Boolean(publishing)} onClose={() => { if (!busy) setPublishing(null); }}
      footer={<><button className="secondary" disabled={busy} onClick={() => setPublishing(null)}>Batal</button><button className="primary" disabled={busy} onClick={() => void publish()}>{busy ? "Menerbitkan…" : "Terbitkan ujian"}</button></>}>
      <p>“{publishing?.title}” akan tampil untuk peserta yang ditetapkan sesuai jadwal.</p>{actionError && <Feedback>{actionError}</Feedback>}
    </ConfirmDialog>
  </div>;
}
