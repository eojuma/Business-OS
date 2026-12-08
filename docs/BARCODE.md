# Barcode and QR scanning

Products can carry an exact barcode/QR value in addition to their optional SKU.
The value is unique per business and is independent of the SKU.

## Labels

The product list can print a label containing a QR code and, when the value is
valid for Code128, a scannable barcode. The label also prints the barcode value
in human-readable text. Products without a value can generate one from the
product screen.

## Scanning

Scanning accepts two input paths:

- Hardware scanners that type the code and press Enter.
- Camera scanning through `@zxing/browser` for QR codes and common 1D barcodes.

The lookup is exact and case-sensitive. Empty values are never matched. A
missing product returns a clear not-found message and leaves the current form
unchanged.

## Screen behaviour

- Sales: a scan adds the product or increments the existing line.
- Purchases: a scan adds or increments a purchase line and pre-fills the unit
  cost from the product cost price.
- Receiving: a scan increments the matching outstanding line by one, capped at
  the remaining quantity.
- Inventory movements: a scan selects the product for the movement form.

## Security and tenancy

Barcode lookup is scoped to the signed-in business. The same barcode may exist
in different businesses.
