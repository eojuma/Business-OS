import React, { useCallback, useMemo, useState } from "react";
import {
  FlatList,
  Pressable,
  RefreshControl,
  StyleSheet,
  Text,
  View,
} from "react-native";
import { router, type Href } from "expo-router";
import { Ionicons } from "@expo/vector-icons";
import {
  PERMISSIONS,
  filterInventory,
  formatCount,
  mergeInventory,
} from "@business-os/shared";
import { endpoints } from "@/lib/endpoints";
import { usePermissions } from "@/hooks/usePermissions";
import { useResource } from "@/hooks/useResource";
import { useNetworkStatus } from "@/hooks/useNetworkStatus";
import {
  Badge,
  Card,
  FormField,
  OfflineBanner,
  PermissionDenied,
  Screen,
  ScreenHeader,
  StateView,
} from "@/components/ui";
import { useTheme } from "@/theme/theme-provider";
import { radius, spacing, typography } from "@/theme/tokens";

type InventoryData = Awaited<ReturnType<typeof loadInventory>>;

function loadInventory(signal?: AbortSignal) {
  return Promise.all([
    endpoints.products(signal),
    endpoints.inventoryLevels(signal),
  ]).then(([products, levels]) => ({ products, levels }));
}

export function InventoryScreen() {
  const { colors } = useTheme();
  const { can } = usePermissions();
  const offline = useNetworkStatus();
  const canView = can(PERMISSIONS.productsRead) && can(PERMISSIONS.inventoryRead);
  const [query, setQuery] = useState("");
  const [lowOnly, setLowOnly] = useState(false);

  const loader = useCallback((signal?: AbortSignal) => loadInventory(signal), []);
  const resource = useResource<InventoryData>(loader, { enabled: canView });

  const rows = useMemo(
    () =>
      resource.data
        ? mergeInventory(resource.data.products, resource.data.levels)
        : [],
    [resource.data],
  );
  const lowCount = useMemo(() => rows.filter((row) => row.lowStock).length, [rows]);
  const visible = useMemo(() => {
    const filtered = filterInventory(rows, query);
    return lowOnly ? filtered.filter((row) => row.lowStock) : filtered;
  }, [rows, query, lowOnly]);

  if (!canView) {
    return (
      <Screen>
        <ScreenHeader eyebrow="Stock" title="Inventory" />
        <PermissionDenied message="Your role does not have access to inventory." />
      </Screen>
    );
  }

  return (
    <Screen scroll={false} testID="inventory-screen">
      <ScreenHeader
        eyebrow="Stock"
        title="Inventory"
        subtitle="Search products and spot low stock quickly."
        right={
          resource.data ? (
            <Badge
              label={`${formatCount(rows.length)} items`}
              tone={lowCount > 0 ? "warning" : "primary"}
            />
          ) : undefined
        }
      />
      {offline || resource.networkError ? <OfflineBanner /> : null}

      {resource.loading && !resource.data ? (
        <StateView kind="loading" title="Loading inventory" />
      ) : resource.error && !resource.data ? (
        <StateView
          kind={resource.networkError ? "offline" : "error"}
          title={resource.networkError ? "You are offline" : "Unable to load inventory"}
          message={resource.error}
          actionLabel="Try again"
          onAction={resource.reload}
        />
      ) : (
        <>
          <FormField
            label="Search inventory"
            testID="inventory-search"
            value={query}
            onChangeText={setQuery}
            placeholder="Name, SKU, barcode or category"
            autoCapitalize="none"
            returnKeyType="search"
            inputStyle={styles.searchInput}
          />
          <Pressable
            accessibilityRole="checkbox"
            accessibilityState={{ checked: lowOnly }}
            accessibilityLabel="Show low stock only"
            onPress={() => setLowOnly((value) => !value)}
            style={[
              styles.lowFilter,
              {
                backgroundColor: lowOnly ? colors.warningSoft : colors.card,
                borderColor: lowOnly ? colors.warning : colors.border,
              },
            ]}
          >
            <Ionicons
              name={lowOnly ? "checkbox" : "square-outline"}
              size={18}
              color={lowOnly ? colors.warningStrong : colors.muted}
            />
            <Text
              style={[
                styles.lowFilterText,
                { color: lowOnly ? colors.warningStrong : colors.foreground },
              ]}
            >
              Low stock only ({formatCount(lowCount)})
            </Text>
          </Pressable>

          <FlatList
            testID="inventory-list"
            data={visible}
            keyExtractor={(item) => item.product.id}
            keyboardShouldPersistTaps="handled"
            contentContainerStyle={styles.listContent}
            refreshControl={
              <RefreshControl
                refreshing={resource.refreshing}
                onRefresh={resource.refresh}
                tintColor={colors.primary}
                colors={[colors.primary]}
              />
            }
            ListEmptyComponent={
              <StateView
                kind="empty"
                title={rows.length === 0 ? "No products yet" : "No matching products"}
                message={
                  rows.length === 0
                    ? "Add products in the web workspace to see them here."
                    : "Try a different search term or clear the low-stock filter."
                }
              />
            }
            renderItem={({ item }) => (
              <Pressable
                accessibilityRole="button"
                accessibilityLabel={`${item.product.name}, ${formatCount(item.quantity)} ${item.product.unit} in stock${item.lowStock ? ", low stock" : ""}`}
                onPress={() =>
                  router.push(`/product/${item.product.id}` as Href)
                }
                style={({ pressed }) => [
                  styles.rowPressable,
                  { opacity: pressed ? 0.8 : 1 },
                ]}
              >
                <Card style={styles.rowCard}>
                  <View style={styles.rowTop}>
                    <View style={styles.rowText}>
                      <Text
                        numberOfLines={2}
                        style={[styles.rowTitle, { color: colors.foreground }]}
                      >
                        {item.product.name}
                      </Text>
                      <Text style={[styles.rowMeta, { color: colors.muted }]}>
                        {[item.product.category, item.product.sku]
                          .filter(Boolean)
                          .join(" · ") || item.product.unit}
                      </Text>
                    </View>
                    <Ionicons
                      name="chevron-forward"
                      size={18}
                      color={colors.subtle}
                    />
                  </View>
                  <View style={styles.rowBottom}>
                    <Text
                      style={[
                        styles.stockText,
                        {
                          color: item.lowStock ? colors.warningStrong : colors.foreground,
                        },
                      ]}
                    >
                      {formatCount(item.quantity)} {item.product.unit} in stock
                    </Text>
                    {item.lowStock ? <Badge label="Low stock" tone="warning" /> : null}
                  </View>
                </Card>
              </Pressable>
            )}
          />
        </>
      )}
    </Screen>
  );
}

