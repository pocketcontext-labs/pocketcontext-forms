export type BlockType =
  | "welcome"
  | "end"
  | "short_text"
  | "long_text"
  | "email"
  | "number"
  | "date"
  | "multiple_choice"
  | "checkboxes"
  | "dropdown"
  | "yes_no";

export type ThemeId =
  | "paper"
  | "ink"
  | "sunshine"
  | "ocean"
  | "coral"
  | "forest"
  | "lavender"
  | "dawn"
  | "mist";

export type ImageSide = "none" | "left" | "right" | "full-left" | "full-right";

export type AnswerValue = string | number | boolean | string[] | null | undefined;

export type CustomThemeFont = "" | "sans" | "plex" | "serif" | "mono";
export type CustomThemeRadius = "" | "sm" | "md" | "lg";
export type FormLayout = "conversational" | "classic";

export interface CustomTheme {
  bg?: string;
  text?: string;
  muted?: string;
  accent?: string;
  accentText?: string;
  field?: string;
  fieldBorder?: string;
  font?: CustomThemeFont;
  radius?: CustomThemeRadius;
}

export interface FormSettings {
  showProgress: boolean;
  allowEmbed: boolean;
  layout?: FormLayout;
  customTheme?: CustomTheme;
  requireChallenge?: boolean;
  minSubmitMs?: number;
  blockedDomains?: string[];
}

export interface FormRecord {
  id: string;
  title: string;
  slug: string;
  status: "draft" | "published" | "archived";
  theme: ThemeId;
  logo_asset_id: string;
  logo_url: string;
  settings: FormSettings;
  webhook_configured?: boolean;
  webhook_secret_configured?: boolean;
  notify_webhook_format?: string;
  webhook_last_status?: number;
  webhook_last_error?: string;
  webhook_last_delivery_at?: string;
  revision: number;
  published_at: string;
  archived_at: string;
  created: string;
  updated: string;
  started_count?: number;
  completed_count?: number;
  unfinished_count?: number;
  spam_count?: number;
  completion_rate?: number;
}

export interface BlockOptions {
  choices?: string[];
  placeholder?: string;
  maxLength?: number;
  buttonLabel?: string;
  imageSide?: ImageSide;
}

export interface BlockRecord {
  id: string;
  form_id?: string;
  position: number;
  type: BlockType;
  title: string;
  description: string;
  required: boolean;
  image_asset_id?: string;
  image_url: string;
  options: BlockOptions;
}

export interface ResponseField {
  block_id: string;
  title: string;
  type: BlockType;
  value: AnswerValue;
}

export interface ResponseRecord {
  id: string;
  form_id: string;
  form_title?: string;
  form_slug?: string;
  status: "started" | "completed" | "spam";
  spam_reason?: string;
  answers: Record<string, AnswerValue>;
  fields?: ResponseField[];
  last_block_id: string;
  started_at: string;
  completed_at: string;
  archived_at: string;
  created: string;
  updated: string;
}

export interface FormStats {
  started: number;
  completed: number;
  unfinished: number;
  spam?: number;
  completion_rate: number;
  top_dropoff_block_id?: string;
  top_dropoff_block_title?: string;
  top_dropoff_count?: number;
}

export interface DashboardSummary {
  forms_count: number;
  published_count: number;
  started_count: number;
  completed_count: number;
  unfinished_count: number;
  completion_rate: number;
}

export interface FormEventRecord {
  id: string;
  event_type: string;
  actor: string;
  reported_agent: string;
  detail?: Record<string, unknown>;
  created: string;
}

export interface ThemeMeta {
  id: ThemeId;
  label: string;
  bg: string;
  text: string;
  muted: string;
  accent: string;
  accentText: string;
  field: string;
  fieldBorder: string;
  dark: boolean;
}

export const THEMES: ThemeMeta[] = [
  { id: "paper", label: "Paper", bg: "#fafaf8", text: "#1c242b", muted: "#5b6670", accent: "#275d45", accentText: "#ffffff", field: "#ffffff", fieldBorder: "#d0d7de", dark: false },
  { id: "ink", label: "Ink", bg: "#12161b", text: "#f3f6f9", muted: "#98a4b0", accent: "#6ee7b7", accentText: "#0c1712", field: "#1b222a", fieldBorder: "#313c47", dark: true },
  { id: "sunshine", label: "Sunshine", bg: "#fffbeb", text: "#2c2414", muted: "#786544", accent: "#d97706", accentText: "#ffffff", field: "#ffffff", fieldBorder: "#ecd9a8", dark: false },
  { id: "ocean", label: "Ocean", bg: "#0f2537", text: "#f0f7fc", muted: "#96b8d1", accent: "#38bdf8", accentText: "#082032", field: "#16334a", fieldBorder: "#2a5373", dark: true },
  { id: "coral", label: "Coral", bg: "#2b1819", text: "#fff2f0", muted: "#d9a7a0", accent: "#fb7185", accentText: "#2a0c10", field: "#3b2223", fieldBorder: "#5e383a", dark: true },
  { id: "forest", label: "Forest", bg: "#13251e", text: "#eff7f3", muted: "#98b8aa", accent: "#4ade80", accentText: "#0b1f14", field: "#1b342a", fieldBorder: "#2e5445", dark: true },
  { id: "lavender", label: "Lavender", bg: "#1f1b2e", text: "#f4f2fc", muted: "#b0a6cf", accent: "#a78bfa", accentText: "#161124", field: "#2b2640", fieldBorder: "#443d63", dark: true },
  { id: "dawn", label: "Dawn", bg: "#fdf5f2", text: "#2d1f1c", muted: "#7a5f58", accent: "#c2410c", accentText: "#ffffff", field: "#ffffff", fieldBorder: "#e8cfc7", dark: false },
  { id: "mist", label: "Mist", bg: "#f1f5f9", text: "#1e293b", muted: "#64748b", accent: "#2563eb", accentText: "#ffffff", field: "#ffffff", fieldBorder: "#cbd5e1", dark: false },
];

