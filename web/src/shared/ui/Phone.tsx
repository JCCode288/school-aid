import type { ReactNode } from "react";
import { Link } from "react-router-dom";
import { $api } from "../api/client";
import { useSession } from "../session";
import { OfflineBanner } from "./kit";
import { t } from "../text/id";

function useSchoolPhone() {
  const { school } = useSession();
  const q = $api.useQuery("get", "/schools/{slug}", { params: { path: { slug: school } } }, { retry: false });
  return { phone: q.data?.phone ?? null, name: q.data?.name ?? "" };
}

export function PhonePage({ title, back, children, foot, step }: { title?: string; back?: string; children: ReactNode; foot?: ReactNode; step?: { n: number; of: number; name: string } }) {
  const { phone } = useSchoolPhone();
  const { me, signOut } = useSession();
  return (
    <div className="phone">
      <OfflineBanner />
      <header className="phone-top">
        {back ? (
          <Link to={back} className="pill" style={{ background: "transparent", color: "var(--ink)" }}>
            ‹ {t.back}
          </Link>
        ) : (
          <span className="brand">⌂ {t.appName}</span>
        )}
        <span className="row">
          {phone && (
            <a className="pill" href={`tel:${phone.replace(/\s/g, "")}`}>
              ☎ {t.help}
            </a>
          )}
          {me && !back && (
            <button className="pill" onClick={() => void signOut()}>
              {t.signOut}
            </button>
          )}
        </span>
      </header>
      <main className="phone-main">
        {step && (
          <div>
            <div className="stepname">
              Langkah {step.n} dari {step.of}: {step.name}
            </div>
            <div aria-hidden="true" className="stepbar">
              {Array.from({ length: step.of }, (_, i) => (
                <i key={i} className={i < step.n ? "on" : ""} />
              ))}
            </div>
          </div>
        )}
        {title && <h1>{title}</h1>}
        {children}
      </main>
      {foot && <footer className="phone-foot">{foot}</footer>}
    </div>
  );
}

export function SchoolCall() {
  const { phone } = useSchoolPhone();
  if (!phone) return null;
  return (
    <a className="btn btn-secondary" href={`tel:${phone.replace(/\s/g, "")}`}>
      ☎ {t.login.callSchool}
    </a>
  );
}
