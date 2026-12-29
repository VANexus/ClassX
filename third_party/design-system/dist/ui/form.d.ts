import React from 'react';
export declare const Field: React.FC<React.InputHTMLAttributes<HTMLInputElement>>;
export declare const SelectField: React.FC<React.SelectHTMLAttributes<HTMLSelectElement>>;
export declare const Textarea: React.FC<React.TextareaHTMLAttributes<HTMLTextAreaElement>>;
/** 复选框：保留原生 input 的键盘与读屏行为，只统一外观。 */
export declare const Checkbox: React.ForwardRefExoticComponent<React.InputHTMLAttributes<HTMLInputElement> & React.RefAttributes<HTMLInputElement>>;
export declare const Label: React.FC<{
    children: React.ReactNode;
    htmlFor?: string;
    hint?: React.ReactNode;
    className?: string;
}>;
export declare const Switch: React.FC<{
    checked: boolean;
    onCheckedChange: (v: boolean) => void;
    label: string;
    disabled?: boolean;
    className?: string;
}>;
//# sourceMappingURL=form.d.ts.map