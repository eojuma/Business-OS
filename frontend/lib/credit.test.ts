import { describe, expect, it } from "vitest";

import { agingBucketLabel, creditSignal, daysOverdue, needsCreditOverride } from "./credit";

describe("creditSignal", () => {
  it("flags a hold regardless of limit", () => {
    expect(creditSignal({ credit_limit: 1000, balance: 0, credit_hold: true }, 10)).toBe("hold");
  });

  it("flags over-limit credit", () => {
    expect(creditSignal({ credit_limit: 1000, balance: 900 }, 200)).toBe("over_limit");
  });

  it("allows credit within the limit", () => {
    expect(creditSignal({ credit_limit: 1000, balance: 500 }, 400)).toBe("ok");
  });

  it("needs override only when not ok", () => {
    expect(needsCreditOverride({ credit_limit: 1000, balance: 0 }, 500)).toBe(false);
    expect(needsCreditOverride({ credit_limit: 1000, balance: 0, credit_hold: true }, 500)).toBe(true);
  });
});

describe("daysOverdue", () => {
  it("counts whole days past due", () => {
    const now = new Date("2024-02-10T12:00:00Z");
    expect(daysOverdue("2024-02-01T00:00:00Z", now)).toBe(9);
  });

  it("is zero when not yet due", () => {
    const now = new Date("2024-02-10T12:00:00Z");
    expect(daysOverdue("2024-03-01T00:00:00Z", now)).toBe(0);
  });
});

describe("agingBucketLabel", () => {
  it("labels buckets", () => {
    expect(agingBucketLabel("days_90_plus")).toBe("90+ days");
  });
});
