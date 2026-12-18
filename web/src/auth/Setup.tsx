import { useState, type FormEvent } from "react";
import { btn } from "../theme/classes";
import { Link } from "react-router-dom";
import { $api, toApiError, fetchClient } from "../shared/api/client";
import { useSession } from "../shared/session";
import { Button, ErrorBox, Field, TextField } from "../shared/ui/kit";
import { PhonePage } from "../shared/ui/Phone";
import { t } from "../shared/text/id";

export function Setup() {
  const { setSchool } = useSession();
  const needed = $api.useQuery("get", "/setup");
  const [v, setV] = useState({ code: "", npsn: "", name: "", slug: "", lat: "", lon: "", time_zone: "Asia/Jakarta", phone: "", admin_name: "", admin_login: "", admin_password: "" });
  const [error, setError] = useState<unknown>(null);
  const [done, setDone] = useState(false);
  const [busy, setBusy] = useState(false);
  const set = (k: keyof typeof v) => (e: { target: { value: string } }) => setV({ ...v, [k]: e.target.value });

  async function submit(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError(null);
    const { error: err, response } = await fetchClient.POST("/setup", {
      body: {
        code: v.code.trim(), npsn: v.npsn.trim(), name: v.name.trim(), slug: v.slug.trim(),
        lat: Number(v.lat.replace(",", ".")), lon: Number(v.lon.replace(",", ".")), time_zone: v.time_zone,
        phone: v.phone.trim() || null, admin_name: v.admin_name.trim(), admin_login: v.admin_login.trim(), admin_password: v.admin_password,
      },
    });
    setBusy(false);
    if (err) return setError(toApiError(err, response.status));
    setSchool(v.slug.trim());
    setDone(true);
  }

  if (needed.data && !needed.data.needed && !done) {
    return <PhonePage title={t.setup.title}><p>Server ini sudah punya sekolah.</p><Link to="/petugas">{t.login.staffLink}</Link></PhonePage>;
  }
  if (done) return <PhonePage title={t.setup.title}><p>{t.setup.done}</p><Link className={btn("primary")} to="/petugas">{t.login.submit}</Link></PhonePage>;

  return (
    <PhonePage title={t.setup.title}>
      <form onSubmit={submit} className="flex-1 flex flex-col gap-3.5 px-4 pt-2 pb-4" style={{ padding: 0 }}>
        <TextField id="code" label={t.setup.code} value={v.code} onChange={set("code")} />
        <TextField id="npsn" label={t.setup.npsn} value={v.npsn} onChange={set("npsn")} />
        <TextField id="name" label={t.setup.name} value={v.name} onChange={set("name")} />
        <TextField id="slug" label={t.setup.slug} value={v.slug} onChange={set("slug")} />
        <TextField id="lat" label={t.setup.lat} inputMode="decimal" value={v.lat} onChange={set("lat")} />
        <TextField id="lon" label={t.setup.lon} inputMode="decimal" value={v.lon} onChange={set("lon")} />
        <Field label={t.setup.zone} htmlFor="zone">
          <select id="zone" value={v.time_zone} onChange={set("time_zone")}>
            <option value="Asia/Jakarta">WIB</option>
            <option value="Asia/Makassar">WITA</option>
            <option value="Asia/Jayapura">WIT</option>
          </select>
        </Field>
        <TextField id="phone" label={t.setup.phone} inputMode="tel" value={v.phone} onChange={set("phone")} />
        <TextField id="adminName" label={t.setup.adminName} value={v.admin_name} onChange={set("admin_name")} />
        <TextField id="adminLogin" label={t.setup.adminLogin} value={v.admin_login} onChange={set("admin_login")} />
        <TextField id="adminPassword" type="password" label={t.setup.adminPassword} value={v.admin_password} onChange={set("admin_password")} />
        <ErrorBox error={error} />
        <Button type="submit" busy={busy}>{t.setup.submit}</Button>
      </form>
    </PhonePage>
  );
}
