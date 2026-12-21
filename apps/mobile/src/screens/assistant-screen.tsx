import React, { useCallback, useRef, useState } from "react";
import {
  KeyboardAvoidingView,
  Platform,
  Pressable,
  ScrollView,
  StyleSheet,
  Text,
  TextInput,
  View,
  type ScrollViewInstance,
} from "react-native";
import { Ionicons } from "@expo/vector-icons";
import {
  PERMISSIONS,
  canConfirmPreview,
  formatMoney,
  toAssistantHistory,
  type AssistantPreview,
} from "@business-os/shared";
import { endpoints } from "@/lib/endpoints";
import { errorMessage } from "@/lib/errors";
import { usePermissions } from "@/hooks/usePermissions";
import { useNetworkStatus } from "@/hooks/useNetworkStatus";
import {
  Badge,
  IconButton,
  OfflineBanner,
  PermissionDenied,
  Screen,
  ScreenHeader,
  StateView,
} from "@/components/ui";
import { useTheme } from "@/theme/theme-provider";
import { radius, spacing, touchTarget, typography } from "@/theme/tokens";

type ChatEntry = {
  id: string;
  role: "user" | "assistant";
  text: string;
  preview?: AssistantPreview;
  resolution?: "confirmed" | "cancelled";
};

const SUGGESTIONS = [
  { label: "Record a sale", prompt: "sold 3 cement" },
  { label: "Profit today", prompt: "what's my profit today?" },
  { label: "Low stock", prompt: "which products are low on stock?" },
  { label: "Who owes me?", prompt: "who owes me money?" },
];

