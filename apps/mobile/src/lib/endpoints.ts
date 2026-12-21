import {
  assistantConfirmResponseSchema,
  assistantPreviewSchema,
  createSaleRequestSchema,
  createApiClient,
  customersSchema,
  interpretRequestSchema,
  loginResponseSchema,
  overviewSchema,
  priceQuoteSchema,
  productSchema,
  productsSchema,
  recordedSaleSchema,
  stockLevelsSchema,
  stockMovementsSchema,
  userSchema,
  type ApiClient,
  type AssistantConfirmRequest,
  type AssistantPreview,
  type AssistantSaleResult,
  type CreateSaleRequest,
  type Customer,
  type InterpretRequest,
  type LoginInput,
  type LoginResponse,
  type Overview,
  type PriceQuote,
  type Product,
  type RecordedSale,
  type StockLevel,
  type StockMovement,
  type User,
} from "@business-os/shared";
import { getApiBaseUrl } from "./config";
import { loadSession } from "./secure-storage";

let sessionExpiredHandler: (() => void | Promise<void>) | null = null;

/** Registers the auth-layer callback invoked after a protected 401. */
export function setSessionExpiredHandler(
  handler: (() => void | Promise<void>) | null,
): () => void {
  sessionExpiredHandler = handler;
  return () => {
    if (sessionExpiredHandler === handler) sessionExpiredHandler = null;
  };
}

export const api: ApiClient = createApiClient({
  baseUrl: getApiBaseUrl(),
  getToken: async () => (await loadSession()).token,
  onUnauthorized: async () => {
    await sessionExpiredHandler?.();
  },
});

export function createEndpoints(client: ApiClient) {
  return {
    login: (input: LoginInput): Promise<LoginResponse> =>
      client.post("/auth/login", input, {
        auth: false,
        schema: loginResponseSchema,
        skipUnauthorizedHandler: true,
      }),
    me: (signal?: AbortSignal): Promise<User> =>
      client.get("/auth/me", { schema: userSchema, signal }),
    resendVerification: (email: string): Promise<unknown> =>
      client.post(
        "/auth/email/resend",
        { email },
        { auth: false, skipUnauthorizedHandler: true },
      ),
    overview: (signal?: AbortSignal): Promise<Overview> =>
      client.get("/analytics/overview", { schema: overviewSchema, signal }),
    products: (signal?: AbortSignal): Promise<Product[]> =>
      client.get("/products", { schema: productsSchema, signal }),
    inventoryLevels: (signal?: AbortSignal): Promise<StockLevel[]> =>
      client.get("/inventory/levels", { schema: stockLevelsSchema, signal }),
    product: (id: string, signal?: AbortSignal): Promise<Product> =>
      client.get(`/products/${id}`, { schema: productSchema, signal }),
    productMovements: (
      productId: string,
      signal?: AbortSignal,
    ): Promise<StockMovement[]> =>
      client.get(`/inventory/movements/${productId}`, {
        schema: stockMovementsSchema,
        signal,
      }),
    customers: (signal?: AbortSignal): Promise<Customer[]> =>
      client.get("/customers", { schema: customersSchema, signal }),
    previewSale: (
      payload: CreateSaleRequest,
      signal?: AbortSignal,
    ): Promise<PriceQuote> =>
      client.post("/sales/preview", createSaleRequestSchema.parse(payload), {
        schema: priceQuoteSchema,
        signal,
      }),
    createSale: (payload: CreateSaleRequest): Promise<RecordedSale> =>
      client.post("/sales", createSaleRequestSchema.parse(payload), {
        schema: recordedSaleSchema,
      }),
    interpret: (
      payload: InterpretRequest,
      signal?: AbortSignal,
    ): Promise<AssistantPreview> =>
      client.post("/assistant/interpret", interpretRequestSchema.parse(payload), {
        schema: assistantPreviewSchema,
        signal,
      }),
    confirmAssistantSale: (
      payload: AssistantConfirmRequest,
    ): Promise<AssistantSaleResult> =>
      client.post("/assistant/confirm", payload, {
        schema: assistantConfirmResponseSchema,
      }),
  };
}

export const endpoints = createEndpoints(api);
