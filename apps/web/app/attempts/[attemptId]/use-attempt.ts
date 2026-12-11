"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { useRouter } from "next/navigation";
import { api, useOnline } from "../../ui";

type Option = { id: string; number: number; content: { text?: string } };
export type Question = {
  id: string; number: number; question_type: "single_choice" | "essay"; content: { text?: string };
  points: number; marked_for_review: boolean; options: Option[];
};
type Answer = { option_id?: string; text?: string };
type Attempt = {
  id: string; title: string; subject_name: string; status: string; deadline_at: string; server_time: string;
  require_fullscreen: boolean; log_focus_changes: boolean; log_clipboard: boolean;
  questions: Question[]; answers: { question_id: string; answer: Answer; version: number }[];
};
type SaveState = "pending" | "saved" | "error";
const headers = () => ({ "Content-Type": "application/json", "X-CSRF-Token": sessionStorage.getItem("cbt-csrf") ?? "" });
const wait = (ms: number) => new Promise<void>(resolve => setTimeout(resolve, ms));
const connectError = "Jawaban belum tersimpan. Periksa koneksi lalu coba lagi.";

export function useAttempt(id: string) {
  const router = useRouter();
  const online = useOnline();
  const [attempt, setAttempt] = useState<Attempt | null>(null);
  const [answers, setAnswers] = useState<Record<string, Answer>>({});
  const [review, setReview] = useState<Record<string, boolean>>({});
  const [reviewBusy, setReviewBusy] = useState<Record<string, boolean>>({});
  const [save, setSave] = useState<Record<string, SaveState>>({});
  const [remaining, setRemaining] = useState<number | null>(null);
  const [reconnecting, setReconnecting] = useState(false);
  const [fullscreen, setFullscreen] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [hasConflict, setHasConflict] = useState(false);
  const [loadError, setLoadError] = useState("");
  const [loadRetry, retryLoad] = useState(0);
  const versions = useRef<Record<string, number>>({});
  const dirty = useRef(new Map<string, Answer>());
  const attempts = useRef(new Map<string, { answer: Answer; version: number }>());
  const conflicts = useRef(new Map<string, string>());
  const timers = useRef(new Map<string, ReturnType<typeof setTimeout>>());
  const workers = useRef(new Map<string, Promise<void>>());
  const submitting = useRef(false);
  const autoTried = useRef(false);
  const path = api + "/attempts/" + id;

  useEffect(() => {
    const controller = new AbortController();
    const queued = timers.current;
    async function load() {
      try {
        if (!sessionStorage.getItem("cbt-csrf")) {
          const session = await fetch(api + "/auth/me", { credentials: "include", signal: controller.signal });
          if (session.status === 401) return router.replace("/login");
          if (!session.ok) throw new Error("Sesi tidak dapat diperiksa.");
          const { data } = await session.json();
          sessionStorage.setItem("cbt-csrf", data.csrf_token);
        }
        const response = await fetch(path, { credentials: "include", cache: "no-store", signal: controller.signal });
        if (response.status === 401) return router.replace("/login");
        const payload = await response.json();
        if (!response.ok) throw new Error(payload.error?.message ?? "Ujian tidak dapat dibuka.");
        if (controller.signal.aborted) return;
        const data: Attempt = payload.data;
        versions.current = Object.fromEntries(data.answers.map(item => [item.question_id, item.version]));
        setAnswers(Object.fromEntries(data.answers.map(item => [item.question_id, item.answer])));
        setSave(Object.fromEntries(data.answers.map(item => [item.question_id, "saved"])));
        setReview(Object.fromEntries(data.questions.map(question => [question.id, question.marked_for_review])));
        setAttempt(data);
      } catch (cause) {
        if (!controller.signal.aborted) setLoadError(cause instanceof Error && !(cause instanceof TypeError) ? cause.message : "Periksa koneksi, lalu coba buka ujian lagi.");
      }
    }
    void load();
    return () => { controller.abort(); queued.forEach(clearTimeout); queued.clear(); };
  }, [loadRetry, path, router]);

  useEffect(() => {
    if (attempt?.status !== "in_progress") return;
    const start = performance.now();
    const duration = Date.parse(attempt.deadline_at) - Date.parse(attempt.server_time);
    const tick = () => setRemaining(Math.max(0, Math.ceil((duration - (performance.now() - start)) / 1000)));
    tick();
    const timer = window.setInterval(tick, 250);
    document.addEventListener("visibilitychange", tick);
    return () => { window.clearInterval(timer); document.removeEventListener("visibilitychange", tick); };
  }, [attempt]);

  const logEvent = useCallback((event_type: string) => {
    void fetch(path + "/activity", {
      method: "POST", credentials: "include", headers: headers(), keepalive: true,
      body: JSON.stringify({ event_type, details: { visibility: document.visibilityState } }),
    }).catch(() => {});
  }, [path]);

  const saveOne = useCallback((questionId: string): Promise<void> => {
    const pending = workers.current.get(questionId);
    if (pending) return pending;
    const work = (async () => {
      let answer = dirty.current.get(questionId);
      while (answer) {
        if (!navigator.onLine) throw new Error(connectError);
        const conflict = conflicts.current.get(questionId);
        if (conflict) {
          setSave(previous => ({ ...previous, [questionId]: "error" }));
          throw new Error(conflict);
        }
        const previous = attempts.current.get(questionId);
        const version = previous?.answer === answer ? previous.version : (versions.current[questionId] ?? 0) + 1;
        attempts.current.set(questionId, { answer, version });
        versions.current[questionId] = version;
        let stored = false;
        let message = connectError;
        for (let i = 0; i < 3; i++) {
          try {
            const response = await fetch(path + "/answers/" + questionId, {
              method: "PUT", credentials: "include", headers: headers(), signal: AbortSignal.timeout(7000),
              body: JSON.stringify({ answer, version }),
            });
            const payload = await response.json();
            if (response.ok) {
              versions.current[questionId] = payload.data.version;
              stored = true;
              break;
            }
            message = payload.error?.message ?? connectError;
            if (response.status === 409 && payload.error?.code === "answer_version_conflict") {
              conflicts.current.set(questionId, message);
              setHasConflict(true);
              setError(message);
            }
            if (response.status < 500) break;
          } catch {}
          if (i < 2 && navigator.onLine) await wait(400 * (i + 1));
          if (!navigator.onLine) break;
        }
        if (!stored) {
          setSave(previous => ({ ...previous, [questionId]: "error" }));
          throw new Error(message);
        }
        if (dirty.current.get(questionId) === answer) {
          dirty.current.delete(questionId);
          attempts.current.delete(questionId);
          setSave(previous => ({ ...previous, [questionId]: "saved" }));
        }
        answer = dirty.current.get(questionId);
      }
    })().finally(() => workers.current.delete(questionId));
    workers.current.set(questionId, work);
    return work;
  }, [path]);

  const flush = useCallback(async () => {
    const results = await Promise.allSettled([...dirty.current.keys()].map(questionId => {
      clearTimeout(timers.current.get(questionId));
      timers.current.delete(questionId);
      return saveOne(questionId);
    }));
    const failure = results.find(result => result.status === "rejected");
    if (failure?.status === "rejected") throw failure.reason;
  }, [saveOne]);

  const active = attempt?.status === "in_progress";
  useEffect(() => {
    if (!active) return;
    const onOnline = () => {
      logEvent("connection_restored");
      autoTried.current = false;
      setReconnecting(true);
      void flush().catch(() => {}).finally(() => setReconnecting(false));
    };
    const onOffline = () => logEvent("connection_lost");
    const visibility = () => logEvent(document.hidden ? "visibility_hidden" : "visibility_visible");
    const full = () => {
      const enabled = Boolean(document.fullscreenElement);
      setFullscreen(enabled);
      if (!enabled && attempt.require_fullscreen) logEvent("fullscreen_exit");
    };
    const copy = () => logEvent("copy_attempt");
    const paste = () => logEvent("paste_attempt");
    const warn = (event: BeforeUnloadEvent) => {
      if (dirty.current.size) { event.preventDefault(); event.returnValue = ""; }
    };
    setFullscreen(Boolean(document.fullscreenElement));
    window.addEventListener("online", onOnline);
    window.addEventListener("offline", onOffline);
    window.addEventListener("beforeunload", warn);
    document.addEventListener("fullscreenchange", full);
    if (attempt.log_focus_changes) document.addEventListener("visibilitychange", visibility);
    if (attempt.log_clipboard) { document.addEventListener("copy", copy); document.addEventListener("paste", paste); }
    return () => {
      window.removeEventListener("online", onOnline);
      window.removeEventListener("offline", onOffline);
      window.removeEventListener("beforeunload", warn);
      document.removeEventListener("fullscreenchange", full);
      document.removeEventListener("visibilitychange", visibility);
      document.removeEventListener("copy", copy);
      document.removeEventListener("paste", paste);
    };
  }, [active, attempt, flush, logEvent]);

  function changeAnswer(questionId: string, value: Answer) {
    if (submitting.current || remaining === 0) return;
    setAnswers(previous => ({ ...previous, [questionId]: value }));
    dirty.current.set(questionId, value);
    setSave(previous => ({ ...previous, [questionId]: "pending" }));
    clearTimeout(timers.current.get(questionId));
    timers.current.set(questionId, setTimeout(() => {
      timers.current.delete(questionId);
      if (navigator.onLine) void saveOne(questionId).catch(() => {});
    }, 550));
  }

  const submit = useCallback(async (automatic = false) => {
    if (!active || submitting.current || !navigator.onLine) return;
    submitting.current = true;
    setBusy(true);
    setError("");
    try {
      try { await flush(); } catch (cause) { if (!automatic) throw cause; }
      const response = await fetch(path + "/submit", {
        method: "POST", credentials: "include", headers: headers(), signal: AbortSignal.timeout(10000),
      });
      const payload = await response.json();
      if (!response.ok) throw new Error(payload.error?.message ?? "Jawaban belum berhasil dikirim.");
      setAttempt(previous => previous && { ...previous, status: payload.data.status });
      return true;
    } catch (cause) {
      setError(cause instanceof Error && !(cause instanceof TypeError) ? cause.message : "Belum berhasil mengirim jawaban. Periksa koneksi dan coba lagi.");
      return false;
    } finally {
      submitting.current = false;
      setBusy(false);
    }
  }, [active, flush, path]);

  useEffect(() => {
    if (!active || remaining !== 0 || !online || busy || autoTried.current) return;
    autoTried.current = true;
    void submit(true);
  }, [active, remaining, online, busy, submit]);

  async function toggleReview(question: Question) {
    const marked = !review[question.id];
    setReview(previous => ({ ...previous, [question.id]: marked }));
    setReviewBusy(previous => ({ ...previous, [question.id]: true }));
    try {
      const response = await fetch(path + "/questions/" + question.id + "/review", {
        method: "PUT", credentials: "include", headers: headers(), body: JSON.stringify({ marked_for_review: marked }),
        signal: AbortSignal.timeout(7000),
      });
      if (!response.ok) throw new Error();
    } catch {
      setReview(previous => ({ ...previous, [question.id]: !marked }));
      setError("Penanda soal belum tersimpan. Coba tandai lagi.");
    } finally {
      setReviewBusy(previous => ({ ...previous, [question.id]: false }));
    }
  }

  async function retrySave() {
    try { await flush(); setError(""); } catch (cause) { setError(cause instanceof Error ? cause.message : connectError); }
  }

  async function useServerAnswers() {
    setBusy(true);
    try {
      const response = await fetch(path, { credentials: "include", cache: "no-store", signal: AbortSignal.timeout(7000) });
      if (response.status === 401) return router.replace("/login");
      if (!response.ok) throw new Error();
      const { data }: { data: Attempt } = await response.json();
      const stored = new Map(data.answers.map(item => [item.question_id, item]));
      const restored: Record<string, Answer> = {};
      const saved: Record<string, SaveState> = {};
      for (const questionId of conflicts.current.keys()) {
        const serverAnswer = stored.get(questionId);
        versions.current[questionId] = serverAnswer?.version ?? 0;
        dirty.current.delete(questionId);
        attempts.current.delete(questionId);
        restored[questionId] = serverAnswer?.answer ?? {};
        saved[questionId] = "saved";
      }
      conflicts.current.clear();
      setAnswers(previous => ({ ...previous, ...restored }));
      setSave(previous => ({ ...previous, ...saved }));
      setHasConflict(false);
      setAttempt(data);
      setError("");
    } catch {
      setError("Jawaban dari server belum dapat dimuat. Periksa koneksi dan coba lagi.");
    } finally {
      setBusy(false);
    }
  }

  async function enterFullscreen() {
    try { await document.documentElement.requestFullscreen(); setError(""); } catch {
      setError("Layar penuh tidak tersedia. Coba gunakan peramban yang mendukung layar penuh.");
    }
  }

  return {
    attempt, answers, review, reviewBusy, save, remaining, online, reconnecting, fullscreen, busy, error, loadError,
    changeAnswer, toggleReview, submit, retrySave, hasConflict, useServerAnswers, enterFullscreen,
    reload: () => { setLoadError(""); retryLoad(value => value + 1); },
  };
}
