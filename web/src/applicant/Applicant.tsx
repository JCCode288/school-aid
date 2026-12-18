import { Navigate, Route, Routes } from "react-router-dom";
import { Home } from "./Home";
import { Wizard } from "./Wizard";
import { StatusPage } from "./StatusPage";

export function Applicant() {
  return (
    <Routes>
      <Route path="/isi/:step" element={<Wizard />} />
      <Route path="/status" element={<StatusPage />} />
      <Route path="/" element={<Home />} />
      <Route path="*" element={<Navigate to="/" replace />} />
    </Routes>
  );
}
