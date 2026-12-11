import { Portal } from "./portal";
import type { Metadata } from "next";
import "./globals.css";
import "./workspace.css";
import "./exam-room.css";

export const metadata: Metadata = { title: "Ruang Ujian", description: "Portal ujian sekolah" };
export default function RootLayout({ children }: Readonly<{ children: React.ReactNode }>) {
  return <html lang="id"><body><Portal>{children}</Portal></body></html>;
}