const styles = StyleSheet.create({
  searchInput: {
    paddingVertical: spacing.sm,
  },
  lowFilter: {
    flexDirection: "row",
    alignItems: "center",
    gap: spacing.sm,
    borderWidth: 1,
    borderRadius: radius.sm,
    paddingHorizontal: spacing.md,
    minHeight: 44,
    marginBottom: spacing.md,
  },
  lowFilterText: {
    fontSize: typography.sm,
    fontWeight: "600",
  },
  listContent: {
    paddingBottom: spacing.xxl * 2,
    gap: spacing.sm,
  },
  rowPressable: {
    borderRadius: radius.md,
  },
  rowCard: {
    padding: spacing.md,
    gap: spacing.sm,
  },
  rowTop: {
    flexDirection: "row",
    alignItems: "center",
    gap: spacing.sm,
  },
  rowText: {
    flex: 1,
  },
  rowTitle: {
    fontSize: typography.base,
    fontWeight: "700",
  },
  rowMeta: {
    fontSize: typography.xs,
    marginTop: 2,
  },
  rowBottom: {
    flexDirection: "row",
    alignItems: "center",
    justifyContent: "space-between",
    gap: spacing.sm,
  },
  stockText: {
    fontSize: typography.sm,
    fontWeight: "700",
  },
});
