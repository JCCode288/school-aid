import { useState } from "react";
import { btn, button, chip } from "../theme/classes";
import { Link, useNavigate } from "react-router-dom";
import { $api } from "../shared/api/client";
import { Button, Check, ErrorBox, Modal, TextField } from "../shared/ui/kit";
import { rupiah } from "../shared/format";
import { t } from "../shared/text/id";
import { useInvalidate, type StepData } from "./hooks";

export function StepReview({ app, consent, live }: StepData) {
  const nav = useNavigate();
  const invalidate = useInvalidate();
  const giveConsent = $api.useMutation("put", "/applications/{id}/consent");
  const submit = $api.useMutation("post", "/applications/{id}/submit");
  const loc = $api.useQuery("get", "/applications/{id}/location", { params: { path: { id: app.id } } });
  const [agree, setAgree] = useState(Boolean(app.consent));
  const [training, setTraining] = useState(app.consent?.allows_training ?? false);
  const [truth, setTruth] = useState(Boolean(app.consent));
  const [name, setName] = useState(app.consent?.guardian_name ?? "");
  const [relation, setRelation] = useState(app.consent?.relation ?? "");
  const [full, setFull] = useState(false);
  const [error, setError] = useState<unknown>(null);

  const members = app.household ?? [];
  const parentsIncome = members.filter((m) => ["FATHER", "MOTHER", "GUARDIAN"].includes(m.relation)).reduce((s, m) => s + m.monthly_income, 0);
  const home = loc.data?.homes?.find((h) => h.source === "FAMILY");
  const houseCount = live.filter((d) => d.type !== "SKTM" && d.type !== "SURVEY_PHOTO").length;
  const sktm = live.some((d) => d.type === "SKTM");
  const ready = agree && truth && name.trim() && relation && consent;

  const rows: [string, string, string][] = [
    [t.review.child, members.find((m) => m.relation === "APPLICANT")?.full_name ?? "", "/isi/1"],
    [t.review.nik, app.nik_last4 ? `…${app.nik_last4}` : t.review.none, "/isi/1"],
    [t.review.people, `${members.length} orang`, "/isi/2"],
    [t.review.income, `${rupiah(parentsIncome)} ${t.review.month}`, "/isi/2"],
    [t.review.house, `${app.housing ? t.housing[app.housing] : ""}${home?.address ? `, ${home.address}` : ""}`, "/isi/3"],
    [t.review.photos, `${houseCount} foto`, "/isi/4"],
    [t.review.sktm, sktm ? t.sktm.uploaded : t.review.none, "/isi/5"],
  ];

  async function send() {
    setError(null);
    try {
      await giveConsent.mutateAsync({
        params: { path: { id: app.id } },
        body: { guardian_name: name.trim(), relation: relation.trim(), text_version: consent!.version, allows_training: training },
      });
      await submit.mutateAsync({ params: { path: { id: app.id } } });
      await invalidate();
      nav("/status", { replace: true });
    } catch (e) {
      setError(e);
    }
  }

  return (
    <>
      <h1>{t.review.title}</h1>
      <div>
        {rows.map(([label, value, to]) => (
          <div key={label} className="flex items-center gap-3 py-2.5 border-b border-line [&>div]:flex-1 [&>div]:min-w-0 [&>div]:text-base [&_small]:block [&_small]:text-muted-foreground [&_small]:text-sm">
            <div>
              <small>{label}</small>
              <strong>{value}</strong>
            </div>
            <Link className={btn("quiet", button.small)} to={to} aria-label={`${t.review.change} ${label}`}>
              {t.review.change}
            </Link>
          </div>
        ))}
      </div>
      {consent && (
        <section>
          <h2>{t.consent.title}</h2>
          <div className="whitespace-pre-wrap max-h-[50dvh] overflow-auto text-sm border-2 border-line rounded-card p-3">{consent.summary}</div>
          <p>
            <button type="button" className="min-h-chip px-3 rounded-full border-2 text-sm font-normal cursor-pointer bg-surface border-line" onClick={() => setFull(true)}>{t.consent.full}</button> <span className="text-muted-foreground">{t.consent.version(consent.version)}</span>
          </p>
          <Check checked={agree} onChange={setAgree}><strong>{t.consent.agree}</strong></Check>
          <Check checked={training} onChange={setTraining}>{t.consent.training}</Check>
          <TextField id="guardian" label={t.consent.name} value={name} onChange={(e) => setName(e.target.value)} />
          <div className="flex flex-wrap gap-1.5">
            {t.consent.relations.map((r) => (
              <button key={r} type="button" className={chip(relation === r)} aria-pressed={relation === r} onClick={() => setRelation(r)}>
                {r}
              </button>
            ))}
          </div>
          <Check checked={truth} onChange={setTruth}>{t.consent.statement}</Check>
          <Modal open={full} title={t.consent.title} onClose={() => setFull(false)}>
            <div className="whitespace-pre-wrap max-h-[50dvh] overflow-auto text-sm border-2 border-line rounded-card p-3">{consent.body}</div>
            <Button variant="secondary" onClick={() => setFull(false)}>{t.back}</Button>
          </Modal>
        </section>
      )}
      <ErrorBox error={error} />
      <Button busy={giveConsent.isPending || submit.isPending} disabled={!ready} onClick={() => void send()}>
        {ready ? t.review.send : t.review.needConsent}
      </Button>
    </>
  );
}
