import { useEffect, useRef, useState, type ButtonHTMLAttributes, type InputHTMLAttributes, type ReactNode } from "react";
import { Link } from "react-router-dom";
import { ApiError } from "../api/client";
import { errorText, t } from "../text/id";

type Variant = "primary" | "secondary" | "quiet" | "danger";

export function Button({ variant = "primary", busy, children, ...rest }: ButtonHTMLAttributes<HTMLButtonElement> & { variant?: Variant; busy?: boolean }) {
  return (
    <button type="button" {...rest} className={`btn btn-${variant} ${rest.className ?? ""}`} disabled={rest.disabled || busy}>
      {busy ? t.loading : children}
    </button>
  );
}

export function LinkButton({ to, variant = "primary", children }: { to: string; variant?: Variant; children: ReactNode }) {
  return (
    <Link to={to} className={`btn btn-${variant}`}>
      {children}
    </Link>
  );
}

export function Field({ label, hint, error, children, htmlFor }: { label: string; hint?: string; error?: string | null; children: ReactNode; htmlFor?: string }) {
  return (
    <div className="field">
      <label htmlFor={htmlFor}>{label}</label>
      {children}
      {hint && <p className="hint">{hint}</p>}
      {error && (
        <p className="error" role="alert">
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
    <fieldset className={`choice ${columns ? "choice-row" : ""}`}>
      <legend>{legend}</legend>
      {options.map((o) => (
        <label key={o.value} className={`card-option ${value === o.value ? "on" : ""}`}>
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
    <label className="check">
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
    <div className="error-box" role="alert">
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
  return <p className="muted">{t.loading}</p>;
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
    <dialog ref={ref} onClose={onClose} className="modal">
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
  return useOnline() ? null : <div className="banner">{t.offline}</div>;
}

export function StepBar({ step, total }: { step: number; total: number }) {
  return (
    <div aria-hidden="true" className="stepbar">
      {Array.from({ length: total }, (_, i) => (
        <i key={i} className={i < step ? "on" : ""} />
      ))}
    </div>
  );
}
