"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { api, attemptLabels, EmptyState, Feedback, jakarta, LoadingState, PageHeading } from "../ui";

type Result = {
  attempt_id: string; exam_title: string; subject_name: string; status: string;
  score: number; max_score: number; percent: number; is_final: boolean; submitted_at: string | null;
};
const number = new Intl.NumberFormat("id-ID", { maximumFractionDigits: 1 });

export default function ResultsPage() {
  const router = useRouter();
  const [items, setItems] = useState<Result[] | null>(null);
  const [error, setError] = useState("");
  const [retry, setRetry] = useState(0);
  useEffect(() => {
    const controller = new AbortController();
    fetch(api + "/student/results", { credentials: "include", signal: controller.signal }).then(async res => {
      if (res.status === 401) return router.replace("/login");
      const payload = await res.json();
      if (!res.ok) throw new Error(payload.error?.message ?? "Hasil ujian tidak dapat dimuat.");
      if (!controller.signal.aborted) setItems(payload.data ?? []);
    }).catch(cause => {
      if (!controller.signal.aborted) setError(cause instanceof TypeError ? "Periksa koneksi untuk melihat hasil ujian." : cause.message);
    });
    return () => controller.abort();
  }, [retry, router]);

  return <div className="student-page">
    <PageHeading title="Hasil ujian" description="Lihat nilai yang sudah tersedia dari sekolah." />
    {error && <Feedback>{error} <button className="text-button" onClick={() => { setRetry(value => value + 1); setError(""); }}>Coba lagi</button></Feedback>}
    {!items && !error && <LoadingState label="Memuat hasil ujian…" />}
    {items?.length === 0 && <EmptyState title="Belum ada hasil ujian" description="Nilai akan muncul sesuai pengaturan publikasi ujian sekolah.">
      <Link className="secondary" href="/exams">Lihat ujian saya</Link>
    </EmptyState>}
    {items && items.length > 0 && <div className="student-exam-list">{items.map(item => <article className="result-card" key={item.attempt_id}>
      <div><span className="exam-subject">{item.subject_name}</span><h2>{item.exam_title}</h2>
        <p>{attemptLabels[item.status] ?? item.status}{item.submitted_at && <> · {jakarta(item.submitted_at)} WIB</>}</p>
      </div>
      <div className="result-score">{item.is_final ? <><strong>{number.format(item.percent)}%</strong><span>{number.format(item.score)} dari {number.format(item.max_score)} poin</span></> : <span className="badge badge-upcoming">Menunggu penilaian</span>}</div>
    </article>)}</div>}
  </div>;
}