export const CUSTOM_THEME_FONT_STACKS: Record<Exclude<CustomThemeFont, "">, string> = {
  sans: 'Inter, ui-sans-serif, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif',
  plex: '"IBM Plex Sans", ui-sans-serif, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif',
  serif: 'ui-serif, Georgia, Cambria, "Times New Roman", Times, serif',
  mono: 'ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, "Liberation Mono", monospace',
};

export const CUSTOM_THEME_RADIUS_VALUES: Record<Exclude<CustomThemeRadius, "">, string> = {
  sm: "6px",
  md: "10px",
  lg: "16px",
};

const HEX_COLOR_RE = /^#[0-9a-fA-F]{6}$/;

export function isValidHexColor(value: string): boolean {
  return HEX_COLOR_RE.test(value.trim());
}

export function cleanCustomTheme(ct?: CustomTheme | null): CustomTheme | undefined {
  if (!ct) return undefined;
  const out: CustomTheme = {};
  if (ct.bg) {
    const v = ct.bg.trim().toLowerCase();
    if (v === "transparent" || HEX_COLOR_RE.test(v)) out.bg = v;
  }
  const colorKeys = ["text", "muted", "accent", "accentText", "field", "fieldBorder"] as const;
  for (const key of colorKeys) {
    const raw = ct[key];
    if (raw && HEX_COLOR_RE.test(raw.trim())) {
      out[key] = raw.trim().toLowerCase();
    }
  }
  if (ct.font && ct.font in CUSTOM_THEME_FONT_STACKS) {
    out.font = ct.font;
  }
  if (ct.radius && ct.radius in CUSTOM_THEME_RADIUS_VALUES) {
    out.radius = ct.radius;
  }
  return Object.keys(out).length > 0 ? out : undefined;
}

export function customThemeToCSSVars(ct?: CustomTheme | null): Record<string, string> | undefined {
  const cleaned = cleanCustomTheme(ct);
  if (!cleaned) return undefined;
  const vars: Record<string, string> = {};
  if (cleaned.bg) vars["--f-bg"] = cleaned.bg;
  if (cleaned.text) vars["--f-text"] = cleaned.text;
  if (cleaned.muted) vars["--f-muted"] = cleaned.muted;
  if (cleaned.accent) vars["--f-accent"] = cleaned.accent;
  if (cleaned.accentText) vars["--f-accent-text"] = cleaned.accentText;
  if (cleaned.field) vars["--f-field"] = cleaned.field;
  if (cleaned.fieldBorder) vars["--f-field-border"] = cleaned.fieldBorder;
  if (cleaned.font) vars["--f-font"] = CUSTOM_THEME_FONT_STACKS[cleaned.font];
  if (cleaned.radius) vars["--f-radius"] = CUSTOM_THEME_RADIUS_VALUES[cleaned.radius];
  return Object.keys(vars).length > 0 ? vars : undefined;
}

export const BLOCK_TYPE_LABELS: Record<BlockType, string> = {
  welcome: "Welcome screen",
  short_text: "Short answer",
  long_text: "Paragraph",
  email: "Email",
  number: "Number",
  date: "Date",
  multiple_choice: "Multiple choice",
  checkboxes: "Checkboxes",
  dropdown: "Dropdown",
  yes_no: "Yes / No",
  end: "Thank you screen",
};

export const QUESTION_BLOCK_TYPES: BlockType[] = [
  "short_text",
  "long_text",
  "email",
  "number",
  "date",
  "multiple_choice",
  "checkboxes",
  "dropdown",
  "yes_no",
];

export function isQuestionBlock(type: BlockType): boolean {
  return type !== "welcome" && type !== "end";
}

const EMAIL_RE = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;

export function validateAnswerClient(block: BlockRecord, value: AnswerValue): string | null {
  if (!isQuestionBlock(block.type)) return null;
  const empty =
    value === undefined ||
    value === null ||
    (typeof value === "string" && value.trim() === "") ||
    (Array.isArray(value) && value.length === 0);

  if (empty) {
    return block.required ? "This question is required." : null;
  }

  switch (block.type) {
    case "short_text":
    case "long_text": {
      const s = String(value);
      const max = block.options.maxLength || (block.type === "short_text" ? 120 : 2000);
      if (s.length > max) return `Please keep your answer under ${max} characters.`;
      return null;
    }
    case "email": {
      if (!EMAIL_RE.test(String(value).trim())) return "Please enter a valid email address.";
      return null;
    }
    case "number": {
      const n = Number(value);
      if (!Number.isFinite(n)) return "Please enter a valid number.";
      return null;
    }
    case "date": {
      if (!/^\d{4}-\d{2}-\d{2}$/.test(String(value).trim())) return "Please choose a valid date.";
      return null;
    }
    default:
      return null;
  }
}

export function formatAnswerDisplay(value: AnswerValue): string {
  if (value === undefined || value === null || value === "") return "—";
  if (typeof value === "boolean") return value ? "Yes" : "No";
  if (Array.isArray(value)) return value.length ? value.join(", ") : "—";
  return String(value);
}
