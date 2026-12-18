import { lazy, Suspense } from "react";
import { Route, Routes } from "react-router-dom";
import { useSession } from "./shared/session";
import { Spinner } from "./shared/ui/kit";
import { Login, SecondFactor } from "./auth/Login";
import { Setup } from "./auth/Setup";
import { Applicant } from "./applicant/Applicant";

const BackOffice = lazy(() => import("./backoffice/BackOffice"));

export function App() {
  const { status, me } = useSession();
  if (status === "loading") return <Spinner />;
  if (status === "out") {
    return (
      <Routes>
        <Route path="/pendaftaran" element={<Setup />} />
        <Route path="/petugas" element={<Login staff />} />
        <Route path="*" element={<Login staff={false} />} />
      </Routes>
    );
  }
  if (me && (me.second_factor === "SETUP" || me.second_factor === "REQUIRED")) return <SecondFactor mode={me.second_factor} />;
  if (me?.is_staff) {
    return (
      <Suspense fallback={<Spinner />}>
        <BackOffice />
      </Suspense>
    );
  }
  return <Applicant />;
}
