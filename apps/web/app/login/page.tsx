"use client";

import { useState, type FormEvent } from "react";
import { useRouter } from "next/navigation";
import { Eye, EyeOff, LoaderCircle } from "lucide-react";
import { api, Brand, Feedback, useOnline } from "../ui";

export default function LoginPage() {
  const router = useRouter();
  const online = useOnline();
  const [passwordVisible, setPasswordVisible] = useState(false);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = new FormData(event.currentTarget);
    setError("");
    setBusy(true);
    try {
      const response = await fetch(api + "/auth/login", {
        method: "POST", credentials: "include", headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ username: String(form.get("username")).trim(), password: form.get("password") }),
      });
      const payload = await response.json().catch(() => null);
      if (!response.ok) throw new Error(payload?.error?.message ?? "Belum bisa masuk. Coba lagi.");
      sessionStorage.setItem("cbt-csrf", payload.data.csrf_token);
      router.replace(payload.data.user.roles.includes("student") ? "/exams" : "/dashboard");
    } catch (cause) {
      setError(cause instanceof Error && !(cause instanceof TypeError) ? cause.message : "Koneksi ke server gagal. Coba lagi.");
      setBusy(false);
    }
  }

  return <main className="login-shell">
    <Brand />
    <section className="login-card">
      <div className="login-heading"><h1>Masuk ke Ruang Ujian</h1><p>Gunakan akun yang diberikan oleh sekolah.</p></div>
      {!online && <Feedback kind="offline">Anda sedang luring. Sambungkan ke internet untuk masuk.</Feedback>}
      <form onSubmit={submit} aria-busy={busy}>
        <label htmlFor="username">Nama pengguna<input id="username" name="username" autoComplete="username" autoCapitalize="none" spellCheck={false} required maxLength={120} /></label>
        <div>
          <label htmlFor="password">Kata sandi</label>
          <div className="password-field">
            <input id="password" name="password" type={passwordVisible ? "text" : "password"} autoComplete="current-password" required maxLength={1024} />
            <button className="secondary" type="button" aria-controls="password" aria-label={passwordVisible ? "Sembunyikan kata sandi" : "Tampilkan kata sandi"} onClick={() => setPasswordVisible(value => !value)}>
              {passwordVisible ? <EyeOff size={18} aria-hidden="true" /> : <Eye size={18} aria-hidden="true" />}
            </button>
          </div>
        </div>
        {error && <Feedback>{error}</Feedback>}
        <button className="primary login-submit" disabled={busy || !online}>{busy && <LoaderCircle className="spin" size={17} aria-hidden="true" />}{busy ? "Sedang masuk…" : "Masuk"}</button>
      </form>
    </section>
    <p className="login-foot">Lupa kata sandi? Hubungi admin sekolah.</p>
  </main>;
}
