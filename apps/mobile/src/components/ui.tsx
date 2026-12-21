import React, { type ComponentProps, type ReactNode } from "react";
import {
  ActivityIndicator,
  Pressable,
  RefreshControl,
  ScrollView,
  StyleSheet,
  Text,
  TextInput,
  View,
  type KeyboardTypeOptions,
  type StyleProp,
  type TextStyle,
  type ViewStyle,
} from "react-native";
import { SafeAreaView } from "react-native-safe-area-context";
import { Ionicons } from "@expo/vector-icons";
import { useTheme } from "@/theme/theme-provider";
import { radius, spacing, touchTarget, typography } from "@/theme/tokens";

type IconName = ComponentProps<typeof Ionicons>["name"];

export function Screen({
  children,
  scroll = true,
  refreshing = false,
  onRefresh,
  contentStyle,
  testID,
}: {
  children: ReactNode;
  scroll?: boolean;
  refreshing?: boolean;
  onRefresh?: () => void;
  contentStyle?: StyleProp<ViewStyle>;
  testID?: string;
}) {
  const { colors } = useTheme();
  const style = [styles.screen, { backgroundColor: colors.background }];

  if (!scroll) {
    return (
      <SafeAreaView edges={["top"]} style={style} testID={testID}>
        <View style={[styles.content, contentStyle]}>{children}</View>
      </SafeAreaView>
    );
  }

  return (
    <SafeAreaView edges={["top"]} style={style} testID={testID}>
      <ScrollView
        contentContainerStyle={[styles.content, styles.scrollContent, contentStyle]}
        keyboardShouldPersistTaps="handled"
        refreshControl={
          onRefresh ? (
            <RefreshControl
              refreshing={refreshing}
              onRefresh={onRefresh}
              tintColor={colors.primary}
              colors={[colors.primary]}
            />
          ) : undefined
        }
      >
        {children}
      </ScrollView>
    </SafeAreaView>
  );
}

export function ScreenHeader({
  eyebrow,
  title,
  subtitle,
  right,
}: {
  eyebrow?: string;
  title: string;
  subtitle?: string;
  right?: ReactNode;
}) {
  const { colors } = useTheme();
  return (
    <View style={styles.headerRow}>
      <View style={styles.headerText}>
        {eyebrow ? (
          <Text style={[styles.eyebrow, { color: colors.muted }]}>{eyebrow}</Text>
        ) : null}
        <Text
          accessibilityRole="header"
          style={[styles.title, { color: colors.foreground }]}
        >
          {title}
        </Text>
        {subtitle ? (
          <Text style={[styles.subtitle, { color: colors.muted }]}>{subtitle}</Text>
        ) : null}
      </View>
      {right ? <View>{right}</View> : null}
    </View>
  );
}

export function Card({
  children,
  style,
  testID,
}: {
  children: ReactNode;
  style?: StyleProp<ViewStyle>;
  testID?: string;
}) {
  const { colors } = useTheme();
  return (
    <View
      testID={testID}
      style={[
        styles.card,
        {
          backgroundColor: colors.card,
          borderColor: colors.border,
          shadowColor: "#000",
        },
        style,
      ]}
    >
      {children}
    </View>
  );
}

export function Badge({
  label,
  tone = "muted",
}: {
  label: string;
  tone?: "primary" | "warning" | "danger" | "muted";
}) {
  const { colors } = useTheme();
  const palette =
    tone === "danger"
      ? { bg: colors.dangerSoft, fg: colors.danger }
      : tone === "warning"
        ? { bg: colors.warningSoft, fg: colors.warningStrong }
        : tone === "primary"
          ? { bg: colors.primarySoft, fg: colors.primary }
          : { bg: colors.surfaceMuted, fg: colors.muted };
  return (
    <View style={[styles.badge, { backgroundColor: palette.bg }]}>
      <Text style={[styles.badgeText, { color: palette.fg }]}>{label}</Text>
    </View>
  );
}

export function AppButton({
  title,
  onPress,
  disabled = false,
  loading = false,
  variant = "primary",
  icon,
  testID,
  accessibilityLabel,
  style,
}: {
  title: string;
  onPress: () => void;
  disabled?: boolean;
  loading?: boolean;
  variant?: "primary" | "secondary" | "danger";
  icon?: IconName;
  testID?: string;
  accessibilityLabel?: string;
  style?: StyleProp<ViewStyle>;
}) {
  const { colors } = useTheme();
  const isDisabled = disabled || loading;
  const palette =
    variant === "primary"
      ? {
          bg: colors.primarySolid,
          pressed: colors.primarySolidHover,
          border: colors.primarySolid,
          fg: colors.primaryForeground,
        }
      : variant === "danger"
        ? {
            bg: colors.dangerSoft,
            pressed: colors.dangerSoft,
            border: colors.danger,
            fg: colors.danger,
          }
        : {
            bg: colors.card,
            pressed: colors.hover,
            border: colors.border,
            fg: colors.foreground,
          };

  return (
    <Pressable
      testID={testID}
      accessibilityRole="button"
      accessibilityLabel={accessibilityLabel ?? title}
      accessibilityState={{ disabled: isDisabled, busy: loading }}
      disabled={isDisabled}
      onPress={onPress}
      style={({ pressed }) => [
        styles.button,
        {
          backgroundColor: pressed ? palette.pressed : palette.bg,
          borderColor: palette.border,
          opacity: isDisabled ? 0.55 : 1,
        },
        style,
      ]}
    >
      {loading ? (
        <ActivityIndicator size="small" color={palette.fg} />
      ) : icon ? (
        <Ionicons name={icon} size={18} color={palette.fg} />
      ) : null}
      <Text style={[styles.buttonText, { color: palette.fg }]}>{title}</Text>
    </Pressable>
  );
}

