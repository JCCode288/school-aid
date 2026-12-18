import { useState } from "react";
import { $api } from "../shared/api/client";
import { Button, Check, Choice, ErrorBox, Field, TextField } from "../shared/ui/kit";
import { digitsOnly, parseMoney } from "../shared/rules";
import { inWords, rupiah, groupDigits } from "../shared/format";
import { t } from "../shared/text/id";
import { useInvalidate, type Member, type StepData } from "./hooks";

const blank = (): Member => ({ full_name: "", relation: "SIBLING", employment: "NONE", monthly_income: 0, in_education: false });
const earns = (m: Member) => ["FATHER", "MOTHER", "GUARDIAN"].includes(m.relation);

export function StepFamily({ app, go }: StepData) {
  const invalidate = useInvalidate();
  const save = $api.useMutation("put", "/applications/{id}");
  const [members, setMembers] = useState<Member[]>(() => (app.household?.length ? app.household : [blank()]));
  const [parentStatus, setParentStatus] = useState<string | null>(app.parent_status ?? null);
  const [aid, setAid] = useState<boolean | null>(app.has_social_aid ?? null);
  const [card, setCard] = useState("");
  const [error, setError] = useState<unknown>(null);

  const change = (i: number, patch: Partial<Member>) => setMembers((ms) => ms.map((m, j) => (j === i ? { ...m, ...patch } : m)));
  const parentsTotal = members.filter(earns).reduce((s, m) => s + m.monthly_income, 0);
  const ready = members.every((m) => m.full_name.trim()) && parentStatus && aid !== null && (card === "" || card.length === 16);

  async function next() {
    setError(null);
    try {
      await save.mutateAsync({
        params: { path: { id: app.id } },
        body: { lock_version: app.lock_version, household: members, parent_status: parentStatus, has_social_aid: aid, family_card: card || null },
      });
      await invalidate();
      go(3);
    } catch (e) {
      setError(e);
    }
  }

  return (
    <>
      <h1>{t.family.title}</h1>
      <p className="text-muted-foreground">{t.family.hint}</p>
      <ul className="list-none m-0 p-0 flex flex-col gap-2.5">
        {members.map((m, i) => (
          <li key={i} className="border border-line rounded-card px-4 py-3.5 mb-4 bg-surface" style={{ margin: 0 }}>
            <TextField id={`n${i}`} label={t.family.name} value={m.full_name} onChange={(e) => change(i, { full_name: e.target.value })} readOnly={m.relation === "APPLICANT"} />
            {m.relation === "APPLICANT" ? (
              <p className="text-muted-foreground">{t.relation.APPLICANT}</p>
            ) : (
              <>
                <Field label={t.family.relation} htmlFor={`r${i}`}>
                  <select id={`r${i}`} value={m.relation} onChange={(e) => change(i, { relation: e.target.value })}>
                    {["FATHER", "MOTHER", "GUARDIAN", "SIBLING", "OTHER"].map((r) => (
                      <option key={r} value={r}>{t.relation[r]}</option>
                    ))}
                  </select>
                </Field>
                <Field label={t.family.work} htmlFor={`w${i}`}>
                  <select id={`w${i}`} value={m.employment} onChange={(e) => change(i, { employment: e.target.value })}>
                    {Object.entries(t.employment).map(([k, v]) => (
                      <option key={k} value={k}>{v}</option>
                    ))}
                  </select>
                </Field>
                <TextField
                  id={`i${i}`}
                  label={t.family.income}
                  inputMode="numeric"
                  value={m.monthly_income ? rupiah(m.monthly_income).slice(2) : ""}
                  onChange={(e) => change(i, { monthly_income: parseMoney(e.target.value) })}
                  hint={m.monthly_income ? `${t.family.read} ${inWords(m.monthly_income)} rupiah` : undefined}
                />
              </>
            )}
            <Check checked={m.in_education} onChange={(v) => change(i, { in_education: v })}>{t.family.inSchool}</Check>
            {m.relation !== "APPLICANT" && (
              <Button variant="quiet" onClick={() => setMembers(members.filter((_, j) => j !== i))}>
                {t.family.remove}
              </Button>
            )}
          </li>
        ))}
      </ul>
      <Button variant="secondary" onClick={() => setMembers([...members, blank()])}>
        + {t.family.add}
      </Button>
      <div className="bg-tint rounded-card px-3 py-2.5 text-base">
        {members.length} orang di rumah. {t.family.parentsTotal} <strong>{rupiah(parentsTotal)}</strong> {t.review.month}.
      </div>
      <Choice
        legend={t.family.parents}
        value={parentStatus}
        onChange={setParentStatus}
        options={Object.entries(t.parentStatus).map(([value, label]) => ({ value, label }))}
      />
      <Choice
        legend={t.family.aid}
        columns
        value={aid === null ? null : aid ? "yes" : "no"}
        onChange={(v) => setAid(v === "yes")}
        options={[{ value: "yes", label: t.yes }, { value: "no", label: t.no }]}
      />
      <TextField
        id="kk"
        label={t.family.card}
        hint={app.has_family_card ? "Sudah tersimpan. Isi lagi hanya bila ingin mengubahnya." : t.family.cardHint}
        inputMode="numeric"
        autoComplete="off"
        value={groupDigits(card)}
        onChange={(e) => setCard(digitsOnly(e.target.value))}
      />
      <ErrorBox error={error} />
      <Button busy={save.isPending} disabled={!ready} onClick={() => void next()}>
        {t.next}
      </Button>
    </>
  );
}
