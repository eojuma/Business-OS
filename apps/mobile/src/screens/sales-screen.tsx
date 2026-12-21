import React, { useCallback, useEffect, useMemo, useState } from "react";
import {
  Pressable,
  StyleSheet,
  Text,
  View,
} from "react-native";
import { Ionicons } from "@expo/vector-icons";
import {
  PERMISSIONS,
  buildSaleRequest,
  cartLinesView,
  cartSubtotal,
  filterInventory,
  formatCount,
  formatMoney,
  mergeInventory,
  type Customer,
  type PriceQuote,
  type Product,
  type RecordedSale,
  type SaleType,
  type StockLevel,
} from "@business-os/shared";
import { endpoints } from "@/lib/endpoints";
import { errorMessage } from "@/lib/errors";
import { usePermissions } from "@/hooks/usePermissions";
import { useResource } from "@/hooks/useResource";
import { useNetworkStatus } from "@/hooks/useNetworkStatus";
import {
  AppButton,
  Badge,
  Card,
  FormField,
  OfflineBanner,
  PermissionDenied,
  Screen,
  ScreenHeader,
  SectionLabel,
  StateView,
} from "@/components/ui";
import { useTheme } from "@/theme/theme-provider";
import { radius, spacing, touchTarget, typography } from "@/theme/tokens";

type SalesData = {
  products: Product[];
  levels: StockLevel[];
  customers: Customer[];
};

type CartLine = {
  productId: string;
  quantity: number;
};

function loadSalesData(
  includeCustomers: boolean,
  signal?: AbortSignal,
): Promise<SalesData> {
  return Promise.all([
    endpoints.products(signal),
    endpoints.inventoryLevels(signal),
    includeCustomers ? endpoints.customers(signal) : Promise.resolve([]),
  ]).then(([products, levels, customers]) => ({ products, levels, customers }));
}

