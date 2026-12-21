/* eslint-disable import/first */
import React from "react";
import { fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import { SafeAreaProvider } from "react-native-safe-area-context";
import type { User } from "@business-os/shared";
import { ApiError } from "@business-os/shared";

const mockAuthState: {
  user: User | null;
  loading: boolean;
  sessionExpired: boolean;
  signIn: jest.Mock;
  signOut: jest.Mock;
  resendVerification: jest.Mock;
} = {
  user: null,
  loading: false,
  sessionExpired: false,
  signIn: jest.fn(),
  signOut: jest.fn(),
  resendVerification: jest.fn(),
};

jest.mock("@/hooks/useAuth", () => ({
  useAuth: () => mockAuthState,
}));

jest.mock("@/lib/secure-storage", () => ({
  readThemePreference: jest.fn(async () => "light"),
  writeThemePreference: jest.fn(async () => undefined),
  loadSession: jest.fn(async () => ({ token: null, user: null })),
  saveSession: jest.fn(async () => undefined),
  clearSession: jest.fn(async () => undefined),
  resetSessionCacheForTests: jest.fn(),
}));

jest.mock("@/lib/endpoints", () => ({
  endpoints: {
    overview: jest.fn(),
    products: jest.fn(),
    inventoryLevels: jest.fn(),
    product: jest.fn(),
    productMovements: jest.fn(),
    customers: jest.fn(),
    previewSale: jest.fn(),
    createSale: jest.fn(),
    interpret: jest.fn(),
    confirmAssistantSale: jest.fn(),
  },
  setSessionExpiredHandler: jest.fn(() => () => undefined),
}));

jest.mock("expo-router", () => ({
  router: {
    replace: jest.fn(),
    push: jest.fn(),
    back: jest.fn(),
  },
  useLocalSearchParams: jest.fn(() => ({ id: "p1" })),
}));

jest.mock("@react-native-community/netinfo", () => ({
  addEventListener: jest.fn(() => () => undefined),
  fetch: jest.fn(async () => ({ isConnected: true, isInternetReachable: true })),
}));

jest.mock("@expo/vector-icons", () => {
    // eslint-disable-next-line @typescript-eslint/no-require-imports
  const ReactModule = require("react");
    // eslint-disable-next-line @typescript-eslint/no-require-imports
  const { Text } = require("react-native");
  return {
    Ionicons: ({ name }: { name: string }) =>
      ReactModule.createElement(Text, null, name),
  };
});

import { endpoints } from "@/lib/endpoints";
import { router } from "expo-router";
import { ThemeProvider } from "@/theme/theme-provider";
import { LoginScreen } from "@/screens/login-screen";
import { DashboardScreen } from "@/screens/dashboard-screen";
import { InventoryScreen } from "@/screens/inventory-screen";
import { ProductDetailScreen } from "@/screens/product-detail-screen";
import { SalesScreen } from "@/screens/sales-screen";
import { AssistantScreen } from "@/screens/assistant-screen";

const owner: User = {
  id: "u1",
  business_id: "b1",
  name: "Amina",
  email: "amina@example.com",
  role: "owner",
  active: true,
};

const product = {
  id: "p1",
  business_id: "b1",
  name: "Cement 50kg",
  category: "Building",
  unit: "bag",
  price: 65000,
  cost_price: 50000,
  sku: "CEM-50",
  price_includes_tax: false,
};

const level = {
  id: "l1",
  business_id: "b1",
  location_id: "loc1",
  product_id: "p1",
  quantity: 20,
  low_stock_threshold: 5,
};

const mocked = endpoints as jest.Mocked<typeof endpoints>;

function renderWithProviders(ui: React.ReactElement) {
  return render(
    <SafeAreaProvider
      initialMetrics={{
        frame: { x: 0, y: 0, width: 390, height: 844 },
        insets: { top: 0, left: 0, right: 0, bottom: 0 },
      }}
    >
      <ThemeProvider>{ui}</ThemeProvider>
    </SafeAreaProvider>,
  );
}

beforeEach(() => {
  jest.clearAllMocks();
  mockAuthState.user = owner;
  mockAuthState.loading = false;
  mockAuthState.sessionExpired = false;
  mockAuthState.signIn = jest.fn();
  mockAuthState.signOut = jest.fn();
  mockAuthState.resendVerification = jest.fn();
});

describe("LoginScreen", () => {
  it("validates fields and signs in with valid credentials", async () => {
    mockAuthState.user = null;
    mockAuthState.signIn.mockResolvedValue(owner);
    await renderWithProviders(<LoginScreen />);

    await fireEvent.press(screen.getByTestId("login-submit"));
    expect(screen.getByText("Enter a valid email address.")).toBeTruthy();
    expect(mockAuthState.signIn).not.toHaveBeenCalled();

    await fireEvent.changeText(screen.getByTestId("login-email"), "amina@example.com");
    await fireEvent.changeText(screen.getByTestId("login-password"), "secret");
    await fireEvent.press(screen.getByTestId("login-submit"));

    await waitFor(() => expect(mockAuthState.signIn).toHaveBeenCalledWith("amina@example.com", "secret"));
    await waitFor(() => expect(router.replace).toHaveBeenCalledWith("/"));
  });

  it("shows the expired-session notice and email verification resend", async () => {
    mockAuthState.user = null;
    mockAuthState.sessionExpired = true;
    mockAuthState.signIn.mockRejectedValue(
      new ApiError("Verify your email", { status: 403, code: "email_not_verified" }),
    );
    await renderWithProviders(<LoginScreen />);
    expect(screen.getByText("Your session expired. Please sign in again.")).toBeTruthy();

    await fireEvent.changeText(screen.getByTestId("login-email"), "amina@example.com");
    await fireEvent.changeText(screen.getByTestId("login-password"), "secret");
    await fireEvent.press(screen.getByTestId("login-submit"));

    await waitFor(() => expect(screen.getByText("Resend verification email")).toBeTruthy());
    mockAuthState.resendVerification.mockResolvedValue(undefined);
    await fireEvent.press(screen.getByText("Resend verification email"));
    await waitFor(() =>
      expect(mockAuthState.resendVerification).toHaveBeenCalledWith("amina@example.com"),
    );
  });
});

describe("DashboardScreen", () => {
  it("renders business-health metrics", async () => {
    mocked.overview.mockResolvedValue({
      revenue: 1234500,
      profit: 456700,
      sale_count: 12,
      average_sale: 102875,
      units_sold: 40,
      customer_credit: 250000,
      supplier_debt: 120000,
      low_stock_count: 2,
    });
    await renderWithProviders(<DashboardScreen />);
    await waitFor(() => expect(screen.getByText("Hello, Amina")).toBeTruthy());
    expect(screen.getByText("KSh 12,345.00")).toBeTruthy();
    expect(screen.getByText("KSh 4,567.00")).toBeTruthy();
    expect(screen.getByText("KSh 2,500.00")).toBeTruthy();
    expect(screen.getByText("2 low")).toBeTruthy();
  });

  it("restricts the screen for roles without analytics permission", async () => {
    mockAuthState.user = { ...owner, role: "cashier" };
    await renderWithProviders(<DashboardScreen />);
    expect(screen.getByTestId("permission-denied")).toBeTruthy();
    expect(mocked.overview).not.toHaveBeenCalled();
  });
});

describe("Inventory and product detail", () => {
  it("filters inventory and opens low-stock rows", async () => {
    mocked.products.mockResolvedValue([product]);
    mocked.inventoryLevels.mockResolvedValue([level]);
    await renderWithProviders(<InventoryScreen />);
    await waitFor(() => expect(screen.getByText("Cement 50kg")).toBeTruthy());
    expect(screen.getByText("Low stock only (0)")).toBeTruthy();

    await fireEvent.changeText(screen.getByTestId("inventory-search"), "paint");
    expect(screen.getByText("No matching products")).toBeTruthy();
  });

  it("renders product stock, price and movements", async () => {
    mocked.product.mockResolvedValue(product);
    mocked.inventoryLevels.mockResolvedValue([{ ...level, quantity: 3 }]);
    mocked.productMovements.mockResolvedValue([
      {
        id: "m1",
        business_id: "b1",
        location_id: "loc1",
        product_id: "p1",
        type: "sale",
        quantity: -2,
        note: "sale sale-1",
        created_at: "2026-01-15T10:00:00Z",
      },
    ]);
    await renderWithProviders(<ProductDetailScreen />);
    await waitFor(() => expect(screen.getByText("Cement 50kg")).toBeTruthy());
    expect(screen.getByText("KSh 650.00")).toBeTruthy();
    expect(screen.getByText("3 bag")).toBeTruthy();
    expect(screen.getByText("Sale")).toBeTruthy();
    expect(screen.getByText("-2")).toBeTruthy();
  });
});

describe("SalesScreen", () => {
  it("adds products, prices via preview and records a cash sale", async () => {
    mocked.products.mockResolvedValue([product]);
    mocked.inventoryLevels.mockResolvedValue([level]);
    mocked.customers.mockResolvedValue([]);
    mocked.previewSale.mockResolvedValue({
      subtotal: 130000,
      tax_amount: 0,
      rule_discount: 0,
      promo_discount: 0,
      loyalty_discount: 0,
      manual_discount: 0,
      discount: 0,
      total: 130000,
      messages: [],
      lines: [],
    });
    mocked.createSale.mockResolvedValue({
      id: "sale-1",
      sale_type: "cash",
      total_amount: 130000,
      tax_amount: 0,
      discount: 0,
      created_at: "2026-01-15T10:00:00Z",
    });

    await renderWithProviders(<SalesScreen />);
    await waitFor(() => expect(screen.getByText("Cement 50kg")).toBeTruthy());
    await fireEvent.press(screen.getByTestId("add-product-p1"));
    await fireEvent.press(screen.getByTestId("add-product-p1"));

    await waitFor(
      () => expect(screen.getByTestId("sale-quote-total").props.children).toBe("KSh 1,300.00"),
      { timeout: 2000 },
    );
    expect(mocked.previewSale).toHaveBeenCalledWith(
      { sale_type: "cash", items: [{ product_id: "p1", quantity: 2 }] },
      expect.anything(),
    );

    await fireEvent.press(screen.getByTestId("sale-submit"));
    await waitFor(() => expect(screen.getByText("Sale recorded")).toBeTruthy());
    expect(mocked.createSale).toHaveBeenCalledWith({
      sale_type: "cash",
      items: [{ product_id: "p1", quantity: 2 }],
    });
  });

  it("requires a customer before submitting a credit sale", async () => {
    mocked.products.mockResolvedValue([product]);
    mocked.inventoryLevels.mockResolvedValue([level]);
    mocked.customers.mockResolvedValue([]);
    await renderWithProviders(<SalesScreen />);
    await waitFor(() => expect(screen.getByText("Cement 50kg")).toBeTruthy());
    await fireEvent.press(screen.getByTestId("add-product-p1"));
    await fireEvent.press(screen.getByLabelText("Credit sale"));
    expect(screen.getByText(/Choose a customer to see credit pricing/)).toBeTruthy();
    expect(screen.getByTestId("sale-submit").props.accessibilityState.disabled).toBe(true);
  });
});

describe("AssistantScreen", () => {
  it("interprets a sale, shows confirmation state and records after confirm", async () => {
    mocked.interpret.mockResolvedValue({
      Kind: "sale",
      Understood: true,
      ProductID: "p1",
      ProductName: "Cement 50kg",
      Quantity: 2,
      UnitPrice: 65000,
      TotalAmount: 130000,
      Message: "Sell 2 x Cement 50kg — total KSh 1,300.00. Confirm?",
    });
    mocked.confirmAssistantSale.mockResolvedValue({
      ID: "sale-9",
      TotalAmount: 130000,
    });

    await renderWithProviders(<AssistantScreen />);
    await fireEvent.changeText(screen.getByTestId("assistant-input"), "sold 2 cement");
    await fireEvent.press(screen.getByTestId("assistant-send"));

    await waitFor(() => expect(screen.getByText("Needs confirmation")).toBeTruthy());
    expect(mocked.interpret).toHaveBeenCalledWith({ text: "sold 2 cement", history: [] });

    await fireEvent.press(screen.getByLabelText("Confirm sale of 2 Cement 50kg"));
    await waitFor(() =>
      expect(screen.getByText(/Sale recorded — total KSh 1,300.00/)).toBeTruthy(),
    );
    expect(mocked.confirmAssistantSale).toHaveBeenCalledWith({
      product_id: "p1",
      quantity: 2,
    });
    expect(screen.getByText("Confirmed")).toBeTruthy();
  });

  it("cancels a preview without recording a sale", async () => {
    mocked.interpret.mockResolvedValue({
      Kind: "sale",
      Understood: true,
      ProductID: "p1",
      ProductName: "Cement 50kg",
      Quantity: 1,
      UnitPrice: 65000,
      TotalAmount: 65000,
      Message: "Sell 1 x Cement 50kg. Confirm?",
    });
    await renderWithProviders(<AssistantScreen />);
    await fireEvent.changeText(screen.getByTestId("assistant-input"), "sold 1 cement");
    await fireEvent.press(screen.getByTestId("assistant-send"));
    await waitFor(() => expect(screen.getByText("Cancel")).toBeTruthy());
    await fireEvent.press(screen.getByText("Cancel"));
    expect(screen.getByText("Cancelled")).toBeTruthy();
    expect(screen.getByText("Sale cancelled. Nothing was recorded.")).toBeTruthy();
    expect(mocked.confirmAssistantSale).not.toHaveBeenCalled();
  });
});
