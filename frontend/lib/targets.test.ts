import { describe, expect, it } from "vitest";

import {
  currentTargetMonth,
  formatTargetMonth,
  formatTargetPercent,
  progressBarWidth,
  targetAmountInput,
  targetAmountToCents,
  targetLabel,
  targetStatusLabel,
  validateTargetDraft,
} from "./targets";

describe("target month helpers", () => {
  it("uses the UTC month for the default month", () => {
    expect(currentTargetMonth(new Date("2026-12-31T23:30:00-05:00"))).toBe("2027-01");
    expect(currentTargetMonth(new Date("2026-12-01T00:00:00Z"))).toBe("2026-12");
  });

  it("formats a target month without timezone drift", () => {
    expect(formatTargetMonth("2026-01")).toBe("January 2026");
    expect(formatTargetMonth("2026-12")).toBe("December 2026");
    expect(formatTargetMonth("bad")).toBe("bad");
  });
});

describe("target labels and progress", () => {
  it("labels each scope", () => {
    expect(targetLabel({ scope: "business" })).toBe("All sales");
    expect(targetLabel({ scope: "product", product_name: "Juice" })).toBe("Juice");
    expect(targetLabel({ scope: "product" })).toBe("Product");
    expect(targetLabel({ scope: "category", category: "Drinks" })).toBe("Category: Drinks");
  });

  it("labels status values", () => {
    expect(targetStatusLabel("in_progress")).toBe("In progress");
    expect(targetStatusLabel("threshold_reached")).toBe("Threshold reached");
    expect(targetStatusLabel("achieved")).toBe("Achieved");
  });

  it("formats percentages and clamps progress bar width", () => {
    expect(formatTargetPercent(72)).toBe("72%");
    expect(formatTargetPercent(33.33)).toBe("33.33%");
    expect(formatTargetPercent(125.5)).toBe("125.5%");
    expect(progressBarWidth(-10)).toBe(0);
    expect(progressBarWidth(45.5)).toBe(45.5);
    expect(progressBarWidth(180)).toBe(100);
  });

  it("converts and validates target amounts and thresholds", () => {
    expect(targetAmountToCents("125.50")).toBe(12550);
    expect(targetAmountToCents("0")).toBeNull();
    expect(targetAmountToCents("-1")).toBeNull();
    expect(targetAmountInput(12550)).toBe("125.50");
    expect(validateTargetDraft({ amount: "1000", threshold: "80" })).toEqual({
      amountCents: 100000,
      thresholdPercent: 80,
    });
    expect(validateTargetDraft({ amount: "1000", threshold: "0" }).error).toMatch(/1 and 100/);
    expect(validateTargetDraft({ amount: "1000", threshold: "80.5" }).error).toMatch(/whole number/);
    expect(validateTargetDraft({ amount: "0", threshold: "80" }).error).toMatch(/greater than zero/);
  });
});
