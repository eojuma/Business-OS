import { PERMISSIONS, can, type Permission } from "@business-os/shared";

export type MobileTab = {
  name: "index" | "inventory" | "sales" | "assistant" | "account";
  href: "/" | "/inventory" | "/sales" | "/assistant" | "/account";
  label: string;
  icon: "grid-outline" | "cube-outline" | "cart-outline" | "sparkles-outline" | "person-circle-outline";
  permission: Permission;
};

export const MOBILE_TABS: MobileTab[] = [
  {
    name: "index",
    href: "/",
    label: "Dashboard",
    icon: "grid-outline",
    permission: PERMISSIONS.analyticsRead,
  },
  {
    name: "inventory",
    href: "/inventory",
    label: "Inventory",
    icon: "cube-outline",
    permission: PERMISSIONS.inventoryRead,
  },
  {
    name: "sales",
    href: "/sales",
    label: "Sale",
    icon: "cart-outline",
    permission: PERMISSIONS.salesCreate,
  },
  {
    name: "assistant",
    href: "/assistant",
    label: "Assistant",
    icon: "sparkles-outline",
    permission: PERMISSIONS.assistantUse,
  },
  {
    name: "account",
    href: "/account",
    label: "Account",
    icon: "person-circle-outline",
    permission: PERMISSIONS.accountSelf,
  },
];

export function visibleMobileTabs(role: string | null | undefined): MobileTab[] {
  return MOBILE_TABS.filter((tab) => can(role, tab.permission));
}

/** First tab the signed-in role may open; Account is always permitted. */
export function firstPermittedMobilePath(role: string | null | undefined): string {
  return visibleMobileTabs(role)[0]?.href ?? "/account";
}
