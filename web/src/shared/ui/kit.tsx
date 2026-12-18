import { useEffect, useRef, useState, type ButtonHTMLAttributes, type InputHTMLAttributes, type ReactNode } from "react";
import { btn } from "../../theme/classes";
import { Link } from "react-router-dom";
import { ApiError } from "../api/client";
import { errorText, t } from "../text/id";

type Variant = "primary" | "secondary" | "quiet" | "danger";

export function Button({ variant = "primary", busy, children, ...rest }: ButtonHTMLAttributes<HTMLButtonElement> & { variant?: Variant; busy?: boolean }) {
  return (
    <button type="button" {...rest} className={btn(variant, rest.className)} disabled={rest.disabled || busy}>
      {busy ? t.loading : children}
    </button>
  );
}

export function LinkButton({ to, variant = "primary", children }: { to: string; variant?: Variant; children: ReactNode }) {
  return (
    <Link to={to} className={btn(variant)}>
      {children}
    </Link>
  );
}

export function Field({ label, hint, error, children, htmlFor }: { label: string; hint?: string; error?: string | null; children: ReactNode; htmlFor?: string }) {
  return (
    <div className="flex flex-col gap-2">
      <label htmlFor={htmlFor}>{label}</label>
      {children}
      {hint && <p className="mt-1 text-sm text-muted">{hint}</p>}
      {error && (
        <p className="mt-1 text-sm font-bold" role="alert">
          {error}
        </p>
      )}
    </div>
  );
}

export function TextField({ label, hint, error, id, ...rest }: InputHTMLAttributes<HTMLInputElement> & { label: string; hint?: string; error?: string | null; id: string }) {
  return (
    <Field label={label} hint={hint} error={error} htmlFor={id}>
      <input id={id} {...rest} />
    </Field>
  );
}

export function Choice<T extends string>({ legend, value, options, onChange, columns }: { legend: string; value: T | null | undefined; options: { value: T; label: string; hint?: string }[]; onChange: (v: T) => void; columns?: boolean }) {
  return (
    <fieldset className={`flex gap-2.5 ${columns ? "flex-row flex-wrap [&>legend]:w-full" : "flex-col"}`}>
      <legend>{legend}</legend>
      {options.map((o) => (
        <label key={o.value} className={`flex items-center gap-3 min-h-control px-3 py-2 border-2 rounded-control cursor-pointer [&_input]:size-6 [&_input]:accent-brand [&_input]:shrink-0 [&_small]:block [&_small]:text-muted [&_small]:text-sm ${columns ? "flex-1" : ""} ${value === o.value ? "border-brand bg-tint" : "border-strong"}`}>
          <input type="radio" name={legend} checked={value === o.value} onChange={() => onChange(o.value)} />
          <span>
            <strong>{o.label}</strong>
            {o.hint && <small>{o.hint}</small>}
          </span>
        </label>
      ))}
    </fieldset>
  );
}

export function Check({ checked, onChange, children }: { checked: boolean; onChange: (v: boolean) => void; children: ReactNode }) {
  return (
    <label className="flex items-start gap-3 min-h-11 cursor-pointer text-base [&_input]:size-6 [&_input]:accent-brand [&_input]:shrink-0 [&_input]:m-0">
      <input type="checkbox" checked={checked} onChange={(e) => onChange(e.target.checked)} />
      <span>{children}</span>
    </label>
  );
}

export function ErrorBox({ error }: { error: unknown }) {
  if (!error) return null;
  const e = error as ApiError;
  const text = errorText(e.code) + (e.field && e.code === "required" ? "" : "");
  return (
    <div className="bg-tint border-2 border-brand rounded-card px-3 py-2.5 my-2.5 text-base" role="alert">
      {text}
      {Array.isArray(e.details) && (
        <ul>
          {(e.details as { row: number; field?: string; code: string }[]).slice(0, 12).map((d, i) => (
            <li key={i}>
              Baris {d.row}
              {d.field ? `, ${d.field}` : ""}: {errorText(d.code)}
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

export function Spinner() {
  return <p className="text-muted">{t.loading}</p>;
}

export function Modal({ open, title, onClose, children }: { open: boolean; title: string; onClose: () => void; children: ReactNode }) {
  const ref = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    const d = ref.current;
    if (!d) return;
    if (open && !d.open) d.showModal();
    if (!open && d.open) d.close();
  }, [open]);
  return (
    <dialog ref={ref} onClose={onClose} className="rounded-[14px] p-5 max-w-[560px] w-[calc(100%-32px)] border-0">
      <h2>{title}</h2>
      {children}
    </dialog>
  );
}

export function useOnline() {
  const [online, set] = useState(navigator.onLine);
  useEffect(() => {
    const on = () => set(true);
    const off = () => set(false);
    window.addEventListener("online", on);
    window.addEventListener("offline", off);
    return () => {
      window.removeEventListener("online", on);
      window.removeEventListener("offline", off);
    };
  }, []);
  return online;
}

export function OfflineBanner() {
  return useOnline() ? null : <div className="bg-warn text-on-brand py-2 px-4 text-center">{t.offline}</div>;
}

export function StepBar({ step, total }: { step: number; total: number }) {
  return (
    <div aria-hidden="true" className="flex gap-1.5">
      {Array.from({ length: total }, (_, i) => (
        <i key={i} className={`flex-1 h-2 rounded-full ${i < step ? "bg-brand" : "bg-line"}`} />
      ))}
    </div>
  );
}
