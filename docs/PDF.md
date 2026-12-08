# PDF documents

Business OS can generate branded PDFs in the browser for:

- invoices
- delivery notes
- stock reports

The shared PDF service lives in `frontend/lib/pdf`. It combines the signed-in
business profile with the screen's existing data and downloads the result.

## Branding

The business profile provides the name, phone, email, address and optional
`logo_url`. The logo may be an HTTPS URL or a `data:image/...` URL.

The same branding appears on every generated document.

## Documents

- Invoice PDF: customer, issue/due dates, status, line items, tax, subtotal,
  discount, total, paid and balance.
- Delivery note PDF: source reference, status, carrier, tracking, dispatch
  and delivery timestamps, items, notes and signature lines.
- Stock report PDF: selected location, product codes, quantities, thresholds,
  status and totals.

## Limitations

PDFs are generated in the browser and downloaded directly. They are not stored
on the server. Server-side archival or email delivery can be added later using
the same document data model.