export function SalesScreen() {
  const { colors } = useTheme();
  const { can } = usePermissions();
  const offline = useNetworkStatus();
  const canSell = can(PERMISSIONS.salesCreate) && can(PERMISSIONS.productsRead);
  const canListCustomers = can(PERMISSIONS.customersRead);

  const loader = useCallback(
    (signal?: AbortSignal) => loadSalesData(canListCustomers, signal),
    [canListCustomers],
  );
  const resource = useResource<SalesData>(loader, { enabled: canSell });

  const [query, setQuery] = useState("");
  const [cart, setCart] = useState<CartLine[]>([]);
  const [saleType, setSaleType] = useState<SaleType>("cash");
  const [customerId, setCustomerId] = useState("");
  const [note, setNote] = useState("");
  const [quote, setQuote] = useState<PriceQuote | null>(null);
  const [quoteError, setQuoteError] = useState("");
  const [quoting, setQuoting] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [submitError, setSubmitError] = useState("");
  const [receipt, setReceipt] = useState<RecordedSale | null>(null);
  const [quantityError, setQuantityError] = useState("");

  const products = useMemo(() => resource.data?.products ?? [], [resource.data]);
  const levels = useMemo(() => resource.data?.levels ?? [], [resource.data]);
  const customers = useMemo(() => resource.data?.customers ?? [], [resource.data]);

  const rows = useMemo(() => mergeInventory(products, levels), [products, levels]);
  const visibleProducts = useMemo(
    () =>
      query.trim()
        ? filterInventory(rows, query)
        : rows.filter((row) => row.quantity > 0).slice(0, 12),
    [rows, query],
  );
  const lines = useMemo(() => cartLinesView(cart, products), [cart, products]);
  const estimatedSubtotal = useMemo(() => cartSubtotal(lines), [lines]);
  const selectedCustomer = useMemo(
    () => customers.find((customer) => customer.id === customerId) ?? null,
    [customers, customerId],
  );

  function addProduct(productId: string) {
    setReceipt(null);
    setSubmitError("");
    setQuantityError("");
    setCart((current) => {
      const existing = current.find((line) => line.productId === productId);
      if (existing) {
        return current.map((line) =>
          line.productId === productId
            ? { ...line, quantity: line.quantity + 1 }
            : line,
        );
      }
      return [...current, { productId, quantity: 1 }];
    });
  }

  function changeQuantity(productId: string, delta: number) {
    setSubmitError("");
    setCart((current) =>
      current
        .map((line) =>
          line.productId === productId
            ? { ...line, quantity: line.quantity + delta }
            : line,
        )
        .filter((line) => line.quantity > 0),
    );
  }

  function removeLine(productId: string) {
    setSubmitError("");
    setCart((current) => current.filter((line) => line.productId !== productId));
  }

  function resetSale() {
    setCart([]);
    setSaleType("cash");
    setCustomerId("");
    setNote("");
    setQuote(null);
    setQuoteError("");
    setQuoting(false);
    setSubmitError("");
    setQuantityError("");
    setReceipt(null);
  }

  const canPreview =
    cart.length > 0 && (saleType === "cash" || Boolean(customerId));

  useEffect(() => {
    if (!canPreview || receipt) {
      return;
    }
    const controller = new AbortController();
    let active = true;
    const payload = buildSaleRequest({
      saleType,
      lines: cart,
      customerId: saleType === "credit" ? customerId : customerId || undefined,
      note,
    });
    const timer = setTimeout(() => {
      if (!active) return;
      setQuoting(true);
      setQuoteError("");
      endpoints
        .previewSale(payload, controller.signal)
        .then((result) => {
          if (active) setQuote(result);
        })
        .catch((error) => {
          if (!active || controller.signal.aborted) return;
          setQuote(null);
          setQuoteError(errorMessage(error, "Unable to price this sale."));
        })
        .finally(() => {
          if (active) setQuoting(false);
        });
    }, 250);
    return () => {
      active = false;
      clearTimeout(timer);
      controller.abort();
    };
  }, [canPreview, cart, customerId, note, receipt, saleType]);

  async function submit() {
    if (submitting) return;
    setSubmitError("");
    setQuantityError("");
    if (cart.length === 0) {
      setSubmitError("Add at least one product before submitting.");
      return;
    }
    if (saleType === "credit" && !customerId) {
      setSubmitError("Choose a customer for a credit sale.");
      return;
    }
    if (cart.some((line) => !Number.isInteger(line.quantity) || line.quantity <= 0)) {
      setQuantityError("Quantities must be positive whole numbers.");
      return;
    }
    setSubmitting(true);
    try {
      const payload = buildSaleRequest({
        saleType,
        lines: cart,
        customerId: saleType === "credit" ? customerId : customerId || undefined,
        note,
      });
      const sale = await endpoints.createSale(payload);
      setReceipt(sale);
      setCart([]);
      setNote("");
      setCustomerId("");
      setSaleType("cash");
      setQuote(null);
      setQuoting(false);
      resource.refresh();
    } catch (error) {
      setSubmitError(errorMessage(error, "Unable to record the sale."));
    } finally {
      setSubmitting(false);
    }
  }

  if (!canSell) {
    return (
      <Screen>
        <ScreenHeader eyebrow="Sell" title="New sale" />
        <PermissionDenied message="Your role does not have access to record sales." />
      </Screen>
    );
  }

  return (
    <Screen
      refreshing={resource.refreshing}
      onRefresh={resource.refresh}
      testID="sales-screen"
    >
      <ScreenHeader
        eyebrow="Sell"
        title="New sale"
        subtitle="Add products, choose cash or credit, then submit."
        right={
          cart.length > 0 ? (
            <Badge label={`${cart.length} line${cart.length === 1 ? "" : "s"}`} tone="primary" />
          ) : undefined
        }
      />
      {offline || resource.networkError ? <OfflineBanner /> : null}

      {receipt ? (
        <Card style={[styles.receiptCard, { borderColor: colors.primary }]} testID="sale-receipt">
          <View style={styles.receiptHeader}>
            <Ionicons name="checkmark-circle" size={24} color={colors.primary} />
            <Text style={[styles.receiptTitle, { color: colors.foreground }]}>
              Sale recorded
            </Text>
          </View>
          <View style={styles.receiptRow}>
            <Text style={[styles.receiptLabel, { color: colors.muted }]}>Total</Text>
            <Text style={[styles.receiptValue, { color: colors.foreground }]}>
              {formatMoney(receipt.total_amount)}
            </Text>
          </View>
          <View style={styles.receiptRow}>
            <Text style={[styles.receiptLabel, { color: colors.muted }]}>Type</Text>
            <Text style={[styles.receiptValue, { color: colors.foreground }]}>
              {receipt.sale_type === "credit" ? "Credit" : "Cash"}
            </Text>
          </View>
          <View style={styles.receiptRow}>
            <Text style={[styles.receiptLabel, { color: colors.muted }]}>Reference</Text>
            <Text
              selectable
              style={[styles.receiptRef, { color: colors.foreground }]}
            >
              {receipt.id}
            </Text>
          </View>
          <View style={styles.receiptActions}>
            <AppButton
              title="New sale"
              icon="add-outline"
              onPress={() => setReceipt(null)}
              testID="sale-new"
              style={styles.flexButton}
            />
            <AppButton
              title="Done"
              variant="secondary"
              onPress={resetSale}
              style={styles.flexButton}
            />
          </View>
        </Card>
      ) : null}

      {resource.loading && !resource.data ? (
        <StateView kind="loading" title="Loading products" />
      ) : resource.error && !resource.data ? (
        <StateView
          kind={resource.networkError ? "offline" : "error"}
          title={resource.networkError ? "You are offline" : "Unable to load products"}
          message={resource.error}
          actionLabel="Try again"
          onAction={resource.reload}
        />
      ) : resource.data ? (
        <>
          {!receipt ? (
            <>
              <SectionLabel>Products</SectionLabel>
              <FormField
                label="Search products"
                testID="sales-search"
                value={query}
                onChangeText={setQuery}
                placeholder="Name, SKU, barcode or category"
                autoCapitalize="none"
                returnKeyType="search"
              />
              {rows.length === 0 ? (
                <StateView
                  kind="empty"
                  title="No products yet"
                  message="Add products in the web workspace before recording sales."
                />
              ) : visibleProducts.length === 0 ? (
                <StateView
                  kind="empty"
                  title="No matching products"
                  message="Try a different search term."
                />
              ) : (
                <View style={styles.productList}>
                  {visibleProducts.map((row) => {
                    const inCart =
                      cart.find((line) => line.productId === row.product.id)?.quantity ?? 0;
                    return (
                      <Card key={row.product.id} style={styles.productCard}>
                        <View style={styles.productInfo}>
                          <Text
                            numberOfLines={2}
                            style={[styles.productName, { color: colors.foreground }]}
                          >
                            {row.product.name}
                          </Text>
                          <Text style={[styles.productMeta, { color: colors.muted }]}>
                            {formatMoney(row.product.price)} / {row.product.unit}
                            {row.quantity > 0
                              ? ` · ${formatCount(row.quantity)} in stock`
                              : ` · ${row.quantity < 0 ? "negative stock" : "out of stock"}`}
                          </Text>
                          {row.lowStock ? <Badge label="Low stock" tone="warning" /> : null}
                        </View>
                        <Pressable
                          accessibilityRole="button"
                          accessibilityLabel={`Add ${row.product.name} to sale`}
                          onPress={() => addProduct(row.product.id)}
                          testID={`add-product-${row.product.id}`}
                          style={({ pressed }) => [
                            styles.addButton,
                            {
                              backgroundColor: pressed
                                ? colors.primarySolidHover
                                : colors.primarySolid,
                            },
                          ]}
                        >
                          <Ionicons name="add" size={20} color={colors.primaryForeground} />
                          {inCart > 0 ? (
                            <Text style={[styles.addCount, { color: colors.primaryForeground }]}>
                              {inCart}
                            </Text>
                          ) : null}
                        </Pressable>
                      </Card>
                    );
                  })}
                </View>
              )}
            </>
          ) : null}

          {!receipt && cart.length > 0 ? (
            <View style={styles.section}>
              <SectionLabel>Cart</SectionLabel>
              {lines.length === 0 ? (
                <StateView
                  kind="empty"
                  title="Cart is empty"
                  message="Products removed from the catalogue are skipped."
                />
              ) : (
                <View style={styles.cartList}>
                  {lines.map((line) => (
                    <Card key={line.product.id} style={styles.cartCard}>
                      <View style={styles.cartTop}>
                        <View style={styles.cartInfo}>
                          <Text
                            numberOfLines={2}
                            style={[styles.cartName, { color: colors.foreground }]}
                          >
                            {line.product.name}
                          </Text>
                          <Text style={[styles.cartMeta, { color: colors.muted }]}>
                            {formatMoney(line.product.price)} each ·{" "}
                            {formatMoney(line.subtotal)}
                          </Text>
                        </View>
                        <Pressable
                          accessibilityRole="button"
                          accessibilityLabel={`Remove ${line.product.name}`}
                          onPress={() => removeLine(line.product.id)}
                          hitSlop={8}
                          style={styles.removeButton}
                        >
                          <Ionicons name="trash-outline" size={18} color={colors.danger} />
                        </Pressable>
                      </View>
                      <View style={styles.quantityRow}>
                        <Pressable
                          accessibilityRole="button"
                          accessibilityLabel={`Decrease ${line.product.name} quantity`}
                          onPress={() => changeQuantity(line.product.id, -1)}
                          style={[
                            styles.qtyButton,
                            { borderColor: colors.border, backgroundColor: colors.card },
                          ]}
                        >
                          <Ionicons name="remove" size={18} color={colors.foreground} />
                        </Pressable>
                        <Text
                          accessibilityLabel={`${line.product.name} quantity ${line.quantity}`}
                          style={[styles.qtyValue, { color: colors.foreground }]}
                        >
                          {line.quantity}
                        </Text>
                        <Pressable
                          accessibilityRole="button"
                          accessibilityLabel={`Increase ${line.product.name} quantity`}
                          onPress={() => changeQuantity(line.product.id, 1)}
                          style={[
                            styles.qtyButton,
                            { borderColor: colors.border, backgroundColor: colors.card },
                          ]}
                        >
                          <Ionicons name="add" size={18} color={colors.foreground} />
                        </Pressable>
                      </View>
                    </Card>
                  ))}
                </View>
              )}
              {quantityError ? (
                <Text accessibilityRole="alert" style={[styles.errorText, { color: colors.danger }]}>
                  {quantityError}
                </Text>
              ) : null}
            </View>
          ) : null}

          {!receipt && cart.length > 0 ? (
            <>
              <View style={styles.section}>
                <SectionLabel>Payment</SectionLabel>
                <View style={styles.segment} accessibilityRole="radiogroup">
                  {(["cash", "credit"] as SaleType[]).map((option) => {
                    const selected = saleType === option;
                    return (
                      <Pressable
                        key={option}
                        accessibilityRole="radio"
                        accessibilityState={{ selected }}
                        accessibilityLabel={option === "cash" ? "Cash sale" : "Credit sale"}
                        onPress={() => {
                          setSaleType(option);
                          setSubmitError("");
                        }}
                        style={[
                          styles.segmentOption,
                          {
                            backgroundColor: selected ? colors.primarySoft : colors.card,
                            borderColor: selected ? colors.primary : colors.border,
                          },
                        ]}
                      >
                        <Text
                          style={[
                            styles.segmentText,
                            { color: selected ? colors.primary : colors.foreground },
                          ]}
                        >
                          {option === "cash" ? "Cash" : "Credit"}
                        </Text>
                      </Pressable>
                    );
                  })}
                </View>

                {saleType === "credit" ? (
                  <View style={styles.customerBlock}>
                    <SectionLabel>Customer (required for credit)</SectionLabel>
                    {!canListCustomers ? (
                      <Text style={[styles.hint, { color: colors.muted }]}>
                        Your role cannot list customers. Choose credit from the web workspace.
                      </Text>
                    ) : customers.length === 0 ? (
                      <Text style={[styles.hint, { color: colors.muted }]}>
                        No customers yet. Add one in the web workspace.
                      </Text>
                    ) : (
                      <View style={styles.customerList}>
                        {customers.map((customer) => {
                          const selected = customerId === customer.id;
                          return (
                            <Pressable
                              key={customer.id}
                              accessibilityRole="radio"
                              accessibilityState={{ selected }}
                              accessibilityLabel={`Customer ${customer.name}${customer.balance > 0 ? `, owes ${formatMoney(customer.balance)}` : ""}`}
                              onPress={() => setCustomerId(customer.id)}
                              style={[
                                styles.customerRow,
                                {
                                  borderColor: selected ? colors.primary : colors.border,
                                  backgroundColor: selected ? colors.primarySoft : colors.card,
                                },
                              ]}
                            >
                              <Ionicons
                                name={selected ? "radio-button-on" : "radio-button-off"}
                                size={18}
                                color={selected ? colors.primary : colors.muted}
                              />
                              <View style={styles.customerInfo}>
                                <Text
                                  style={[styles.customerName, { color: colors.foreground }]}
                                >
                                  {customer.name}
                                </Text>
                                <Text style={[styles.customerMeta, { color: colors.muted }]}>
                                  Owed: {formatMoney(customer.balance)} · Limit:{" "}
                                  {formatMoney(customer.credit_limit)}
                                  {customer.credit_hold ? " · On hold" : ""}
                                </Text>
                              </View>
                            </Pressable>
                          );
                        })}
                      </View>
                    )}
                    {selectedCustomer?.credit_hold ? (
                      <Text accessibilityRole="alert" style={[styles.errorText, { color: colors.warningStrong }]}>
                        This customer is on credit hold. The server may reject the sale.
                      </Text>
                    ) : null}
                  </View>
                ) : null}

                <FormField
                  label="Note (optional)"
                  testID="sales-note"
                  value={note}
                  onChangeText={setNote}
                  placeholder="Delivery details or reference"
                  autoCapitalize="sentences"
                  multiline
                  inputStyle={styles.noteInput}
                />
              </View>

              <Card style={styles.quoteCard} testID="sale-quote">
                <SectionLabel>Summary</SectionLabel>
                {saleType === "credit" && !customerId ? (
                  <Text style={[styles.hint, { color: colors.muted }]}>
                    Choose a customer to see credit pricing.
                  </Text>
                ) : quoting && !quote ? (
                  <View style={styles.quoteLoading}>
                    <Text style={[styles.hint, { color: colors.muted }]}>
                      Calculating total...
                    </Text>
                  </View>
                ) : quoteError ? (
                  <View style={styles.quoteLoading}>
                    <Text accessibilityRole="alert" style={[styles.errorText, { color: colors.danger }]}>
                      {quoteError}
                    </Text>
                  </View>
                ) : quote ? (
                  <View style={styles.quoteRows}>
                    <View style={styles.quoteRow}>
                      <Text style={[styles.quoteLabel, { color: colors.muted }]}>Subtotal</Text>
                      <Text style={[styles.quoteValue, { color: colors.foreground }]}>
                        {formatMoney(quote.subtotal)}
                      </Text>
                    </View>
                    {quote.discount > 0 ? (
                      <View style={styles.quoteRow}>
                        <Text style={[styles.quoteLabel, { color: colors.muted }]}>Discount</Text>
                        <Text style={[styles.quoteValue, { color: colors.primary }]}>
                          -{formatMoney(quote.discount)}
                        </Text>
                      </View>
                    ) : null}
                    {quote.tax_amount > 0 ? (
                      <View style={styles.quoteRow}>
                        <Text style={[styles.quoteLabel, { color: colors.muted }]}>Tax</Text>
                        <Text style={[styles.quoteValue, { color: colors.foreground }]}>
                          {formatMoney(quote.tax_amount)}
                        </Text>
                      </View>
                    ) : null}
                    <View style={[styles.divider, { backgroundColor: colors.borderSubtle }]} />
                    <View style={styles.quoteRow}>
                      <Text style={[styles.quoteTotalLabel, { color: colors.foreground }]}>
                        Total
                      </Text>
                      <Text
                        testID="sale-quote-total"
                        style={[styles.quoteTotalValue, { color: colors.foreground }]}
                      >
                        {formatMoney(quote.total)}
                      </Text>
                    </View>
                    {quote.messages.map((message) => (
                      <Text key={message} style={[styles.hint, { color: colors.warningStrong }]}>
                        {message}
                      </Text>
                    ))}
                    {quoting ? (
                      <Text style={[styles.hint, { color: colors.muted }]}>Updating...</Text>
                    ) : null}
                  </View>
                ) : (
                  <View style={styles.quoteRow}>
                    <Text style={[styles.quoteLabel, { color: colors.muted }]}>
                      Estimated total
                    </Text>
                    <Text style={[styles.quoteValue, { color: colors.foreground }]}>
                      {formatMoney(estimatedSubtotal)}
                    </Text>
                  </View>
                )}
              </Card>

              {submitError ? (
                <View
                  accessibilityRole="alert"
                  style={[styles.errorBanner, { backgroundColor: colors.dangerSoft }]}
                >
                  <Text style={{ color: colors.danger, fontSize: typography.sm }}>
                    {submitError}
                  </Text>
                </View>
              ) : null}

              <AppButton
                testID="sale-submit"
                title={submitting ? "Recording sale..." : "Submit sale"}
                icon="checkmark-circle-outline"
                onPress={submit}
                loading={submitting}
                disabled={
                  cart.length === 0 ||
                  (saleType === "credit" && !customerId) ||
                  !quote
                }
                style={styles.submitButton}
              />
              <AppButton
                title="Clear sale"
                variant="secondary"
                onPress={resetSale}
                disabled={submitting}
                style={styles.clearButton}
              />
            </>
          ) : null}
        </>
      ) : null}
    </Screen>
  );
}

