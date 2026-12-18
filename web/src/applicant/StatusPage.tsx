import { useState } from "react";
import { Navigate, useNavigate } from "react-router-dom";
import { $api } from "../shared/api/client";
import { Button, ErrorBox, Modal, Spinner } from "../shared/ui/kit";
import { PhonePage, SchoolCall } from "../shared/ui/Phone";
import { dateLong } from "../shared/format";
import { useSession } from "../shared/session";
import { t } from "../shared/text/id";
import { useApplication, useInvalidate } from "./hooks";

export function StatusPage() {
  const { me } = useSession();
  const nav = useNavigate();
  const invalidate = useInvalidate();
  const appQ = useApplication();
  const app = appQ.app;
  const statusQ = $api.useQuery("get", "/applications/{id}/status", { params: { path: { id: app?.id ?? "" } } }, { enabled: !!app, refetchInterval: 60_000 });
  const withdraw = $api.useMutation("post", "/applications/{id}/withdraw");
  const [ask, setAsk] = useState(false);
  const [error, setError] = useState<unknown>(null);
  const zone = me?.school.time_zone ?? "Asia/Jakarta";
  const name = me?.student?.full_name ?? "";
  const first = name.split(" ")[0];

  if (appQ.isLoading || statusQ.isLoading) return <PhonePage><Spinner /></PhonePage>;
  if (!app || !statusQ.data) return <Navigate to="/" replace />;
  const st = statusQ.data;
  const sent = app.submitted_at ? dateLong(app.submitted_at, zone) : "";
  const decided = st.since ? dateLong(st.since, zone) : "";

  if (app.status === "DRAFT") return <Navigate to="/" replace />;

  if (st.status === "APPROVED") {
    return (
      <PhonePage foot={<SchoolCall />}>
        <div className="bg-brand text-on-brand rounded-2xl p-5 flex flex-col gap-2.5 [&_h1]:text-on-brand">
          <span style={{ fontSize: 48 }}>✓</span>
          <h1>{first} {t.after.approved}</h1>
          <span>{first} {t.after.approvedBody}</span>
        </div>
        <div>
          <h2 style={{ marginTop: 0 }}>{t.after.next}</h2>
          {t.after.nextBody}
        </div>
        <p className="text-muted-foreground">{t.after.decidedOn} {decided}</p>
      </PhonePage>
    );
  }

  if (st.status === "REJECTED") {
    return (
      <PhonePage foot={<SchoolCall />}>
        <h1>{first} {t.after.rejected}</h1>
        {st.reason && (
          <div className="bg-tint rounded-card px-3 py-2.5 text-base">
            <strong>{t.after.reason}</strong>
            <br />
            {st.reason}
          </div>
        )}
        <div>
          <h2 style={{ marginTop: 0 }}>{t.after.whatYouCan}</h2>
          {t.after.talk}
        </div>
        <p className="text-muted-foreground">{t.after.decidedOn} {decided}</p>
      </PhonePage>
    );
  }

  if (st.status === "WITHDRAWN") return <PhonePage title={t.after.withdrawn}><SchoolCall /></PhonePage>;

  if (st.status === "REVISION") {
    return (
      <PhonePage foot={<Button onClick={() => nav("/isi/1")}>{t.after.fix}</Button>}>
        <h1>{t.after.revisionTitle}</h1>
        <div className="bg-tint rounded-card px-3 py-2.5 text-base">
          <strong>{t.after.revisionNote}</strong>
          <br />
          {st.reason ?? "Ada isian yang perlu diperbaiki."}
        </div>
        <SchoolCall />
      </PhonePage>
    );
  }

  const steps = [
    { on: true, title: t.after.sent, body: `${t.after.sentOn} ${sent}` },
    { on: ["VERIFIED", "SURVEYED", "SURVEY", "DECIDING"].includes(st.status), title: t.after.checking, body: t.after.checkingWhy },
    { on: ["SURVEY", "SURVEYED", "DECIDING"].includes(st.status), title: t.after.visit, body: t.after.visitWhy },
    { on: st.status === "DECIDING", title: t.after.decision, body: t.after.decisionWhy },
  ];
  return (
    <PhonePage foot={<Button variant="quiet" onClick={() => setAsk(true)}>{t.after.withdraw}</Button>}>
      <div>
        <h1>{t.status[st.status] ?? t.after.sent}</h1>
        <p className="text-muted-foreground">{t.after.noMore}</p>
      </div>
      <ol className="list-none p-0 m-0 flex flex-col gap-3.5 [&>li]:flex [&>li]:gap-3.5 [&>li]:items-start">
        {steps.map((s) => (
          <li key={s.title}>
            <span className={`size-7 rounded-full border-[3px] border-brand shrink-0 mt-0.5 ${s.on ? "bg-brand" : ""}`} />
            <span>
              <strong>{s.title}</strong>
              <br />
              <span className="text-muted-foreground">{s.body}</span>
            </span>
          </li>
        ))}
      </ol>
      <p className="text-muted-foreground">{t.after.keepOpen}</p>
      <ErrorBox error={error} />
      <Modal open={ask} title={t.after.withdraw} onClose={() => setAsk(false)}>
        <p>{t.after.withdrawAsk}</p>
        <div className="flex flex-wrap items-center gap-3">
          <Button variant="secondary" onClick={() => setAsk(false)}>{t.cancel}</Button>
          <Button
            variant="danger"
            busy={withdraw.isPending}
            onClick={async () => {
              try {
                await withdraw.mutateAsync({ params: { path: { id: app.id } } });
                await invalidate();
                setAsk(false);
              } catch (e) {
                setError(e);
                setAsk(false);
              }
            }}
          >
            {t.after.withdraw}
          </Button>
        </div>
      </Modal>
    </PhonePage>
  );
}
