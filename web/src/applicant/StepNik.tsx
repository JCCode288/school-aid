import { useState } from "react";
import { $api, toApiError } from "../shared/api/client";
import { Button, ErrorBox, TextField } from "../shared/ui/kit";
import { digitsOnly, nikProblem } from "../shared/rules";
import { groupDigits } from "../shared/format";
import { useSession } from "../shared/session";
import { t } from "../shared/text/id";
import { useInvalidate, type StepData } from "./hooks";

export function StepNik({ app, go }: StepData) {
  const { me } = useSession();
  const invalidate = useInvalidate();
  const [nik, setNik] = useState("");
  const [error, setError] = useState<unknown>(null);
  const [used, setUsed] = useState(false);
  const check = $api.useMutation("post", "/applications/{id}/nik-check");
  const save = $api.useMutation("put", "/applications/{id}/nik");

  const stored = app.nik_last4 && nik === "";
  const complete = nik.length === 16;

  async function next(skip: boolean) {
    setError(null);
    setUsed(false);
    try {
      if (!skip && !stored) {
        if (nikProblem(nik)) throw toApiError({ code: "nik_format" });
        const c = await check.mutateAsync({ params: { path: { id: app.id } }, body: { nik } });
        if (c.used_in_period) return setUsed(true);
        await save.mutateAsync({ params: { path: { id: app.id } }, body: { nik } });
      } else if (skip) {
        await save.mutateAsync({ params: { path: { id: app.id } }, body: { nik: null } });
      }
      await invalidate();
      go(2);
    } catch (e) {
      setError(e);
    }
  }

  return (
    <>
      <h1>{t.nik.title.replace("anak", me?.student?.full_name.split(" ")[0] ?? "anak")}</h1>
      <p className="text-muted-foreground">{t.nik.hint}</p>
      {stored && (
        <div className="bg-tint rounded-card px-3 py-2.5 text-base">
          NIK tersimpan, berakhiran <strong>…{app.nik_last4}</strong>. Isi di bawah hanya bila ingin mengubahnya.
        </div>
      )}
      <TextField
        id="nik"
        label={t.nik.label}
        inputMode="numeric"
        autoComplete="off"
        value={groupDigits(nik)}
        onChange={(e) => setNik(digitsOnly(e.target.value))}
      />
      {complete ? <strong>✓ {t.nik.complete}</strong> : nik.length > 0 && <strong>{t.nik.left(16 - nik.length)}</strong>}
      {used && <div className="bg-tint border-2 border-brand rounded-card px-3 py-2.5 my-2.5 text-base" role="alert">{t.nik.used}</div>}
      <ErrorBox error={error} />
      <Button busy={check.isPending || save.isPending} disabled={!stored && !complete} onClick={() => void next(false)}>
        {t.next}
      </Button>
      <Button variant="secondary" onClick={() => void next(true)}>
        {t.nik.skip}
      </Button>
    </>
  );
}
