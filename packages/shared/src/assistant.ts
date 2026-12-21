import type { AssistantHistoryMessage, AssistantPreview } from "./schemas";

export const ZERO_UUID = "00000000-0000-0000-0000-000000000000";

/** True when the assistant preview describes a sale that can be confirmed. */
export function canConfirmPreview(preview: AssistantPreview | null | undefined): boolean {
  if (!preview) return false;
  if (preview.Kind !== "sale" || !preview.Understood) return false;
  if (!preview.ProductID || preview.ProductID === ZERO_UUID) return false;
  return Number.isInteger(preview.Quantity) && preview.Quantity > 0;
}

/** Keeps the same last-8-turn history window the backend applies. */
export function toAssistantHistory(
  entries: ReadonlyArray<{ role: "user" | "assistant"; text: string }>,
): AssistantHistoryMessage[] {
  return entries
    .filter((entry) => entry.text.trim().length > 0)
    .slice(-8)
    .map((entry) => ({ role: entry.role, text: entry.text }));
}

export function assistantHistoryWithMessage(
  entries: ReadonlyArray<{ role: "user" | "assistant"; text: string }>,
  text: string,
): AssistantHistoryMessage[] {
  return toAssistantHistory([...entries, { role: "user", text }]);
}