export function IconButton({
  icon,
  accessibilityLabel,
  onPress,
  testID,
}: {
  icon: IconName;
  accessibilityLabel: string;
  onPress: () => void;
  testID?: string;
}) {
  const { colors } = useTheme();
  return (
    <Pressable
      testID={testID}
      accessibilityRole="button"
      accessibilityLabel={accessibilityLabel}
      onPress={onPress}
      hitSlop={6}
      style={({ pressed }) => [
        styles.iconButton,
        {
          backgroundColor: pressed ? colors.hover : colors.card,
          borderColor: colors.border,
        },
      ]}
    >
      <Ionicons name={icon} size={20} color={colors.foreground} />
    </Pressable>
  );
}

export function StateView({
  kind,
  title,
  message,
  actionLabel,
  onAction,
  testID,
}: {
  kind: "loading" | "empty" | "error" | "offline";
  title: string;
  message?: string;
  actionLabel?: string;
  onAction?: () => void;
  testID?: string;
}) {
  const { colors } = useTheme();
  const icon: IconName =
    kind === "offline"
      ? "cloud-offline-outline"
      : kind === "error"
        ? "alert-circle-outline"
        : kind === "empty"
          ? "file-tray-outline"
          : "hourglass-outline";

  return (
    <Card style={styles.stateCard} testID={testID}>
      <View
        accessibilityLiveRegion="polite"
        accessibilityRole={kind === "error" || kind === "offline" ? "alert" : undefined}
        style={styles.stateInner}
      >
        {kind === "loading" ? (
          <ActivityIndicator size="large" color={colors.primary} />
        ) : (
          <Ionicons name={icon} size={30} color={colors.muted} />
        )}
        <Text style={[styles.stateTitle, { color: colors.foreground }]}>{title}</Text>
        {message ? (
          <Text style={[styles.stateMessage, { color: colors.muted }]}>{message}</Text>
        ) : null}
        {actionLabel && onAction ? (
          <AppButton
            title={actionLabel}
            onPress={onAction}
            variant="secondary"
            style={styles.stateAction}
          />
        ) : null}
      </View>
    </Card>
  );
}

export function OfflineBanner() {
  const { colors } = useTheme();
  return (
    <View
      accessibilityRole="alert"
      style={[styles.offlineBanner, { backgroundColor: colors.warningSoft }]}
    >
      <Ionicons name="cloud-offline-outline" size={16} color={colors.warningStrong} />
      <Text style={[styles.offlineText, { color: colors.warningStrong }]}>
        You are offline. Check your connection and try again.
      </Text>
    </View>
  );
}

export function PermissionDenied({
  message = "Your role does not have access to this screen.",
}: {
  message?: string;
}) {
  return (
    <StateView
      kind="error"
      title="Access restricted"
      message={message}
      testID="permission-denied"
    />
  );
}

export function FormField({
  label,
  value,
  onChangeText,
  placeholder,
  secureTextEntry,
  keyboardType,
  autoCapitalize = "none",
  error,
  multiline,
  editable = true,
  onSubmitEditing,
  returnKeyType,
  testID,
  inputStyle,
}: {
  label: string;
  value: string;
  onChangeText: (value: string) => void;
  placeholder?: string;
  secureTextEntry?: boolean;
  keyboardType?: KeyboardTypeOptions;
  autoCapitalize?: "none" | "sentences" | "words" | "characters";
  error?: string;
  multiline?: boolean;
  editable?: boolean;
  onSubmitEditing?: () => void;
  returnKeyType?: "done" | "go" | "next" | "search" | "send";
  testID?: string;
  inputStyle?: StyleProp<TextStyle>;
}) {
  const { colors } = useTheme();
  return (
    <View style={styles.fieldGroup}>
      <Text style={[styles.fieldLabel, { color: colors.foreground }]}>{label}</Text>
      <TextInput
        testID={testID}
        accessibilityLabel={label}
        value={value}
        onChangeText={onChangeText}
        placeholder={placeholder}
        placeholderTextColor={colors.subtle}
        secureTextEntry={secureTextEntry}
        keyboardType={keyboardType}
        autoCapitalize={autoCapitalize}
        autoCorrect={false}
        editable={editable}
        multiline={multiline}
        onSubmitEditing={onSubmitEditing}
        returnKeyType={returnKeyType}
        style={[
          styles.input,
          {
            borderColor: error ? colors.danger : colors.border,
            backgroundColor: colors.card,
            color: colors.foreground,
          },
          multiline ? styles.inputMultiline : null,
          inputStyle,
        ]}
      />
      {error ? (
        <Text accessibilityRole="alert" style={[styles.fieldError, { color: colors.danger }]}>
          {error}
        </Text>
      ) : null}
    </View>
  );
}

