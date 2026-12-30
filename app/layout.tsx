import { GeistMono } from "geist/font/mono";
import { GeistSans } from "geist/font/sans";
import type { Metadata } from "next";
import { Suspense } from "react";
import { AppSessionProvider } from "@/components/AppSessionProvider";
import "./globals.css";

export const metadata: Metadata = {
  title: "SOCL-X · 智能选课中台",
  description: "查看选课倒计时、培养方案诊断、红黑榜口碑与智能排课推荐。",
};

// Resolve the preference before first paint. No account data is stored here.
const appearance = `(function(){
  var root = document.documentElement, key = 'socl.appearance';
  var media = window.matchMedia('(prefers-color-scheme: dark)');
  function apply(){
    var pref = 'system';
    try { var value = localStorage.getItem(key); if (value==='dark'||value==='light') pref=value; } catch {}
    root.dataset.appearance=pref;
    root.dataset.theme=pref==='system' ? (media.matches?'dark':'light') : pref;
  }
  apply();
  media.addEventListener('change',apply);
  window.addEventListener('storage',function(e){if(e.key===key||!e.key)apply()});
})()`;

export default function RootLayout({
  children,
  modal,
}: Readonly<{
  children: React.ReactNode;
  modal: React.ReactNode;
}>) {
  return (
    <html lang="zh-CN" suppressHydrationWarning className={`${GeistSans.variable} ${GeistMono.variable}`}>
      <head>
        {/* biome-ignore lint/security/noDangerouslySetInnerHtml: static pre-paint theme script with no user input */}
        <script dangerouslySetInnerHTML={{ __html: appearance }} />
      </head>
      <body>
        <Suspense fallback={null}>
          <AppSessionProvider>
            {children}
            {modal}
          </AppSessionProvider>
        </Suspense>
      </body>
    </html>
  );
}