export function AssistantScreen() {
  const { colors } = useTheme();
  const { can } = usePermissions();
  const offline = useNetworkStatus();
  const canUse = can(PERMISSIONS.assistantUse);

  const [entries, setEntries] = useState<ChatEntry[]>([]);
  const [input, setInput] = useState("");
  const [sending, setSending] = useState(false);
  const [confirmingId, setConfirmingId] = useState<string | null>(null);
  const [error, setError] = useState("");
  const [failedText, setFailedText] = useState("");
  const idRef = useRef(0);
  const scrollRef = useRef<ScrollViewInstance>(null);

  const nextId = useCallback(() => {
    idRef.current += 1;
    return `entry-${idRef.current}`;
  }, []);

  const scrollToEnd = useCallback(() => {
    requestAnimationFrame(() => scrollRef.current?.scrollToEnd({ animated: true }));
  }, []);

  const send = useCallback(
    async (rawText?: string) => {
      const text = (rawText ?? input).trim();
      if (!text || sending || confirmingId) return;
      setError("");
      setFailedText("");
      setInput("");

      const history = toAssistantHistory(
        entries.map((entry) => ({ role: entry.role, text: entry.text })),
      );
      const userEntry: ChatEntry = { id: nextId(), role: "user", text };
      setEntries((current) => [...current, userEntry]);
      setSending(true);
      scrollToEnd();

      try {
        const preview = await endpoints.interpret({ text, history });
        setEntries((current) => [
          ...current,
          {
            id: nextId(),
            role: "assistant",
            text: preview.Message,
            preview:
              preview.Kind === "sale" && preview.Understood ? preview : undefined,
          },
        ]);
      } catch (failure) {
        setError(errorMessage(failure, "Something went wrong understanding that."));
        setFailedText(text);
      } finally {
        setSending(false);
        scrollToEnd();
      }
    },
    [confirmingId, entries, input, nextId, scrollToEnd, sending],
  );

  const confirmSale = useCallback(
    async (entryId: string, preview: AssistantPreview) => {
      if (confirmingId) return;
      setError("");
      setConfirmingId(entryId);
      try {
        const sale = await endpoints.confirmAssistantSale({
          product_id: preview.ProductID,
          quantity: preview.Quantity,
        });
        setEntries((current) => [
          ...current.map((entry) =>
            entry.id === entryId ? { ...entry, resolution: "confirmed" as const } : entry,
          ),
          {
            id: nextId(),
            role: "assistant",
            text: `Sale recorded — total ${formatMoney(sale.TotalAmount)}. Reference ${sale.ID}.`,
          },
        ]);
      } catch (failure) {
        setError(errorMessage(failure, "Failed to record the sale."));
      } finally {
        setConfirmingId(null);
        scrollToEnd();
      }
    },
    [confirmingId, nextId, scrollToEnd],
  );

  const cancelSale = useCallback(
    (entryId: string) => {
      if (confirmingId) return;
      setError("");
      setEntries((current) => [
        ...current.map((entry) =>
          entry.id === entryId ? { ...entry, resolution: "cancelled" as const } : entry,
        ),
        {
          id: nextId(),
          role: "assistant",
          text: "Sale cancelled. Nothing was recorded.",
        },
      ]);
      scrollToEnd();
    },
    [confirmingId, nextId, scrollToEnd],
  );

  const newChat = useCallback(() => {
    if (sending || confirmingId) return;
    setEntries([]);
    setInput("");
    setError("");
    setFailedText("");
  }, [confirmingId, sending]);

  if (!canUse) {
    return (
      <Screen>
        <ScreenHeader eyebrow="Assistant" title="Ask Business OS" />
        <PermissionDenied message="Your role does not have access to the assistant." />
      </Screen>
    );
  }

  const busy = sending || confirmingId !== null;

  return (
    <KeyboardAvoidingView
      style={[styles.flex, { backgroundColor: colors.background }]}
      behavior={Platform.OS === "ios" ? "padding" : undefined}
    >
      <Screen scroll={false} contentStyle={styles.screenContent} testID="assistant-screen">
        <ScreenHeader
          eyebrow="Assistant"
          title="Ask Business OS"
          subtitle="Record sales or ask about stock, profit and credit."
          right={
            <IconButton
              icon="create-outline"
              accessibilityLabel="Start new chat"
              onPress={newChat}
              testID="assistant-new-chat"
            />
          }
        />
        {offline ? <OfflineBanner /> : null}

        <ScrollView
          ref={scrollRef}
          style={styles.messages}
          contentContainerStyle={styles.messagesContent}
          keyboardShouldPersistTaps="handled"
          onContentSizeChange={scrollToEnd}
          testID="assistant-messages"
        >
          {entries.length === 0 ? (
            <View style={styles.emptyWrap}>
              <StateView
                kind="empty"
                title="Start a conversation"
                message="Try one of these quick prompts, or type your own question."
              />
              <View style={styles.suggestions}>
                {SUGGESTIONS.map((suggestion) => (
                  <Pressable
                    key={suggestion.prompt}
                    accessibilityRole="button"
                    accessibilityLabel={`Use suggestion: ${suggestion.label}`}
                    onPress={() => setInput(suggestion.prompt)}
                    style={[
                      styles.suggestion,
                      {
                        backgroundColor: colors.card,
                        borderColor: colors.border,
                      },
                    ]}
                  >
                    <Ionicons name="sparkles-outline" size={15} color={colors.primary} />
                    <Text style={[styles.suggestionText, { color: colors.foreground }]}>
                      {suggestion.label}
                    </Text>
                  </Pressable>
                ))}
              </View>
            </View>
          ) : (
            entries.map((entry) => (
              <View
                key={entry.id}
                style={[
                  styles.bubble,
                  entry.role === "user" ? styles.userBubble : styles.assistantBubble,
                  entry.role === "user"
                    ? { backgroundColor: colors.primarySolid }
                    : {
                        backgroundColor: colors.card,
                        borderColor: colors.border,
                      },
                ]}
              >
                <Text
                  selectable
                  style={[
                    styles.bubbleText,
                    {
                      color:
                        entry.role === "user"
                          ? colors.primaryForeground
                          : colors.foreground,
                    },
                  ]}
                >
                  {entry.text}
                </Text>

                {entry.preview ? (
                  <View
                    style={[
                      styles.previewCard,
                      {
                        backgroundColor: colors.surfaceMuted,
                        borderColor: colors.border,
                      },
                    ]}
                    testID={`assistant-preview-${entry.id}`}
                  >
                    <View style={styles.previewHeader}>
                      <Text style={[styles.previewTitle, { color: colors.foreground }]}>
                        {entry.preview.ProductName || "Sale preview"}
                      </Text>
                      {entry.resolution ? (
                        <Badge
                          label={
                            entry.resolution === "confirmed" ? "Confirmed" : "Cancelled"
                          }
                          tone={entry.resolution === "confirmed" ? "primary" : "muted"}
                        />
                      ) : canConfirmPreview(entry.preview) ? (
                        <Badge label="Needs confirmation" tone="warning" />
                      ) : null}
                    </View>
                    <View style={styles.previewRow}>
                      <Text style={[styles.previewLabel, { color: colors.muted }]}>
                        Quantity
                      </Text>
                      <Text style={[styles.previewValue, { color: colors.foreground }]}>
                        {entry.preview.Quantity}
                      </Text>
                    </View>
                    <View style={styles.previewRow}>
                      <Text style={[styles.previewLabel, { color: colors.muted }]}>
                        Unit price
                      </Text>
                      <Text style={[styles.previewValue, { color: colors.foreground }]}>
                        {formatMoney(entry.preview.UnitPrice)}
                      </Text>
                    </View>
                    <View style={[styles.divider, { backgroundColor: colors.border }]} />
                    <View style={styles.previewRow}>
                      <Text style={[styles.previewTotalLabel, { color: colors.foreground }]}>
                        Total
                      </Text>
                      <Text style={[styles.previewTotal, { color: colors.foreground }]}>
                        {formatMoney(entry.preview.TotalAmount)}
                      </Text>
                    </View>

                    {!entry.resolution && canConfirmPreview(entry.preview) ? (
                      <View style={styles.previewActions}>
                        <Pressable
                          accessibilityRole="button"
                          accessibilityLabel={`Confirm sale of ${entry.preview.Quantity} ${entry.preview.ProductName}`}
                          accessibilityState={{
                            disabled: busy,
                            busy: confirmingId === entry.id,
                          }}
                          disabled={busy}
                          onPress={() => confirmSale(entry.id, entry.preview!)}
                          testID={`assistant-confirm-${entry.id}`}
                          style={({ pressed }) => [
                            styles.confirmButton,
                            {
                              backgroundColor: pressed
                                ? colors.primarySolidHover
                                : colors.primarySolid,
                              opacity: busy && confirmingId !== entry.id ? 0.5 : 1,
                            },
                          ]}
                        >
                          <Ionicons
                            name="checkmark"
                            size={16}
                            color={colors.primaryForeground}
                          />
                          <Text
                            style={[
                              styles.confirmText,
                              { color: colors.primaryForeground },
                            ]}
                          >
                            {confirmingId === entry.id ? "Confirming..." : "Confirm sale"}
                          </Text>
                        </Pressable>
                        <Pressable
                          accessibilityRole="button"
                          accessibilityLabel="Cancel sale"
                          accessibilityState={{ disabled: busy }}
                          disabled={busy}
                          onPress={() => cancelSale(entry.id)}
                          testID={`assistant-cancel-${entry.id}`}
                          style={[
                            styles.cancelButton,
                            {
                              borderColor: colors.border,
                              backgroundColor: colors.card,
                              opacity: busy ? 0.5 : 1,
                            },
                          ]}
                        >
                          <Text style={[styles.cancelText, { color: colors.foreground }]}>
                            Cancel
                          </Text>
                        </Pressable>
                      </View>
                    ) : null}
                  </View>
                ) : null}
              </View>
            ))
          )}

          {sending ? (
            <View
              accessibilityLiveRegion="polite"
              style={[
                styles.bubble,
                styles.assistantBubble,
                { backgroundColor: colors.card, borderColor: colors.border },
              ]}
            >
              <Text style={[styles.bubbleText, { color: colors.muted }]}>
                Thinking...
              </Text>
            </View>
          ) : null}

          {error ? (
            <View
              accessibilityRole="alert"
              style={[styles.errorCard, { backgroundColor: colors.dangerSoft }]}
            >
              <Text style={[styles.errorText, { color: colors.danger }]}>{error}</Text>
              {failedText ? (
                <Pressable
                  accessibilityRole="button"
                  accessibilityLabel="Retry message"
                  onPress={() => send(failedText)}
                  style={[
                    styles.retryButton,
                    { borderColor: colors.danger, backgroundColor: colors.card },
                  ]}
                >
                  <Text style={[styles.retryText, { color: colors.danger }]}>
                    Try again
                  </Text>
                </Pressable>
              ) : null}
            </View>
          ) : null}
        </ScrollView>

        {offline ? (
          <Text style={[styles.offlineHint, { color: colors.muted }]}>
            Reconnect to send a message.
          </Text>
        ) : null}

        <View
          style={[
            styles.composer,
            { borderColor: colors.border, backgroundColor: colors.card },
          ]}
        >
          <TextInput
            testID="assistant-input"
            accessibilityLabel="Message assistant"
            value={input}
            onChangeText={setInput}
            placeholder="Ask about stock, sales or profit..."
            placeholderTextColor={colors.subtle}
            editable={!busy}
            multiline
            style={[styles.input, { color: colors.foreground }]}
            onSubmitEditing={() => send()}
          />
          <Pressable
            testID="assistant-send"
            accessibilityRole="button"
            accessibilityLabel="Send message"
            accessibilityState={{ disabled: busy || offline || !input.trim() }}
            disabled={busy || offline || !input.trim()}
            onPress={() => send()}
            style={({ pressed }) => [
              styles.sendButton,
              {
                backgroundColor:
                  busy || offline || !input.trim()
                    ? colors.surfaceMuted
                    : pressed
                      ? colors.primarySolidHover
                      : colors.primarySolid,
              },
            ]}
          >
            <Ionicons
              name="arrow-up"
              size={20}
              color={
                busy || offline || !input.trim()
                  ? colors.subtle
                  : colors.primaryForeground
              }
            />
          </Pressable>
        </View>
      </Screen>
    </KeyboardAvoidingView>
  );
}