export function SectionLabel({ children }: { children: ReactNode }) {
  const { colors } = useTheme();
  return <Text style={[styles.sectionLabel, { color: colors.muted }]}>{children}</Text>;
}

export function LoadingScreen({ message = "Loading..." }: { message?: string }) {
  return (
    <Screen scroll={false} contentStyle={styles.centeredContent}>
      <StateView kind="loading" title={message} />
    </Screen>
  );
}

const styles = StyleSheet.create({
  screen: {
    flex: 1,
  },
  content: {
    paddingHorizontal: spacing.lg,
    paddingTop: spacing.lg,
  },
  scrollContent: {
    paddingBottom: spacing.xxl * 2,
  },
  centeredContent: {
    flex: 1,
    justifyContent: "center",
  },
  headerRow: {
    flexDirection: "row",
    justifyContent: "space-between",
    alignItems: "flex-start",
    gap: spacing.md,
    marginBottom: spacing.lg,
  },
  headerText: {
    flex: 1,
  },
  eyebrow: {
    fontSize: 11,
    fontWeight: "700",
    letterSpacing: 1.4,
    textTransform: "uppercase",
    marginBottom: spacing.xs,
  },
  title: {
    fontSize: typography.xxl,
    fontWeight: "700",
    letterSpacing: -0.4,
  },
  subtitle: {
    fontSize: typography.sm,
    lineHeight: 20,
    marginTop: spacing.xs,
  },
  card: {
    borderRadius: radius.md,
    borderWidth: 1,
    padding: spacing.lg,
    shadowOpacity: 0.06,
    shadowRadius: 18,
    shadowOffset: { width: 0, height: 4 },
    elevation: 2,
  },
  badge: {
    alignSelf: "flex-start",
    borderRadius: radius.full,
    paddingHorizontal: spacing.sm,
    paddingVertical: 3,
  },
  badgeText: {
    fontSize: 11,
    fontWeight: "700",
  },
  button: {
    minHeight: touchTarget,
    borderRadius: radius.sm,
    borderWidth: 1,
    paddingHorizontal: spacing.lg,
    paddingVertical: spacing.md,
    flexDirection: "row",
    alignItems: "center",
    justifyContent: "center",
    gap: spacing.sm,
  },
  buttonText: {
    fontSize: typography.sm,
    fontWeight: "700",
  },
  iconButton: {
    width: touchTarget,
    height: touchTarget,
    borderRadius: radius.sm,
    borderWidth: 1,
    alignItems: "center",
    justifyContent: "center",
  },
  stateCard: {
    marginTop: spacing.sm,
  },
  stateInner: {
    alignItems: "center",
    paddingVertical: spacing.xl,
    gap: spacing.md,
  },
  stateTitle: {
    fontSize: typography.lg,
    fontWeight: "700",
    textAlign: "center",
  },
  stateMessage: {
    fontSize: typography.sm,
    lineHeight: 20,
    textAlign: "center",
  },
  stateAction: {
    marginTop: spacing.sm,
  },
  offlineBanner: {
    flexDirection: "row",
    alignItems: "center",
    gap: spacing.sm,
    borderRadius: radius.sm,
    paddingHorizontal: spacing.md,
    paddingVertical: spacing.sm,
    marginBottom: spacing.md,
  },
  offlineText: {
    flex: 1,
    fontSize: typography.xs,
    fontWeight: "600",
  },
  fieldGroup: {
    marginBottom: spacing.lg,
  },
  fieldLabel: {
    fontSize: typography.sm,
    fontWeight: "600",
    marginBottom: spacing.xs,
  },
  input: {
    minHeight: touchTarget,
    borderWidth: 1,
    borderRadius: radius.sm,
    paddingHorizontal: spacing.md,
    paddingVertical: spacing.sm,
    fontSize: typography.base,
  },
  inputMultiline: {
    minHeight: 96,
    textAlignVertical: "top",
  },
  fieldError: {
    fontSize: typography.xs,
    marginTop: spacing.xs,
  },
  sectionLabel: {
    fontSize: 11,
    fontWeight: "700",
    letterSpacing: 1.4,
    textTransform: "uppercase",
    marginBottom: spacing.sm,
  },
});
