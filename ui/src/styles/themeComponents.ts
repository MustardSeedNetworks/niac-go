/**
 * themeComponents.ts — reusable component styling tokens.
 *
 * All values reference semantic theme tokens declared in src/index.css via
 * Tailwind v4 @theme directive (brand-*, status-*, text-*, bg-*, border-*).
 * No raw Tailwind palette colors — change the @theme block to retheme;
 * do not hardcode here.
 */

export const button = {
  base: 'inline-flex items-center justify-center gap-2 rounded-lg font-medium transition-all duration-200 focus:outline-none focus:ring-2 focus:ring-brand-primary/50 disabled:opacity-50 disabled:cursor-not-allowed',

  variant: {
    // text-on-brand (not text-text-inverse) — text-inverse flips to dark in dark
    // mode and would fail WCAG AA against the constant indigo brand bg.
    // hover:bg-brand-primary/90 avoids the color-shift trap of using the
    // lighter brand-accent (which fails contrast against white text).
    primary:
      'bg-brand-primary text-on-brand shadow-lg shadow-brand-primary/30 hover:bg-brand-primary/90 active:scale-[0.98]',
    secondary:
      'bg-surface-raised text-text-primary hover:bg-surface-hover border border-surface-border',
    ghost: 'text-text-muted hover:text-text-primary hover:bg-surface-raised',
    outline:
      'border border-surface-border text-text-secondary hover:bg-surface-raised hover:border-brand-primary/50',
    danger:
      'bg-status-error/10 text-status-error-strong border border-status-error/30 hover:bg-status-error/20',
    success:
      'bg-status-success/10 text-status-success-strong border border-status-success/30 hover:bg-status-success/20',
  },

  size: {
    xs: 'px-2 py-1 text-xs',
    sm: 'px-3 py-1.5 text-sm',
    md: 'px-4 py-2 text-sm',
    lg: 'px-6 py-3 text-base',
  },
} as const;

export const input = {
  base: 'w-full rounded-lg bg-surface-raised text-text-primary transition-colors focus:outline-none focus:ring-2 focus:ring-brand-primary/50 disabled:opacity-50 disabled:cursor-not-allowed placeholder:text-text-muted',

  state: {
    default: 'border border-surface-border',
    error: 'border border-status-error/50',
    success: 'border border-status-success/50',
  },

  size: {
    sm: 'px-3 py-1.5 text-sm',
    md: 'px-3 py-2.5 text-sm',
    lg: 'px-4 py-3 text-base',
  },
} as const;

export const card = {
  // base: flat by default (canonical 2026-05-22). The pre-audit base had
  // `backdrop-blur-xl` baked in, which made every card a glass card. Glass
  // is now an opt-in variant — use it for overlays over the topology canvas
  // or other content surfaces, not for default UI cards.
  base: 'rounded-xl border',

  variant: {
    default: 'bg-surface-raised border-surface-border',
    elevated: 'bg-surface-raised border-surface-border shadow-xl shadow-scrim/20',
    interactive:
      'bg-surface-raised border-surface-border hover:border-brand-primary/50 cursor-pointer transition-colors',
    glass: 'bg-surface-raised/40 backdrop-blur-2xl border-surface-border shadow-2xl',
  },

  padding: {
    none: '',
    sm: 'p-3',
    md: 'p-4',
    lg: 'p-6',
  },
} as const;

export const badge = {
  base: 'inline-flex items-center gap-1 rounded-full text-xs font-medium',

  variant: {
    default: 'bg-surface-raised text-text-secondary',
    success: 'bg-status-success/20 text-status-success-strong border border-status-success/30',
    warning: 'bg-status-warning/20 text-status-warning-strong border border-status-warning/30',
    error: 'bg-status-error/20 text-status-error-strong border border-status-error/30',
    info: 'bg-status-info/20 text-status-info-strong border border-status-info/30',
    primary: 'bg-brand-primary/20 text-brand-primary-strong border border-brand-primary/30',
    new: 'bg-status-success/20 text-status-success-strong',
    beta: 'bg-status-warning/20 text-status-warning-strong',
  },

  size: {
    xs: 'px-1.5 py-0.5',
    sm: 'px-2 py-0.5',
    md: 'px-2.5 py-1',
  },
} as const;

export const alert = {
  base: 'px-4 py-3 rounded-lg border',

  variant: {
    error: 'bg-status-error/10 border-status-error/20 text-status-error-strong',
    warning: 'bg-status-warning/10 border-status-warning/20 text-status-warning-strong',
    success: 'bg-status-success/10 border-status-success/20 text-status-success-strong',
    info: 'bg-status-info/10 border-status-info/20 text-status-info-strong',
  },
} as const;

export const modal = {
  overlay: 'fixed inset-0 z-50 flex items-center justify-center p-4',
  backdrop: 'absolute inset-0 bg-scrim/60 backdrop-blur-sm',
  content:
    'relative bg-surface-raised border border-surface-border rounded-xl shadow-2xl max-h-[85vh] overflow-y-auto',

  size: {
    sm: 'max-w-md w-full',
    md: 'max-w-2xl w-full',
    lg: 'max-w-4xl w-full',
    xl: 'max-w-6xl w-full',
    full: 'max-w-7xl w-full',
  },
} as const;

export const drawer = {
  overlay: 'fixed inset-0 z-50',
  backdrop: 'absolute inset-0 bg-scrim/50 backdrop-blur-sm',
  content:
    'absolute right-0 top-0 h-full bg-surface-raised border-l border-surface-border shadow-2xl overflow-y-auto',

  size: {
    sm: 'w-80',
    md: 'w-96',
    lg: 'w-[480px]',
    xl: 'w-[600px]',
  },
} as const;

export const status = {
  dot: 'inline-block w-2 h-2 rounded-full',

  color: {
    success: 'bg-status-success',
    warning: 'bg-status-warning',
    error: 'bg-status-error',
    info: 'bg-status-info',
    inactive: 'bg-text-disabled',
    online: 'bg-status-success',
    offline: 'bg-text-disabled',
    pending: 'bg-status-info',
  },

  withLabel: 'inline-flex items-center gap-2',
  pulse: 'animate-pulse',
} as const;

export const icon = {
  size: {
    xs: 'w-3 h-3',
    sm: 'w-4 h-4',
    md: 'w-5 h-5',
    lg: 'w-6 h-6',
    xl: 'w-8 h-8',
  },

  inline: 'inline-flex items-center gap-1.5',
  button: 'inline-flex items-center gap-2',
  leading: 'flex items-center gap-2',
} as const;
