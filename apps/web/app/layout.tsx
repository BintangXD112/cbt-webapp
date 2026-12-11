import { Portal } from "./portal";
import type { Metadata } from "next";
import { Analytics } from "@vercel/analytics/next";
import "./globals.css";
import "./workspace.css";
import "./exam-room.css";

export const metadata: Metadata = { title: "Ruang Ujian", description: "Portal ujian sekolah" };
export default function RootLayout({ children }: Readonly<{ children: React.ReactNode }>) {
  return <html lang="id"><body><Portal>{children}</Portal><Analytics /></body></html>;
}
