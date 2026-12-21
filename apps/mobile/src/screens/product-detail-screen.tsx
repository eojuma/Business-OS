import React, { useCallback, useMemo } from "react";
import { StyleSheet, Text, View } from "react-native";
import { router, useLocalSearchParams } from "expo-router";
import { Ionicons } from "@expo/vector-icons";
import {
  PERMISSIONS,
  formatCount,
  formatDateTime,
  formatMoney,
  movementLabel,
  summarizeStock,
  type Product,
  type StockLevel,
  type StockMovement,
} from "@business-os/shared";
import { endpoints } from "@/lib/endpoints";
import { usePermissions } from "@/hooks/usePermissions";
import { useResource } from "@/hooks/useResource";
import { useNetworkStatus } from "@/hooks/useNetworkStatus";
import {
  Badge,
  Card,
  IconButton,
  OfflineBanner,
  PermissionDenied,
  Screen,
  ScreenHeader,
  SectionLabel,
  StateView,
} from "@/components/ui";
import { useTheme } from "@/theme/theme-provider";
import { spacing, typography } from "@/theme/tokens";

type DetailData = {
  product: Product;
  levels: StockLevel[];
  movements: StockMovement[];
};

export function ProductDetailScreen() {
  const { colors } = useTheme();
  const { can } = usePermissions();
  const offline = useNetworkStatus();
  const params = useLocalSearchParams<{ id?: string }>();
  const productId = Array.isArray(params.id) ? params.id[0] : params.id;
  const canView = can(PERMISSIONS.productsRead) && can(PERMISSIONS.inventoryRead);

  const loader = useCallback(
    async (signal?: AbortSignal): Promise<DetailData> => {
      if (!productId) throw new Error("Product not found.");
      const [product, levels, movements] = await Promise.all([
        endpoints.product(productId, signal),
        endpoints.inventoryLevels(signal),
        endpoints.productMovements(productId, signal),
      ]);
      return {
        product,
        levels: levels.filter((level) => level.product_id === productId),
        movements,
      };
    },
    [productId],
  );
  const resource = useResource<DetailData>(loader, { enabled: canView && Boolean(productId) });

  const stock = useMemo(
    () => summarizeStock(resource.data?.levels ?? []),
    [resource.data],
  );

  const headerRight = (
    <IconButton
      icon="arrow-back"
      accessibilityLabel="Go back"
      onPress={() => router.back()}
      testID="product-back"
    />
  );

  if (!canView) {
    return (
      <Screen>
        <ScreenHeader eyebrow="Inventory" title="Product" right={headerRight} />
        <PermissionDenied message="Your role does not have access to product details." />
      </Screen>
    );
  }

  return (
    <Screen
      refreshing={resource.refreshing}
      onRefresh={resource.refresh}
      testID="product-detail-screen"
    >
      <ScreenHeader
        eyebrow="Inventory"
        title={resource.data?.product.name ?? "Product detail"}
        right={headerRight}
      />
      {offline || resource.networkError ? <OfflineBanner /> : null}

      {resource.loading && !resource.data ? (
        <StateView kind="loading" title="Loading product" />
      ) : resource.error && !resource.data ? (
        <StateView
          kind={resource.networkError ? "offline" : "error"}
          title={resource.networkError ? "You are offline" : "Unable to load product"}
          message={resource.error}
          actionLabel="Try again"
          onAction={resource.reload}
        />
      ) : !resource.data ? (
        <StateView
          kind="empty"
          title="Product not found"
          message="This product may have been removed."
          actionLabel="Go back"
          onAction={() => router.back()}
        />
      ) : (
        <>
          <Card style={styles.heroCard}>
            <View style={styles.priceRow}>
              <View>
                <Text style={[styles.priceLabel, { color: colors.muted }]}>Selling price</Text>
                <Text style={[styles.price, { color: colors.foreground }]}>
                  {formatMoney(resource.data.product.price)}
                </Text>
              </View>
              {stock.lowStock ? <Badge label="Low stock" tone="warning" /> : null}
            </View>
            <View style={[styles.divider, { backgroundColor: colors.borderSubtle }]} />
            <View style={styles.stockRow}>
              <View>
                <Text style={[styles.priceLabel, { color: colors.muted }]}>Stock on hand</Text>
                <Text style={[styles.stockValue, { color: colors.foreground }]}>
                  {formatCount(stock.quantity)} {resource.data.product.unit}
                </Text>
              </View>
              <View style={styles.stockSide}>
                <Text style={[styles.priceLabel, { color: colors.muted }]}>Low-stock threshold</Text>
                <Text style={[styles.stockThreshold, { color: colors.foreground }]}>
                  {stock.locations > 0 ? formatCount(stock.lowStockThreshold) : "Not stocked yet"}
                </Text>
              </View>
            </View>
            <Text style={[styles.meta, { color: colors.muted }]}>
              {[
                resource.data.product.category,
                `Unit: ${resource.data.product.unit}`,
                resource.data.product.sku ? `SKU: ${resource.data.product.sku}` : "",
                resource.data.product.barcode ? `Barcode: ${resource.data.product.barcode}` : "",
              ]
                .filter(Boolean)
                .join(" · ")}
            </Text>
          </Card>

          <View style={styles.section}>
            <SectionLabel>Stock value</SectionLabel>
            <Card>
              <View style={styles.infoRow}>
                <Text style={[styles.infoLabel, { color: colors.muted }]}>Cost price</Text>
                <Text style={[styles.infoValue, { color: colors.foreground }]}>
                  {formatMoney(resource.data.product.cost_price)}
                </Text>
              </View>
              <View style={[styles.divider, { backgroundColor: colors.borderSubtle }]} />
              <View style={styles.infoRow}>
                <Text style={[styles.infoLabel, { color: colors.muted }]}>Reorder point</Text>
                <Text style={[styles.infoValue, { color: colors.foreground }]}>
                  {resource.data.product.reorder_point != null
                    ? formatCount(resource.data.product.reorder_point)
                    : "Not set"}
                </Text>
              </View>
            </Card>
          </View>

          <View style={styles.section}>
            <SectionLabel>Recent movements</SectionLabel>
            {resource.data.movements.length === 0 ? (
              <StateView
                kind="empty"
                title="No stock movements yet"
                message="Sales, restocks and adjustments will appear here."
              />
            ) : (
              <View style={styles.movements}>
                {resource.data.movements.map((movement) => {
                  const incoming = movement.quantity >= 0;
                  return (
                    <Card key={movement.id} style={styles.movementCard}>
                      <View style={styles.movementTop}>
                        <View style={styles.movementType}>
                          <Ionicons
                            name={incoming ? "arrow-down-circle-outline" : "arrow-up-circle-outline"}
                            size={18}
                            color={incoming ? colors.primary : colors.warning}
                          />
                          <Text style={[styles.movementLabel, { color: colors.foreground }]}>
                            {movementLabel(movement.type)}
                          </Text>
                        </View>
                        <Text
                          accessibilityLabel={`Quantity change ${movement.quantity}`}
                          style={[
                            styles.movementQty,
                            { color: incoming ? colors.primary : colors.warningStrong },
                          ]}
                        >
                          {incoming ? "+" : ""}
                          {formatCount(movement.quantity)}
                        </Text>
                      </View>
                      <Text style={[styles.movementMeta, { color: colors.muted }]}>
                        {formatDateTime(movement.created_at)}
                        {movement.note ? ` · ${movement.note}` : ""}
                      </Text>
                    </Card>
                  );
                })}
              </View>
            )}
          </View>
        </>
      )}
    </Screen>
  );
}

