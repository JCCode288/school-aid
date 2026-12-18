import { describe, expect, it } from "vitest";
import { dateLong, decimal, groupDigits, inWords, rupiah, timeShort } from "./format";
import { answerProblem, digitsOnly, inIndonesia, isoDate, nikProblem, parseMoney } from "./rules";

describe("format", () => {
  it("writes money, decimals, dates and times the Indonesian way", () => {
    expect(rupiah(2400000)).toBe("Rp2.400.000");
    expect(decimal(83.75)).toBe("83,75");
    expect(dateLong("2026-12-18T05:00:00Z", "Asia/Jakarta")).toBe("18 Desember 2026");
    expect(timeShort("2026-12-18T07:30:00Z", "Asia/Jakarta")).toBe("14.30 WIB");
    expect(timeShort("2026-12-18T07:30:00Z", "Asia/Makassar")).toBe("15.30 WITA");
    expect(timeShort("2026-12-18T07:30:00Z", "Asia/Jayapura")).toBe("16.30 WIT");
  });

  it("uses the school's time zone for the date", () => {
    expect(dateLong("2026-12-31T20:00:00Z", "Asia/Jakarta")).toBe("1 Januari 2027");
    expect(dateLong("2026-12-31T20:00:00Z", "Asia/Jayapura")).toBe("1 Januari 2027");
    expect(dateLong("2026-12-31T16:00:00Z", "Asia/Jakarta")).toBe("31 Desember 2026");
  });

  it("reads an amount aloud", () => {
    expect(inWords(2400000)).toBe("dua juta empat ratus ribu");
    expect(inWords(1500000)).toBe("satu juta lima ratus ribu");
    expect(inWords(0)).toBe("nol");
  });

  it("groups digits by four", () => {
    expect(groupDigits("9901011501100001")).toBe("9901 0115 0110 0001");
  });
});

describe("rules", () => {
  it("accepts a NIK of 16 digits, with spaces, and refuses others", () => {
    expect(nikProblem("9901 0115 0110 0001")).toBeNull();
    expect(nikProblem("990101150110000")).toBe("format");
    expect(digitsOnly("99a01-0115 0110 0001 99")).toBe("9901011501100001");
  });

  it("parses money and checks positions inside Indonesia", () => {
    expect(parseMoney("Rp 2.400.000")).toBe(2400000);
    expect(inIndonesia(-7.25, 110.4)).toBe(true);
    expect(inIndonesia(110.4, -7.25)).toBe(false);
  });

  it("checks dates strictly", () => {
    expect(isoDate("2027-02-29")).toBeNull();
    expect(isoDate("2027-02-28")).toBe("2027-02-28");
  });

  it("applies the same answer rules as the server", () => {
    const q = { code: "X", kind: "NUMBER" as const, options: [], is_required: true };
    expect(answerProblem(q, "abc")).toBe("number_expected");
    expect(answerProblem(q, -1)).toBe("number_out_of_range");
    expect(answerProblem(q, null)).toBe("required");
    expect(answerProblem({ ...q, kind: "CHOICE", options: ["a"] }, "b")).toBe("choice_not_allowed");
    expect(answerProblem({ ...q, kind: "YES_NO" }, "ya")).toBe("yes_no_expected");
  });
});
