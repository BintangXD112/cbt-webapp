"use client";

import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { BookOpenCheck, ClipboardList, LogOut, Settings, Users } from "lucide-react";

const api = process.env.NEXT_PUBLIC_API_URL ?? "http://localhost:8080/api/v1";
type User = { full_name: string; username: string; roles: string[] };

export default function DashboardPage() {
  const router = useRouter();
  const [user, setUser] = useState<User | null>(null);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    fetch(`${api}/auth/me`, { credentials: "include" })
      .then(async response => {
        if (!response.ok) throw new Error();
        const result = await response.json();
        sessionStorage.setItem("cbt-csrf", result.data.csrf_token);
        if (result.data.user.roles.includes("student")) {
          router.replace("/exams");
          return;
        }
        setUser(result.data.user);
      })
      .catch(() => router.replace("/login"))
      .finally(() => setLoading(false));
  }, [router]);

  async function logout() {
    await fetch(`${api}/auth/logout`, {
      method: "POST", credentials: "include",
      headers: { "X-CSRF-Token": sessionStorage.getItem("cbt-csrf") ?? "" },
    });
    sessionStorage.removeItem("cbt-csrf");
    router.replace("/login");
  }

  if (loading) return <main className="dashboard-shell"><p>Memuat akun…</p></main>;
  const canManage = user?.roles.some(role => ["super_admin", "admin", "teacher"].includes(role));
  const canMonitor = user?.roles.some(role => ["super_admin", "admin", "teacher", "supervisor"].includes(role));
  return <main className="dashboard-shell">
    <header className="topbar"><a className="brand" href="/"><span className="brand-mark"><BookOpenCheck size={21}/></span><span>ruang<span className="brand-accent">ujian</span></span></a><button className="logout" onClick={logout}><LogOut size={16}/> Keluar</button></header>
    <section className="welcome"><p className="eyebrow">PORTAL SEKOLAH</p><h1>Halo, {user?.full_name}</h1><p>Anda masuk sebagai {user?.roles.join(", ")}.</p></section>
    <section className="dashboard-links">
      {canManage && <>
        <DashboardLink href="/manage" icon={<Users size={19}/>} title="Data sekolah" detail="Kelola pengguna, kelas, dan mata pelajaran"/>
        <DashboardLink href="/questions" icon={<BookOpenCheck size={19}/>} title="Bank soal" detail="Buat bank soal serta soal pilihan ganda dan esai"/>
        <DashboardLink href="/exams-admin" icon={<BookOpenCheck size={19}/>} title="Pengelolaan ujian" detail="Buat jadwal, tetapkan peserta, dan terbitkan ujian"/>
        <DashboardLink href="/grading" icon={<ClipboardList size={19}/>} title="Penilaian esai" detail="Tinjau dan tetapkan nilai jawaban esai"/>
        <DashboardLink href="/results-admin" icon={<ClipboardList size={19}/>} title="Rekap dan publikasi hasil" detail="Periksa nilai dan umumkan hasil ujian"/>
      </>}
      {canMonitor && <DashboardLink href="/monitoring" icon={<ClipboardList size={19}/>} title="Pemantauan ujian" detail="Lihat status peserta dan aktivitas ujian"/>}
      {user?.roles.includes("super_admin") && <DashboardLink href="/settings-admin" icon={<Settings size={19}/>} title="Pengaturan sekolah" detail="Profil sekolah dan kebijakan pemantauan"/>}
      {user?.roles.includes("student") && <>
        <DashboardLink href="/exams" icon={<BookOpenCheck size={19}/>} title="Ujian saya" detail="Lihat ujian yang tersedia untuk Anda"/>
        <DashboardLink href="/results" icon={<ClipboardList size={19}/>} title="Hasil ujian" detail="Lihat hasil yang sudah diumumkan"/>
      </>}
    </section>
  </main>;
}

function DashboardLink({ href, icon, title, detail }: { href: string; icon: React.ReactNode; title: string; detail: string }) {
  return <a href={href}><span className="feature-icon">{icon}</span><span><strong>{title}</strong><small>{detail}</small></span><ClipboardList size={17}/></a>;
}
