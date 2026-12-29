import type React from 'react';
import { type EvidenceResolver } from './ref-guard.js';
export * from './ref-guard.js';
export interface A2uiRuntimeContextValue {
    busyAction: string | null;
    onAction: (actionId: string, idempotencyKey?: string) => void;
    resolveEvidence?: EvidenceResolver;
    onInspectEvidence?: (evidenceId: string) => void;
}
export declare const openUiA2uiLibrary: Required<import("@openuidev/react-lang").Library<never>>;
export declare const OpenUiBlock: React.FC<{
    code: string;
    streaming: boolean;
    onAction: (action: string, idempotencyKey?: string) => void;
    busyAction: string | null;
    resolveEvidence?: EvidenceResolver;
    onInspectEvidence?: (evidenceId: string) => void;
    onValidate?: (invalid: boolean) => void;
}>;
//# sourceMappingURL=index.d.ts.map