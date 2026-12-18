import { useState } from "react";
import { Navigate, useNavigate } from "react-router-dom";
import { $api, toApiError } from "../shared/api/client";
import { useSession } from "../shared/session";
import { Button, ErrorBox, Spinner } from "../shared/ui/kit";
import { PhonePage, SchoolCall } from "../shared/ui/Phone";
import { dateLong } from "../shared/format";
import { t } from "../shared/text/id";
import { useApplication, useCurrentPeriod, useInvalidate } from "./hooks";

export function Home() {
  const { me } = useSession();
  const nav = useNavigate();
  const invalidate = useInvalidate();
  const appQ = useApplication();
  const periodQ = useCurrentPeriod();
  const start = $api.useMutation("post", "/applications");
  const [error, setError] = useState<unknown>(null);

  if (appQ.isLoading || periodQ.isLoading) return <PhonePage><Spinner /></PhonePage>;
  const app = appQ.app;
  const zone = me?.school.time_zone ?? "Asia/Jakarta";

  if (app && app.status !== "DRAFT" && app.status !== "REVISION") return <Navigate to="/status" replace />;
  if (app?.status === "REVISION") return <Navigate to="/status" replace />;

  const period = periodQ.data?.period;
  const open = periodQ.data?.is_open ?? false;

  async function begin() {
    if (!period) return;
    setError(null);
    try {
      if (!app) await start.mutateAsync({ body: { id: crypto.randomUUID(), period_id: period.id } });
      await invalidate();
      nav("/isi/1");
    } catch (e) {
      setError(toApiError(e));
    }
  }

  return (
    <PhonePage
      foot={
        open ? (
          <Button busy={start.isPending} onClick={() => void begin()}>
            {app ? t.home2.continue : t.home2.start}
          </Button>
        ) : undefined
      }
    >
      <div>
        <p className="text-muted-foreground" style={{ margin: 0 }}>{t.home2.parent}</p>
        <h1>{me?.student?.full_name ?? me?.user.full_name}</h1>
      </div>
      {period && (
        <div className="bg-brand text-on-brand rounded-2xl p-5 flex flex-col gap-2.5 [&_h1]:text-on-brand">
          <strong style={{ fontSize: 23 }}>{period.name}</strong>
          <span>
            {t.home2.openUntil}
            <br />
            <strong>{dateLong(period.closes_at, zone)}</strong>
          </span>
        </div>
      )}
      {!open && <div className="bg-tint rounded-card px-3 py-2.5 text-base">{t.home2.closed}</div>}
      <h2 style={{ margin: "4px 0 0" }}>{t.home2.prepare}</h2>
      <ul className="list-none m-0 p-0 flex flex-col gap-2.5">
        {[
          [t.home2.kk, t.home2.kkWhy],
          [t.home2.athome, t.home2.athomeWhy],
          [t.home2.sktm, t.home2.sktmWhy],
        ].map(([a, b]) => (
          <li key={a} className="border-2 border-line rounded-card p-3 flex gap-3 items-center [&>div]:flex-1 [&>div]:min-w-0">
            <div>
              <strong>{a}</strong>
              <br />
              <span className="text-muted-foreground">{b}</span>
            </div>
          </li>
        ))}
      </ul>
      <div className="bg-tint rounded-card px-3 py-2.5 text-base">
        <strong>{t.home2.stop}</strong>
        <br />
        {t.home2.saved}
      </div>
      <ErrorBox error={error} />
      <SchoolCall />
    </PhonePage>
  );
}
