import { describe, expect, it } from "vitest";
import { exportFilename } from "./export";

describe("exportFilename", () => {
  it("reads a quoted Content-Disposition filename", () => {
    expect(exportFilename('attachment; filename="sales-2026-12-10.csv"', "sales")).toBe(
      "sales-2026-12-10.csv",
    );
  });

  it("reads an unquoted filename", () => {
    expect(exportFilename("attachment; filename=products.csv", "products")).toBe("products.csv");
  });

  it("falls back to an entity and date", () => {
    const today = new Date("2026-12-10T08:00:00Z");
    expect(exportFilename(undefined, "customers", today)).toBe("customers-2026-12-10.csv");
  });
});
