"use client";

import * as Dialog from "@radix-ui/react-dialog";
import { X } from "lucide-react";
import { useState } from "react";

export function ConfirmReasonDialog({
  open,
  onOpenChange,
  title,
  description,
  confirmLabel = "确认执行",
  danger = true,
  requireReason = true,
  defaultReason = "",
  pending = false,
  onConfirm,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  title: string;
  description: string;
  confirmLabel?: string;
  danger?: boolean;
  requireReason?: boolean;
  defaultReason?: string;
  pending?: boolean;
  onConfirm: (reason: string) => void | Promise<void>;
}) {
  const [reason, setReason] = useState(defaultReason);
  const [prevOpen, setPrevOpen] = useState(open);
  if (prevOpen !== open) {
    setPrevOpen(open);
    if (open) setReason(defaultReason);
  }

  return (
    <Dialog.Root open={open} onOpenChange={onOpenChange}>
      <Dialog.Portal>
        <Dialog.Overlay
          style={{
            position: "fixed",
            inset: 0,
            background: "rgba(15, 23, 42, 0.45)",
            backdropFilter: "blur(4px)",
            zIndex: 80,
          }}
        />
        <Dialog.Content
          className="glass-panel"
          style={{
            position: "fixed",
            top: "50%",
            left: "50%",
            transform: "translate(-50%, -50%)",
            width: "min(460px, 92vw)",
            padding: 24,
            borderRadius: 18,
            zIndex: 81,
            display: "grid",
            gap: 14,
          }}
        >
          <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center", gap: 12 }}>
            <Dialog.Title style={{ margin: 0, fontSize: 17 }}>{title}</Dialog.Title>
            <Dialog.Close asChild>
              <button type="button" className="btn small quiet" aria-label="关闭">
                <X size={16} />
              </button>
            </Dialog.Close>
          </div>
          <Dialog.Description className="muted" style={{ margin: 0, fontSize: 13.5, lineHeight: 1.55 }}>
            {description}
          </Dialog.Description>
          <label style={{ display: "grid", gap: 6 }}>
            <span style={{ fontSize: 12.5, fontWeight: 600 }}>
              审计原因{requireReason ? "（必填）" : "（选填）"}
            </span>
            <input
              className="field"
              value={reason}
              placeholder="请简要说明操作原因，将记入全站审计日志"
              onChange={(e) => setReason(e.target.value)}
            />
          </label>
          <div style={{ display: "flex", justifyContent: "flex-end", gap: 8 }}>
            <Dialog.Close asChild>
              <button type="button" className="btn" disabled={pending}>
                取消
              </button>
            </Dialog.Close>
            <button
              type="button"
              className={danger ? "btn danger" : "btn primary"}
              disabled={pending || (requireReason && !reason.trim())}
              onClick={() => onConfirm(reason.trim())}
            >
              {pending ? "执行中…" : confirmLabel}
            </button>
          </div>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
}