const styles = StyleSheet.create({
  productList: {
    gap: spacing.sm,
    marginBottom: spacing.sm,
  },
  productCard: {
    flexDirection: "row",
    alignItems: "center",
    gap: spacing.md,
    padding: spacing.md,
  },
  productInfo: {
    flex: 1,
    gap: spacing.xs,
  },
  productName: {
    fontSize: typography.sm,
    fontWeight: "700",
  },
  productMeta: {
    fontSize: typography.xs,
  },
  addButton: {
    width: touchTarget,
    height: touchTarget,
    borderRadius: radius.sm,
    alignItems: "center",
    justifyContent: "center",
    flexDirection: "row",
    gap: 2,
  },
  addCount: {
    fontSize: typography.xs,
    fontWeight: "700",
  },
  section: {
    marginTop: spacing.lg,
  },
  cartList: {
    gap: spacing.sm,
  },
  cartCard: {
    padding: spacing.md,
    gap: spacing.md,
  },
  cartTop: {
    flexDirection: "row",
    alignItems: "flex-start",
    gap: spacing.sm,
  },
  cartInfo: {
    flex: 1,
    gap: spacing.xs,
  },
  cartName: {
    fontSize: typography.sm,
    fontWeight: "700",
  },
  cartMeta: {
    fontSize: typography.xs,
  },
  removeButton: {
    padding: spacing.xs,
  },
  quantityRow: {
    flexDirection: "row",
    alignItems: "center",
    gap: spacing.md,
  },
  qtyButton: {
    width: touchTarget,
    height: touchTarget,
    borderWidth: 1,
    borderRadius: radius.sm,
    alignItems: "center",
    justifyContent: "center",
  },
  qtyValue: {
    minWidth: 32,
    textAlign: "center",
    fontSize: typography.base,
    fontWeight: "700",
  },
  segment: {
    flexDirection: "row",
    gap: spacing.sm,
  },
  segmentOption: {
    flex: 1,
    minHeight: touchTarget,
    borderWidth: 1,
    borderRadius: radius.sm,
    alignItems: "center",
    justifyContent: "center",
  },
  segmentText: {
    fontSize: typography.sm,
    fontWeight: "700",
  },
  customerBlock: {
    marginTop: spacing.lg,
  },
  customerList: {
    gap: spacing.sm,
  },
  customerRow: {
    flexDirection: "row",
    alignItems: "center",
    gap: spacing.sm,
    borderWidth: 1,
    borderRadius: radius.sm,
    padding: spacing.md,
    minHeight: touchTarget,
  },
  customerInfo: {
    flex: 1,
    gap: 2,
  },
  customerName: {
    fontSize: typography.sm,
    fontWeight: "700",
  },
  customerMeta: {
    fontSize: typography.xs,
  },
  hint: {
    fontSize: typography.xs,
    lineHeight: 18,
  },
  noteInput: {
    minHeight: 72,
    paddingTop: spacing.sm,
  },
  quoteCard: {
    marginTop: spacing.lg,
  },
  quoteRows: {
    gap: spacing.sm,
  },
  quoteLoading: {
    paddingVertical: spacing.xs,
  },
  quoteRow: {
    flexDirection: "row",
    alignItems: "center",
    justifyContent: "space-between",
    gap: spacing.md,
  },
  quoteLabel: {
    fontSize: typography.sm,
  },
  quoteValue: {
    fontSize: typography.sm,
    fontWeight: "700",
  },
  quoteTotalLabel: {
    fontSize: typography.base,
    fontWeight: "700",
  },
  quoteTotalValue: {
    fontSize: typography.xl,
    fontWeight: "700",
  },
  divider: {
    height: 1,
  },
  errorText: {
    fontSize: typography.xs,
    marginTop: spacing.xs,
  },
  errorBanner: {
    borderRadius: radius.sm,
    padding: spacing.md,
    marginTop: spacing.lg,
  },
  submitButton: {
    marginTop: spacing.lg,
  },
  clearButton: {
    marginTop: spacing.sm,
  },
  receiptCard: {
    gap: spacing.sm,
    marginBottom: spacing.lg,
  },
  receiptHeader: {
    flexDirection: "row",
    alignItems: "center",
    gap: spacing.sm,
    marginBottom: spacing.xs,
  },
  receiptTitle: {
    fontSize: typography.lg,
    fontWeight: "700",
  },
  receiptRow: {
    flexDirection: "row",
    justifyContent: "space-between",
    alignItems: "center",
    gap: spacing.md,
  },
  receiptLabel: {
    fontSize: typography.sm,
  },
  receiptValue: {
    fontSize: typography.sm,
    fontWeight: "700",
  },
  receiptRef: {
    fontSize: typography.xs,
    flexShrink: 1,
    textAlign: "right",
  },
  receiptActions: {
    flexDirection: "row",
    gap: spacing.sm,
    marginTop: spacing.sm,
  },
  flexButton: {
    flex: 1,
  },
});
