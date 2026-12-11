"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { ArrowRight, BookPlus, CalendarPlus, ClipboardCheck, Radio, UserPlus } from "lucide-react";
import { usePortalUser } from "../portal";
import { api, EmptyState, Feedback, LoadingState, PageHeading } from "../ui";

type Exam = { id: string; title: string; subject_name: string; status: string };
type Pending = { attempt_id: string; exam_title: string; student_name: string; essays_pending: number };

export default function DashboardPage() {
  const user = usePortalUser();
  const canGrade = user?.roles.some(role => ["teacher", "admin", "super_admin"].includes(role)) ?? false;
  const [exams, setExams] = useState<Exam[] | null>(null);
  const [pending, setPending] = useState<Pending[] | null>(null);
  const [failed, setFailed] = useState(false);
  const [retry, setRetry] = useState(0);

  useEffect(() => {
    const controller = new AbortController();
    async function load<T>(path: string, setData: (data: T[]) => void) {
      try {
        const res = await fetch(api + path, { credentials: "include", signal: controller.signal });
        if (!res.ok) throw new Error();
        const { data } = await res.json();
        if (!controller.signal.aborted) setData(data ?? []);
      } catch {
        if (!controller.signal.aborted) setFailed(true);
      }
    }
    void load("/monitoring/exams", setExams);
    if (canGrade) void load("/grading/pending", setPending);
    return () => controller.abort();
  }, [canGrade, retry]);

  const activeExams = exams?.filter(exam => exam.status === "active");
  const canManageUsers = user?.roles.some(role => role === "admin" || role === "super_admin");
  const actions = [
    { href: "/exams-admin#buat-draf", label: "Buat draf ujian", icon: CalendarPlus },
    { href: "/questions#tambah-soal", label: "Tambah soal", icon: BookPlus },
    ...(canManageUsers ? [{ href: "/manage#tambah-data", label: "Tambah pengguna", icon: UserPlus }] : []),
  ];
  return <div className="staff-page">
    <PageHeading title={"Selamat datang, " + (user?.full_name ?? "")} description="Pantau ujian dan lanjutkan pekerjaan sekolah Anda.">
      <span className="dashboard-date">{new Intl.DateTimeFormat("id-ID", { dateStyle: "full", timeZone: "Asia/Jakarta" }).format(new Date())}</span>
    </PageHeading>
    {failed && <Feedback>Sebagian ringkasan belum dapat dimuat. <button className="text-button" onClick={() => { setFailed(false); setRetry(value => value + 1); }}>Coba lagi</button></Feedback>}
    <div className="overview-grid">
      <section className="manage-panel">
        <div className="manage-title"><h2><Radio size={20} aria-hidden="true" /> Ujian berlangsung</h2>{activeExams && <strong className="summary-count">{activeExams.length}</strong>}</div>
        {activeExams ? activeExams.length ? <ul className="summary-list">{activeExams.slice(0, 4).map(exam => <li key={exam.id}><strong>{exam.title}</strong><small>{exam.subject_name}</small></li>)}</ul> : <EmptyState title="Tidak ada ujian berlangsung" /> : !failed && <LoadingState label="Memuat status ujian…" />}
        <Link href="/monitoring" className="summary-link">Buka pemantauan <ArrowRight size={16} aria-hidden="true" /></Link>
      </section>
      {canGrade && <section className="manage-panel">
        <div className="manage-title"><h2><ClipboardCheck size={20} aria-hidden="true" /> Penilaian tertunda</h2>{pending && <strong className="summary-count">{pending.length}</strong>}</div>
        {pending ? pending.length ? <ul className="summary-list">{pending.slice(0, 4).map(item => <li key={item.attempt_id}><strong>{item.student_name}</strong><small>{item.exam_title} · {item.essays_pending} esai</small></li>)}</ul> : <EmptyState title="Tidak ada jawaban menunggu penilaian" /> : !failed && <LoadingState label="Memuat antrean penilaian…" />}
        <Link href="/grading" className="summary-link">Buka penilaian <ArrowRight size={16} aria-hidden="true" /></Link>
      </section>}
    </div>
    {canGrade && <section className="quick-actions"><h2>Akses cepat</h2><div className="action-grid">
      {actions.map(({ href, label, icon: Icon }) => <Link href={href} key={href}><Icon size={19} aria-hidden="true" /><span>{label}</span><ArrowRight size={16} aria-hidden="true" /></Link>)}
    </div></section>}
  </div>;
}
