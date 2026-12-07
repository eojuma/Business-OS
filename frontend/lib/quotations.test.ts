import { describe, expect, it } from "vitest";

import {
  canConvert,
  canTransition,
  effectiveStatus,
  nextStatuses,
  statusClass,
  statusLabel,
  type Quotation,
} from "./quotations";

function quotation(overrides: Partial<Quotation> = {}): Quotation {
  return {
    id: "q1",
    sale_type: "quotation",
    status: "draft",
    total_amount: 1000,
    discount: 0,
    created_at: "2024-01-01T00:00:00Z",
    ...overrides,
  };
}

const NOW = new Date("2024-06-01T12:00:00Z");

describe("effectiveStatus", () => {
  it("reports expired when a draft is past its validity", () => {
    const q = quotation({ status: "draft", valid_until: "2024-05-01T00:00:00Z" });
    expect(effectiveStatus(q, NOW)).toBe("expired");
  });

  it("reports sent when still valid", () => {
    const q = quotation({ status: "sent", valid_until: "2024-07-01T00:00:00Z" });
    expect(effectiveStatus(q, NOW)).toBe("sent");
  });

  it("honours an explicit effective_status", () => {
    const q = quotation({ status: "sent", effective_status: "accepted" });
    expect(effectiveStatus(q, NOW)).toBe("accepted");
  });

  it("never expires an accepted quotation", () => {
    const q = quotation({ status: "accepted", valid_until: "2020-01-01T00:00:00Z" });
    expect(effectiveStatus(q, NOW)).toBe("accepted");
  });
});

describe("canConvert", () => {
  it("allows non-expired, non-converted quotations", () => {
    expect(canConvert(quotation({ status: "draft" }), NOW)).toBe(true);
  });

  it("blocks expired quotations", () => {
    const q = quotation({ status: "sent", valid_until: "2024-01-01T00:00:00Z" });
    expect(canConvert(q, NOW)).toBe(false);
  });

  it("blocks already-converted quotations", () => {
    expect(canConvert(quotation({ converted_sale_id: "sale-1" }), NOW)).toBe(false);
  });
});

describe("transitions", () => {
  it("only allows forward moves", () => {
    expect(canTransition("draft", "sent")).toBe(true);
    expect(canTransition("sent", "accepted")).toBe(true);
    expect(canTransition("draft", "accepted")).toBe(false);
    expect(canTransition("accepted", "sent")).toBe(false);
  });

  it("suggests the next step from the effective status", () => {
    expect(nextStatuses(quotation({ status: "draft" }), NOW)).toEqual(["sent"]);
    expect(nextStatuses(quotation({ status: "sent" }), NOW)).toEqual(["accepted"]);
    expect(nextStatuses(quotation({ status: "accepted" }), NOW)).toEqual([]);
  });
});

describe("labels", () => {
  it("renders human labels and classes", () => {
    expect(statusLabel("expired")).toBe("Expired");
    expect(statusClass("accepted")).toContain("success");
  });
});
