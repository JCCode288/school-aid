import { useEffect, useState, type ComponentProps, type InputHTMLAttributes, type ReactNode } from "react";
import { Button as UiButton, buttonVariants } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Checkbox } from "@/components/ui/checkbox";
import { RadioGroup, RadioGroupItem } from "@/components/ui/radio-group";
import { Dialog, DialogContent, DialogHeader, DialogTitle, DialogDescription } from "@/components/ui/dialog";
import { cn } from "@/lib/utils";
import { Link } from "react-router-dom";
import { ApiError } from "../api/client";
import { errorText, t } from "../text/id";

type Variant = "primary" | "secondary" | "quiet" | "danger";

const variantMap = { primary: "default", secondary: "outline", quiet: "secondary", danger: "destructive" } as const;

export function Button({ variant = "primary", busy, children, ...rest }: Omit<ComponentProps<typeof UiButton>, "variant"> & { variant?: Variant; busy?: boolean }) {
  return (
    <UiButton type="button" {...rest} variant={variantMap[variant]} disabled={rest.disabled || busy}>
      {busy ? t.loading : children}
    </UiButton>
  );
}

export function LinkButton({ to, variant = "primary", children }: { to: string; variant?: Variant; children: ReactNode }) {
  return (
    <Link to={to} className={buttonVariants({ variant: variantMap[variant] })}>
      {children}
    </Link>
  );
}
export function Field({ label, hint, error, children, htmlFor }: { label: string; hint?: string; error?: string | null; children: ReactNode; htmlFor?: string }) {
  return (
    <div className="flex flex-col gap-2">
      <Label htmlFor={htmlFor}>{label}</Label>
      {children}
      {hint && <p className="mt-1 text-sm text-muted-foreground">{hint}</p>}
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
      <Input id={id} {...rest} />
    </Field>
  );
}

export function Choice<T extends string>({ legend, value, options, onChange, columns }: { legend: string; value: T | null | undefined; options: { value: T; label: string; hint?: string }[]; onChange: (v: T) => void; columns?: boolean }) {
  return (
    <fieldset className="flex flex-col gap-2.5">
      <legend className="mb-2">{legend}</legend>
      <RadioGroup value={value ?? ""} onValueChange={(v) => onChange(v as T)} aria-label={legend} className={cn("gap-2.5", columns && "grid-flow-col auto-cols-fr")}>
        {options.map((o) => (
          <Label
            key={o.value}
            className={cn("min-h-[var(--h-control)] cursor-pointer rounded-control border-2 px-3 py-2", value === o.value ? "border-primary bg-tint" : "border-input")}
          >
            <RadioGroupItem value={o.value} />
            <span className="flex flex-col">
              <strong>{o.label}</strong>
              {o.hint && <small className="text-sm font-normal text-muted-foreground">{o.hint}</small>}
            </span>
          </Label>
        ))}
      </RadioGroup>
    </fieldset>
  );
}

export function Check({ checked, onChange, children }: { checked: boolean; onChange: (v: boolean) => void; children: ReactNode }) {
  return (
    <Label className="min-h-11 cursor-pointer items-start gap-3 text-base font-normal">
      <Checkbox checked={checked} onCheckedChange={(v) => onChange(v === true)} />
      <span>{children}</span>
    </Label>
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
  return <p className="text-muted-foreground">{t.loading}</p>;
}

export function Modal({ open, title, onClose, children }: { open: boolean; title: string; onClose: () => void; children: ReactNode }) {
  return (
    <Dialog open={open} onOpenChange={(o) => !o && onClose()}>
      <DialogContent className="max-w-[560px] gap-3">
        <DialogHeader>
          <DialogTitle>{title}</DialogTitle>
          <DialogDescription className="sr-only">{title}</DialogDescription>
        </DialogHeader>
        {children}
      </DialogContent>
    </Dialog>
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
