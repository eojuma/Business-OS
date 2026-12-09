import { describe, expect, it } from "vitest";
import {
  gradeLabel,
  scoreText,
  scoreTone,
  trendMonthLabel,
  trendRejectedShare,
  type ScoreTrend,
} from "./supplier-scorecard";

describe("supplier scorecard helpers", () => {
  it("formats score percentages and missing data", () => {
    expect(scoreText(92.46)).toBe("92.5%");
    expect(scoreText(0)).toBe("0.0%");
    expect(scoreText(null)).toBe("No data");
    expect(scoreText(undefined)).toBe("No data");
  });

  it("maps scores to tones", () => {
    expect(scoreTone(90)).toBe("success");
    expect(scoreTone(85)).toBe("success");
    expect(scoreTone(84.9)).toBe("warning");
    expect(scoreTone(70)).toBe("warning");
    expect(scoreTone(69.9)).toBe("danger");
    expect(scoreTone(null)).toBe("muted");
  });

  it("labels grades", () => {
    expect(gradeLabel("A")).toBe("Excellent");
    expect(gradeLabel("B")).toBe("Reliable");
    expect(gradeLabel("C")).toBe("Watch");
    expect(gradeLabel("D")).toBe("At risk");
    expect(gradeLabel("")).toBe("Not rated");
  });

  it("formats trend months without timezone drift", () => {
    expect(trendMonthLabel("2026-01")).toBe("Jan 2026");
    expect(trendMonthLabel("2026-12")).toBe("Dec 2026");
    expect(trendMonthLabel("invalid")).toBe("invalid");
  });

  it("renders rejected unit shares", () => {
    const trend = { ordered_units: 12, rejected_units: 3 } as ScoreTrend;
    expect(trendRejectedShare(trend)).toBe("3 of 12");
    expect(trendRejectedShare({ ...trend, ordered_units: 0 })).toBe("—");
  });
});
