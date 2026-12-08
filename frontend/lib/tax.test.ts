import { describe, expect, it } from "vitest";
import { computeTaxLine, formatTaxRate } from "./tax";

describe("tax presentation", () => {
  it("formats basis-point rates", () => {
    expect(formatTaxRate(1600)).toBe("16%");
    expect(formatTaxRate(1650)).toBe("16.50%");
    expect(formatTaxRate(0)).toBe("0%");
  });

  it("adds exclusive tax per line", () => {
    expect(computeTaxLine(1000, 1, 1600, false)).toEqual({ net: 1000, tax: 160, gross: 1160 });
    expect(computeTaxLine(333, 3, 1600, false)).toEqual({ net: 999, tax: 160, gross: 1159 });
  });

  it("extracts inclusive tax per line", () => {
    expect(computeTaxLine(1160, 1, 1600, true)).toEqual({ net: 1000, tax: 160, gross: 1160 });
    expect(computeTaxLine(1000, 1, 1600, true)).toEqual({ net: 862, tax: 138, gross: 1000 });
  });

  it("keeps zero-rate lines untouched", () => {
    expect(computeTaxLine(1250, 2, 0, true)).toEqual({ net: 2500, tax: 0, gross: 2500 });
  });
});
