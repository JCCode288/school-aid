import { buttonVariants } from "@/components/ui/button";

export const button = {
  base: "flex items-center justify-center gap-3 min-h-control w-btn px-3.5 py-2 rounded-control border-2 border-brand text-lg font-bold text-center no-underline cursor-pointer disabled:bg-disabled disabled:text-muted-foreground disabled:border-disabled disabled:cursor-default",
  primary: "bg-brand text-on-brand",
  secondary: "bg-surface text-brand",
  quiet: "bg-tint text-brand border-tint",
  danger: "bg-surface text-danger border-danger",
  small: "w-auto min-h-11 text-base",
};

export const chip = (on: boolean) =>
  `min-h-chip px-3 rounded-full border-2 text-sm font-normal cursor-pointer ${on ? "bg-tint border-brand" : "bg-surface border-line"}`;

export const chipFilled = (on: boolean) =>
  `px-3 py-1.5 rounded-full border cursor-pointer text-sm ${on ? "bg-brand text-on-brand border-brand" : "bg-surface text-ink border-line"}`;

export const tag = {
  base: "inline-block px-2 py-0.5 rounded-[10px] text-sm font-bold bg-tint text-brand",
  ok: "bg-ok-bg text-ok",
  warn: "bg-warn-bg text-warn",
};

export const card = "border border-line rounded-card px-4 py-3.5 mb-4 bg-surface";
export const panel = "bg-tint rounded-card px-3 py-2.5 text-base";
export const errorBox = "bg-tint border-2 border-brand rounded-card px-3 py-2.5 my-2.5 text-base";
export const muted = "text-muted-foreground";
export const row = "flex flex-wrap items-center gap-3";
export const photo = "border-2 border-line rounded-card p-1.5 flex flex-col gap-1.5 [&_input]:min-h-11 [&_input]:text-sm [&_input]:font-normal";
export const photoImage = "aspect-[4/3] bg-tint rounded-lg";
export const album = "grid grid-cols-[repeat(auto-fill,minmax(150px,1fr))] gap-3";

const variantMap = { primary: "default", secondary: "outline", quiet: "secondary", danger: "destructive" } as const;

export const btn = (variant: keyof typeof variantMap = "primary", extra = "") =>
  buttonVariants({ variant: variantMap[variant], className: extra });