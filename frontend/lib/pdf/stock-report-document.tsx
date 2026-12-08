import { Document, Page, Text, View } from "@react-pdf/renderer";
import { PdfFooter, PdfHeader, pdfStyles } from "./pdf-layout";
import { formatPdfDateTime } from "./format";
import type { StockReportPdfData } from "./types";

export function StockReportDocument({ data }: { data: StockReportPdfData }) {
  return (
    <Document>
      <Page size="A4" style={pdfStyles.page}>
        <PdfHeader branding={data.branding} title="STOCK REPORT" subtitle={data.locationName} />
        <View style={[pdfStyles.between, pdfStyles.section]}>
          <View><Text style={pdfStyles.label}>Location</Text><Text style={pdfStyles.value}>{data.locationName}</Text></View>
          <View><Text style={pdfStyles.label}>Generated</Text><Text>{formatPdfDateTime(data.generatedAt)}</Text></View>
        </View>
        <View style={[pdfStyles.row, { gap: 12, marginBottom: 12 }]}>
          <View style={{ flex: 1, backgroundColor: "#f3f4f6", padding: 8 }}><Text style={pdfStyles.label}>Products</Text><Text style={pdfStyles.value}>{data.productCount}</Text></View>
          <View style={{ flex: 1, backgroundColor: "#f3f4f6", padding: 8 }}><Text style={pdfStyles.label}>Total units</Text><Text style={pdfStyles.value}>{data.totalUnits}</Text></View>
          <View style={{ flex: 1, backgroundColor: "#f3f4f6", padding: 8 }}><Text style={pdfStyles.label}>Low stock</Text><Text style={pdfStyles.value}>{data.lowStockCount}</Text></View>
        </View>
        <View style={pdfStyles.table}>
          <View style={pdfStyles.tableHead}>
            <Text style={[pdfStyles.cell, { flex: 4 }]}>Product</Text>
            <Text style={[pdfStyles.cell, { flex: 2 }]}>Code</Text>
            <Text style={[pdfStyles.cellRight, { flex: 1 }]}>Unit</Text>
            <Text style={[pdfStyles.cellRight, { flex: 1 }]}>Qty</Text>
            <Text style={[pdfStyles.cellRight, { flex: 1 }]}>Threshold</Text>
            <Text style={[pdfStyles.cellRight, { flex: 1 }]}>Status</Text>
          </View>
          {data.rows.map((row, index) => (
            <View key={index} style={pdfStyles.tableRow} wrap={false}>
              <Text style={[pdfStyles.cell, { flex: 4 }]}>{row.productName}</Text>
              <Text style={[pdfStyles.cell, { flex: 2 }]}>{row.code || "—"}</Text>
              <Text style={[pdfStyles.cellRight, { flex: 1 }]}>{row.unit}</Text>
              <Text style={[pdfStyles.cellRight, { flex: 1 }]}>{row.quantity}</Text>
              <Text style={[pdfStyles.cellRight, { flex: 1 }]}>{row.threshold}</Text>
              <Text style={[pdfStyles.cellRight, { flex: 1, fontFamily: row.status === "Low" ? "Helvetica-Bold" : "Helvetica" }]}>{row.status}</Text>
            </View>
          ))}
        </View>
        <PdfFooter branding={data.branding} />
      </Page>
    </Document>
  );
}