const styles = StyleSheet.create({
  flex: { flex: 1 },
  screenContent: {
    flex: 1,
    paddingBottom: spacing.md,
  },
  messages: {
    flex: 1,
  },
  messagesContent: {
    gap: spacing.sm,
    paddingBottom: spacing.md,
  },
  emptyWrap: {
    gap: spacing.md,
  },
  suggestions: {
    flexDirection: "row",
    flexWrap: "wrap",
    gap: spacing.sm,
  },
  suggestion: {
    flexDirection: "row",
    alignItems: "center",
    gap: spacing.sm,
    borderWidth: 1,
    borderRadius: radius.full,
    paddingHorizontal: spacing.md,
    minHeight: touchTarget - 8,
  },
  suggestionText: {
    fontSize: typography.xs,
    fontWeight: "700",
  },
  bubble: {
    maxWidth: "92%",
    borderRadius: radius.md,
    padding: spacing.md,
    gap: spacing.sm,
  },
  userBubble: {
    alignSelf: "flex-end",
    borderWidth: 0,
  },
  assistantBubble: {
    alignSelf: "flex-start",
    borderWidth: 1,
  },
  bubbleText: {
    fontSize: typography.sm,
    lineHeight: 20,
  },
  previewCard: {
    borderWidth: 1,
    borderRadius: radius.sm,
    padding: spacing.md,
    gap: spacing.xs,
    marginTop: spacing.xs,
  },
  previewHeader: {
    flexDirection: "row",
    alignItems: "center",
    justifyContent: "space-between",
    gap: spacing.sm,
    marginBottom: spacing.xs,
  },
  previewTitle: {
    fontSize: typography.sm,
    fontWeight: "700",
    flex: 1,
  },
  previewRow: {
    flexDirection: "row",
    alignItems: "center",
    justifyContent: "space-between",
    gap: spacing.sm,
  },
  previewLabel: {
    fontSize: typography.xs,
  },
  previewValue: {
    fontSize: typography.xs,
    fontWeight: "700",
  },
  divider: {
    height: 1,
    marginVertical: spacing.xs,
  },
  previewTotalLabel: {
    fontSize: typography.sm,
    fontWeight: "700",
  },
  previewTotal: {
    fontSize: typography.base,
    fontWeight: "700",
  },
  previewActions: {
    flexDirection: "row",
    gap: spacing.sm,
    marginTop: spacing.sm,
  },
  confirmButton: {
    flex: 1,
    minHeight: touchTarget,
    borderRadius: radius.sm,
    flexDirection: "row",
    alignItems: "center",
    justifyContent: "center",
    gap: spacing.xs,
  },
  confirmText: {
    fontSize: typography.xs,
    fontWeight: "700",
  },
  cancelButton: {
    minHeight: touchTarget,
    borderWidth: 1,
    borderRadius: radius.sm,
    paddingHorizontal: spacing.md,
    alignItems: "center",
    justifyContent: "center",
  },
  cancelText: {
    fontSize: typography.xs,
    fontWeight: "700",
  },
  errorCard: {
    borderRadius: radius.sm,
    padding: spacing.md,
    gap: spacing.sm,
  },
  errorText: {
    fontSize: typography.sm,
  },
  retryButton: {
    alignSelf: "flex-start",
    borderWidth: 1,
    borderRadius: radius.sm,
    paddingHorizontal: spacing.md,
    minHeight: touchTarget - 8,
    justifyContent: "center",
  },
  retryText: {
    fontSize: typography.xs,
    fontWeight: "700",
  },
  offlineHint: {
    fontSize: typography.xs,
    marginBottom: spacing.xs,
  },
  composer: {
    flexDirection: "row",
    alignItems: "flex-end",
    gap: spacing.sm,
    borderWidth: 1,
    borderRadius: radius.md,
    padding: spacing.sm,
  },
  input: {
    flex: 1,
    minHeight: touchTarget - 8,
    maxHeight: 120,
    fontSize: typography.sm,
    paddingHorizontal: spacing.xs,
    paddingVertical: spacing.sm,
  },
  sendButton: {
    width: touchTarget,
    height: touchTarget,
    borderRadius: radius.sm,
    alignItems: "center",
    justifyContent: "center",
  },
});
