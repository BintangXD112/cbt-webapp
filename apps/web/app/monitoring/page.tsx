"use client";

import { useState } from "react";
import { RefreshCw } from "lucide-react";
import { attemptLabels, EmptyState, examLabels, Feedback, jakarta, LoadingState, PageHeading } from "../ui";
import { useResource } from "../use-resource";

type Exam = { id: string; title: string; status: string; subject_name: string };
type Person = { attempt_id: string; student_name: string; username: string; status: string; started_at: string; deadline_at: string; last_activity: string | null; last_activity_at: string | null };
type Activity = { id: string; student_name: string; event_type: string; occurred_at: string };
const events: Record<string, string> = {
  visibility_hidden: "Berpindah tab", visibility_visible: "Kembali ke tab ujian", fullscreen_exit: "Keluar dari layar penuh",
  copy_attempt: "Percobaan menyalin", paste_attempt: "Percobaan menempel", connection_lost: "Koneksi terputus", connection_restored: "Koneksi pulih",
};
const format = (date: string) => jakarta(date, "short");

export default function MonitoringPage() {
  const [examId, setExamId] = useState("");
  const exams = useResource<Exam[]>("/monitoring/exams");
  const selected = exams.data?.find(exam => exam.id === examId) ?? exams.data?.[0];
  const path = selected ? "/monitoring/exams/" + selected.id : null;
  const participants = useResource<Person[]>(path);
  const activity = useResource<Activity[]>(path ? path + "/activity" : null);
  const items = participants.data ?? [];
  const log = activity.data ?? [];
  const refresh = () => { participants.refresh(); activity.refresh(); };

  return <div className="staff-page">
    <PageHeading title="Pemantauan ujian" description="Periksa status peserta dan aktivitas yang tercatat. Muat ulang untuk melihat data terbaru." />
    {exams.loading && <LoadingState label="Memuat daftar ujian…" />}
    {exams.error && <Feedback>{exams.error} <button className="text-button" onClick={exams.refresh}>Coba lagi</button></Feedback>}
    {!exams.loading && !exams.error && !selected && <EmptyState title="Belum ada ujian yang dapat dipantau" description="Ujian terjadwal, berlangsung, atau berakhir akan muncul di sini." />}
    {selected && <>
      <div className="monitor-controls">
        <label>Ujian<select value={selected.id} onChange={e => setExamId(e.target.value)}>{exams.data?.map(exam => <option key={exam.id} value={exam.id}>{exam.title} · {exam.subject_name} · {examLabels[exam.status] ?? exam.status}</option>)}</select></label>
        <button className="secondary" disabled={participants.loading || activity.loading} onClick={refresh}><RefreshCw size={16} aria-hidden="true" /> Muat ulang</button>
      </div>
      <section className="manage-panel monitor-panel">
        <div className="manage-title"><div><h2>Peserta{participants.data && " (" + items.length + ")"}</h2><p>Waktu ditampilkan dalam WIB.</p></div></div>
        {participants.loading ? <LoadingState label="Memuat peserta…" /> : participants.error ? <Feedback>{participants.error} <button className="text-button" onClick={participants.refresh}>Coba lagi</button></Feedback> :
          items.length === 0 ? <EmptyState title="Belum ada percobaan ujian" description="Peserta akan terlihat setelah membuka ujian." /> :
          <div className="table-scroll" role="region" aria-label="Status peserta" tabIndex={0}><table className="data-table">
            <thead><tr><th scope="col">Siswa</th><th scope="col">Status</th><th scope="col">Mulai</th><th scope="col">Batas waktu</th><th scope="col">Aktivitas terbaru</th></tr></thead>
            <tbody>{items.map(person => <tr key={person.attempt_id}><td>{person.student_name}<small className="table-sub">{person.username}</small></td>
              <td><span className={"monitor-status " + person.status}>{attemptLabels[person.status] ?? person.status}</span></td>
              <td>{format(person.started_at)}</td><td>{format(person.deadline_at)}</td>
              <td>{person.last_activity ? events[person.last_activity] ?? person.last_activity : "Belum ada"}{person.last_activity_at && <small className="table-sub">{format(person.last_activity_at)}</small>}</td>
            </tr>)}</tbody>
          </table></div>}
      </section>
      <section className="manage-panel monitor-panel">
        <div className="manage-title"><div><h2>Aktivitas peserta</h2><p>Perubahan fokus atau koneksi perlu ditinjau oleh pengawas.</p></div></div>
        {activity.loading ? <LoadingState label="Memuat aktivitas…" /> : activity.error ? <Feedback>{activity.error} <button className="text-button" onClick={activity.refresh}>Coba lagi</button></Feedback> :
          log.length === 0 ? <EmptyState title="Belum ada aktivitas tercatat" /> :
          <div className="activity-list">{log.slice(0, 50).map(event => <article key={event.id}><span className="event-dot" aria-hidden="true" /><div>
            <strong>{events[event.event_type] ?? event.event_type}</strong><p>{event.student_name} · {format(event.occurred_at)} WIB</p>
          </div></article>)}</div>}
      </section>
    </>}
  </div>;
}
