import { useQueryClient } from "@tanstack/react-query";
import { $api, type Schemas } from "../shared/api/client";

export type View = Schemas["IntakeView"];
export type Kind = Schemas["EvidenceKind"];
export type Doc = Schemas["EvidenceDocument"];
export type Member = Schemas["IntakeMember"];
export type ConsentText = Schemas["IntakeConsentText"];

export interface StepData {
  app: View;
  docs: Doc[];
  live: Doc[];
  kinds: Kind[];
  consent: ConsentText | null;
  step: number;
  go: (n: number) => void;
}

export function useApplication() {
  const q = $api.useQuery("get", "/applications/mine");
  return { ...q, app: q.data?.application ?? null };
}

export function useCurrentPeriod() {
  return $api.useQuery("get", "/periods/current");
}

export function useForm(periodId: string | undefined) {
  const q = $api.useQuery("get", "/periods/{id}/form", { params: { path: { id: periodId ?? "" } } }, { enabled: !!periodId });
  const kinds = ((q.data?.kinds as Kind[] | null) ?? []).filter((k) => k.is_active);
  const consent = (q.data?.consent as ConsentText | null) ?? null;
  return { ...q, kinds, consent };
}

export function useInvalidate() {
  const qc = useQueryClient();
  return () => qc.invalidateQueries();
}

export function isLive(d: Doc) {
  return !d.removed_at && !d.replaced_by;
}

export function groupCount(kind: Kind, kinds: Kind[], docs: Doc[]): { own: number; group: number; max: number } {
  const live = docs.filter(isLive);
  const root = kind.counts_toward ?? kind.code;
  const rootKind = kinds.find((k) => k.code === root) ?? kind;
  const inGroup = live.filter((d) => {
    const k = kinds.find((x) => x.code === d.type);
    return k && (k.counts_toward ?? k.code) === root;
  }).length;
  return { own: live.filter((d) => d.type === kind.code).length, group: inGroup, max: rootKind.max_files };
}

export function firstUnfinishedStep(app: View, docs: Doc[], kinds: Kind[]): number {
  if (!app.nik_last4 && !app.household?.some((m) => m.relation !== "APPLICANT")) return 1;
  if (!app.has_social_aid && app.has_social_aid !== false) return 2;
  if (!app.housing) return 3;
  const live = docs.filter(isLive);
  const missing = kinds.some((k) => k.required && live.filter((d) => d.type === k.code).length < k.min_files);
  return missing ? 4 : 6;
}
