"use client";

import { PageHeader } from "@/components/app-shell";
import { CurrencyConverter } from "@/components/currency-converter";
import { usePermissions } from "@/hooks/usePermissions";
import { PERMISSIONS } from "@/lib/permissions";

export default function CurrencyConverterPage() {
  const { can } = usePermissions();

  if (!can(PERMISSIONS.financeRead)) {
    return (
      <div className="panel p-6 text-sm text-muted">
        Your role does not have access to the currency converter.
      </div>
    );
  }

  return (
    <div>
      <PageHeader
        eyebrow="Finance"
        title="Currency converter"
        description="Convert amounts using live ECB reference rates. Rates refresh every 15 minutes."
      />
      <CurrencyConverter />
    </div>
  );
}
