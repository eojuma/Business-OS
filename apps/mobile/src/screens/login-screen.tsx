import React, { useState } from "react";
import {
  Platform,
  StyleSheet,
  Text,
  View,
  KeyboardAvoidingView,
} from "react-native";
import { router, type Href } from "expo-router";
import { Ionicons } from "@expo/vector-icons";
import { ApiError, loginInputSchema } from "@business-os/shared";
import { useAuth } from "@/hooks/useAuth";
import { errorMessage } from "@/lib/errors";
import { firstPermittedMobilePath } from "@/lib/navigation";
import { AppButton, FormField, Screen } from "@/components/ui";
import { ThemeToggle } from "@/components/theme-toggle";
import { useTheme } from "@/theme/theme-provider";
import { radius, spacing, typography } from "@/theme/tokens";

export function LoginScreen() {
  const { colors } = useTheme();
  const { signIn, sessionExpired, resendVerification } = useAuth();
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [fieldErrors, setFieldErrors] = useState<{ email?: string; password?: string }>({});
  const [formError, setFormError] = useState("");
  const [pendingEmail, setPendingEmail] = useState("");
  const [notice, setNotice] = useState("");
  const [loading, setLoading] = useState(false);
  const [resending, setResending] = useState(false);

  async function submit() {
    setFormError("");
    setNotice("");
    const parsed = loginInputSchema.safeParse({ email, password });
    if (!parsed.success) {
      const errors = parsed.error.flatten().fieldErrors;
      setFieldErrors({
        email: errors.email?.[0],
        password: errors.password?.[0],
      });
      return;
    }
    setFieldErrors({});
    setLoading(true);
    try {
      const user = await signIn(parsed.data.email, parsed.data.password);
      router.replace(firstPermittedMobilePath(user.role) as Href);
    } catch (error) {
      if (error instanceof ApiError && error.code === "email_not_verified") {
        setPendingEmail(parsed.data.email);
        setFormError(error.message || "Verify your email before signing in.");
      } else {
        setFormError(errorMessage(error, "Unable to sign in. Please try again."));
      }
    } finally {
      setLoading(false);
    }
  }

  async function resend() {
    if (!pendingEmail || resending) return;
    setResending(true);
    setNotice("");
    try {
      await resendVerification(pendingEmail);
      setNotice("Verification email sent. Check your inbox.");
    } catch (error) {
      setNotice(errorMessage(error, "Could not send the email. Try again shortly."));
    } finally {
      setResending(false);
    }
  }

  return (
    <KeyboardAvoidingView
      style={[styles.flex, { backgroundColor: colors.background }]}
      behavior={Platform.OS === "ios" ? "padding" : undefined}
    >
      <Screen contentStyle={styles.content}>
        <View style={styles.topRow}>
          <View style={styles.brandRow}>
            <View style={[styles.brandMark, { backgroundColor: colors.primarySoft }]}>
              <Ionicons name="storefront-outline" size={22} color={colors.primary} />
            </View>
            <Text style={[styles.brand, { color: colors.foreground }]}>
              Business <Text style={{ color: colors.primary }}>OS</Text>
            </Text>
          </View>
          <ThemeToggle />
        </View>

        <View style={styles.hero}>
          <Text style={[styles.eyebrow, { color: colors.muted }]}>Welcome back</Text>
          <Text
            accessibilityRole="header"
            style={[styles.title, { color: colors.foreground }]}
          >
            Sign in to your workspace
          </Text>
          <Text style={[styles.subtitle, { color: colors.muted }]}>
            Quick stock, sales and business-health answers on the go.
          </Text>
        </View>

        {sessionExpired ? (
          <View
            accessibilityRole="alert"
            style={[styles.banner, { backgroundColor: colors.warningSoft }]}
          >
            <Text style={{ color: colors.warningStrong, fontSize: typography.sm }}>
              Your session expired. Please sign in again.
            </Text>
          </View>
        ) : null}

        {formError ? (
          <View
            accessibilityRole="alert"
            style={[styles.banner, { backgroundColor: colors.dangerSoft }]}
          >
            <Text style={{ color: colors.danger, fontSize: typography.sm }}>
              {formError}
            </Text>
            {pendingEmail ? (
              <AppButton
                title={resending ? "Sending..." : "Resend verification email"}
                onPress={resend}
                loading={resending}
                variant="secondary"
                style={styles.resendButton}
              />
            ) : null}
          </View>
        ) : null}

        {notice ? (
          <View style={[styles.banner, { backgroundColor: colors.primarySoft }]}>
            <Text style={{ color: colors.primary, fontSize: typography.sm }}>{notice}</Text>
          </View>
        ) : null}

        <FormField
          label="Email"
          testID="login-email"
          value={email}
          onChangeText={(value) => {
            setEmail(value);
            setPendingEmail("");
            setNotice("");
            if (fieldErrors.email) setFieldErrors((prev) => ({ ...prev, email: undefined }));
          }}
          placeholder="you@example.com"
          keyboardType="email-address"
          error={fieldErrors.email}
          editable={!loading}
          returnKeyType="next"
        />
        <FormField
          label="Password"
          testID="login-password"
          value={password}
          onChangeText={(value) => {
            setPassword(value);
            if (fieldErrors.password) setFieldErrors((prev) => ({ ...prev, password: undefined }));
          }}
          placeholder="Enter your password"
          secureTextEntry
          error={fieldErrors.password}
          editable={!loading}
          returnKeyType="go"
          onSubmitEditing={submit}
        />

        <AppButton
          testID="login-submit"
          title={loading ? "Signing in..." : "Sign in"}
          onPress={submit}
          loading={loading}
          icon="arrow-forward"
        />

        <View style={styles.apiNote}>
          <Ionicons name="server-outline" size={14} color={colors.subtle} />
          <Text style={[styles.apiText, { color: colors.subtle }]}>
            Connects to the Business OS API configured for this build.
          </Text>
        </View>
      </Screen>
    </KeyboardAvoidingView>
  );
}

const styles = StyleSheet.create({
  flex: { flex: 1 },
  content: {
    paddingTop: spacing.lg,
    paddingBottom: spacing.xxl,
  },
  topRow: {
    flexDirection: "row",
    alignItems: "center",
    justifyContent: "space-between",
    gap: spacing.md,
  },
  brandRow: {
    flexDirection: "row",
    alignItems: "center",
    gap: spacing.sm,
  },
  brandMark: {
    width: 40,
    height: 40,
    borderRadius: radius.sm,
    alignItems: "center",
    justifyContent: "center",
  },
  brand: {
    fontSize: typography.lg,
    fontWeight: "700",
  },
  hero: {
    marginTop: spacing.xxl * 1.5,
    marginBottom: spacing.xl,
  },
  eyebrow: {
    fontSize: 11,
    fontWeight: "700",
    letterSpacing: 1.4,
    textTransform: "uppercase",
    marginBottom: spacing.sm,
  },
  title: {
    fontSize: typography.display,
    fontWeight: "700",
    letterSpacing: -0.5,
  },
  subtitle: {
    fontSize: typography.sm,
    lineHeight: 20,
    marginTop: spacing.sm,
  },
  banner: {
    borderRadius: radius.sm,
    padding: spacing.md,
    marginBottom: spacing.lg,
    gap: spacing.sm,
  },
  resendButton: {
    alignSelf: "flex-start",
  },
  apiNote: {
    flexDirection: "row",
    alignItems: "center",
    justifyContent: "center",
    gap: spacing.xs,
    marginTop: spacing.xl,
  },
  apiText: {
    fontSize: typography.xs,
  },
});
