import { useRef, useState } from "react";
import { $api, upload, toApiError } from "../shared/api/client";
import { Button, ErrorBox } from "../shared/ui/kit";
import { SecureFile } from "../shared/ui/SecureFile";
import { t } from "../shared/text/id";
import { groupCount, useInvalidate, type Doc, type Kind, type StepData } from "./hooks";

interface Pending {
  id: string;
  name: string;
  progress: number;
  error?: unknown;
  retry: () => void;
}

function position(): Promise<{ lat: number; lon: number; accuracy: number } | null> {
  return new Promise((resolve) => {
    if (!navigator.geolocation) return resolve(null);
    navigator.geolocation.getCurrentPosition(
      (p) => resolve({ lat: p.coords.latitude, lon: p.coords.longitude, accuracy: p.coords.accuracy }),
      () => resolve(null),
      { enableHighAccuracy: true, timeout: 8000, maximumAge: 0 },
    );
  });
}

function Album({ app, kind, kinds, docs }: { app: StepData["app"]; kind: Kind; kinds: Kind[]; docs: Doc[] }) {
  const invalidate = useInvalidate();
  const reading = $api.useMutation("post", "/applications/{id}/readings");
  const change = $api.useMutation("patch", "/documents/{id}");
  const input = useRef<HTMLInputElement>(null);
  const retakeOf = useRef<string | null>(null);
  const [pending, setPending] = useState<Pending[]>([]);
  const [error, setError] = useState<unknown>(null);
  const live = docs.filter((d) => d.type === kind.code && !d.removed_at && !d.replaced_by);
  const counts = groupCount(kind, kinds, docs);
  const full = counts.group >= counts.max || counts.own >= kind.max_files;

  function start(file: File, replaces: string | null) {
    const id = crypto.randomUUID();
    const run = async () => {
      setPending((p) => [...p.filter((x) => x.id !== id), { id, name: file.name, progress: 0, retry: run }]);
      try {
        let readingId: string | undefined;
        if (kind.record_position) {
          const pos = await position();
          const r = await reading.mutateAsync({
            params: { path: { id: app.id } },
            body: pos
              ? { purpose: "PHOTO", permission: "GRANTED", point: { lat: pos.lat, lon: pos.lon }, accuracy_m: pos.accuracy, raw: null }
              : { purpose: "PHOTO", permission: "DENIED", raw: null },
          });
          readingId = r.id;
        }
        const form = new FormData();
        form.set("id", id);
        form.set("type", kind.code);
        form.set("source", "CAMERA");
        if (replaces) form.set("replaces_id", replaces);
        if (readingId) form.set("reading_id", readingId);
        if (kind.caption_rule === "REQUIRED") form.set("caption", kind.quick_captions?.[0] ?? kind.label);
        form.set("file", file);
        await upload(`/applications/${app.id}/documents`, form, (f) => setPending((p) => p.map((x) => (x.id === id ? { ...x, progress: f } : x))));
        setPending((p) => p.filter((x) => x.id !== id));
        await invalidate();
      } catch (e) {
        setPending((p) => p.map((x) => (x.id === id ? { ...x, error: toApiError(e) } : x)));
      }
    };
    void run();
  }

  async function edit(id: string, patch: { caption?: string; remove?: boolean }) {
    setError(null);
    try {
      await change.mutateAsync({ params: { path: { id } }, body: { remove: false, ...patch } });
      await invalidate();
    } catch (e) {
      setError(e);
    }
  }

  const accept = kind.accepts === "FILE" ? "application/pdf" : kind.accepts === "BOTH" ? "image/jpeg,image/png,image/webp,application/pdf" : "image/jpeg,image/png,image/webp";

  return (
    <section>
      <h2 style={{ margin: "8px 0" }}>{kind.label}</h2>
      {kind.instructions && <p className="muted">{kind.instructions}</p>}
      <p className="muted">{t.photos.count(counts.group, counts.max)}</p>
      <div className="album">
        {live.map((d) => (
          <div key={d.id} className="photo">
            <SecureFile id={d.id} preview mime={d.mime_type} alt={d.caption ?? kind.label} />
            {kind.caption_rule !== "OFF" && (
              <input
                aria-label={t.photos.caption}
                placeholder={t.photos.caption}
                defaultValue={d.caption ?? ""}
                onBlur={(e) => e.target.value !== (d.caption ?? "") && void edit(d.id, { caption: e.target.value })}
              />
            )}
            {kind.caption_rule !== "OFF" && !d.caption && (
              <div className="quick">
                {(kind.quick_captions ?? []).map((q) => (
                  <button key={q} type="button" className="chip" onClick={() => void edit(d.id, { caption: q })}>{q}</button>
                ))}
              </div>
            )}
            <div className="row">
              <button type="button" className="chip" onClick={() => { retakeOf.current = d.id; input.current?.click(); }}>{t.photos.retake}</button>
              <button type="button" className="chip" onClick={() => void edit(d.id, { remove: true })}>{t.photos.remove}</button>
            </div>
          </div>
        ))}
        {pending.map((p) => (
          <div key={p.id} className="photo">
            <div className="progress"><i style={{ width: `${Math.round(p.progress * 100)}%` }} /></div>
            <span className="muted">{p.error ? t.photos.failed : t.photos.uploading}</span>
            {p.error ? <ErrorBox error={p.error} /> : null}
            {p.error ? <button type="button" className="chip" onClick={p.retry}>{t.retry}</button> : null}
          </div>
        ))}
      </div>
      <input
        ref={input}
        type="file"
        hidden
        accept={accept}
        capture={kind.accepts === "PHOTO" ? "environment" : undefined}
        multiple={!retakeOf.current}
        onChange={(e) => {
          const files = Array.from(e.target.files ?? []);
          files.forEach((f) => start(f, retakeOf.current));
          retakeOf.current = null;
          e.target.value = "";
        }}
      />
      <ErrorBox error={error} />
      <Button variant="secondary" disabled={full} onClick={() => { retakeOf.current = null; input.current?.click(); }}>
        {kind.accepts === "FILE" ? t.sktm.have : `+ ${t.photos.take}`}
      </Button>
    </section>
  );
}

export function StepPhotos({ app, docs, kinds, go, house }: StepData & { house?: boolean }) {
  const shown = kinds.filter((k) => k.code !== "SURVEY_PHOTO" && (house ? k.accepts === "PHOTO" : k.accepts !== "PHOTO"));
  const live = docs.filter((d) => !d.removed_at && !d.replaced_by);
  const missing = shown.filter((k) => k.required && live.filter((d) => d.type === k.code).length < k.min_files);
  const hint = house ? t.photos.hint : t.sktm.hint;
  return (
    <>
      <h1>{house ? t.photos.title : t.sktm.title}</h1>
      <p className="muted">{hint}</p>
      {!house && <div className="panel">{t.sktm.optional}</div>}
      {shown.map((k) => (
        <Album key={k.code} app={app} kind={k} kinds={kinds} docs={docs} />
      ))}
      {missing.map((k) => (
        <p key={k.code} className="error">{t.photos.missing(k.label)}</p>
      ))}
      <Button disabled={missing.length > 0} onClick={() => go(house ? 5 : 6)}>
        {house ? t.next : live.some((d) => d.type === "SKTM") ? t.next : t.sktm.none}
      </Button>
    </>
  );
}
