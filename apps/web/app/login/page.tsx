"use client";

import { FormEvent, useState } from "react";
import { useRouter } from "next/navigation";
import { BookOpenCheck, LoaderCircle, ShieldCheck } from "lucide-react";

const api = process.env.NEXT_PUBLIC_API_URL ?? "http://localhost:8080/api/v1";

export default function LoginPage() {
  const router = useRouter();
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault(); setError(""); setBusy(true);
    try {
      const response = await fetch(`${api}/auth/login`, { method: "POST", credentials: "include", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ username, password }) });
      const payload = await response.json();
      if (!response.ok) throw new Error(payload?.error?.message ?? "Tidak dapat masuk. Periksa kembali data Anda.");
      sessionStorage.setItem("cbt-csrf", payload.data.csrf_token);
      router.replace(payload.data.user.roles.includes("student") ? "/exams" : "/dashboard");
    } catch (cause) { setError(cause instanceof Error ? cause.message : "Koneksi ke server gagal."); }
    finally { setBusy(false); }
  }

  return <main className="login-shell"><a className="brand" href="/"><span className="brand-mark"><BookOpenCheck size={21}/></span><span>ruang<span className="brand-accent">ujian</span></span></a><section className="login-card"><div className="login-heading"><span className="feature-icon"><ShieldCheck size={20}/></span><p className="eyebrow">PORTAL SEKOLAH</p><h1>Selamat datang</h1><p>Masuk menggunakan akun yang diberikan sekolah Anda.</p></div><form onSubmit={submit}><label htmlFor="username">Nama pengguna</label><input id="username" autoComplete="username" value={username} onChange={e=>setUsername(e.target.value)} required maxLength={120}/><label htmlFor="password">Kata sandi</label><input id="password" type="password" autoComplete="current-password" value={password} onChange={e=>setPassword(e.target.value)} required maxLength={1024}/>{error&&<p role="alert" className="form-error">{error}</p>}<button className="primary login-submit" disabled={busy}>{busy&&<LoaderCircle className="spin" size={16}/>}Masuk ke akun</button></form></section><p className="login-foot">Akses dilindungi dengan sesi aman. Hubungi administrator sekolah jika Anda mengalami kendala.</p></main>;
}
