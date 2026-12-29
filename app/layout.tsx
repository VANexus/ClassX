import type { Metadata } from "next";
import "./globals.css";

export const metadata: Metadata = {
  title: "XClass",
  description: "查看选课倒计时、管理任务、编排志愿与核对个人课表。",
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

export default function RootLayout({ children }: Readonly<{ children: React.ReactNode }>) {
  return (
    <html lang="zh-CN" suppressHydrationWarning>
      <head><script dangerouslySetInnerHTML={{ __html: appearance }} /></head>
      <body>
        <div aria-hidden="true" className="scenery" />
        {children}
      </body>
    </html>
  );
}
