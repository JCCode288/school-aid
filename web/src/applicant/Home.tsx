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
        <p className="muted" style={{ margin: 0 }}>{t.home2.parent}</p>
        <h1>{me?.student?.full_name ?? me?.user.full_name}</h1>
      </div>
      {period && (
        <div className="hero">
          <strong style={{ fontSize: 23 }}>{period.name}</strong>
          <span>
            {t.home2.openUntil}
            <br />
            <strong>{dateLong(period.closes_at, zone)}</strong>
          </span>
        </div>
      )}
      {!open && <div className="panel">{t.home2.closed}</div>}
      <h2 style={{ margin: "4px 0 0" }}>{t.home2.prepare}</h2>
      <ul className="list">
        {[
          [t.home2.kk, t.home2.kkWhy],
          [t.home2.athome, t.home2.athomeWhy],
          [t.home2.sktm, t.home2.sktmWhy],
        ].map(([a, b]) => (
          <li key={a} className="box">
            <div>
              <strong>{a}</strong>
              <br />
              <span className="muted">{b}</span>
            </div>
          </li>
        ))}
      </ul>
      <div className="panel">
        <strong>{t.home2.stop}</strong>
        <br />
        {t.home2.saved}
      </div>
      <ErrorBox error={error} />
      <SchoolCall />
    </PhonePage>
  );
}
