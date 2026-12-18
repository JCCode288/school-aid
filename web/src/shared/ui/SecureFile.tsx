import { useEffect, useRef, useState } from "react";
import { authFetch } from "../api/client";

const MAX_CACHED = 50;
const MAX_PARALLEL = 4;

const cache = new Map<string, string>();
let running = 0;
const waiting: (() => void)[] = [];

function acquire(): Promise<void> {
  if (running < MAX_PARALLEL) {
    running++;
    return Promise.resolve();
  }
  return new Promise((resolve) => waiting.push(() => { running++; resolve(); }));
}

function release() {
  running--;
  waiting.shift()?.();
}

function remember(key: string, url: string) {
  cache.set(key, url);
  if (cache.size > MAX_CACHED) {
    const oldest = cache.keys().next().value as string;
    URL.revokeObjectURL(cache.get(oldest)!);
    cache.delete(oldest);
  }
}

export function clearSecureFiles() {
  cache.forEach((u) => URL.revokeObjectURL(u));
  cache.clear();
}

export function SecureFile({ id, preview, mime, alt, className, onOpen }: { id: string; preview?: boolean; mime?: string; alt: string; className?: string; onOpen?: () => void }) {
  const holder = useRef<HTMLDivElement>(null);
  const [url, setUrl] = useState<string | null>(() => cache.get(`${id}:${preview}`) ?? null);
  const [failed, setFailed] = useState(false);

  useEffect(() => {
    if (url || !holder.current) return;
    let cancelled = false;
    const key = `${id}:${preview}`;
    const observer = new IntersectionObserver(async ([entry]) => {
      if (!entry.isIntersecting) return;
      observer.disconnect();
      await acquire();
      try {
        const res = await authFetch(`/api/files/${id}${preview ? "?size=preview" : ""}`);
        if (!res.ok) throw new Error("no file");
        const blobUrl = URL.createObjectURL(await res.blob());
        if (preview) remember(key, blobUrl);
        if (!cancelled) setUrl(blobUrl);
      } catch {
        if (!cancelled) setFailed(true);
      } finally {
        release();
      }
    });
    observer.observe(holder.current);
    return () => {
      cancelled = true;
      observer.disconnect();
    };
  }, [id, preview, url]);

  useEffect(
    () => () => {
      if (url && !preview) URL.revokeObjectURL(url);
    },
    [url, preview],
  );

  const isPdf = mime === "application/pdf";
  return (
    <div ref={holder} className={`flex items-center justify-center overflow-hidden [&_img]:w-full [&_img]:h-full [&_img]:object-cover [&_object]:w-full [&_object]:h-full ${className ?? ""}`}>
      {failed ? (
        <span className="text-muted-foreground">Gagal memuat</span>
      ) : url && isPdf && !preview ? (
        <object data={url} type="application/pdf" aria-label={alt} />
      ) : url && !isPdf ? (
        <img src={url} alt={alt} onClick={onOpen} />
      ) : url ? (
        <a href={url} target="_blank" rel="noreferrer">
          {alt}
        </a>
      ) : (
        <span className="text-muted-foreground">…</span>
      )}
    </div>
  );
}
