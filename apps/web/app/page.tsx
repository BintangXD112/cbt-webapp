import { BookOpenCheck, CalendarDays, ClipboardList, GraduationCap, ShieldCheck } from "lucide-react";

const items = [
  { icon: CalendarDays, title: "Jadwal ujian", text: "Pantau jadwal dan persiapan ujian sekolah." },
  { icon: ClipboardList, title: "Bank soal", text: "Kelola soal secara terstruktur per mata pelajaran." },
  { icon: ShieldCheck, title: "Pelaksanaan tertib", text: "Jawaban tersimpan dan waktu ujian dikelola server." },
];

export default function Home() {
  return <main className="shell">
    <header className="topbar"><a className="brand" href="#"><span className="brand-mark"><BookOpenCheck size={21}/></span><span>ruang<span className="brand-accent">ujian</span></span></a><span className="secure"><ShieldCheck size={15}/> Portal sekolah</span></header>
    <section className="hero"><div className="hero-copy"><p className="eyebrow">PLATFORM UJIAN SEKOLAH</p><h1>Belajar terarah.<br/><span>Ujian lebih tenang.</span></h1><p className="lead">Satu ruang untuk persiapan, pelaksanaan, dan evaluasi ujian yang tertib dan mudah diakses.</p><a className="primary" href="/login">Masuk ke akun <span aria-hidden>→</span></a><p className="help">Siswa, guru, atau administrator? Gunakan akun sekolah Anda.</p></div><div className="hero-art" aria-hidden><div className="art-orbit orbit-one"/><div className="art-orbit orbit-two"/><div className="art-card"><div className="art-icon"><GraduationCap size={31}/></div><div className="art-lines"><i/><i/><i/></div><div className="art-check">✓</div></div><div className="art-dot dot-one"/><div className="art-dot dot-two"/></div></section>
    <section className="features" aria-label="Fitur platform">{items.map(({icon: Icon,title,text})=><article className="feature" key={title}><span className="feature-icon"><Icon size={19}/></span><div><h2>{title}</h2><p>{text}</p></div></article>)}</section>
    <footer><span>© {new Date().getFullYear()} Ruang Ujian</span><span>Dirancang untuk kegiatan belajar yang lebih baik.</span></footer>
  </main>;
}
