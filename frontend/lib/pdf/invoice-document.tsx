import { Document, Page, Text, View } from "@react-pdf/renderer";
import { PdfFooter, PdfHeader, pdfStyles } from "./pdf-layout";
import { formatPdfDate, formatPdfMoney } from "./format";
import type { InvoicePdfData } from "./types";

export function InvoiceDocument({ data }: { data: InvoicePdfData }) {
  return (
    <Document>
      <Page size="A4" style={pdfStyles.page}>
        <PdfHeader branding={data.branding} title="INVOICE" subtitle={data.invoiceNumber} />
        <View style={[pdfStyles.between, pdfStyles.section]}>
          <View>
            <Text style={pdfStyles.label}>Billed to</Text>
            <Text style={pdfStyles.value}>{data.customerName}</Text>
            {data.customerPhone && <Text style={pdfStyles.muted}>{data.customerPhone}</Text>}
            {data.customerEmail && <Text style={pdfStyles.muted}>{data.customerEmail}</Text>}
          </View>
          <View>
            <Text style={pdfStyles.label}>Issued</Text>
            <Text>{formatPdfDate(data.issueDate)}</Text>
            <Text style={[pdfStyles.label, { marginTop: 6 }]}>Due</Text>
            <Text>{formatPdfDate(data.dueDate)}</Text>
            <Text style={[pdfStyles.label, { marginTop: 6 }]}>Status</Text>
            <Text style={pdfStyles.value}>{data.status.toUpperCase()}</Text>
          </View>
        </View>

        <View style={pdfStyles.table}>
          <View style={pdfStyles.tableHead}>
            <Text style={[pdfStyles.cell, { flex: 4 }]}>Item</Text>
            <Text style={[pdfStyles.cellRight, { flex: 1 }]}>Qty</Text>
            <Text style={[pdfStyles.cellRight, { flex: 2 }]}>Unit</Text>
            <Text style={[pdfStyles.cellRight, { flex: 2 }]}>Tax</Text>
            <Text style={[pdfStyles.cellRight, { flex: 2 }]}>Amount</Text>
          </View>
          {data.lineItems.map((item, index) => (
            <View key={index} style={pdfStyles.tableRow} wrap={false}>
              <Text style={[pdfStyles.cell, { flex: 4 }]}>{item.productName}</Text>
              <Text style={[pdfStyles.cellRight, { flex: 1 }]}>{item.quantity}</Text>
              <Text style={[pdfStyles.cellRight, { flex: 2 }]}>{formatPdfMoney(item.unitPrice, data.branding)}</Text>
              <Text style={[pdfStyles.cellRight, { flex: 2 }]}>{item.taxLabel}</Text>
              <Text style={[pdfStyles.cellRight, { flex: 2 }]}>{formatPdfMoney(item.amount, data.branding)}</Text>
            </View>
          ))}
        </View>

        <View style={{ marginTop: 12, marginLeft: "auto", width: "45%" }}>
          <View style={pdfStyles.between}><Text style={pdfStyles.label}>Subtotal</Text><Text>{formatPdfMoney(data.subtotal, data.branding)}</Text></View>
          {data.taxAmount > 0 && <View style={pdfStyles.between}><Text style={pdfStyles.label}>VAT included</Text><Text>{formatPdfMoney(data.taxAmount, data.branding)}</Text></View>}
          {data.discount > 0 && <View style={pdfStyles.between}><Text style={pdfStyles.label}>Discount</Text><Text>-{formatPdfMoney(data.discount, data.branding)}</Text></View>}
          <View style={[pdfStyles.between, { borderTopWidth: 1, borderTopColor: "#d1d5db", marginTop: 5, paddingTop: 5 }]}><Text style={pdfStyles.value}>Total</Text><Text style={pdfStyles.value}>{formatPdfMoney(data.total, data.branding)}</Text></View>
          <View style={pdfStyles.between}><Text style={pdfStyles.label}>Paid</Text><Text>{formatPdfMoney(data.amountPaid, data.branding)}</Text></View>
          <View style={pdfStyles.between}><Text style={pdfStyles.value}>Balance</Text><Text style={pdfStyles.value}>{formatPdfMoney(data.balance, data.branding)}</Text></View>
        </View>
        <PdfFooter branding={data.branding} />
      </Page>
    </Document>
  );
}
