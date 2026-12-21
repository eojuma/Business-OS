import React from "react";
import { Redirect, Stack, type Href } from "expo-router";
import { useAuth } from "@/hooks/useAuth";
import { firstPermittedMobilePath } from "@/lib/navigation";
import { LoadingScreen } from "@/components/ui";

export default function AuthLayout() {
  const { user, loading } = useAuth();

  if (loading) return <LoadingScreen message="Checking your session" />;
  if (user) {
    return <Redirect href={firstPermittedMobilePath(user.role) as Href} />;
  }

  return (
    <Stack screenOptions={{ headerShown: false }}>
      <Stack.Screen name="login" />
    </Stack>
  );
}
