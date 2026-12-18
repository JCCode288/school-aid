import { Navigate, useNavigate, useParams } from "react-router-dom";
import { $api } from "../shared/api/client";
import { PhonePage } from "../shared/ui/Phone";
import { Spinner } from "../shared/ui/kit";
import { t } from "../shared/text/id";
import { isLive, useApplication, useCurrentPeriod, useForm, type Doc } from "./hooks";
import { StepNik } from "./StepNik";
import { StepFamily } from "./StepFamily";
import { StepHome } from "./StepHome";
import { StepPhotos } from "./StepPhotos";
import { StepReview } from "./StepReview";

export interface StepProps {
  step: number;
  go: (n: number) => void;
}

export function Wizard() {
  const { step } = useParams();
  const n = Math.min(6, Math.max(1, Number(step) || 1));
  const nav = useNavigate();
  const appQ = useApplication();
  const periodQ = useCurrentPeriod();
  const form = useForm(periodQ.data?.period.id);
  const app = appQ.app;
  const docsQ = $api.useQuery("get", "/applications/{id}/documents", { params: { path: { id: app?.id ?? "" } } }, { enabled: !!app });

  if (appQ.isLoading || periodQ.isLoading || form.isLoading || (app && docsQ.isLoading)) return <PhonePage><Spinner /></PhonePage>;
  if (!app || (app.status !== "DRAFT" && app.status !== "REVISION")) return <Navigate to="/" replace />;

  const docs: Doc[] = docsQ.data?.documents ?? [];
  const go = (to: number) => nav(to > 6 ? "/status" : `/isi/${Math.max(1, to)}`);
  const props = { app, docs, kinds: form.kinds, consent: form.consent, step: n, go, live: docs.filter(isLive) };
  const body = [<StepNik {...props} />, <StepFamily {...props} />, <StepHome {...props} />, <StepPhotos {...props} house />, <StepPhotos {...props} />, <StepReview {...props} />][n - 1];
  return (
    <PhonePage back={n === 1 ? "/" : `/isi/${n - 1}`} step={{ n, of: 6, name: t.steps[n - 1] }}>
      {body}
    </PhonePage>
  );
}
