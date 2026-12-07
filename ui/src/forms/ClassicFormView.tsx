import type { CSSProperties, FormEvent } from "react";
import { useMemo } from "react";
import type { AnswerValue, BlockRecord, CustomTheme, ThemeId } from "./types";
import { customThemeToCSSVars, isQuestionBlock } from "./types";

export interface ClassicFormViewProps {
  title: string;
  blocks: BlockRecord[];
  theme: ThemeId;
  customTheme?: CustomTheme;
  embed?: boolean;
  logoUrl?: string;
  answers: Record<string, AnswerValue>;
  onChange: (blockId: string, value: AnswerValue) => void;
  onSubmit: () => void | Promise<void>;
  fieldErrors?: Record<string, string>;
  formError?: string | null;
  submitted?: boolean;
  busy?: boolean;
}

export function ClassicFormView({
  title,
  blocks,
  theme,
  customTheme,
  embed = false,
  logoUrl,
  answers,
  onChange,
  onSubmit,
  fieldErrors = {},
  formError,
  submitted = false,
  busy = false,
}: ClassicFormViewProps) {
  const customStyle = useMemo(
    () => (customTheme ? (customThemeToCSSVars(customTheme) as CSSProperties) : undefined),
    [customTheme],
  );

  const welcomeBlock = blocks.find((b) => b.type === "welcome");
  const endBlock = blocks.find((b) => b.type === "end");
  const questions = blocks.filter((b) => isQuestionBlock(b.type));
  const submitLabel = welcomeBlock?.options.buttonLabel?.trim() || "Submit";
  const runnerCls = embed
    ? "pcf-runner pcf-runner--embed pcf-runner--classic"
    : "pcf-runner pcf-runner--classic";

  const handleSubmit = (e: FormEvent) => {
    e.preventDefault();
    void onSubmit();
  };

  return (
    <div className={runnerCls} data-theme={theme} style={customStyle}>
      {logoUrl && !embed && (
        <header className="pcf-logo">
          <img src={logoUrl} alt="" />
        </header>
      )}

      <main className="pcf-classic-main">
        {submitted ? (
          <div className="pcf-classic-done" role="status" aria-live="polite">
            <div className="pcf-classic-check" aria-hidden="true">
              ✓
            </div>
            <h2 className="pcf-classic-done-title">
              {endBlock?.title || "Thank you!"}
            </h2>
            <p className="pcf-classic-done-desc">
              {endBlock?.description || "Your response has been recorded."}
            </p>
          </div>
        ) : (
          <form className="pcf-classic-form" onSubmit={handleSubmit} noValidate>
            {!embed && (
              <header className="pcf-classic-header">
                <h1 className="pcf-classic-title">
                  {welcomeBlock?.title || title}
                </h1>
                {welcomeBlock?.description && (
                  <p className="pcf-classic-desc">{welcomeBlock.description}</p>
                )}
              </header>
            )}

            <div className="pcf-classic-fields">
              {questions.map((block) => {
                const val = answers[block.id];
                const err = fieldErrors[block.id];
                const fieldId = `pcf-field-${block.id}`;

                return (
                  <div key={block.id} className="pcf-classic-field">
                    <label
                      className="pcf-classic-label"
                      htmlFor={
                        block.type === "multiple_choice" ||
                        block.type === "checkboxes" ||
                        block.type === "yes_no"
                          ? undefined
                          : fieldId
                      }
                    >
                      <span>{block.title || "Untitled question"}</span>
                      {block.required && (
                        <span className="pcf-required" aria-hidden="true">
                          *
                        </span>
                      )}
                    </label>
                    {block.description && (
                      <p className="pcf-classic-hint">{block.description}</p>
                    )}

                    {(block.type === "short_text" ||
                      block.type === "email" ||
                      block.type === "number" ||
                      block.type === "date") && (
                      <input
                        id={fieldId}
                        type={
                          block.type === "email"
                            ? "email"
                            : block.type === "number"
                              ? "number"
                              : block.type === "date"
                                ? "date"
                                : "text"
                        }
                        required={block.required}
                        maxLength={block.options.maxLength || undefined}
                        placeholder={block.options.placeholder || ""}
                        value={val == null ? "" : String(val)}
                        onChange={(e) => onChange(block.id, e.target.value)}
                        className={`pcf-classic-input${err ? " pcf-classic-input--error" : ""}`}
                      />
                    )}

                    {block.type === "long_text" && (
                      <textarea
                        id={fieldId}
                        rows={3}
                        required={block.required}
                        maxLength={block.options.maxLength || undefined}
                        placeholder={block.options.placeholder || ""}
                        value={val == null ? "" : String(val)}
                        onChange={(e) => onChange(block.id, e.target.value)}
                        className={`pcf-classic-textarea${err ? " pcf-classic-input--error" : ""}`}
                      />
                    )}

                    {block.type === "dropdown" && (
                      <select
                        id={fieldId}
                        required={block.required}
                        value={val == null ? "" : String(val)}
                        onChange={(e) => onChange(block.id, e.target.value)}
                        className={`pcf-classic-select${err ? " pcf-classic-input--error" : ""}`}
                      >
                        <option value="">Select an option…</option>
                        {(block.options.choices || []).map((c) => (
                          <option key={c} value={c}>
                            {c}
                          </option>
                        ))}
                      </select>
                    )}

                    {block.type === "multiple_choice" && (
                      <div
                        role="radiogroup"
                        aria-label={block.title}
                        className="pcf-classic-choices"
                      >
                        {(block.options.choices || []).map((choice) => {
                          const selected = val === choice;
                          return (
                            <button
                              key={choice}
                              type="button"
                              role="radio"
                              aria-checked={selected}
                              data-selected={selected ? "true" : undefined}
                              onClick={() => onChange(block.id, choice)}
                              className="pcf-classic-choice"
                            >
                              <span className="pcf-classic-choice-dot" aria-hidden="true" />
                              <span>{choice}</span>
                            </button>
                          );
                        })}
                      </div>
                    )}

                    {block.type === "checkboxes" && (
                      <div
                        role="group"
                        aria-label={block.title}
                        className="pcf-classic-choices"
                      >
                        {(block.options.choices || []).map((choice) => {
                          const cur = Array.isArray(val) ? val.map(String) : [];
                          const selected = cur.includes(choice);
                          return (
                            <button
                              key={choice}
                              type="button"
                              role="checkbox"
                              aria-checked={selected}
                              data-selected={selected ? "true" : undefined}
                              onClick={() => {
                                const next = selected
                                  ? cur.filter((item) => item !== choice)
                                  : [...cur, choice];
                                onChange(block.id, next);
                              }}
                              className="pcf-classic-choice"
                            >
                              <span className="pcf-classic-choice-box" aria-hidden="true">
                                {selected ? "✓" : ""}
                              </span>
                              <span>{choice}</span>
                            </button>
                          );
                        })}
                      </div>
                    )}

                    {block.type === "yes_no" && (
                      <div
                        role="radiogroup"
                        aria-label={block.title}
                        className="pcf-classic-yesno"
                      >
                        {[
                          { label: "Yes", value: true },
                          { label: "No", value: false },
                        ].map((opt) => {
                          const selected = val === opt.value;
                          return (
                            <button
                              key={opt.label}
                              type="button"
                              role="radio"
                              aria-checked={selected}
                              data-selected={selected ? "true" : undefined}
                              onClick={() => onChange(block.id, opt.value)}
                              className="pcf-classic-choice"
                            >
                              <span className="pcf-classic-choice-dot" aria-hidden="true" />
                              <span>{opt.label}</span>
                            </button>
                          );
                        })}
                      </div>
                    )}

                    {err && (
                      <p role="alert" className="pcf-classic-field-error">
                        {err}
                      </p>
                    )}
                  </div>
                );
              })}
            </div>

            {formError && (
              <p role="alert" className="pcf-error">
                {formError}
              </p>
            )}

            <div className="pcf-classic-actions">
              <button
                type="submit"
                disabled={busy}
                className="pcf-cta pcf-classic-submit"
              >
                <span>{busy ? "Submitting…" : submitLabel}</span>
                {!busy && (
                  <span className="pcf-classic-submit-arrow" aria-hidden="true">
                    →
                  </span>
                )}
              </button>
            </div>
          </form>
        )}
      </main>
    </div>
  );
}
