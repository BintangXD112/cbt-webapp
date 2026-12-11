"use client";

import { createContext, useContext, useEffect, useState, type ReactNode } from "react";
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { BookCopy, CalendarDays, ClipboardCheck, ClipboardList, LayoutDashboard, LogOut, Menu, Radio, Settings, Users } from "lucide-react";
import { api, Brand, Feedback, LoadingState, roleLabels, useOnline } from "./ui";

const teaching = ["teacher", "admin", "super_admin"];
export const sections = [
  { href: "/dashboard", label: "Ringkasan", icon: LayoutDashboard, roles: [...teaching, "supervisor"] },
  { href: "/manage", label: "Data sekolah", icon: Users, roles: teaching },
  { href: "/questions", label: "Bank soal", icon: BookCopy, roles: teaching },
  { href: "/exams-admin", label: "Pengelolaan ujian", icon: CalendarDays, roles: teaching },
  { href: "/monitoring", label: "Pemantauan", icon: Radio, roles: [...teaching, "supervisor"] },
  { href: "/grading", label: "Penilaian esai", icon: ClipboardCheck, roles: teaching },
  { href: "/results-admin", label: "Hasil ujian", icon: ClipboardList, roles: teaching },
  { href: "/settings-admin", label: "Pengaturan", icon: Settings, roles: ["super_admin"] },
];
const studentSections = [
  { href: "/exams", label: "Ujian saya", icon: CalendarDays, roles: ["student"] },
  { href: "/results", label: "Hasil ujian", icon: ClipboardList, roles: ["student"] },
];
type User = { full_name: string; username: string; roles: string[] };
const UserContext = createContext<User | null>(null);
export const usePortalUser = () => useContext(UserContext);

function NavLinks({ items, pathname }: { items: typeof sections; pathname: string }) {
  return items.map(({ href, label, icon: Icon }) => <Link key={href} href={href} aria-current={pathname === href ? "page" : undefined}>
    <Icon size={18} aria-hidden="true" /><span>{label}</span>
  </Link>);
}

function SignedInPortal({ children, student }: { children: ReactNode; student: boolean }) {
  const pathname = usePathname();
  const router = useRouter();
  const [user, setUser] = useState<User | null>(null);
  const [failure, setFailure] = useState("");
  const [retry, setRetry] = useState(0);
  const [signingOut, setSigningOut] = useState(false);
  const [logoutError, setLogoutError] = useState("");
  const online = useOnline();
  const items = (student ? studentSections : sections).filter(page => user?.roles.some(role => page.roles.includes(role)));
  const home = student ? "/exams" : "/dashboard";

  useEffect(() => {
    const controller = new AbortController();
    fetch(api + "/auth/me", { credentials: "include", cache: "no-store", signal: controller.signal }).then(async res => {
      if (res.status === 401) return router.replace("/login");
      if (!res.ok) throw new Error();
      const { data } = await res.json();
      if (controller.signal.aborted) return;
      sessionStorage.setItem("cbt-csrf", data.csrf_token);
      const roles: string[] = data.user.roles;
      if (!student && roles.includes("student") && !sections[0].roles.some(role => roles.includes(role))) return router.replace("/exams");
      if (student && !roles.includes("student")) return router.replace("/dashboard");
      setUser(data.user);
    }).catch(() => { if (!controller.signal.aborted) setFailure("Sesi tidak dapat diperiksa. Periksa koneksi lalu coba lagi."); });
    return () => controller.abort();
  }, [router, student, retry]);

  async function logout() {
    setSigningOut(true);
    setLogoutError("");
    try {
      const res = await fetch(api + "/auth/logout", {
        method: "POST", credentials: "include", headers: { "X-CSRF-Token": sessionStorage.getItem("cbt-csrf") ?? "" },
      });
      if (!res.ok && res.status !== 401) throw new Error();
      sessionStorage.removeItem("cbt-csrf");
      router.replace("/login");
    } catch {
      setSigningOut(false);
      setLogoutError("Belum berhasil keluar. Periksa koneksi lalu coba lagi.");
    }
  }

  const profile = user && <><span className="portal-avatar" aria-hidden="true">{user.full_name.trim().charAt(0).toUpperCase() || "?"}</span><div>
    <strong>{user.full_name}</strong><small>{user.roles.map(role => roleLabels[role] ?? role).join(" · ")}</small>
  </div></>;
  const logoutButton = <button type="button" className="secondary portal-logout" onClick={() => void logout()} disabled={signingOut}><LogOut size={16} aria-hidden="true" />{signingOut ? "Keluar…" : "Keluar"}</button>;

  return <div className={"portal " + (student ? "student-portal" : "staff-portal")}>
    <a href="#portal-content" className="skip-link">Lewati ke konten</a>
    {!student && <aside className="portal-sidebar">
      <Brand href={home} /><nav aria-label="Navigasi staf"><NavLinks items={items} pathname={pathname} /></nav>
      {profile && <div className="sidebar-footer"><div className="portal-profile">{profile}</div>{logoutButton}</div>}
    </aside>}
    <div className="portal-main">
      <header className="portal-header">
        <div className="portal-mobile-brand"><Brand href={home} /></div>
        {!student && <span className="portal-breadcrumb">{items.find(item => item.href === pathname)?.label ?? "Portal sekolah"}</span>}
        {student && <nav className="student-nav" aria-label="Navigasi siswa"><NavLinks items={items} pathname={pathname} /></nav>}
        {!student && user && <div className="portal-header-profile">{roleLabels[user.roles[0]] ?? user.roles[0]}</div>}
        {student && user && <div className="student-logout">{logoutButton}</div>}
        {!student && <details className="portal-menu" key={pathname}>
          <summary><Menu size={19} aria-hidden="true" /> Menu</summary>
          <div className="portal-menu-panel"><nav aria-label="Navigasi staf seluler"><NavLinks items={items} pathname={pathname} /></nav>{user && logoutButton}</div>
        </details>}
      </header>
      <main id="portal-content" className="portal-content" tabIndex={-1}>
        {!online && <Feedback kind="offline">Anda sedang luring. Perubahan baru memerlukan koneksi internet.</Feedback>}
        {logoutError && <Feedback>{logoutError}</Feedback>}
        {failure ? <><Feedback>{failure}</Feedback><button className="secondary" onClick={() => { setFailure(""); setRetry(value => value + 1); }}>Coba lagi</button></> :
          !user ? <LoadingState label="Memeriksa sesi…" /> :
          !items.some(item => item.href === pathname) ? <Feedback>Halaman ini tidak tersedia untuk peran Anda. Pilih menu yang tersedia.</Feedback> :
          <UserContext.Provider value={user}>{children}</UserContext.Provider>}
      </main>
    </div>
  </div>;
}

export function Portal({ children }: { children: ReactNode }) {
  const pathname = usePathname();
  const student = studentSections.some(page => page.href === pathname);
  if (!student && !sections.some(page => page.href === pathname)) return children;
  return <SignedInPortal student={student} key={student ? "student" : "staff"}>{children}</SignedInPortal>;
}
