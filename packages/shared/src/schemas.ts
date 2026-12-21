import { z } from "zod";

const nonEmptyId = z.string().min(1);

export const userSchema = z
  .object({
    id: nonEmptyId,
    name: z.string(),
    email: z.string(),
    role: z.string(),
    business_id: nonEmptyId,
    active: z.boolean().default(true),
    email_verified: z.boolean().optional(),
  })
  .passthrough();

export type User = z.infer<typeof userSchema>;

export const loginInputSchema = z.object({
  email: z.string().trim().email("Enter a valid email address."),
  password: z.string().min(1, "Enter your password."),
});

export type LoginInput = z.infer<typeof loginInputSchema>;

export const loginResponseSchema = z.object({
  token: z.string().min(1),
  user: userSchema,
});

export type LoginResponse = z.infer<typeof loginResponseSchema>;

export const overviewSchema = z.object({
  revenue: z.number(),
  profit: z.number(),
  sale_count: z.number(),
  average_sale: z.number(),
  units_sold: z.number(),
  customer_credit: z.number(),
  supplier_debt: z.number(),
  low_stock_count: z.number(),
});

export type Overview = z.infer<typeof overviewSchema>;

export const productSchema = z
  .object({
    id: nonEmptyId,
    business_id: nonEmptyId,
    name: z.string(),
    category: z.string().default(""),
    unit: z.string().default("unit"),
    price: z.number(),
    cost_price: z.number().default(0),
    sku: z.string().optional(),
    barcode: z.string().optional(),
    reorder_point: z.number().nullable().optional(),
    reorder_quantity: z.number().nullable().optional(),
    tax_name: z.string().optional(),
    tax_rate_bps: z.number().optional(),
    price_includes_tax: z.boolean().optional(),
  })
  .passthrough();

export type Product = z.infer<typeof productSchema>;
export const productsSchema = z.array(productSchema);

export const stockLevelSchema = z.object({
  id: nonEmptyId,
  business_id: nonEmptyId,
  location_id: nonEmptyId,
  product_id: nonEmptyId,
  quantity: z.number(),
  low_stock_threshold: z.number(),
  updated_at: z.string().optional(),
});

export type StockLevel = z.infer<typeof stockLevelSchema>;
export const stockLevelsSchema = z.array(stockLevelSchema);

export const movementTypeSchema = z.enum([
  "restock",
  "sale",
  "adjustment",
  "return",
  "transfer_in",
  "transfer_out",
]);

export type MovementType = z.infer<typeof movementTypeSchema>;

export const stockMovementSchema = z.object({
  id: nonEmptyId,
  business_id: nonEmptyId,
  location_id: nonEmptyId,
  product_id: nonEmptyId,
  transfer_id: z.string().nullable().optional(),
  type: movementTypeSchema,
  quantity: z.number(),
  note: z.string().optional(),
  created_at: z.string(),
});

export type StockMovement = z.infer<typeof stockMovementSchema>;
export const stockMovementsSchema = z.array(stockMovementSchema);

export const customerSchema = z
  .object({
    id: nonEmptyId,
    business_id: nonEmptyId,
    name: z.string(),
    phone: z.string().optional(),
    email: z.string().optional(),
    balance: z.number().default(0),
    credit_limit: z.number().default(0),
    credit_hold: z.boolean().optional(),
  })
  .passthrough();

export type Customer = z.infer<typeof customerSchema>;
export const customersSchema = z.array(customerSchema);

export const saleTypeSchema = z.enum(["cash", "credit"]);

export type SaleType = z.infer<typeof saleTypeSchema>;

export const saleItemInputSchema = z.object({
  product_id: nonEmptyId,
  quantity: z.number().int().positive(),
});

export type SaleItemInput = z.infer<typeof saleItemInputSchema>;

export const createSaleRequestSchema = z.object({
  sale_type: saleTypeSchema.default("cash"),
  customer_id: nonEmptyId.optional(),
  location_id: nonEmptyId.optional(),
  note: z.string().optional(),
  items: z.array(saleItemInputSchema).min(1, "Add at least one product."),
});

export type CreateSaleRequest = z.infer<typeof createSaleRequestSchema>;

export const quoteLineSchema = z
  .object({
    product_id: nonEmptyId,
    quantity: z.number(),
    unit_price: z.number(),
    subtotal: z.number(),
    discount: z.number().default(0),
    rule_id: z.string().nullable().optional(),
    rule_name: z.string().optional(),
    total: z.number(),
  })
  .passthrough();

export const priceQuoteSchema = z
  .object({
    subtotal: z.number(),
    tax_amount: z.number(),
    rule_discount: z.number().default(0),
    promo_discount: z.number().default(0),
    loyalty_discount: z.number().default(0),
    manual_discount: z.number().default(0),
    discount: z.number(),
    total: z.number(),
    promo_code: z.string().optional(),
    promo_valid: z.boolean().optional(),
    loyalty_enabled: z.boolean().optional(),
    messages: z.array(z.string()).default([]),
    lines: z.array(quoteLineSchema).default([]),
  })
  .passthrough();

export type PriceQuote = z.infer<typeof priceQuoteSchema>;

export const recordedSaleSchema = z
  .object({
    id: nonEmptyId,
    sale_type: saleTypeSchema.or(z.string()),
    total_amount: z.number(),
    tax_amount: z.number().default(0),
    discount: z.number().default(0),
    customer_id: z.string().optional(),
    created_at: z.string(),
    line_items: z.array(z.unknown()).optional(),
  })
  .passthrough();

export type RecordedSale = z.infer<typeof recordedSaleSchema>;

export const assistantHistoryRoleSchema = z.enum(["user", "assistant"]);

export const assistantHistoryMessageSchema = z.object({
  role: assistantHistoryRoleSchema,
  text: z.string(),
});

export type AssistantHistoryMessage = z.infer<typeof assistantHistoryMessageSchema>;

export const interpretRequestSchema = z.object({
  text: z.string().trim().min(1, "Type a message."),
  history: z.array(assistantHistoryMessageSchema).default([]),
});

export type InterpretRequest = z.infer<typeof interpretRequestSchema>;

// The assistant service exposes Go field names (no json tags), so the mobile
// and web clients must read the capitalized response keys.
export const assistantPreviewSchema = z
  .object({
    Kind: z.string(),
    Understood: z.boolean(),
    ProductID: z.string().default(""),
    ProductName: z.string().default(""),
    Quantity: z.number().default(0),
    UnitPrice: z.number().default(0),
    TotalAmount: z.number().default(0),
    Message: z.string(),
  })
  .passthrough();

export type AssistantPreview = z.infer<typeof assistantPreviewSchema>;

export const assistantConfirmRequestSchema = z.object({
  product_id: nonEmptyId,
  quantity: z.number().int().positive(),
});

export type AssistantConfirmRequest = z.infer<typeof assistantConfirmRequestSchema>;

export const assistantSaleResultSchema = z
  .object({
    ID: nonEmptyId,
    TotalAmount: z.number(),
  })
  .passthrough();

export type AssistantSaleResult = z.infer<typeof assistantSaleResultSchema>;

export const assistantConfirmResponseSchema = assistantSaleResultSchema;

export const unauthorizedMessage = "Your session expired. Please sign in again.";
