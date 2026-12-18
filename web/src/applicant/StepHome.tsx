import { useState } from "react";
import { $api, list } from "../shared/api/client";
import { Button, Choice, ErrorBox, Field, TextField } from "../shared/ui/kit";
import { MapPin, type Pin } from "../shared/ui/MapPin";
import { inIndonesia } from "../shared/rules";
import { t } from "../shared/text/id";
import { useInvalidate, type StepData } from "./hooks";

type GpsResult = { pin: Pin; accuracy: number } | { denied: "PERMISSION_DENIED" | "UNAVAILABLE" };

function readPosition(): Promise<GpsResult> {
  return new Promise((resolve) => {
    if (!navigator.geolocation) return resolve({ denied: "UNAVAILABLE" });
    navigator.geolocation.getCurrentPosition(
      (p) => resolve({ pin: { lat: p.coords.latitude, lon: p.coords.longitude }, accuracy: p.coords.accuracy }),
      (e) => resolve({ denied: e.code === 1 ? "PERMISSION_DENIED" : "UNAVAILABLE" }),
      { enableHighAccuracy: true, timeout: 15000, maximumAge: 0 },
    );
  });
}

export function StepHome({ app, go }: StepData) {
  const invalidate = useInvalidate();
  const loc = $api.useQuery("get", "/applications/{id}/location", { params: { path: { id: app.id } } });
  const villages = $api.useQuery("get", "/villages");
  const saveApp = $api.useMutation("put", "/applications/{id}");
  const reading = $api.useMutation("post", "/applications/{id}/readings");
  const home = $api.useMutation("put", "/applications/{id}/home");

  const saved = loc.data?.homes?.find((h) => h.source === "FAMILY");
  const [housing, setHousing] = useState<string | null>(app.housing ?? null);
  const [village, setVillage] = useState(saved?.village_code ?? "");
  const [address, setAddress] = useState(saved?.address ?? "");
  const [pin, setPin] = useState<Pin | null>(saved?.lat != null && saved.lon != null ? { lat: saved.lat, lon: saved.lon } : null);
  const [accuracy, setAccuracy] = useState<number | null>(saved?.accuracy_m ?? null);
  const [method, setMethod] = useState<"PHONE_GPS" | "MAP_PIN">((saved?.method as "PHONE_GPS" | "MAP_PIN") ?? "MAP_PIN");
  const [gps, setGps] = useState<"idle" | "wait" | "denied" | "weak">("idle");
  const [error, setError] = useState<unknown>(null);
  const [hydrated, setHydrated] = useState(false);

  if (saved && !hydrated && !village) {
    setHydrated(true);
    setVillage(saved.village_code);
    setAddress(saved.address ?? "");
    if (saved.lat != null && saved.lon != null) setPin({ lat: saved.lat, lon: saved.lon });
  }

  async function useGps() {
    setGps("wait");
    const r = await readPosition();
    if ("denied" in r) {
      setGps("denied");
      await reading.mutateAsync({ params: { path: { id: app.id } }, body: { purpose: "FORM_OPENED", permission: "DENIED", raw: { reason: r.denied } } }).catch(() => undefined);
      return;
    }
    setPin(r.pin);
    setAccuracy(r.accuracy);
    setMethod("PHONE_GPS");
    setGps(r.accuracy > 100 ? "weak" : "idle");
    await reading.mutateAsync({ params: { path: { id: app.id } }, body: { purpose: "HOME_PIN", permission: "GRANTED", point: r.pin, accuracy_m: r.accuracy, raw: null } }).catch(() => undefined);
  }

  const ready = housing && village && address.trim() && pin && inIndonesia(pin.lat, pin.lon);

  async function next() {
    setError(null);
    try {
      await saveApp.mutateAsync({ params: { path: { id: app.id } }, body: { lock_version: app.lock_version, housing } });
      await home.mutateAsync({ params: { path: { id: app.id } }, body: { village_code: village, address, point: pin, accuracy_m: method === "PHONE_GPS" ? accuracy : null, method } });
      await invalidate();
      go(4);
    } catch (e) {
      setError(e);
    }
  }

  return (
    <>
      <Choice
        legend={t.home.title}
        value={housing}
        onChange={setHousing}
        options={[
          { value: "RENTED", label: "Menyewa", hint: "Mengontrak atau kos" },
          { value: "SHARED", label: "Menumpang", hint: "Di rumah saudara atau orang lain" },
          { value: "OWNED", label: "Milik sendiri", hint: "Rumah milik keluarga kami" },
        ]}
      />
      <h2 style={{ margin: "8px 0 0" }}>{t.home.where}</h2>
      <Field label={t.home.village} htmlFor="village">
        <select id="village" value={village} onChange={(e) => setVillage(e.target.value)}>
          <option value="">—</option>
          {list(villages.data).map((v) => (
            <option key={v.code} value={v.code}>{v.name}</option>
          ))}
        </select>
      </Field>
      <TextField id="address" label={t.home.address} value={address} onChange={(e) => setAddress(e.target.value)} />
      <div className="bg-tint rounded-card px-3 py-2.5 text-base">
        <strong>{t.home.permissionTitle}</strong>
        <br />
        {t.home.permissionBody}
      </div>
      <Button variant="secondary" busy={gps === "wait"} onClick={() => void useGps()}>
        {t.home.useGps}
      </Button>
      {gps === "denied" && <div className="bg-tint rounded-card px-3 py-2.5 text-base">{t.home.gpsDenied}</div>}
      {gps === "weak" && <div className="bg-tint rounded-card px-3 py-2.5 text-base">{t.home.gpsWeak}</div>}
      <p style={{ margin: 0, fontWeight: 700 }}>{t.home.confirm}</p>
      <MapPin
        value={pin}
        onChange={(p) => {
          setPin(p);
          setMethod("MAP_PIN");
          setAccuracy(null);
        }}
      />
      <ErrorBox error={error} />
      <Button busy={saveApp.isPending || home.isPending} disabled={!ready} onClick={() => void next()}>
        {t.next}
      </Button>
    </>
  );
}
