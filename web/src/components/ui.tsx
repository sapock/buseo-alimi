// 여러 화면에서 쓰는 작은 부품들(디자인 기준이 한곳에 모여 있다).

export function cx(...c: (string | false | null | undefined)[]) {
  return c.filter(Boolean).join(" ");
}

/** 흰 면(카드). title이 없으면 머리 없이 내용만. */
export function Card({
  title,
  description,
  children,
  actions,
  className,
}: {
  title?: React.ReactNode;
  description?: React.ReactNode;
  children: React.ReactNode;
  actions?: React.ReactNode;
  className?: string;
}) {
  return (
    <section className={cx("surface p-5 sm:p-6", className)}>
      {(title || actions) && (
        <div className="mb-4 flex flex-wrap items-start justify-between gap-3">
          <div className="min-w-0">
            {title && <h2 className="text-[15px] font-semibold tracking-tight text-zinc-900">{title}</h2>}
            {description && <p className="mt-0.5 text-sm text-zinc-500">{description}</p>}
          </div>
          {actions}
        </div>
      )}
      {children}
    </section>
  );
}

type Variant = "primary" | "secondary" | "danger" | "ghost" | "soft";
type Size = "sm" | "md" | "lg";

const variants: Record<Variant, string> = {
  primary:
    "bg-brand-600 text-white shadow-sm shadow-brand-600/20 hover:bg-brand-700 disabled:bg-brand-300 disabled:shadow-none",
  secondary:
    "bg-white text-zinc-700 ring-1 ring-inset ring-zinc-200 shadow-xs hover:bg-zinc-50 hover:text-zinc-900 disabled:text-zinc-400",
  danger: "bg-white text-red-600 ring-1 ring-inset ring-red-200 hover:bg-red-50",
  ghost: "text-zinc-600 hover:bg-zinc-100 hover:text-zinc-900",
  soft: "bg-brand-50 text-brand-700 hover:bg-brand-100",
};
const sizes: Record<Size, string> = {
  sm: "h-8 px-2.5 text-[13px] gap-1.5",
  md: "h-9 px-3.5 text-sm gap-1.5",
  lg: "h-11 px-5 text-[15px] gap-2",
};

export function buttonClass(variant: Variant = "secondary", size: Size = "md", className = "") {
  return cx(
    "inline-flex shrink-0 items-center justify-center whitespace-nowrap rounded-lg font-medium transition-colors",
    "focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-brand-500 disabled:cursor-not-allowed",
    variants[variant],
    sizes[size],
    className,
  );
}

export function Button({
  variant = "secondary",
  size = "md",
  className = "",
  ...props
}: React.ButtonHTMLAttributes<HTMLButtonElement> & { variant?: Variant; size?: Size }) {
  return <button type="button" className={buttonClass(variant, size, className)} {...props} />;
}

/** 너비를 따로 정하는 입력 칸(w-40 등을 덧붙여 쓴다). */
export const inputBase =
  "h-10 rounded-lg border-0 bg-white px-3 text-sm text-zinc-900 ring-1 ring-inset ring-zinc-200 shadow-xs placeholder:text-zinc-400 transition focus:outline-none focus:ring-2 focus:ring-brand-500";

export const inputClass = "w-full " + inputBase;

/** 두세 개 중 하나 고르기(공지/Todo, 부서 전체/개인 선택 등). */
export function Segmented<T extends string>({
  value,
  options,
  onChange,
  label,
  role = "radiogroup",
}: {
  value: T;
  options: readonly (readonly [T, React.ReactNode])[];
  onChange: (v: T) => void;
  label: string;
  role?: "radiogroup" | "tablist";
}) {
  return (
    <div role={role} aria-label={label} className="inline-flex rounded-xl bg-zinc-100 p-1">
      {options.map(([v, text]) => {
        const on = v === value;
        return (
          <button
            key={v}
            type="button"
            role={role === "tablist" ? "tab" : "radio"}
            aria-checked={role === "radiogroup" ? on : undefined}
            aria-selected={role === "tablist" ? on : undefined}
            onClick={() => onChange(v)}
            className={cx(
              "inline-flex h-8 items-center gap-1.5 rounded-lg px-3.5 text-sm font-medium transition",
              on
                ? "bg-white text-zinc-900 shadow-sm ring-1 ring-zinc-900/5"
                : "text-zinc-500 hover:text-zinc-800",
            )}
          >
            {text}
          </button>
        );
      })}
    </div>
  );
}

type Tone = "gray" | "brand" | "violet" | "sky" | "red" | "amber" | "green";
const tones: Record<Tone, string> = {
  gray: "bg-zinc-100 text-zinc-600 ring-zinc-500/10",
  brand: "bg-brand-50 text-brand-700 ring-brand-600/15",
  violet: "bg-violet-50 text-violet-700 ring-violet-600/15",
  sky: "bg-sky-50 text-sky-700 ring-sky-600/15",
  red: "bg-red-50 text-red-700 ring-red-600/15",
  amber: "bg-amber-50 text-amber-800 ring-amber-600/20",
  green: "bg-emerald-50 text-emerald-700 ring-emerald-600/15",
};

export function Badge({
  tone = "gray",
  children,
  className,
}: {
  tone?: Tone;
  children: React.ReactNode;
  className?: string;
}) {
  return (
    <span
      className={cx(
        "inline-flex shrink-0 items-center gap-1 rounded-md px-1.5 py-0.5 text-xs font-medium ring-1 ring-inset",
        tones[tone],
        className,
      )}
    >
      {children}
    </span>
  );
}

const avatarColors = [
  "bg-indigo-500",
  "bg-sky-500",
  "bg-emerald-500",
  "bg-amber-500",
  "bg-rose-500",
  "bg-violet-500",
  "bg-teal-500",
];

/** 이름 첫 글자 동그라미. */
export function Avatar({ name, size = "md" }: { name: string; size?: "sm" | "md" }) {
  let h = 0;
  for (const ch of name) h = (h * 31 + ch.charCodeAt(0)) >>> 0;
  return (
    <span
      aria-hidden
      className={cx(
        "inline-flex shrink-0 items-center justify-center rounded-full font-semibold text-white",
        avatarColors[h % avatarColors.length],
        size === "sm" ? "h-6 w-6 text-[11px]" : "h-8 w-8 text-xs",
      )}
    >
      {name.slice(0, 1)}
    </span>
  );
}

/** 알림 상자. */
export function Notice({
  tone = "amber",
  icon,
  children,
  className,
}: {
  tone?: "amber" | "red" | "brand" | "gray" | "green";
  icon?: React.ReactNode;
  children: React.ReactNode;
  className?: string;
}) {
  const t = {
    amber: "bg-amber-50 text-amber-900 ring-amber-600/15",
    red: "bg-red-50 text-red-800 ring-red-600/15",
    brand: "bg-brand-50 text-brand-900 ring-brand-600/15",
    gray: "bg-zinc-50 text-zinc-700 ring-zinc-900/5",
    green: "bg-emerald-50 text-emerald-800 ring-emerald-600/15",
  }[tone];
  return (
    <div className={cx("flex gap-3 rounded-xl p-3.5 text-sm ring-1 ring-inset", t, className)}>
      {icon && <span className="mt-0.5 shrink-0">{icon}</span>}
      <div className="min-w-0 flex-1">{children}</div>
    </div>
  );
}
