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

export interface FormSettings {
  showProgress: boolean;
  allowEmbed: boolean;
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
  revision: number;
  published_at: string;
  archived_at: string;
  created: string;
  updated: string;
  started_count?: number;
  completed_count?: number;
  unfinished_count?: number;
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

export interface ResponseRecord {
  id: string;
  form_id: string;
  status: "started" | "completed";
  answers: Record<string, AnswerValue>;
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
  accent: string;
  dark: boolean;
}

export const THEMES: ThemeMeta[] = [
  { id: "paper", label: "Paper", bg: "#fafaf8", accent: "#275d45", dark: false },
  { id: "ink", label: "Ink", bg: "#12161b", accent: "#6ee7b7", dark: true },
  { id: "sunshine", label: "Sunshine", bg: "#fffbeb", accent: "#d97706", dark: false },
  { id: "ocean", label: "Ocean", bg: "#0f2537", accent: "#38bdf8", dark: true },
  { id: "coral", label: "Coral", bg: "#2b1819", accent: "#fb7185", dark: true },
  { id: "forest", label: "Forest", bg: "#13251e", accent: "#4ade80", dark: true },
  { id: "lavender", label: "Lavender", bg: "#1f1b2e", accent: "#a78bfa", dark: true },
  { id: "dawn", label: "Dawn", bg: "#fdf5f2", accent: "#c2410c", dark: false },
  { id: "mist", label: "Mist", bg: "#f1f5f9", accent: "#2563eb", dark: false },
];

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
