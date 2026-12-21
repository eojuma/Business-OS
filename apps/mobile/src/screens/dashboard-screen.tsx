import React, { useCallback, useMemo } from "react";
import { StyleSheet, Text, View } from "react-native";
import { router, type Href } from "expo-router";
import { Ionicons } from "@expo/vector-icons";
import {
  PERMISSIONS,
  formatCount,
  formatMoney,
  type Overview,
} from "@business-os/shared";
import { endpoints } from "@/lib/endpoints";
import { useAuth } from "@/hooks/useAuth";
import { usePermissions } from "@/hooks/usePermissions";
import { useResource } from "@/hooks/useResource";
import { useNetworkStatus } from "@/hooks/useNetworkStatus";
import {
  AppButton,
  Badge,
  Card,
  OfflineBanner,
  PermissionDenied,
  Screen,
  ScreenHeader,
  SectionLabel,
  StateView,
} from "@/components/ui";
import { useTheme } from "@/theme/theme-provider";
import { spacing, typography } from "@/theme/tokens";

function greeting(): string {
  const hour = new Date().getHours();
  if (hour < 12) return "Good morning";
  if (hour < 17) return "Good afternoon";
  return "Good evening";
}

function MetricCard({
  label,
  value,
  note,
  icon,
  tone = "primary",
}: {
  label: string;
  value: string;
  note?: string;
  icon: React.ComponentProps<typeof Ionicons>["name"];
  tone?: "primary" | "warning" | "danger";
}) {
  const { colors } = useTheme();
  const toneColor =
    tone === "warning"
      ? colors.warning
      : tone === "danger"
        ? colors.danger
        : colors.primary;
  return (
    <Card style={styles.metricCard}>
      <View style={styles.metricTop}>
        <Text style={[styles.metricLabel, { color: colors.muted }]}>{label}</Text>
        <Ionicons name={icon} size={18} color={toneColor} />
      </View>
      <Text
        accessibilityLabel={`${label}: ${value}`}
        style={[styles.metricValue, { color: colors.foreground }]}
      >
        {value}
      </Text>
      {note ? (
        <Text style={[styles.metricNote, { color: toneColor }]}>{note}</Text>
      ) : null}
    </Card>
  );
}

