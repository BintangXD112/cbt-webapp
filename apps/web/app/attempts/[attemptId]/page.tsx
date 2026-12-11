"use client";

import { useMemo, useRef, useState } from "react";
import Link from "next/link";
import { useParams } from "next/navigation";
import { AlertCircle, Check, ChevronLeft, ChevronRight, Clock3, Flag, Maximize, Send, Wifi, WifiOff } from "lucide-react";
import { Brand, ConfirmDialog, Feedback, LoadingState } from "../../ui";
import { useAttempt } from "./use-attempt";

function clock(seconds: number | null) {
  if (seconds === null) return "--:--";
  return [Math.floor(seconds / 3600), Math.floor(seconds % 3600 / 60), seconds % 60]
    .map(value => String(value).padStart(2, "0")).join(":");
}

export default function ExamAttemptPage() {
  const { attemptId } = useParams<{ attemptId: string }>();
  return <AttemptRoom key={attemptId} id={attemptId} />;
}

function AttemptRoom({ id }: { id: string }) {
  const state = useAttempt(id);
  const { attempt, answers, save, review, reviewBusy, remaining, busy, online, reconnecting, fullscreen, error, loadError } = state;
  const [index, setIndex] = useState(0);
  const [confirm, setConfirm] = useState(false);
  const questionTitle = useRef<HTMLHeadingElement>(null);
  const answered = useMemo(() => new Set(Object.entries(answers)
    .filter(([, value]) => value.option_id || value.text?.trim()).map(([id]) => id)), [answers]);
  const current = attempt?.questions[index];
  const pending = Object.values(save).some(status => status === "pending");
  const unsaved = Object.values(save).some(status => status === "error");
  const locked = busy || remaining === 0 || remaining === null;

  function navigate(next: number) {
    setIndex(next);
    requestAnimationFrame(() => {
      questionTitle.current?.focus({ preventScroll: true });
      questionTitle.current?.scrollIntoView({ block: "start" });
    });
  }

  if (!attempt) return <main className="exam-loading">{loadError ? <>
    <Feedback>{loadError}</Feedback><button className="primary" onClick={state.reload}>Coba lagi</button><Link className="secondary" href="/exams">Kembali ke ujian saya</Link>
  </> : <LoadingState label="Memuat soal dan jawaban tersimpan…" />}</main>;

  if (attempt.status !== "in_progress") return <main className="exam-loading">
    <span className="feature-icon"><Check size={24} aria-hidden="true" /></span>
    <h1>{attempt.status === "expired" ? "Waktu ujian habis" : "Ujian sudah berakhir"}</h1>
    <p>{attempt.status === "expired" ? "Server menutup ujian dan mencatat jawaban yang sudah tersimpan." : "Jawaban yang tersimpan sudah diterima oleh server."}</p>
    <div className="dialog-actions"><Link className="secondary" href="/exams">Ujian saya</Link><Link className="primary" href="/results">Lihat hasil ujian</Link></div>
  </main>;

  const total = attempt.questions.length;
  const missing = total - answered.size;
  const marked = attempt.questions.filter(item => review[item.id]).length;
  const saveText = !online ? "Perubahan belum tersinkron" : reconnecting ? "Menyinkronkan jawaban…" : unsaved ? "Ada jawaban belum tersimpan" : pending ? "Menyimpan jawaban…" : answered.size ? "Jawaban tersimpan di server" : "Simpan otomatis aktif";
  const currentSaved = current && save[current.id] === "saved";
  const currentError = current && save[current.id] === "error";

  return <main className="exam-shell">
    <header className="exam-top">
      <Brand href="" compact />
      <div className="exam-heading"><h1>{attempt.title}</h1><span>{attempt.subject_name}</span></div>
      <div className={"timer" + (remaining !== null && remaining <= 300 ? " timer-urgent" : "")}>
        <Clock3 size={20} aria-hidden="true" /><div><span>Sisa waktu</span><strong role="timer" aria-live="off">{clock(remaining)}</strong></div>
      </div>
    </header>
    <div className="exam-body">
      <div className="exam-subbar" role="status" aria-live="polite">
        <span className={online ? "connection" : "connection disconnected"}>{online ? <Wifi size={17} aria-hidden="true" /> : <WifiOff size={17} aria-hidden="true" />}
          {!online ? "Koneksi terputus" : reconnecting ? "Koneksi pulih" : "Terhubung"}</span>
        <span className={"save-state" + (unsaved ? " disconnected" : "")}>{unsaved ? <AlertCircle size={17} aria-hidden="true" /> : !pending && online && !reconnecting ? <Check size={17} aria-hidden="true" /> : null}{saveText}</span>
      </div>
      <div className="exam-notices">
        {!online && <Feedback kind="offline">Jangan tutup halaman. Anda masih bisa mengisi jawaban di tab ini hingga waktu habis. Jawaban disinkronkan saat koneksi pulih.</Feedback>}
        {attempt.require_fullscreen && !fullscreen && <Feedback kind="warning">Ujian ini mewajibkan layar penuh. <button className="secondary" onClick={() => void state.enterFullscreen()}><Maximize size={16} aria-hidden="true" /> Aktifkan layar penuh</button></Feedback>}
        {remaining !== null && remaining <= 300 && <p className="time-notice" role="status">{remaining === 0 ? "Waktu habis. Server akan menutup ujian." : "Waktu tersisa lima menit atau kurang."}</p>}
        {error && <Feedback>{error}</Feedback>}
        {state.hasConflict && remaining !== 0 && <Feedback kind="warning">
          Jawaban berubah di sesi lain. Untuk soal yang berkonflik, Anda dapat mengganti isian di tab ini dengan jawaban yang sudah tersimpan.
          <button className="secondary" onClick={() => void state.useServerAnswers()} disabled={!online || busy}>Gunakan jawaban server</button>
        </Feedback>}
        {unsaved && !state.hasConflict && remaining !== 0 && <button className="secondary" onClick={() => void state.retrySave()} disabled={!online || busy}>Coba simpan lagi</button>}
      </div>
      <div className="exam-layout">
        <section className="question-card" aria-labelledby="question-title">
          {current ? <>
            <div className="question-meta">
              <h2 id="question-title" ref={questionTitle} tabIndex={-1}>Soal {current.number} dari {total}</h2>
              <span>{current.question_type === "essay" ? "Esai" : "Pilihan ganda"} · {current.points} poin</span>
            </div>
            <p className="question-text">{current.content?.text}</p>
            {current.question_type === "single_choice" ? <fieldset className="options" disabled={locked}>
              <legend>Pilih satu jawaban</legend>
              {current.options.map(option => {
                const selected = answers[current.id]?.option_id === option.id;
                return <label key={option.id} className={"option" + (selected ? " selected" : "")}>
                  <input type="radio" name={"answer-" + current.id} checked={selected} onChange={() => state.changeAnswer(current.id, { option_id: option.id })} />
                  <span className="option-letter" aria-hidden="true">{String.fromCharCode(64 + option.number)}</span><span>{option.content?.text}</span>
                </label>;
              })}
            </fieldset> : <label className="essay-label">Jawaban Anda
              <textarea rows={7} maxLength={60000} disabled={locked} value={answers[current.id]?.text ?? ""}
                onChange={e => state.changeAnswer(current.id, { text: e.target.value })} />
            </label>}
            <div className="question-status">
              <button type="button" className="secondary review-toggle" aria-pressed={Boolean(review[current.id])} disabled={locked || !online || reviewBusy[current.id]} onClick={() => void state.toggleReview(current)}>
                <Flag size={17} aria-hidden="true" /> {review[current.id] ? "Hapus penanda" : "Tandai soal"}
              </button>
              <span>{currentError ? "Belum tersimpan" : currentSaved ? "Jawaban tersimpan" : save[current.id] === "pending" ? "Jawaban menunggu sinkronisasi" : " "}</span>
            </div>
            <div className="question-actions">
              <button className="secondary" disabled={index === 0} onClick={() => navigate(index - 1)}><ChevronLeft size={18} aria-hidden="true" /> Sebelumnya</button>
              {index + 1 < total ? <button className="primary" onClick={() => navigate(index + 1)}>Berikutnya <ChevronRight size={18} aria-hidden="true" /></button> :
                <button className="primary" onClick={() => setConfirm(true)} disabled={busy || !online || remaining === 0}>Tinjau pengiriman <ChevronRight size={18} aria-hidden="true" /></button>}
            </div>
          </> : <><h2 id="question-title">Soal tidak tersedia</h2><p>Hubungi pengawas jika seharusnya ada soal pada ujian ini.</p></>}
        </section>
        <aside className="exam-sidebar" aria-label="Navigasi soal dan pengiriman">
          <h2>Navigasi soal</h2>
          <p>{answered.size} dari {total} terjawab{marked ? " · " + marked + " ditandai" : ""}</p>
          <progress className="exam-progress" value={answered.size} max={total || 1} aria-label="Jumlah soal terjawab" />
          <div className="question-grid">{attempt.questions.map((question, position) => {
            const status = [index === position && "current", answered.has(question.id) && "answered", review[question.id] && "marked"].filter(Boolean).join(" ");
            return <button type="button" key={question.id} aria-current={index === position ? "step" : undefined}
              aria-label={"Soal " + question.number + (answered.has(question.id) ? ", terjawab" : ", belum terjawab") + (review[question.id] ? ", ditandai" : "")}
              className={status} onClick={() => navigate(position)}>
              {question.number}{review[question.id] && <Flag size={11} aria-hidden="true" />}
            </button>;
          })}</div>
          <div className="grid-legend"><span><i className="legend-current" />Aktif</span><span><i className="legend-answered" />Terjawab</span><span><i />Kosong</span><span><Flag size={13} aria-hidden="true" />Ditandai</span></div>
          <button className="primary finish-button" disabled={busy || !online || remaining === null} onClick={() => remaining === 0 ? void state.submit(true) : setConfirm(true)}><Send size={16} aria-hidden="true" />
            {busy ? "Memproses…" : remaining === 0 ? "Periksa status" : "Kirim jawaban"}</button>
        </aside>
      </div>
    </div>
    <ConfirmDialog title="Kirim dan akhiri ujian?" open={confirm && remaining !== 0} onClose={() => setConfirm(false)}
      footer={<><button className="secondary" onClick={() => setConfirm(false)}>Kembali ke soal</button>
        <button className="primary" disabled={busy || !online || remaining === 0} onClick={() => void state.submit().then(success => { if (success) setConfirm(false); })}>{busy ? "Mengirim…" : "Kirim jawaban"}</button></>}>
      <p>{answered.size} dari {total} soal sudah dijawab. Setelah dikirim, jawaban tidak dapat diubah.</p>
      {missing > 0 && <Feedback kind="warning">{missing} soal belum dijawab.</Feedback>}
      {!online && <Feedback kind="offline">Koneksi terputus. Sambungkan kembali untuk mengirim.</Feedback>}
      {error && <Feedback>{error}</Feedback>}
    </ConfirmDialog>
  </main>;
}
