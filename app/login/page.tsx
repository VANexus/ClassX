import { redirect } from "next/navigation";
import { Suspense } from "react";
import { getSessionUserOptional } from "@/lib/server/data";
import { LoginClient } from "./LoginClient";

async function LoginGate() {
  const user = await getSessionUserOptional();
  if (user) redirect("/");
  return <LoginClient />;
}

export default function LoginPage() {
  return (
    <Suspense fallback={<LoginClient />}>
      <LoginGate />
    </Suspense>
  );
}
