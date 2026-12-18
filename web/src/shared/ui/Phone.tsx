import type { ReactNode } from "react";
import { btn } from "../../theme/classes";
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
    <div data-layout="phone" className="max-w-[480px] mx-auto min-h-dvh flex flex-col text-base">
      <OfflineBanner />
      <header className="flex flex-nowrap items-center justify-between gap-2 px-3 pt-2 pb-1">
        {back ? (
          <Link to={back} className="flex items-center gap-2 min-h-10 px-2.5 rounded-[10px] bg-tint font-bold text-sm text-brand no-underline border-0 cursor-pointer whitespace-nowrap">
            ‹ {t.back}
          </Link>
        ) : (
          <span className="font-bold text-lg text-brand whitespace-nowrap">⌂ {t.appName}</span>
        )}
        <span className="flex flex-wrap items-center gap-3">
          {phone && (
            <a className="flex items-center gap-2 min-h-10 px-2.5 rounded-[10px] bg-tint font-bold text-sm text-brand no-underline border-0 cursor-pointer whitespace-nowrap" href={`tel:${phone.replace(/\s/g, "")}`}>
              ☎ {t.help}
            </a>
          )}
          {me && !back && (
            <button className="flex items-center gap-2 min-h-10 px-2.5 rounded-[10px] bg-tint font-bold text-sm text-brand no-underline border-0 cursor-pointer whitespace-nowrap" onClick={() => void signOut()}>
              {t.signOut}
            </button>
          )}
        </span>
      </header>
      <main className="flex-1 flex flex-col gap-3.5 px-4 pt-2 pb-4">
        {step && (
          <div>
            <div className="text-sm font-bold text-brand mb-2">
              Langkah {step.n} dari {step.of}: {step.name}
            </div>
            <div aria-hidden="true" className="flex gap-1.5">
              {Array.from({ length: step.of }, (_, i) => (
                <i key={i} className={`flex-1 h-2 rounded-full ${i < step.n ? "bg-brand" : "bg-line"}`} />
              ))}
            </div>
          </div>
        )}
        {title && <h1>{title}</h1>}
        {children}
      </main>
      {foot && <footer className="sticky bottom-0 flex flex-col gap-3 px-4 pt-2.5 pb-4 border-t border-line bg-surface">{foot}</footer>}
    </div>
  );
}

export function SchoolCall() {
  const { phone } = useSchoolPhone();
  if (!phone) return null;
  return (
    <a className={btn("secondary")} href={`tel:${phone.replace(/\s/g, "")}`}>
      ☎ {t.login.callSchool}
    </a>
  );
}
