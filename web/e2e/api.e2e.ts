import { expect, test, type APIRequestContext } from "@playwright/test";
import { school, staff } from "./accounts";

async function token(request: APIRequestContext) {
  const res = await request.post("/api/auth/login", { data: { school, login: staff.login, password: staff.password } });
  expect(res.ok()).toBeTruthy();
  return (await res.json()).access_token as string;
}

test("protected routes refuse a request without a token", async ({ request }) => {
  for (const path of ["/api/queue", "/api/users", "/api/visits"]) {
    expect((await request.get(path)).status(), path).toBe(401);
  }
});

test("bad Excel data sent straight to the server is refused row by row", async ({ request }) => {
  const auth = { Authorization: `Bearer ${await token(request)}` };
  const bad = (visit_id: string, answers: Record<string, unknown>) => ({
    visit_id, answers, data_matches: true, findings: "", recommendation: "PROPOSE", visited_at: "2999-01-01T00:00:00Z",
  });
  const res = await request.post("/api/visits/checked", {
    headers: auth,
    data: {
      visits: [
        bad("00000000-0000-4000-8000-000000000001", { not_a_question: "x" }),
        bad("00000000-0000-4000-8000-000000000002", { income: 999999999 }),
        bad("00000000-0000-4000-8000-000000000003", { "=1+1": "formula" }),
      ],
    },
  });
  if (res.ok()) {
    const results = (await res.json()).items as { saved: boolean }[];
    expect(results.length).toBe(3);
    expect(results.every((r) => !r.saved)).toBeTruthy();
  } else {
    expect(res.status()).toBeGreaterThanOrEqual(400);
    expect(res.status()).toBeLessThan(500);
  }
});