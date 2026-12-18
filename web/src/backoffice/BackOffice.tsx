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
    <div className="office">
      <OfflineBanner />
      <nav className="office-bar" aria-label="Menu petugas">
        <span className="brand">{me?.school.name} · {t.appName}</span>
        {links.map((l) => (
          <NavLink key={l.to} to={l.to} className={({ isActive }) => (isActive ? "active" : "")}>
            {l.label}
          </NavLink>
        ))}
        <span className="who">
          {me?.user.full_name}
          <button onClick={() => void signOut()}>{t.signOut}</button>
        </span>
      </nav>
      <main className="office-main">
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
