"use client";

import { useEffect, useState, type FormEvent } from "react";
import { BookOpenCheck, GraduationCap, Plus, RefreshCw, Users } from "lucide-react";
import { usePortalUser } from "../portal";
import { access, EmptyState, Feedback, LoadingState, PageHeading, roleLabels } from "../ui";

type Section = "users" | "classes" | "subjects";
type Row = { id: string } & Record<string, string | number | boolean | string[]>;
const pageSize = 25;
const sections = {
  users: { title: "Pengguna", icon: Users, columns: { full_name: "Nama", username: "Nama pengguna", email: "Surel", roles: "Peran", is_active: "Status" } },
  classes: { title: "Kelas", icon: GraduationCap, columns: { name: "Nama kelas", grade_level: "Tingkat", student_count: "Jumlah siswa" } },
  subjects: { title: "Mata pelajaran", icon: BookOpenCheck, columns: { name: "Nama mata pelajaran" } },
};

export default function ManagePage() {
  const user = usePortalUser();
  const isSuper = user?.roles.includes("super_admin");
  const isAdmin = isSuper || user?.roles.includes("admin");
  const tabs: Section[] = isAdmin ? ["users", "classes", "subjects"] : ["subjects"];
  const [section, setSection] = useState<Section>(tabs[0]);
  const [rows, setRows] = useState<Row[] | null>(null);
  const [input, setInput] = useState("");
  const [query, setQuery] = useState("");
  const [page, setPage] = useState(0);
  const [reload, setReload] = useState(0);
  const [busy, setBusy] = useState(false);
  const [loadError, setLoadError] = useState("");
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const { title, columns } = sections[section];

  useEffect(() => {
    const controller = new AbortController();
    const params = new URLSearchParams({ limit: String(pageSize + 1), offset: String(page * pageSize) });
    if (query && section === "users") params.set("q", query);
    access<Row[]>("/" + section + "/" + (section === "users" ? "?" + params : ""), { signal: controller.signal })
      .then(items => { if (!controller.signal.aborted) setRows(items ?? []); })
      .catch(cause => { if (!controller.signal.aborted) setLoadError(cause.message); });
    return () => controller.abort();
  }, [section, query, page, reload]);

  function refresh() {
    setRows(null);
    setLoadError("");
    setReload(value => value + 1);
  }

  async function create(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = event.currentTarget;
    const fields = Object.fromEntries(new FormData(form));
    setBusy(true);
    setNotice("");
    setError("");
    try {
      await access("/" + section + "/", { method: "POST", json: fields });
      form.reset();
      setNotice(title + " berhasil ditambahkan.");
      refresh();
    } catch (cause) { setError(cause instanceof Error ? cause.message : "Data tidak dapat disimpan."); }
    finally { setBusy(false); }
  }

  return <div className="staff-page">
    <PageHeading title="Data sekolah" description={isAdmin ? "Lihat dan tambahkan akun, kelas, dan mata pelajaran." : "Lihat dan tambahkan mata pelajaran sekolah."} />
    {tabs.length > 1 && <nav className="manage-tabs" aria-label="Jenis data">{tabs.map(item => {
      const Icon = sections[item].icon;
      return <button key={item} className={item === section ? "active" : ""} aria-pressed={item === section} disabled={busy}
        onClick={() => { if (item !== section) { setSection(item); setPage(0); setQuery(""); setInput(""); setError(""); setNotice(""); refresh(); } }}>
        <Icon size={17} aria-hidden="true" /> {sections[item].title}
      </button>;
    })}</nav>}
    {notice && <Feedback kind="success">{notice}</Feedback>}
    <div className="manage-grid">
      <section className="manage-panel">
        <div className="manage-title"><h2>{title}</h2><button className="secondary" onClick={refresh}><RefreshCw size={15} aria-hidden="true" /> Muat ulang</button></div>
        {section === "users" && <form className="list-filter" onSubmit={event => { event.preventDefault(); setPage(0); setQuery(input.trim()); refresh(); }}>
          <label>Cari pengguna<input type="search" value={input} onChange={e => setInput(e.target.value)} placeholder="Nama atau nama pengguna" /></label>
          <button className="secondary" type="submit">Cari</button>
        </form>}
        {loadError && <Feedback>{loadError} <button className="text-button" onClick={refresh}>Coba lagi</button></Feedback>}
        {!rows && !loadError && <LoadingState />}
        {rows?.length === 0 && <EmptyState title={query ? "Pencarian tidak menemukan hasil" : "Belum ada data pada halaman ini"} />}
        {rows && rows.length > 0 && <div className="table-scroll" role="region" aria-label={"Daftar " + title.toLowerCase()} tabIndex={0}>
          <table className={"data-table table-" + section}>
            <thead><tr>{Object.entries(columns).map(([key, value]) => <th scope="col" key={key}>{value}</th>)}{section !== "subjects" && <th scope="col">ID</th>}</tr></thead>
            <tbody>{(section === "users" ? rows.slice(0, pageSize) : rows).map(row => <tr key={row.id}>
              {Object.keys(columns).map(key => <td key={key}>{cell(row[key])}</td>)}
              {section !== "subjects" && <td><button className="text-button" onClick={() => void navigator.clipboard.writeText(row.id).then(() => setNotice("ID disalin."), () => setError("ID tidak dapat disalin."))}>Salin ID</button></td>}
            </tr>)}</tbody>
          </table>
        </div>}
        {section === "users" && rows && (page > 0 || rows.length > pageSize) && <nav className="list-pagination" aria-label="Halaman data">
          <button className="secondary" disabled={page === 0} onClick={() => { setPage(value => value - 1); refresh(); }}>Sebelumnya</button>
          <span>Halaman {page + 1}</span>
          <button className="secondary" disabled={rows.length <= pageSize} onClick={() => { setPage(value => value + 1); refresh(); }}>Berikutnya</button>
        </nav>}
      </section>
      <section className="manage-panel" id="tambah-data">
        <h2><Plus size={18} aria-hidden="true" /> Tambah {title.toLowerCase()}</h2>
        {error && <Feedback>{error}</Feedback>}
        <form className="manage-form" onSubmit={create} key={section}>
          {section === "users" ? <>
            <label>Nama pengguna<input name="username" required minLength={3} maxLength={80} pattern="[A-Za-z0-9._\\-]+" title="Gunakan huruf, angka, titik, garis bawah, atau tanda hubung" autoComplete="off" /></label>
            <label>Nama lengkap<input name="full_name" required maxLength={160} /></label>
            <label>Surel (opsional)<input name="email" type="email" /></label>
            <label>Kata sandi awal<input name="password" type="password" autoComplete="new-password" minLength={12} maxLength={1024} required aria-describedby="password-help" /></label>
            <p id="password-help" className="muted">Gunakan minimal 12 karakter.</p>
            <label>Peran<select name="role">{["student", "teacher", "supervisor", "admin", ...(isSuper ? ["super_admin"] : [])].map(role => <option key={role} value={role}>{roleLabels[role]}</option>)}</select></label>
          </> : <>
            <label>{section === "classes" ? "Nama kelas" : "Nama mata pelajaran"}<input name="name" required maxLength={120} /></label>
            {section === "classes" && <label>Tingkat<input name="grade_level" required maxLength={40} placeholder="Contoh: X" /></label>}
          </>}
          <button className="primary login-submit" disabled={busy}>{busy ? "Menyimpan…" : "Simpan"}</button>
        </form>
      </section>
    </div>
  </div>;
}

function cell(value: Row[string] | undefined) {
  if (Array.isArray(value)) return value.map(role => roleLabels[role] ?? role).join(", ");
  if (typeof value === "boolean") return <span className={"badge " + (value ? "badge-available" : "")}>{value ? "Aktif" : "Nonaktif"}</span>;
  return value ?? "—";
}
