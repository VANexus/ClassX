export type RefCheck = {
    status: 'ok';
    evidenceId: string;
} | {
    status: 'streaming_pending';
} | {
    status: 'literal_violation';
    reason: string;
};
export type EvidenceResolver = (evidenceId: string) => {
    value: number;
    unit?: string;
} | null;
export declare const REF_NUMERIC_FIELDS: Record<string, string[]>;
export declare function parseRef(value: unknown): string | null;
export declare function checkNumericRef(value: unknown, streaming?: boolean): RefCheck;
export declare function resolveNumericField(raw: unknown, resolveEvidence: EvidenceResolver | undefined, streaming?: boolean): {
    text: string;
    unverified: boolean;
    pending: boolean;
    evidenceId?: string;
};
//# sourceMappingURL=ref-guard.d.ts.map