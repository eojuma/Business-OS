import { Document, Page, Text, View } from "@react-pdf/renderer";
import { PdfFooter, PdfHeader, pdfStyles } from "./pdf-layout";
import { formatPdfDateTime } from "./format";
import type { DeliveryNotePdfData } from "./types";

export function DeliveryNoteDocument({ data }: { data: DeliveryNotePdfData }) {
  return (
    <Document>
      <Page size="A4" style={pdfStyles.page}>
        <PdfHeader branding={data.branding} title="DELIVERY NOTE" subtitle={`Delivery ${data.deliveryId.slice(0, 8).toUpperCase()}`} />
        <View style={[pdfStyles.between, pdfStyles.section]}>
          <View>
            <Text style={pdfStyles.label}>Source</Text>
            <Text style={pdfStyles.value}>{data.sourceReference}</Text>
            <Text style={pdfStyles.muted}>{data.sourceType}</Text>
          </View>
          <View>
            <Text style={pdfStyles.label}>Status</Text>
            <Text style={pdfStyles.value}>{data.status.toUpperCase()}</Text>
            {data.carrier && <Text style={pdfStyles.muted}>Carrier: {data.carrier}</Text>}
            {data.trackingNumber && <Text style={pdfStyles.muted}>Tracking: {data.trackingNumber}</Text>}
          </View>
          <View>
            <Text style={pdfStyles.label}>Dispatched</Text>
            <Text>{formatPdfDateTime(data.dispatchedAt)}</Text>
            <Text style={[pdfStyles.label, { marginTop: 6 }]}>Delivered</Text>
            <Text>{formatPdfDateTime(data.deliveredAt)}</Text>
          </View>
        </View>

        <View style={pdfStyles.table}>
          <View style={pdfStyles.tableHead}>
            <Text style={[pdfStyles.cell, { flex: 6 }]}>Item</Text>
            <Text style={[pdfStyles.cellRight, { flex: 2 }]}>Quantity</Text>
          </View>
          {data.items.map((item, index) => (
            <View key={index} style={pdfStyles.tableRow}>
              <Text style={[pdfStyles.cell, { flex: 6 }]}>{item.productName}</Text>
              <Text style={[pdfStyles.cellRight, { flex: 2 }]}>{item.quantity}</Text>
            </View>
          ))}
        </View>

        {data.notes && (
          <View style={[pdfStyles.section, { marginTop: 14 }]}>
            <Text style={pdfStyles.label}>Notes</Text>
            <Text>{data.notes}</Text>
          </View>
        )}

        <View style={[pdfStyles.row, { marginTop: 40, gap: 40 }]}>
          <View style={{ flex: 1, borderTopWidth: 1, borderTopColor: "#9ca3af", paddingTop: 5 }}>
            <Text style={pdfStyles.label}>Delivered by</Text>
          </View>
          <View style={{ flex: 1, borderTopWidth: 1, borderTopColor: "#9ca3af", paddingTop: 5 }}>
            <Text style={pdfStyles.label}>Received by</Text>
          </View>
        </View>
        <PdfFooter branding={data.branding} />
      </Page>
    </Document>
  );
}
