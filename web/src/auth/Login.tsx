import { useState, type FormEvent } from "react";
import { Link } from "react-router-dom";
import { useSession } from "../shared/session";
import { Button, ErrorBox, TextField } from "../shared/ui/kit";
import { PhonePage, SchoolCall } from "../shared/ui/Phone";
import { $api, fetchClient, toApiError } from "../shared/api/client";
import { t } from "../shared/text/id";
import { digitsOnly } from "../shared/rules";

export function Login({ staff }: { staff: boolean }) {
  const { signIn, firstSignIn, school } = useSession();
  const info = $api.useQuery("get", "/schools/{slug}", { params: { path: { slug: school } } }, { retry: false });
  const [login, setLogin] = useState("");
  const [password, setPassword] = useState("");
  const [code, setCode] = useState("");
  const [first, setFirst] = useState(false);
  const [showPassword, setShowPassword] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>(null);

  async function submit(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      if (first) await firstSignIn(login.trim(), code, password);
      else await signIn(login.trim(), password);
    } catch (err) {
      setError(err);
    } finally {
      setBusy(false);
    }
  }

  const body = (
    <form onSubmit={submit} className="flex-1 flex flex-col gap-3.5 px-4 pt-2 pb-4" style={{ padding: 0 }}>
      <p style={{ fontWeight: 700, margin: 0 }}>{info.data?.name}</p>
      <h1>{first ? t.login.firstSubmit : t.login.title}</h1>
      <TextField
        id="login"
        label={staff ? t.login.idStaff : t.login.id}
        hint={staff ? undefined : t.login.idHint}
        inputMode={staff ? "text" : "numeric"}
        autoComplete="username"
        value={login}
        onChange={(e) => setLogin(staff ? e.target.value : digitsOnly(e.target.value, 20))}
      />
      {first && <TextField id="code" label={t.login.firstCode} autoComplete="one-time-code" value={code} onChange={(e) => setCode(e.target.value)} />}
      <div className="flex flex-col gap-2">
        <div className="flex flex-wrap items-center gap-3" style={{ justifyContent: "space-between" }}>
          <label htmlFor="password">{first ? t.login.newPassword : t.login.password}</label>
          <button type="button" className="min-h-chip px-3 rounded-full border-2 text-sm font-normal cursor-pointer bg-surface border-line" onClick={() => setShowPassword(!showPassword)}>
            {showPassword ? t.hide : t.show}
          </button>
        </div>
        <input id="password" type={showPassword ? "text" : "password"} autoComplete={first ? "new-password" : "current-password"} value={password} onChange={(e) => setPassword(e.target.value)} />
      </div>
      <ErrorBox error={error} />
      <Button type="submit" busy={busy} disabled={!login || !password || (first && !code)} variant="primary">
        {first ? t.login.firstSubmit : t.login.submit}
      </Button>
      {!first && (
        <div className="bg-tint rounded-card px-3 py-2.5 text-base">
          <p style={{ margin: "0 0 10px" }}>
            <strong>{t.login.firstTitle}</strong>
            <br />
            {t.login.firstHint}
          </p>
          <Button variant="secondary" onClick={() => setFirst(true)}>
            {t.login.haveCode}
          </Button>
        </div>
      )}
      <SchoolCall />
      <p style={{ textAlign: "center" }}>
        <Link to={staff ? "/" : "/petugas"}>{staff ? t.login.studentLink : t.login.staffLink}</Link>
      </p>
    </form>
  );
  return <PhonePage>{body}</PhonePage>;
}

export function SecondFactor({ mode }: { mode: "SETUP" | "REQUIRED" }) {
  const { reloadMe, signOut } = useSession();
  const [url, setUrl] = useState<string | null>(null);
  const [qr, setQr] = useState<string | null>(null);
  const [code, setCode] = useState("");
  const [recovery, setRecovery] = useState<string[] | null>(null);
  const [error, setError] = useState<unknown>(null);
  const [busy, setBusy] = useState(false);

  async function start() {
    setError(null);
    const { data, error: e, response } = await fetchClient.POST("/auth/second-factor/setup");
    if (e) return setError(toApiError(e, response.status));
    setUrl(data.otpauth_url);
    const { toDataURL } = await import("./qr");
    setQr(await toDataURL(data.otpauth_url));
  }

  async function send() {
    setBusy(true);
    setError(null);
    try {
      if (mode === "SETUP") {
        const { data, error: e, response } = await fetchClient.POST("/auth/second-factor/confirm", { body: { code } });
        if (e) throw toApiError(e, response.status);
        setRecovery(data.recovery_codes ?? []);
      } else {
        const { error: e, response } = await fetchClient.POST("/auth/second-factor", { body: { code } });
        if (e) throw toApiError(e, response.status);
        reloadMe();
      }
    } catch (err) {
      setError(err);
    } finally {
      setBusy(false);
    }
  }

  if (recovery) {
    return (
      <PhonePage title={t.login.secondFactorSetup}>
        <p>{t.login.recovery}</p>
        <pre className="bg-tint rounded-card px-3 py-2.5 text-base">{recovery.join("\n")}</pre>
        <Button onClick={reloadMe}>{t.login.done}</Button>
      </PhonePage>
    );
  }
  return (
    <PhonePage title={mode === "SETUP" ? t.login.secondFactorSetup : t.login.secondFactor}>
      {mode === "SETUP" && !url && <Button onClick={() => void start()}>{t.login.secondFactorSetup}</Button>}
      {mode === "SETUP" && url && (
        <>
          <p>{t.login.secondFactorScan}</p>
          {qr && <img src={qr} alt="Kode QR untuk aplikasi autentikator" width={220} height={220} />}
        </>
      )}
      {(mode === "REQUIRED" || url) && (
        <>
          <TextField id="code" label={t.login.secondFactor} hint={t.login.secondFactorHint} inputMode="numeric" autoComplete="one-time-code" value={code} onChange={(e) => setCode(e.target.value)} />
          <ErrorBox error={error} />
          <Button busy={busy} disabled={!code} onClick={() => void send()}>
            {t.login.submit}
          </Button>
        </>
      )}
      <Button variant="quiet" onClick={() => void signOut()}>
        {t.signOut}
      </Button>
    </PhonePage>
  );
}
