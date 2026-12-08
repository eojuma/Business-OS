/* eslint-disable jsx-a11y/alt-text -- react-pdf Image has no alt prop */
import { Image, StyleSheet, Text, View } from "@react-pdf/renderer";
import type { PdfBranding } from "./types";

export const pdfStyles = StyleSheet.create({
  page: { paddingTop: 36, paddingHorizontal: 36, paddingBottom: 48, fontFamily: "Helvetica", fontSize: 9, color: "#111827" },
  header: { flexDirection: "row", justifyContent: "space-between", borderBottomWidth: 1, borderBottomColor: "#d1d5db", paddingBottom: 14, marginBottom: 18 },
  brand: { flexDirection: "row", gap: 10, maxWidth: "60%" },
  logo: { width: 46, height: 46, objectFit: "contain" },
  businessName: { fontSize: 16, fontFamily: "Helvetica-Bold", marginBottom: 3 },
  muted: { color: "#6b7280" },
  title: { fontSize: 18, fontFamily: "Helvetica-Bold", textAlign: "right" },
  subtitle: { fontSize: 9, color: "#6b7280", textAlign: "right", marginTop: 2 },
  section: { marginBottom: 14 },
  row: { flexDirection: "row" },
  between: { flexDirection: "row", justifyContent: "space-between" },
  label: { color: "#6b7280", marginBottom: 2 },
  value: { fontFamily: "Helvetica-Bold", marginBottom: 2 },
  table: { borderTopWidth: 1, borderTopColor: "#d1d5db", marginTop: 8 },
  tableHead: { flexDirection: "row", backgroundColor: "#f3f4f6", paddingVertical: 6, paddingHorizontal: 4 },
  tableRow: { flexDirection: "row", borderBottomWidth: 1, borderBottomColor: "#e5e7eb", paddingVertical: 5, paddingHorizontal: 4 },
  cell: { fontSize: 8 },
  cellRight: { fontSize: 8, textAlign: "right" },
  footer: { position: "absolute", bottom: 22, left: 36, right: 36, borderTopWidth: 1, borderTopColor: "#e5e7eb", paddingTop: 6, fontSize: 7, color: "#6b7280", flexDirection: "row", justifyContent: "space-between" },
});

export function PdfHeader({ branding, title, subtitle }: { branding: PdfBranding; title: string; subtitle?: string }) {
  return (
    <View style={pdfStyles.header}>
      <View style={pdfStyles.brand}>
        {branding.logoUrl && (
          <Image src={branding.logoUrl} style={pdfStyles.logo} />
        )}
        <View>
          <Text style={pdfStyles.businessName}>{branding.name}</Text>
          {branding.address && <Text style={pdfStyles.muted}>{branding.address}</Text>}
          {branding.phone && <Text style={pdfStyles.muted}>{branding.phone}</Text>}
          {branding.email && <Text style={pdfStyles.muted}>{branding.email}</Text>}
        </View>
      </View>
      <View>
        <Text style={pdfStyles.title}>{title}</Text>
        {subtitle && <Text style={pdfStyles.subtitle}>{subtitle}</Text>}
      </View>
    </View>
  );
}

export function PdfFooter({ branding }: { branding: PdfBranding }) {
  return (
    <View style={pdfStyles.footer} fixed>
      <Text>{branding.name}</Text>
      <Text render={({ pageNumber, totalPages }) => `Page ${pageNumber} of ${totalPages}`} />
    </View>
  );
}
