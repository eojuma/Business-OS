import React, { useState } from "react";
import { Alert, StyleSheet, Text, View } from "react-native";
import { router, type Href } from "expo-router";
import { Ionicons } from "@expo/vector-icons";
import { PERMISSIONS, roleLabel } from "@business-os/shared";
import { useAuth } from "@/hooks/useAuth";
import { usePermissions } from "@/hooks/usePermissions";
import { getApiBaseUrl } from "@/lib/config";
import { AppButton, Card, PermissionDenied, Screen, ScreenHeader, SectionLabel } from "@/components/ui";
import { ThemeToggle } from "@/components/theme-toggle";
import { useTheme } from "@/theme/theme-provider";
import { spacing, typography } from "@/theme/tokens";

export function AccountScreen() {
  const { colors } = useTheme();
  const { user, signOut } = useAuth();
  const { can } = usePermissions();
  const [signingOut, setSigningOut] = useState(false);

  async function performSignOut() {
    if (signingOut) return;
    setSigningOut(true);
    try {
      await signOut();
      router.replace("/login" as Href);
    } finally {
      setSigningOut(false);
    }
  }

  function confirmSignOut() {
    Alert.alert(
      "Sign out",
      "You will need to sign in again on this device.",
      [
        { text: "Cancel", style: "cancel" },
        { text: "Sign out", style: "destructive", onPress: () => void performSignOut() },
      ],
      { cancelable: true },
    );
  }

  if (!can(PERMISSIONS.accountSelf)) {
    return (
      <Screen>
        <ScreenHeader eyebrow="Profile" title="Account" />
        <PermissionDenied message="Your role does not have access to account settings." />
      </Screen>
    );
  }

  return (
    <Screen testID="account-screen">
      <ScreenHeader
        eyebrow="Profile"
        title="Account"
        subtitle="Session, appearance and connection details."
      />

      <Card style={styles.profileCard}>
        <View style={styles.identityRow}>
          <View style={[styles.avatar, { backgroundColor: colors.primarySoft }]}>
            <Ionicons name="person-outline" size={22} color={colors.primary} />
          </View>
          <View style={styles.identityText}>
            <Text
              accessibilityRole="header"
              style={[styles.name, { color: colors.foreground }]}
            >
              {user?.name ?? "Signed in"}
            </Text>
            <Text style={[styles.email, { color: colors.muted }]}>
              {user?.email ?? ""}
            </Text>
          </View>
        </View>
        <View style={[styles.divider, { backgroundColor: colors.borderSubtle }]} />
        <View style={styles.infoRow}>
          <Text style={[styles.infoLabel, { color: colors.muted }]}>Role</Text>
          <Text style={[styles.infoValue, { color: colors.foreground }]}>
            {roleLabel(user?.role)}
          </Text>
        </View>
        <View style={[styles.divider, { backgroundColor: colors.borderSubtle }]} />
        <View style={styles.infoRow}>
          <Text style={[styles.infoLabel, { color: colors.muted }]}>Business ID</Text>
          <Text
            selectable
            style={[styles.infoValue, styles.mono, { color: colors.foreground }]}
          >
            {user?.business_id ?? "—"}
          </Text>
        </View>
      </Card>

      <View style={styles.section}>
        <SectionLabel>Appearance</SectionLabel>
        <Card style={styles.appearanceCard}>
          <ThemeToggle />
          <Text style={[styles.hint, { color: colors.muted }]}>
            Choose light, dark or follow your device setting. The app uses the same
            palette as the web workspace.
          </Text>
        </Card>
      </View>

      <View style={styles.section}>
        <SectionLabel>Connection</SectionLabel>
        <Card style={styles.appearanceCard}>
          <Text style={[styles.infoLabel, { color: colors.muted }]}>API base URL</Text>
          <Text
            selectable
            style={[styles.infoValue, styles.mono, { color: colors.foreground }]}
          >
            {getApiBaseUrl()}
          </Text>
          <Text style={[styles.hint, { color: colors.muted }]}>
            Set EXPO_PUBLIC_API_URL before starting the app to point at a local
            network address or deployed API.
          </Text>
        </Card>
      </View>

      <View style={styles.section}>
        <AppButton
          testID="account-sign-out"
          title={signingOut ? "Signing out..." : "Sign out"}
          icon="log-out-outline"
          variant="danger"
          loading={signingOut}
          onPress={confirmSignOut}
        />
      </View>
    </Screen>
  );
}

const styles = StyleSheet.create({
  profileCard: {
    gap: spacing.sm,
  },
  identityRow: {
    flexDirection: "row",
    alignItems: "center",
    gap: spacing.md,
    marginBottom: spacing.xs,
  },
  avatar: {
    width: 48,
    height: 48,
    borderRadius: 24,
    alignItems: "center",
    justifyContent: "center",
  },
  identityText: {
    flex: 1,
    gap: 2,
  },
  name: {
    fontSize: typography.lg,
    fontWeight: "700",
  },
  email: {
    fontSize: typography.sm,
  },
  divider: {
    height: 1,
  },
  infoRow: {
    flexDirection: "row",
    alignItems: "center",
    justifyContent: "space-between",
    gap: spacing.md,
    paddingVertical: spacing.sm,
  },
  infoLabel: {
    fontSize: typography.xs,
    fontWeight: "600",
  },
  infoValue: {
    fontSize: typography.sm,
    fontWeight: "700",
    flexShrink: 1,
    textAlign: "right",
  },
  mono: {
    fontSize: typography.xs,
  },
  section: {
    marginTop: spacing.xl,
  },
  appearanceCard: {
    gap: spacing.sm,
  },
  hint: {
    fontSize: typography.xs,
    lineHeight: 18,
  },
});
