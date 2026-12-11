import Link from "next/link";
import { ArrowRight, CalendarDays, ClipboardList, ShieldCheck } from "lucide-react";
import { Brand } from "./ui";

const features = [
  { icon: CalendarDays, title: "Jadwal ujian", text: "Siswa dapat memeriksa jadwal dan melanjutkan ujian yang sedang dikerjakan." },
  { icon: ClipboardList, title: "Persiapan soal", text: "Guru dapat menyiapkan soal dan jadwal sesuai mata pelajaran." },
  { icon: ShieldCheck, title: "Pemantauan", text: "Pengawas dapat memeriksa status peserta saat ujian berlangsung." },
];

export default function Home() {
  return <main className="shell">
    <header className="topbar"><Brand /><span className="secure">Portal sekolah</span></header>
    <section className="hero">
      <div>
        <h1>Portal ujian <span>sekolah</span></h1>
        <p className="lead">Siapkan, kerjakan, dan pantau ujian sekolah di Ruang Ujian.</p>
        <Link className="primary" href="/login">Masuk <ArrowRight size={18} aria-hidden="true" /></Link>
        <p className="help">Gunakan akun yang diberikan oleh sekolah.</p>
      </div>
      <aside className="home-note"><span className="feature-icon"><ClipboardList size={21} aria-hidden="true" /></span>
        <h2>Sebelum mulai ujian</h2><p>Periksa jadwal, pastikan koneksi stabil, dan ikuti arahan pengawas.</p>
      </aside>
    </section>
    <section className="features" aria-label="Fitur Ruang Ujian">{features.map(({ icon: Icon, title, text }) => <article className="feature" key={title}>
      <span className="feature-icon"><Icon size={19} aria-hidden="true" /></span><div><h2>{title}</h2><p>{text}</p></div>
    </article>)}</section>
    <footer className="site-footer">© {new Date().getFullYear()} Ruang Ujian</footer>
  </main>;
}
