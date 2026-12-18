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
      <nav className="flex flex-wrap items-center gap-1 px-5 bg-brand text-on-brand" aria-label="Menu petugas">
        <span className="font-bold text-lg mr-5 py-3.5">{me?.school.name} · {t.appName}</span>
        {links.map((l) => (
          <NavLink key={l.to} to={l.to} className={({ isActive }) => `px-3.5 py-4 no-underline text-on-brand border-b-4 hover:text-on-brand ${isActive ? "border-on-brand font-bold" : "border-transparent"}`}>
            {l.label}
          </NavLink>
        ))}
        <span className="ml-auto flex items-center gap-3">
          {me?.user.full_name}
          <button className="bg-transparent text-on-brand border border-on-brand rounded-lg px-3 py-1.5 cursor-pointer" onClick={() => void signOut()}>{t.signOut}</button>
        </span>
      </nav>
      <main className="p-5 max-w-[1280px] mx-auto">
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
