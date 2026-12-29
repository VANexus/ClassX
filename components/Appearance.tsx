"use client";

import { Moon, Sun, Monitor } from "lucide-react";
import { useSyncExternalStore } from "react";

const options = [
  { value: "light", label: "浅色", icon: Sun },
  { value: "dark", label: "深色", icon: Moon },
  { value: "system", label: "跟随系统", icon: Monitor },
] as const;
type Appearance = typeof options[number]["value"];

function subscribe(notify: () => void) {
  const observer = new MutationObserver(notify);
  observer.observe(document.documentElement, { attributes: true, attributeFilter: ["data-appearance"] });
  return () => observer.disconnect();
}

function choose(value: Appearance) {
  const root = document.documentElement;
  try { localStorage.setItem("socl.appearance", value); } catch { /* Still apply to this document. */ }
  root.dataset.appearance = value;
  root.dataset.theme = value === "system" ? (matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light") : value;
}

export function Appearance() {
  const choice = useSyncExternalStore(subscribe, () => document.documentElement.dataset.appearance, () => "system");
  return (
    <div role="group" aria-label="外观" className="appearance">
      {options.map(({ value, label, icon: Icon }) => (
        <button type="button" key={value} title={label} aria-label={label}
          aria-pressed={choice === value} data-mode={value} onClick={() => choose(value)}>
          <Icon size={17} strokeWidth={1.9} aria-hidden />
        </button>
      ))}
    </div>
  );
}