const styles = StyleSheet.create({
  heroCard: {
    gap: spacing.md,
  },
  priceRow: {
    flexDirection: "row",
    alignItems: "flex-start",
    justifyContent: "space-between",
    gap: spacing.md,
  },
  priceLabel: {
    fontSize: typography.xs,
    fontWeight: "600",
  },
  price: {
    fontSize: typography.xxl,
    fontWeight: "700",
    marginTop: spacing.xs,
  },
  divider: {
    height: 1,
  },
  stockRow: {
    flexDirection: "row",
    justifyContent: "space-between",
    gap: spacing.md,
  },
  stockSide: {
    alignItems: "flex-end",
    flexShrink: 1,
  },
  stockValue: {
    fontSize: typography.lg,
    fontWeight: "700",
    marginTop: spacing.xs,
  },
  stockThreshold: {
    fontSize: typography.sm,
    fontWeight: "700",
    marginTop: spacing.xs,
  },
  meta: {
    fontSize: typography.xs,
    lineHeight: 18,
  },
  section: {
    marginTop: spacing.xl,
  },
  infoRow: {
    flexDirection: "row",
    justifyContent: "space-between",
    alignItems: "center",
    paddingVertical: spacing.sm,
  },
  infoLabel: {
    fontSize: typography.sm,
  },
  infoValue: {
    fontSize: typography.sm,
    fontWeight: "700",
  },
  movements: {
    gap: spacing.sm,
  },
  movementCard: {
    padding: spacing.md,
    gap: spacing.xs,
  },
  movementTop: {
    flexDirection: "row",
    alignItems: "center",
    justifyContent: "space-between",
    gap: spacing.sm,
  },
  movementType: {
    flexDirection: "row",
    alignItems: "center",
    gap: spacing.sm,
  },
  movementLabel: {
    fontSize: typography.sm,
    fontWeight: "700",
  },
  movementQty: {
    fontSize: typography.base,
    fontWeight: "700",
  },
  movementMeta: {
    fontSize: typography.xs,
  },
});
