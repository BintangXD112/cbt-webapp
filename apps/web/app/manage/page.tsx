"use client";

import { FormEvent, useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { BookOpenCheck, GraduationCap, Plus, RefreshCw, Users } from "lucide-react";

const api = process.env.NEXT_PUBLIC_API_URL ?? "http://localhost:8080/api/v1";
type Row = Record<string, string | number | boolean | string[]>;
type Section = "users" | "classes" | "subjects";
const labels: Record<Section, string> = { users: "Pengguna", classes: "Kelas", subjects: "Mata pelajaran" };

export default function ManagePage() {
  const router = useRouter();
  const [section, setSection] = useState<Section>("users");
  const [rows, setRows] = useState<Row[]>([]);
  const [csrf, setCsrf] = useState("");
  const [roles, setRoles] = useState<string[]>([]);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  useEffect(() => {
    fetch(`${api}/auth/me`, { credentials: "include" }).then(async r => {
      if (!r.ok) throw new Error();
      const d = await r.json(); setCsrf(d.data.csrf_token); setRoles(d.data.user.roles); if (d.data.user.roles.includes("teacher") && !d.data.user.roles.some((x:string)=>["admin","super_admin"].includes(x))) setSection("subjects"); sessionStorage.setItem("cbt-csrf", d.data.csrf_token);
      if (!d.data.user.roles.some((x: string) => ["admin", "super_admin", "teacher"].includes(x))) throw new Error();
    }).catch(() => router.replace("/login"));
  }, [router]);
  async function load(s = section) {
    setBusy(true); setError("");
    try { const r = await fetch(`${api}/${s}`, { credentials: "include" }); const d = await r.json(); if (!r.ok) throw new Error(d.error?.message ?? "Data tidak dapat dimuat."); setRows(d.data); }
    catch (e) { setError(e instanceof Error ? e.message : "Terjadi kesalahan."); }
    finally { setBusy(false); }
  }
  useEffect(() => { void load(section); }, [section]);
  async function create(event: FormEvent<HTMLFormElement>) {
    event.preventDefault(); const target = event.currentTarget; const form = new FormData(target); const payload: Record<string, unknown> = {};
    form.forEach((v, k) => { payload[k] = v; });
    if (section === "users") payload.email = payload.email ?? "";
    setBusy(true); setError(""); setNotice("");
    try { const r = await fetch(`${api}/${section}`, { method: "POST", credentials: "include", headers: { "Content-Type": "application/json", "X-CSRF-Token": csrf }, body: JSON.stringify(payload) }); const d = await r.json(); if (!r.ok) throw new Error(d.error?.message ?? "Data tidak dapat disimpan."); target.reset(); setNotice(`${labels[section]} berhasil ditambahkan.`); await load(); }
    catch (e) { setError(e instanceof Error ? e.message : "Terjadi kesalahan."); setBusy(false); }
  }
  const columns: Record<Section, string[]> = { users: ["full_name", "username", "email", "roles", "is_active"], classes: ["name", "grade_level", "student_count"], subjects: ["name"] };
  return <main className="dashboard-shell manage-shell"><header className="topbar"><a className="brand" href="/dashboard"><span className="brand-mark"><BookOpenCheck size={21}/></span><span>ruang<span className="brand-accent">ujian</span></span></a><a className="secondary" href="/dashboard">Kembali ke dashboard</a></header>
    <section className="welcome"><p className="eyebrow">ADMINISTRASI SEKOLAH</p><h1>Pengelolaan data</h1><p>Kelola akun, kelas, dan mata pelajaran sekolah.</p></section>
    <nav className="manage-tabs" aria-label="Jenis data">{([...(roles.some(x=>["admin","super_admin"].includes(x))?["users","classes"] as Section[]:[]),"subjects"] as Section[]).map(s => <button key={s} className={section === s ? "active" : ""} onClick={() => setSection(s)}>{s === "users" ? <Users size={16}/> : s === "classes" ? <GraduationCap size={16}/> : <BookOpenCheck size={16}/>} {labels[s]}</button>)}</nav>
    <section className="manage-grid"><div className="manage-panel"><div className="manage-title"><div><h2>{labels[section]}</h2><p>Data tersimpan di server sekolah.</p></div><button className="secondary" disabled={busy} onClick={() => void load()}><RefreshCw size={15}/> Muat ulang</button></div>
      {error && <p className="form-error" role="alert">{error}</p>}{busy && rows.length === 0 ? <p className="muted">Memuat data…</p> : rows.length === 0 ? <div className="manage-empty"><Users size={22}/><p>Belum ada data untuk ditampilkan.</p></div> : <div className="table-scroll"><table className="data-table"><thead><tr>{columns[section].map(c => <th key={c}>{columnLabel(c)}</th>)}</tr></thead><tbody>{rows.map((row, i) => <tr key={String(row.id ?? i)}>{columns[section].map(c => <td key={c}>{Array.isArray(row[c]) ? (row[c] as string[]).join(", ") : typeof row[c] === "boolean" ? (row[c] ? "Aktif" : "Nonaktif") : String(row[c] ?? "—")}</td>)}</tr>)}</tbody></table></div>}</div>
      <div className="manage-panel"><h2><Plus size={18}/> Tambah {labels[section].toLowerCase()}</h2><p className="muted">Isi informasi berikut. Kata sandi awal minimal 12 karakter.</p><form className="manage-form" onSubmit={create}>
        {section === "users" ? <><Field name="username" label="Username" required/><Field name="full_name" label="Nama lengkap" required/><Field name="email" label="Email" type="email"/><Field name="password" label="Kata sandi awal" type="password" required minLength={12}/><label>Peran<select name="role" required><option value="student">Siswa</option><option value="teacher">Guru</option><option value="admin">Admin</option></select></label></> : section === "classes" ? <><Field name="name" label="Nama kelas" required/><Field name="grade_level" label="Tingkat" required placeholder="Contoh: X"/></> : <Field name="name" label="Nama mata pelajaran" required/>}
        {notice && <p className="form-success" role="status">{notice}</p>}<button className="primary login-submit" disabled={busy}><Plus size={16}/> Simpan {labels[section].toLowerCase()}</button></form>
      </div></section>
    </main>;
}
function Field(p: {name:string;label:string;type?:string;required?:boolean;minLength?:number;placeholder?:string}) { return <label>{p.label}<input name={p.name} type={p.type ?? "text"} required={p.required} minLength={p.minLength} placeholder={p.placeholder}/></label>; }
function columnLabel(s:string) { return ({full_name:"Nama",username:"Username",email:"Email",roles:"Peran",is_active:"Status",name:"Nama",grade_level:"Tingkat",student_count:"Jumlah siswa",code:"Kode",description:"Deskripsi"} as Record<string,string>)[s] ?? s; }
