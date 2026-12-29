import { jsx as _jsx, jsxs as _jsxs } from "react/jsx-runtime";
import { createLibrary, defineComponent, Renderer, useIsStreaming, useRenderNode, } from '@openuidev/react-lang';
import { AlertTriangle, ArrowRight, CheckCircle2, Info, ShieldAlert } from 'lucide-react';
import { createContext, Fragment, useContext } from 'react';
import { Streamdown } from 'streamdown';
import { z } from 'zod';
import { Badge, Button, Divider, Metric, riskMeta, Spinner, Surface } from '../components.js';
import { Alert } from '../ui/feedback.js';
import { resolveNumericField } from './ref-guard.js';
export * from './ref-guard.js';
const A2uiRuntimeContext = createContext({
    busyAction: null,
    onAction: () => undefined,
});
function useChildren(children) {
    const renderNode = useRenderNode();
    return (children ?? []).map((child, index) => _jsx(Fragment, { children: renderNode(child) }, index));
}
const Answer = defineComponent({
    name: 'Answer',
    description: '回答的结构化容器；root 必须使用它',
    props: z.object({ children: z.array(z.any()).optional(), title: z.string().optional() }),
    component: ({ props }) => {
        const children = useChildren(props.children);
        return (_jsxs("div", { className: "space-y-2.5", children: [props.title ? (_jsx("div", { className: "text-dense font-medium text-[var(--text-primary)]", children: props.title })) : null, children] }));
    },
});
const Section = defineComponent({
    name: 'Section',
    description: '带标题的分组',
    props: z.object({ title: z.string(), children: z.array(z.any()).optional(), hint: z.string().optional() }),
    component: ({ props }) => {
        const children = useChildren(props.children);
        return (_jsxs("section", { className: "rounded-lg border border-[var(--border-subtle)] bg-[var(--surface-base)]", children: [_jsxs("div", { className: "flex items-baseline justify-between gap-2 border-b border-[var(--border-subtle)] px-3 py-2", children: [_jsx("h3", { className: "text-dense font-medium text-[var(--text-primary)]", children: props.title }), props.hint ? (_jsx("span", { className: "shrink-0 text-meta text-[var(--text-tertiary)]", children: props.hint })) : null] }), _jsx("div", { className: "space-y-2 px-3 py-2.5", children: children })] }));
    },
});
const Column = defineComponent({
    name: 'Column',
    description: '垂直布局容器',
    props: z.object({ children: z.array(z.any()).optional() }),
    component: ({ props }) => _jsx("div", { className: "flex flex-col gap-2.5", children: useChildren(props.children) }),
});
const Row = defineComponent({
    name: 'Row',
    description: '三列水平容器',
    props: z.object({ children: z.array(z.any()).optional() }),
    component: ({ props }) => (_jsx("div", { className: "@container", children: _jsx("div", { className: "grid grid-cols-1 gap-2.5 @lg:grid-cols-3", children: useChildren(props.children) }) })),
});
const Grid = defineComponent({
    name: 'Grid',
    description: '网格容器',
    props: z.object({ cols: z.number().min(1).max(4).optional(), children: z.array(z.any()).optional() }),
    component: ({ props }) => {
        const colClass = props.cols === 1
            ? 'grid-cols-1'
            : props.cols === 2
                ? 'grid-cols-1 @md:grid-cols-2'
                : props.cols === 4
                    ? 'grid-cols-1 @md:grid-cols-2 @3xl:grid-cols-4'
                    : 'grid-cols-1 @lg:grid-cols-3';
        return (_jsx("div", { className: "@container", children: _jsx("div", { className: `grid gap-2.5 ${colClass}`, children: useChildren(props.children) }) }));
    },
});
const Card = defineComponent({
    name: 'Card',
    description: '结构化卡片',
    props: z.object({
        title: z.string().optional(),
        subtitle: z.string().optional(),
        children: z.array(z.any()).optional(),
    }),
    component: ({ props }) => (_jsxs(Surface, { padding: "sm", className: "space-y-2", children: [props.title ? (_jsx("div", { className: "text-dense font-medium text-[var(--text-primary)]", children: props.title })) : null, props.subtitle ? _jsx("div", { className: "text-meta text-[var(--text-tertiary)]", children: props.subtitle }) : null, useChildren(props.children)] })),
});
const DividerComp = defineComponent({
    name: 'Divider',
    description: '分割线',
    props: z.object({}),
    component: () => _jsx(Divider, {}),
});
const MetricCard = defineComponent({
    name: 'MetricCard',
    description: '带证据引用校验的指标卡',
    props: z.object({
        label: z.string(),
        value: z.union([z.string(), z.number()]),
        subtext: z.string().optional(),
    }),
    component: ({ props }) => {
        const rt = useContext(A2uiRuntimeContext);
        const streaming = useIsStreaming();
        const resolved = resolveNumericField(props.value, rt.resolveEvidence, streaming);
        return (_jsxs("div", { className: "flex items-baseline justify-between gap-3 border-b border-[var(--border-subtle)] py-1 last:border-b-0", children: [_jsx("span", { className: "min-w-0 truncate text-dense text-[var(--text-secondary)]", children: props.label }), _jsxs("span", { className: "flex shrink-0 items-baseline gap-1.5", children: [_jsx("span", { className: `font-mono-code text-dense tabular-nums ${resolved.unverified ? 'text-[var(--text-tertiary)]' : 'text-[var(--text-primary)]'}`, children: resolved.text }), props.subtext ? (_jsx("span", { className: "text-meta text-[var(--text-tertiary)]", children: props.subtext })) : null] })] }));
    },
});
const RiskBadgeComp = defineComponent({
    name: 'RiskBadge',
    description: '风险等级徽章',
    props: z.object({ level: z.enum(['low', 'medium', 'high', 'critical']), label: z.string().optional() }),
    component: ({ props }) => {
        const meta = riskMeta(props.level);
        return _jsx(Badge, { tone: meta.tone, children: props.label ?? meta.label });
    },
});
const EvidenceCard = defineComponent({
    name: 'EvidenceCard',
    description: '证据条目卡',
    props: z.object({
        evidence_id: z.string(),
        title: z.string(),
        excerpt: z.string().optional(),
        as_of: z.string().optional(),
    }),
    component: ({ props }) => {
        const rt = useContext(A2uiRuntimeContext);
        return (_jsxs(Surface, { padding: "sm", className: "space-y-1", children: [_jsxs("div", { className: "flex items-center justify-between gap-2", children: [_jsx("button", { type: "button", onClick: () => rt.onInspectEvidence?.(props.evidence_id), className: "text-left text-dense font-medium text-[var(--text-primary)] hover:underline", children: props.title }), props.as_of ? (_jsx("span", { className: "font-mono-code text-meta text-[var(--text-tertiary)]", children: props.as_of })) : null] }), props.excerpt ? _jsx("p", { className: "text-meta text-[var(--text-secondary)]", children: props.excerpt }) : null] }));
    },
});
const ConflictCard = defineComponent({
    name: 'ConflictCard',
    description: '单条分歧卡',
    props: z.object({ kind: z.string(), topic: z.string(), resolution_note: z.string() }),
    component: ({ props }) => (_jsxs(Surface, { padding: "sm", className: "space-y-1", children: [_jsxs("div", { className: "flex items-center gap-2", children: [_jsx(Badge, { tone: "warn", children: props.kind }), _jsx("span", { className: "text-dense font-medium text-[var(--text-primary)]", children: props.topic })] }), _jsx("p", { className: "text-meta text-[var(--text-secondary)]", children: props.resolution_note })] })),
});
const TransmissionChain = defineComponent({
    name: 'TransmissionChain',
    description: '风险传导链',
    props: z.object({ nodes: z.array(z.string()) }),
    component: ({ props }) => (_jsx("div", { className: "flex flex-wrap items-center gap-1.5", children: props.nodes.map((node, i) => (_jsxs(Fragment, { children: [_jsx(Badge, { tone: "neutral", children: node }), i < props.nodes.length - 1 ? _jsx(ArrowRight, { className: "size-3 text-[var(--text-tertiary)]" }) : null] }, i))) })),
});
const ConfirmActionCard = defineComponent({
    name: 'ConfirmActionCard',
    description: '人工审批动作卡',
    props: z.object({
        title: z.string(),
        description: z.string(),
        risk_level: z.enum(['L1', 'L2']),
        action_id: z.string(),
        idempotency_key: z.string(),
    }),
    component: ({ props }) => {
        const rt = useContext(A2uiRuntimeContext);
        const busy = rt.busyAction === props.action_id;
        return (_jsxs(Surface, { padding: "sm", className: "space-y-2 border-[var(--warn-border)]", children: [_jsxs("div", { className: "flex items-center justify-between gap-2", children: [_jsx("span", { className: "text-dense font-medium text-[var(--text-primary)]", children: props.title }), _jsx(Badge, { tone: props.risk_level === 'L2' ? 'danger' : 'warn', children: props.risk_level })] }), _jsx("p", { className: "text-meta text-[var(--text-secondary)]", children: props.description }), _jsxs(Button, { size: "sm", variant: "primary", disabled: rt.busyAction !== null, onClick: () => rt.onAction(props.action_id, props.idempotency_key), children: [busy ? _jsx(Spinner, { className: "size-3" }) : _jsx(CheckCircle2, { className: "size-3.5" }), "\u786E\u8BA4\u6267\u884C"] })] }));
    },
});
const MarkdownProse = defineComponent({
    name: 'MarkdownProse',
    description: 'Markdown 段落',
    props: z.object({ content: z.string() }),
    component: ({ props }) => (_jsx(Streamdown, { mode: "static", className: "ai-prose text-dense text-[var(--text-secondary)]", children: props.content })),
});
const ProbabilityLadder = defineComponent({
    name: 'ProbabilityLadder',
    description: '5/10/20日预警概率梯',
    props: z.object({
        title: z.string().optional(),
        as_of: z.string().optional(),
        horizons: z.array(z.object({ label: z.string(), value: z.union([z.string(), z.null()]), note: z.string().optional() })),
    }),
    component: ({ props }) => {
        const rt = useContext(A2uiRuntimeContext);
        const streaming = useIsStreaming();
        return (_jsxs(Surface, { padding: "sm", className: "space-y-2", children: [props.title ? (_jsx("div", { className: "text-dense font-medium text-[var(--text-primary)]", children: props.title })) : null, _jsx("div", { className: "grid grid-cols-3 gap-2", children: props.horizons.map((h, i) => {
                        const val = h.value === null
                            ? { text: '未接入', unverified: true }
                            : resolveNumericField(h.value, rt.resolveEvidence, streaming);
                        return _jsx(Metric, { label: h.label, value: val.text }, i);
                    }) })] }));
    },
});
const ActorCard = defineComponent({
    name: 'ActorCard',
    description: '三主体风险卡',
    props: z.object({
        role: z.enum(['regulator', 'investor', 'financing', 'institution']),
        role_label: z.string(),
        level: z.enum(['low', 'medium', 'high', 'critical']).optional(),
        action: z.string(),
        reason: z.string(),
        loss_basis: z.string().optional(),
        as_of: z.string().optional(),
        stale: z.boolean().optional(),
    }),
    component: ({ props }) => (_jsxs(Surface, { padding: "sm", className: "space-y-1.5", children: [_jsxs("div", { className: "flex items-center justify-between gap-2", children: [_jsx("span", { className: "text-dense font-medium text-[var(--text-primary)]", children: props.role_label }), props.level ? (_jsx(Badge, { tone: riskMeta(props.level).tone, children: props.action })) : (_jsx(Badge, { tone: "neutral", children: props.action }))] }), _jsx("p", { className: "text-meta text-[var(--text-secondary)]", children: props.reason })] })),
});
const ConflictMatrix = defineComponent({
    name: 'ConflictMatrix',
    description: '跨主体分歧矩阵',
    props: z.object({
        title: z.string().optional(),
        conflicts: z.array(z.object({
            kind: z.enum(['fact', 'directional', 'preference', 'modality_conflict']),
            topic: z.string(),
            roles_involved: z.array(z.string()),
            positions: z.record(z.string(), z.string()),
            resolved: z.boolean(),
            resolution_note: z.string(),
        })),
    }),
    component: ({ props }) => (_jsxs(Surface, { padding: "sm", className: "space-y-2", children: [props.title ? (_jsx("div", { className: "text-dense font-medium text-[var(--text-primary)]", children: props.title })) : null, props.conflicts.map((c, i) => (_jsxs("div", { className: "border-b border-[var(--border-subtle)] pb-1.5 last:border-b-0", children: [_jsxs("div", { className: "flex items-center gap-2", children: [_jsx(Badge, { tone: c.resolved ? 'ok' : 'warn', children: c.kind }), _jsx("span", { className: "text-dense text-[var(--text-primary)]", children: c.topic })] }), _jsx("div", { className: "text-meta text-[var(--text-tertiary)]", children: c.resolution_note })] }, i)))] })),
});
const MetricWithCI = defineComponent({
    name: 'MetricWithCI',
    description: '带置信区间的指标',
    props: z.object({
        label: z.string(),
        value: z.union([z.string(), z.null()]),
        ci_low: z.union([z.string(), z.null()]).optional(),
        ci_high: z.union([z.string(), z.null()]).optional(),
        p_value: z.union([z.string(), z.null()]).optional(),
        n: z.number().nullable().optional(),
        significant: z.boolean().optional(),
        unit: z.string().optional(),
    }),
    component: ({ props }) => {
        const rt = useContext(A2uiRuntimeContext);
        const streaming = useIsStreaming();
        const val = props.value === null
            ? { text: '未接入' }
            : resolveNumericField(props.value, rt.resolveEvidence, streaming);
        return _jsx(Metric, { label: props.label, value: val.text });
    },
});
const Callout = defineComponent({
    name: 'Callout',
    description: '提示或风险说明',
    props: z.object({
        tone: z.enum(['info', 'warn', 'warning', 'danger', 'critical']),
        title: z.string(),
        body: z.string(),
    }),
    component: ({ props }) => {
        const normalized = props.tone === 'warning' ? 'warn' : props.tone === 'critical' ? 'danger' : props.tone;
        const Icon = normalized === 'danger' ? ShieldAlert : normalized === 'warn' ? AlertTriangle : Info;
        return (_jsxs(Alert, { tone: normalized, icon: _jsx(Icon, { className: "size-3.5 shrink-0", strokeWidth: 1.8 }), children: [_jsx("div", { className: "font-medium", children: props.title }), _jsx("div", { className: "text-meta text-[var(--text-secondary)]", children: props.body })] }));
    },
});
const Bullets = defineComponent({
    name: 'Bullets',
    description: '要点列表',
    props: z.object({ items: z.array(z.string()) }),
    component: ({ props }) => (_jsx("ul", { className: "space-y-1", children: props.items.map((item, i) => (_jsxs("li", { className: "flex gap-2 text-dense text-[var(--text-secondary)]", children: [_jsx("span", { "aria-hidden": true, className: "mt-[7px] size-1 shrink-0 rounded-full bg-[var(--text-tertiary)]" }), _jsx("span", { className: "min-w-0", children: item })] }, i))) })),
});
const Sources = defineComponent({
    name: 'Sources',
    description: '证据或资料来源',
    props: z.object({
        items: z.array(z.union([
            z.string(),
            z.object({
                title: z.string(),
                kind: z.string().optional(),
                detail: z.string().optional(),
                uri: z.string().optional(),
            }),
        ])),
    }),
    component: ({ props }) => (_jsx("div", { className: "space-y-1", children: props.items.map((item, i) => (_jsxs("div", { className: "flex items-start gap-2 text-dense text-[var(--text-primary)]", children: [_jsx(Badge, { tone: "neutral", children: "\u6765\u6E90" }), _jsx("span", { children: typeof item === 'string' ? item : item.title })] }, i))) })),
});
const Steps = defineComponent({
    name: 'Steps',
    description: '按顺序执行的步骤',
    props: z.object({ items: z.array(z.object({ label: z.string(), detail: z.string().optional() })) }),
    component: ({ props }) => (_jsx("ol", { className: "space-y-2", children: props.items.map((item, i) => (_jsxs("li", { className: "flex gap-2 text-dense", children: [_jsxs("span", { className: "font-mono-code text-meta text-[var(--text-tertiary)]", children: [i + 1, "."] }), _jsxs("div", { children: [_jsx("div", { className: "text-[var(--text-primary)]", children: item.label }), item.detail ? _jsx("div", { className: "text-meta text-[var(--text-tertiary)]", children: item.detail }) : null] })] }, i))) })),
});
const Actions = defineComponent({
    name: 'Actions',
    description: '可执行的下一步动作',
    props: z.object({
        items: z.array(z.object({ label: z.string(), action: z.string(), note: z.string().optional() })),
    }),
    component: ({ props }) => {
        const rt = useContext(A2uiRuntimeContext);
        const streaming = useIsStreaming();
        return (_jsx("div", { className: "flex flex-wrap gap-1.5", children: props.items.map((item, i) => (_jsxs(Button, { variant: "secondary", size: "sm", disabled: rt.busyAction !== null || streaming, onClick: () => rt.onAction(item.action), title: item.note, children: [rt.busyAction === item.action ? _jsx(Spinner, { className: "size-3" }) : null, item.label] }, i))) }));
    },
});
export const openUiA2uiLibrary = createLibrary({
    components: [
        Answer,
        Section,
        Column,
        Row,
        Grid,
        Card,
        DividerComp,
        MetricCard,
        RiskBadgeComp,
        EvidenceCard,
        ConflictCard,
        TransmissionChain,
        ConfirmActionCard,
        MarkdownProse,
        ProbabilityLadder,
        ActorCard,
        ConflictMatrix,
        MetricWithCI,
        Callout,
        Bullets,
        Sources,
        Steps,
        Actions,
    ],
    root: 'Answer',
});
export const OpenUiBlock = ({ code, streaming, onAction, busyAction, resolveEvidence, onInspectEvidence, onValidate }) => {
    const props = {
        response: code,
        library: openUiA2uiLibrary,
        isStreaming: streaming,
        onError: (errors) => onValidate?.(errors.length > 0),
    };
    return (_jsx(A2uiRuntimeContext.Provider, { value: { busyAction, onAction, resolveEvidence, onInspectEvidence }, children: _jsx(Renderer, { ...props }) }));
};
//# sourceMappingURL=index.js.map