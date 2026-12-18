import { NavLink, Navigate, Route, Routes } from "react-router-dom";
import { useSession } from "../shared/session";
import { OfflineBanner } from "../shared/ui/kit";
import { t } from "../shared/text/id";
import { Queue } from "./Queue";
import { Case } from "./Case";
import { Visits, VisitForm } from "./Visits";
import { Approvals } from "./Approvals";
import { Results } from "./Results";
import { Settings } from "./Settings";

export default function BackOffice() {
  const { me, can, signOut } = useSession();
  const links = [
    { to: "/antrean", label: t.office.queue, right: "CASE_CHECK" },
    { to: "/kunjungan", label: t.office.visits, right: "VISIT_RECORD" },
    { to: "/persetujuan", label: t.office.approvals, right: "CASE_CHECK" },
    { to: "/hasil", label: t.office.results, right: "RESULT_EXPORT" },
    { to: "/pengaturan", label: t.office.settings, right: "SETTINGS_MANAGE" },
  ].filter((l) => can(l.right));
  return (
    <div data-layout="office" className="text-base">
      <OfflineBanner />
      <nav className="flex flex-wrap items-center gap-x-1 bg-brand px-4 text-on-brand md:px-5" aria-label="Menu petugas">
        <span className="min-w-0 flex-1 truncate py-3 text-lg font-bold md:mr-5 md:flex-none">{me?.school.name} · {t.appName}</span>
        <span className="order-2 flex items-center gap-3 py-2 md:order-3 md:ml-auto">
          <span className="hidden sm:inline">{me?.user.full_name}</span>
          <button className="cursor-pointer rounded-lg border border-on-brand bg-transparent px-3 py-1.5 text-on-brand" onClick={() => void signOut()}>{t.signOut}</button>
        </span>
        <div className="order-3 -mx-4 flex w-[calc(100%+2rem)] overflow-x-auto px-4 [scrollbar-width:none] md:order-2 md:mx-0 md:w-auto md:overflow-visible md:px-0">
          {links.map((l) => (
            <NavLink key={l.to} to={l.to} className={({ isActive }) => `whitespace-nowrap border-b-4 px-3.5 py-3 text-on-brand no-underline hover:text-on-brand md:py-4 ${isActive ? "border-on-brand font-bold" : "border-transparent"}`}>
              {l.label}
            </NavLink>
          ))}
        </div>
      </nav>
      <main className="mx-auto flex max-w-[1280px] flex-col gap-4 p-3 md:p-5">
        <Routes>
          <Route path="/antrean" element={<Queue />} />
          <Route path="/kasus/:id" element={<Case />} />
          <Route path="/kunjungan" element={<Visits />} />
          <Route path="/kunjungan/:id" element={<VisitForm />} />
          <Route path="/persetujuan" element={<Approvals />} />
          <Route path="/hasil" element={<Results />} />
          <Route path="/pengaturan/*" element={<Settings />} />
          <Route path="*" element={<Navigate to={links[0]?.to ?? "/antrean"} replace />} />
        </Routes>
      </main>
    </div>
  );
}
