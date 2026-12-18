import { readFileSync } from "node:fs";
import { expect, test, type APIRequestContext } from "@playwright/test";
import { school, staff, student } from "./accounts";

type Spec = { paths: Record<string, Record<string, { "x-permission"?: string }>> };
const spec = JSON.parse(readFileSync("../server/api/openapi.json", "utf8")) as Spec;
const methods = ["get", "post", "put", "patch", "delete"];
const operations = Object.entries(spec.paths).flatMap(([path, item]) =>
  methods.filter((m) => item[m]).map((m) => ({ method: m.toUpperCase(), path, right: item[m]["x-permission"] ?? "" })),
);

async function session(request: APIRequestContext, who: { login: string; password: string }) {
  const res = await request.post("/api/auth/login", { data: { school, login: who.login, password: who.password } });
  expect(res.ok()).toBeTruthy();
  const headers = { Authorization: `Bearer ${((await res.json()) as { access_token: string }).access_token}` };
  const me = (await (await request.get("/api/me", { headers })).json()) as { rights: Record<string, boolean> };
  return { headers, rights: me.rights ?? {} };
}

const filled = (path: string) => `/api${path.replace(/\{[^}]+\}/g, "00000000-0000-4000-8000-000000000000")}`;
const needsRight = (right: string) => right !== "" && right !== "PUBLIC" && right !== "SIGNED_IN";

for (const [name, who] of [["assessor", staff], ["applicant", student]] as const) {
  test(`every route answers the ${name} as the right matrix says`, async ({ request }) => {
    const { headers, rights } = await session(request, who);
    expect(operations.length).toBeGreaterThan(90);
    expect(Object.keys(rights).length).toBeGreaterThan(0);
    const wrong: string[] = [];
    for (const op of operations.filter((o) => needsRight(o.right))) {
      const url = filled(op.path);
      if (!rights[op.right]) {
        const res = await request.fetch(url, { method: op.method, headers, data: op.method === "GET" ? undefined : {} });
        const code = res.status() === 403 ? ((await res.json()) as { code?: string }).code : "";
        if (res.status() !== 403 || code !== "right_missing") wrong.push(`${op.method} ${op.path} gave ${res.status()}, wanted 403 right_missing`);
      } else if (op.method === "GET") {
        const res = await request.get(url, { headers });
        if (res.status() === 403 || res.status() === 401) wrong.push(`${op.method} ${op.path} refused a person who has ${op.right}`);
      }
    }
    expect(wrong).toEqual([]);
  });
}

test("a token from another school's login is not accepted for a made-up school", async ({ request }) => {
  const res = await request.post("/api/auth/login", { data: { school: "sekolah-tidak-ada", login: staff.login, password: staff.password } });
  expect(res.ok()).toBeFalsy();
});