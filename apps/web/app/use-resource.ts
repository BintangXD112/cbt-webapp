"use client";

import { useEffect, useState } from "react";
import { access } from "./ui";

type Snapshot<T> = { path: string; revision: number; data?: T; error?: string };

export function useResource<T>(path: string | null) {
  const [result, setResult] = useState<Snapshot<T>>();
  const [revision, setRevision] = useState(0);
  useEffect(() => {
    if (!path) return;
    const controller = new AbortController();
    access<T>(path, { signal: controller.signal }).then(data => {
      if (!controller.signal.aborted) setResult({ path, revision, data });
    }).catch(cause => {
      if (!controller.signal.aborted) setResult({ path, revision, error: cause.message });
    });
    return () => controller.abort();
  }, [path, revision]);

  const current = result?.path === path && result?.revision === revision ? result : undefined;
  return {
    data: current?.data,
    loading: Boolean(path && !current),
    error: current?.error,
    refresh: () => setRevision(value => value + 1),
  };
}