export function DashboardScreen() {
  const { colors } = useTheme();
  const { user } = useAuth();
  const { can } = usePermissions();
  const offline = useNetworkStatus();
  const canView = can(PERMISSIONS.analyticsRead);
  const canSell = can(PERMISSIONS.salesCreate);
  const canSeeInventory = can(PERMISSIONS.inventoryRead);
  const canUseAssistant = can(PERMISSIONS.assistantUse);

  const load = useCallback((signal?: AbortSignal) => endpoints.overview(signal), []);
  const resource = useResource<Overview>(load, { enabled: canView });

  const data = resource.data;
  const quiet = useMemo(
    () => Boolean(data && data.sale_count === 0 && data.revenue === 0),
    [data],
  );

  if (!canView) {
    return (
      <Screen>
        <ScreenHeader eyebrow="Overview" title="Dashboard" />
        <PermissionDenied message="Your role does not have access to the business overview." />
      </Screen>
    );
  }

  return (
    <Screen refreshing={resource.refreshing} onRefresh={resource.refresh}>
      <ScreenHeader
        eyebrow={greeting()}
        title={user?.name ? `Hello, ${user.name.split(" ")[0]}` : "Dashboard"}
        subtitle="A 30-day view of revenue, profit, stock and credit."
        right={
          data?.low_stock_count ? (
            <Badge label={`${data.low_stock_count} low`} tone="warning" />
          ) : undefined
        }
      />
      {offline || resource.networkError ? <OfflineBanner /> : null}

      {resource.loading && !data ? (
        <StateView kind="loading" title="Loading your business overview" />
      ) : resource.error && !data ? (
        <StateView
          kind={resource.networkError ? "offline" : "error"}
          title={resource.networkError ? "You are offline" : "Unable to load overview"}
          message={resource.error}
          actionLabel="Try again"
          onAction={resource.reload}
        />
      ) : data ? (
        <>
          <View style={styles.grid}>
            <MetricCard
              label="Revenue (30 days)"
              value={formatMoney(data.revenue)}
              note={`${formatCount(data.sale_count)} transactions`}
              icon="cash-outline"
            />
            <MetricCard
              label="Net profit"
              value={formatMoney(data.profit)}
              note="After product costs"
              icon="trending-up-outline"
            />
            <MetricCard
              label="Low stock"
              value={formatCount(data.low_stock_count)}
              note={data.low_stock_count > 0 ? "Needs attention" : "Stock healthy"}
              icon="warning-outline"
              tone={data.low_stock_count > 0 ? "warning" : "primary"}
            />
            <MetricCard
              label="Receivables"
              value={formatMoney(data.customer_credit)}
              note="Customer credit owed"
              icon="card-outline"
              tone={data.customer_credit > 0 ? "warning" : "primary"}
            />
          </View>

          <Card style={styles.detailCard}>
            <SectionLabel>More numbers</SectionLabel>
            <View style={styles.detailRow}>
              <Text style={[styles.detailLabel, { color: colors.muted }]}>Average sale</Text>
              <Text style={[styles.detailValue, { color: colors.foreground }]}>
                {formatMoney(data.average_sale)}
              </Text>
            </View>
            <View style={[styles.divider, { backgroundColor: colors.borderSubtle }]} />
            <View style={styles.detailRow}>
              <Text style={[styles.detailLabel, { color: colors.muted }]}>Units sold</Text>
              <Text style={[styles.detailValue, { color: colors.foreground }]}>
                {formatCount(data.units_sold)}
              </Text>
            </View>
            <View style={[styles.divider, { backgroundColor: colors.borderSubtle }]} />
            <View style={styles.detailRow}>
              <Text style={[styles.detailLabel, { color: colors.muted }]}>Supplier debt</Text>
              <Text style={[styles.detailValue, { color: colors.foreground }]}>
                {formatMoney(data.supplier_debt)}
              </Text>
            </View>
          </Card>

          {quiet ? (
            <Card style={[styles.quietCard, { backgroundColor: colors.surfaceMuted }]}>
              <Text style={[styles.quietTitle, { color: colors.foreground }]}>
                No sales recorded yet
              </Text>
              <Text style={[styles.quietText, { color: colors.muted }]}>
                Record your first sale or ask the assistant about your stock.
              </Text>
            </Card>
          ) : null}

          <View style={styles.actions}>
            {canSell ? (
              <AppButton
                title="Record a sale"
                icon="cart-outline"
                variant="primary"
                onPress={() => router.push("/sales" as Href)}
                style={styles.actionButton}
              />
            ) : null}
            {canSeeInventory ? (
              <AppButton
                title="Open inventory"
                icon="cube-outline"
                variant="secondary"
                onPress={() => router.push("/inventory" as Href)}
                style={styles.actionButton}
              />
            ) : null}
            {canUseAssistant ? (
              <AppButton
                title="Ask assistant"
                icon="sparkles-outline"
                variant="secondary"
                onPress={() => router.push("/assistant" as Href)}
                style={styles.actionButton}
              />
            ) : null}
          </View>
        </>
      ) : null}
    </Screen>
  );
}

const styles = StyleSheet.create({
  grid: {
    flexDirection: "row",
    flexWrap: "wrap",
    gap: spacing.md,
  },
  metricCard: {
    flexGrow: 1,
    flexBasis: "46%",
    minWidth: 145,
  },
  metricTop: {
    flexDirection: "row",
    alignItems: "center",
    justifyContent: "space-between",
    gap: spacing.sm,
  },
  metricLabel: {
    fontSize: typography.xs,
    fontWeight: "600",
    flex: 1,
  },
  metricValue: {
    fontSize: typography.xl,
    fontWeight: "700",
    marginTop: spacing.sm,
  },
  metricNote: {
    fontSize: typography.xs,
    fontWeight: "600",
    marginTop: spacing.xs,
  },
  detailCard: {
    marginTop: spacing.md,
  },
  detailRow: {
    flexDirection: "row",
    justifyContent: "space-between",
    alignItems: "center",
    paddingVertical: spacing.sm,
  },
  detailLabel: {
    fontSize: typography.sm,
  },
  detailValue: {
    fontSize: typography.sm,
    fontWeight: "700",
  },
  divider: {
    height: 1,
  },
  quietCard: {
    marginTop: spacing.md,
    gap: spacing.xs,
  },
  quietTitle: {
    fontSize: typography.sm,
    fontWeight: "700",
  },
  quietText: {
    fontSize: typography.sm,
    lineHeight: 20,
  },
  actions: {
    marginTop: spacing.lg,
    gap: spacing.sm,
  },
  actionButton: {
    alignSelf: "stretch",
  },
});
