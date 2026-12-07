import type { CSSProperties } from "react";
import { useEffect, useMemo, useRef } from "react";
import { Button } from "@ui-sdk/react/button";
import { Radio, RadioGroup } from "@ui-sdk/react/radio";
import { Checkbox, CheckboxGroup } from "@ui-sdk/react/checkbox";
import { Progress, ProgressIndicator, ProgressTrack } from "@ui-sdk/react/progress";
import type { AnswerValue, BlockRecord, CustomTheme, ThemeId } from "./types";
import { customThemeToCSSVars, isQuestionBlock } from "./types";

const CHOICE_KEYS = "ABCDEFGHIJKLMNOPQRSTUVWXYZ";

export interface ScreenViewProps {
  block: BlockRecord;
  theme: ThemeId;
  customTheme?: CustomTheme;
  embed?: boolean;
  logoUrl?: string;
  showProgress?: boolean;
  progress?: number;
  questionNumber?: number;
  totalQuestions?: number;
  value: AnswerValue;
  onChange: (value: AnswerValue) => void;
  onNext: () => void | Promise<void>;
  onBack?: () => void;
  error?: string | null;
  isLastQuestion?: boolean;
  preview?: boolean;
  busy?: boolean;
}

export function ScreenView({
  block,
  theme,
  customTheme,
  embed = false,
  logoUrl,
  showProgress = true,
  progress = 0,
  questionNumber,
  totalQuestions,
  value,
  onChange,
  onNext,
  onBack,
  error,
  isLastQuestion,
  preview = false,
  busy = false,
}: ScreenViewProps) {
  const inputRef = useRef<HTMLInputElement | HTMLTextAreaElement | HTMLSelectElement | null>(null);
  const imageSide = block.image_url ? block.options.imageSide || "none" : "none";
  const hasImage = Boolean(block.image_url && imageSide !== "none");
  const isFullBleed = hasImage && (imageSide === "full-left" || imageSide === "full-right");
  const isSplit = hasImage && (imageSide === "left" || imageSide === "right");
  const imageFirst = imageSide === "left" || imageSide === "full-left";

  // Auto-focus active input when advancing screens (suppressed inside builder preview)
  useEffect(() => {
    if (preview) return;
    const el = inputRef.current;
    if (el) {
      el.focus({ preventScroll: true });
    }
  }, [block.id, preview]);

  // Keyboard shortcuts: Enter to advance, A-Z for choices, Y/N for yes_no
  useEffect(() => {
    if (preview || block.type === "end") return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.metaKey || e.ctrlKey || e.altKey) return;
      const target = e.target as HTMLElement | null;
      const isTextInput =
        target?.tagName === "INPUT" ||
        target?.tagName === "TEXTAREA" ||
        target?.tagName === "SELECT";

      if (e.key === "Enter") {
        if (block.type === "long_text" && e.shiftKey) return;
        if (target?.tagName === "BUTTON" && !isTextInput) return;
        e.preventDefault();
        void onNext();
        return;
      }

      if (isTextInput) return;

      const key = e.key.toUpperCase();
      if (block.type === "yes_no") {
        if (key === "Y") {
          e.preventDefault();
          onChange(true);
        } else if (key === "N") {
          e.preventDefault();
          onChange(false);
        }
        return;
      }

      if (block.type === "multiple_choice" || block.type === "checkboxes") {
        const idx = CHOICE_KEYS.indexOf(key);
        const choices = block.options.choices || [];
        if (idx >= 0 && idx < choices.length) {
          e.preventDefault();
          const chosen = choices[idx];
          if (block.type === "multiple_choice") {
            onChange(chosen);
          } else {
            const cur = Array.isArray(value) ? value.map(String) : [];
            if (cur.includes(chosen)) {
              onChange(cur.filter((c) => c !== chosen));
            } else {
              onChange([...cur, chosen]);
            }
          }
        }
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [block, value, onChange, onNext, preview]);

  const ctaLabel =
    block.type === "welcome"
      ? block.options.buttonLabel || "Start"
      : isLastQuestion
        ? "Submit"
        : "Continue";

  const choices = block.options.choices || [];

  const mediaEl = hasImage ? (
    <div className="pcf-media">
      <img src={block.image_url} alt="" />
    </div>
  ) : null;

  const contentEl = (
    <div className="pcf-content">
      {isQuestionBlock(block.type) && questionNumber !== undefined && (
        <div className="pcf-step-badge">
          Question {questionNumber}
          {totalQuestions ? ` of ${totalQuestions}` : ""}
          {block.required ? " · Required" : ""}
        </div>
      )}
      <h1 className="pcf-title">{block.title || "Untitled question"}</h1>
      {block.description && <p className="pcf-desc">{block.description}</p>}

      {isQuestionBlock(block.type) && (
        <div className="pcf-field">
          {block.type === "short_text" && (
            <input
              ref={inputRef as React.RefObject<HTMLInputElement>}
              type="text"
              className="pcf-input"
              placeholder={block.options.placeholder || "Type your answer..."}
              maxLength={block.options.maxLength || 120}
              value={typeof value === "string" ? value : ""}
              onChange={(e) => onChange(e.target.value)}
            />
          )}

          {block.type === "long_text" && (
            <textarea
              ref={inputRef as React.RefObject<HTMLTextAreaElement>}
              rows={4}
              className="pcf-textarea"
              placeholder={block.options.placeholder || "Write your answer..."}
              maxLength={block.options.maxLength || 2000}
              value={typeof value === "string" ? value : ""}
              onChange={(e) => onChange(e.target.value)}
            />
          )}

          {block.type === "email" && (
            <input
              ref={inputRef as React.RefObject<HTMLInputElement>}
              type="email"
              className="pcf-input"
              placeholder={block.options.placeholder || "name@example.com"}
              value={typeof value === "string" ? value : ""}
              onChange={(e) => onChange(e.target.value)}
            />
          )}

          {block.type === "number" && (
            <input
              ref={inputRef as React.RefObject<HTMLInputElement>}
              type="number"
              className="pcf-input"
              placeholder={block.options.placeholder || "0"}
              value={value === undefined || value === null ? "" : String(value)}
              onChange={(e) =>
                onChange(e.target.value === "" ? "" : Number(e.target.value))
              }
            />
          )}

          {block.type === "date" && (
            <input
              ref={inputRef as React.RefObject<HTMLInputElement>}
              type="date"
              className="pcf-input"
              value={typeof value === "string" ? value : ""}
              onChange={(e) => onChange(e.target.value)}
            />
          )}

          {block.type === "dropdown" && (
            <select
              ref={inputRef as React.RefObject<HTMLSelectElement>}
              className="pcf-select"
              value={typeof value === "string" ? value : ""}
              onChange={(e) => onChange(e.target.value)}
            >
              <option value="">Select an option…</option>
              {choices.map((ch) => (
                <option key={ch} value={ch}>
                  {ch}
                </option>
              ))}
            </select>
          )}

          {block.type === "multiple_choice" && (
            <RadioGroup
              value={typeof value === "string" ? value : undefined}
              onValueChange={(next) => onChange(next)}
              className="pcf-choices"
            >
              {choices.map((ch, idx) => (
                <Radio key={ch} value={ch} className="pcf-choice">
                  <span className="pcf-choice-key">
                    {CHOICE_KEYS[idx] ?? idx + 1}
                  </span>
                  <span>{ch}</span>
                </Radio>
              ))}
            </RadioGroup>
          )}

          {block.type === "checkboxes" && (
            <CheckboxGroup
              value={Array.isArray(value) ? value.map(String) : []}
              onValueChange={(next) => onChange(next)}
              className="pcf-choices"
            >
              {choices.map((ch, idx) => (
                <Checkbox key={ch} value={ch} className="pcf-choice">
                  <span className="pcf-choice-key">
                    {CHOICE_KEYS[idx] ?? idx + 1}
                  </span>
                  <span>{ch}</span>
                </Checkbox>
              ))}
            </CheckboxGroup>
          )}

          {block.type === "yes_no" && (
            <RadioGroup
              value={
                value === true ? "yes" : value === false ? "no" : undefined
              }
              onValueChange={(next) => onChange(next === "yes")}
              className="pcf-choices"
            >
              <Radio value="yes" className="pcf-choice">
                <span className="pcf-choice-key">Y</span>
                <span>Yes</span>
              </Radio>
              <Radio value="no" className="pcf-choice">
                <span className="pcf-choice-key">N</span>
                <span>No</span>
              </Radio>
            </RadioGroup>
          )}
        </div>
      )}

      {error && (
        <div role="alert" className="pcf-error">
          {error}
        </div>
      )}

      {block.type !== "end" && (
        <div className="pcf-actions">
          <Button
            type="button"
            disabled={busy}
            onClick={() => onNext()}
            className="pcf-cta"
          >
            {ctaLabel}
          </Button>
          {onBack && (
            <Button type="button" onClick={onBack} className="pcf-back">
              Back
            </Button>
          )}
          <span className="pcf-hint">
            {block.type === "long_text"
              ? "Press Enter ↵ (Shift+Enter for new line)"
              : "Press Enter ↵"}
          </span>
        </div>
      )}
    </div>
  );

  const customStyle = useMemo(
    () => customThemeToCSSVars(customTheme) as CSSProperties | undefined,
    [customTheme],
  );

  const layoutCls = isFullBleed
    ? "pcf-layout pcf-layout--full"
    : isSplit
      ? "pcf-layout pcf-layout--split"
      : "pcf-layout";

  const runnerCls = embed ? "pcf-runner pcf-runner--embed" : "pcf-runner";

  return (
    <div className={runnerCls} data-theme={theme} style={customStyle}>
      {showProgress && (totalQuestions ?? 0) > 0 && (
        <Progress
          value={progress}
          min={0}
          max={100}
          aria-label="Form progress"
          className="pcf-progress-track"
        >
          <ProgressTrack className="h-full w-full">
            <ProgressIndicator className="pcf-progress-fill" />
          </ProgressTrack>
        </Progress>
      )}
      {preview && (
        <div className="pcf-preview-banner" role="status">
          Preview mode — answers are not recorded
        </div>
      )}
      {logoUrl && !isFullBleed && (
        <div className="pcf-logo">
          <img src={logoUrl} alt="" />
        </div>
      )}
      <main className={isFullBleed ? "pcf-main pcf-main--full" : "pcf-main"}>
        <div className={layoutCls}>
          {imageFirst && mediaEl}
          {contentEl}
          {!imageFirst && mediaEl}
        </div>
      </main>
    </div>
  );
}
