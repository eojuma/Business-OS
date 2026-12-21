import React from "react";
import { Pressable, StyleSheet, Text, View } from "react-native";
import { Ionicons } from "@expo/vector-icons";
import { useTheme, type ThemePreference } from "@/theme/theme-provider";
import { radius, spacing, touchTarget, typography } from "@/theme/tokens";

const OPTIONS: { value: ThemePreference; label: string; icon: "sunny-outline" | "moon-outline" | "contrast-outline" }[] = [
  { value: "light", label: "Light", icon: "sunny-outline" },
  { value: "dark", label: "Dark", icon: "moon-outline" },
  { value: "system", label: "System", icon: "contrast-outline" },
];

export function ThemeToggle() {
  const { colors, preference, setPreference } = useTheme();
  return (
    <View
      accessibilityRole="radiogroup"
      accessibilityLabel="Color theme"
      style={[
        styles.group,
        { backgroundColor: colors.surfaceMuted, borderColor: colors.border },
      ]}
    >
      {OPTIONS.map((option) => {
        const selected = preference === option.value;
        return (
          <Pressable
            key={option.value}
            accessibilityRole="radio"
            accessibilityLabel={`${option.label} theme`}
            accessibilityState={{ selected }}
            onPress={() => setPreference(option.value)}
            style={[
              styles.option,
              selected ? { backgroundColor: colors.card } : null,
            ]}
          >
            <Ionicons
              name={option.icon}
              size={15}
              color={selected ? colors.primary : colors.muted}
            />
            <Text
              style={[
                styles.optionText,
                { color: selected ? colors.foreground : colors.muted },
              ]}
            >
              {option.label}
            </Text>
          </Pressable>
        );
      })}
    </View>
  );
}

const styles = StyleSheet.create({
  group: {
    flexDirection: "row",
    borderRadius: radius.sm,
    borderWidth: 1,
    padding: 3,
    gap: 2,
    alignSelf: "flex-start",
  },
  option: {
    minHeight: touchTarget - 8,
    paddingHorizontal: spacing.sm,
    borderRadius: radius.sm - 2,
    flexDirection: "row",
    alignItems: "center",
    gap: spacing.xs,
  },
  optionText: {
    fontSize: typography.xs,
    fontWeight: "700",
  },
});
