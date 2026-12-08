# Tax handling

Tax is calculated in integer minor units. Percent rates are stored as basis
points (16% = `1600`) so no floating point value reaches a monetary column.

## Rounding rules

- Tax is calculated per line, not on the document total.
- Exclusive pricing: `tax = round_half_up(net * rate_bps / 10000)`.
- Inclusive pricing: `tax = round_half_up(gross * rate_bps / (10000 + rate_bps))`;
  net is `gross - tax`.
- One rounding step is applied per line. Document totals sum the resulting
  integer line amounts; the document total is never rounded again.
- Prorated returns and partial receipts use the same half-up rule. A reversal
  prorates the cumulative quantity and subtracts the previously reversed
  amount, so multiple partial returns cannot drift past the original tax.

## VAT

- A business can define multiple VAT rates. One active rate may be the default.
- A product may select a VAT rate and declare whether its price includes tax.
  A product without a selected rate uses the business default VAT rate.
- Each sale, quotation, purchase and return line stores a snapshot of the tax
  rate name, basis points, inclusive flag, net amount and tax amount. Changing
  a rate later never rewrites an existing document.
- Output VAT comes from invoices, net of completed customer returns. Quotations
  never create invoices and therefore never create output VAT.
- Input VAT comes from fully received purchases.
- Product cost price and cost of goods sold use the net purchase cost. Supplier
  payables use the gross received value.

## Withholding

- Withholding is configured as a default `withholding` tax rate per business.
- It is applied to the net total of received purchases.
- It is informational in this release: it is recorded and reported, but it does
  not change supplier balances or payment flows.
- It is reported separately from output and input VAT.

## Discounts

- Tax is calculated on line prices before a document-level discount.
- The discount reduces the payable total only; it does not reduce the recorded
  tax amount in this release.
- A future release may allocate discounts across lines before tax if statutory
  requirements demand it.

## Receipts

"Receipts" means the printable sale receipt in the sales workspace. The receipt
OCR module is unrelated and does not define tax lines.
