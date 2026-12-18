import { create } from "zustand";
import { persist } from "zustand/middleware";

export const presets = {
  merah: { label: "Merah marun", vars: {} },
  biru: { label: "Biru", vars: { "--brand": "#1d4f91", "--brand-dark": "#12335d", "--tint": "#eaf1fb", "--line": "#d3dde9", "--border-strong": "#6f8199" } },
  hijau: { label: "Hijau", vars: { "--brand": "#1f6b3a", "--brand-dark": "#14472a", "--tint": "#e7f4ec", "--line": "#d0e2d6", "--border-strong": "#6e8a78" } },
} as const;

export type PresetId = keyof typeof presets;
export const scales = [0.9, 1, 1.15, 1.3] as const;

type ThemeState = { preset: PresetId; scale: number; setPreset: (p: PresetId) => void; setScale: (s: number) => void };

export const useTheme = create<ThemeState>()(
  persist(
    (set) => ({ preset: "merah", scale: 1, setPreset: (preset) => set({ preset }), setScale: (scale) => set({ scale }) }),
    { name: "aid-theme" },
  ),
);

const resettable = Object.values(presets).flatMap((p) => Object.keys(p.vars));

export function applyTheme({ preset, scale }: Pick<ThemeState, "preset" | "scale">) {
  const root = document.documentElement.style;
  resettable.forEach((k) => root.removeProperty(k));
  Object.entries(presets[preset]?.vars ?? {}).forEach(([k, v]) => root.setProperty(k, v));
  root.setProperty("--scale", String(scale));
}

applyTheme(useTheme.getState());
useTheme.subscribe(applyTheme);