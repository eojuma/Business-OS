import { describe, expect, it } from "vitest";
import { cashLinePath, forecastLabel, weeklyNet, type ForecastPoint } from "./forecast";

const series: ForecastPoint[] = Array.from({ length: 14 }, (_, index) => ({
  date: `2026-12-${String(index + 1).padStart(2, "0")}T00:00:00Z`,
  inflow: index === 1 ? 1000 : 0,
  outflow: 10,
  net: index === 1 ? 990 : -10,
  closing_cash: 1000 + index * -10 + (index >= 1 ? 1000 : 0),
}));

describe("forecast helpers", () => {
  it("labels confidence levels", () => {
    expect(forecastLabel("high")).toBe("High confidence");
    expect(forecastLabel("medium")).toBe("Medium confidence");
    expect(forecastLabel("low")).toBe("Low confidence");
  });

  it("builds an SVG line path with one point per day", () => {
    const path = cashLinePath(series, 300, 120);
    expect(path.startsWith("M")).toBe(true);
    expect(path.split("L")).toHaveLength(14);
  });

  it("aggregates weekly net cash flow", () => {
    const weeks = weeklyNet(series);
    expect(weeks).toHaveLength(2);
    expect(weeks[0].net).toBe(930);
    expect(weeks[1].net).toBe(-70);
  });
});
