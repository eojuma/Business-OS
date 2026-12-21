export type ThemeColors = {
  background: string;
  foreground: string;
  card: string;
  surfaceMuted: string;
  muted: string;
  subtle: string;
  border: string;
  borderSubtle: string;
  hover: string;
  primary: string;
  primarySolid: string;
  primarySolidHover: string;
  primaryForeground: string;
  primaryHover: string;
  primarySoft: string;
  primaryDeep: string;
  primaryLight: string;
  primaryLightMuted: string;
  warning: string;
  warningStrong: string;
  warningSoft: string;
  danger: string;
  dangerSoft: string;
};

function rgb(r: number, g: number, b: number): string {
  return `rgb(${r}, ${g}, ${b})`;
}

/**
 * Mirrors the semantic tokens in frontend/app/globals.css. The web app defines
 * these as RGB channels; mobile keeps the exact values so both clients share
 * the same light and dark design system.
 */
export const lightColors: ThemeColors = {
  background: rgb(247, 249, 246),
  foreground: rgb(23, 33, 27),
  card: rgb(255, 255, 255),
  surfaceMuted: rgb(242, 245, 241),
  muted: rgb(113, 128, 120),
  subtle: rgb(138, 149, 141),
  border: rgb(229, 233, 228),
  borderSubtle: rgb(238, 241, 237),
  hover: rgb(242, 245, 241),
  primary: rgb(22, 121, 76),
  primarySolid: rgb(22, 121, 76),
  primarySolidHover: rgb(18, 99, 62),
  primaryForeground: rgb(255, 255, 255),
  primaryHover: rgb(18, 99, 62),
  primarySoft: rgb(231, 244, 236),
  primaryDeep: rgb(21, 61, 43),
  primaryLight: rgb(142, 210, 170),
  primaryLightMuted: rgb(168, 200, 181),
  warning: rgb(199, 130, 34),
  warningStrong: rgb(179, 111, 22),
  warningSoft: rgb(255, 243, 223),
  danger: rgb(163, 84, 63),
  dangerSoft: rgb(253, 238, 234),
};

export const darkColors: ThemeColors = {
  background: rgb(15, 21, 18),
  foreground: rgb(232, 239, 234),
  card: rgb(22, 29, 25),
  surfaceMuted: rgb(29, 38, 33),
  muted: rgb(154, 168, 160),
  subtle: rgb(127, 140, 132),
  border: rgb(42, 53, 47),
  borderSubtle: rgb(35, 45, 39),
  hover: rgb(30, 40, 34),
  primary: rgb(74, 222, 148),
  primarySolid: rgb(22, 121, 76),
  primarySolidHover: rgb(18, 99, 62),
  primaryForeground: rgb(255, 255, 255),
  primaryHover: rgb(110, 231, 168),
  primarySoft: rgb(18, 51, 38),
  primaryDeep: rgb(11, 36, 24),
  primaryLight: rgb(142, 210, 170),
  primaryLightMuted: rgb(168, 200, 181),
  warning: rgb(240, 179, 82),
  warningStrong: rgb(247, 200, 115),
  warningSoft: rgb(58, 44, 18),
  danger: rgb(241, 141, 117),
  dangerSoft: rgb(58, 31, 24),
};

export const spacing = {
  xs: 4,
  sm: 8,
  md: 12,
  lg: 16,
  xl: 24,
  xxl: 32,
} as const;

export const radius = {
  sm: 8,
  md: 12,
  lg: 16,
  full: 999,
} as const;

export const typography = {
  xs: 12,
  sm: 14,
  base: 16,
  lg: 18,
  xl: 20,
  xxl: 24,
  display: 30,
} as const;

export const touchTarget = 44;

export function themeColors(resolved: "light" | "dark"): ThemeColors {
  return resolved === "dark" ? darkColors : lightColors;
}
