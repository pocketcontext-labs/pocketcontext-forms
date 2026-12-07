/**
 * Dedicated isolated entry point for public forms (/f/{slug}).
 * Compiles ZERO admin routes, ZERO PocketBase auth SDK, and ZERO createAgent bridge.
 */
import "./public-themes.css";
import { StrictMode, useEffect, useMemo, useRef, useState } from "react";
import { createRoot } from "react-dom/client";
import { ScreenView } from "./forms/ScreenView";
import { ClassicFormView } from "./forms/ClassicFormView";
import type { AnswerValue, BlockRecord, CustomTheme, FormLayout, ThemeId } from "./forms/types";
import { isQuestionBlock, validateAnswerClient } from "./forms/types";

interface PublicFormPayload {
  form: {
    id: string;
    title: string;
    slug: string;
    theme: ThemeId;
    logo_url: string;
    settings: { showProgress: boolean; layout?: FormLayout; customTheme?: CustomTheme };
  };
  blocks: BlockRecord[];
}

function slugFromPath(): string {
  const m = window.location.pathname.match(/^\/f\/([a-z0-9]+(?:-[a-z0-9]+)*)$/);
  return m ? m[1] : "";
}

function isEmbedMode(): boolean {
  return new URLSearchParams(window.location.search).get("embed") === "1";
}

function layoutOverrideFromSearch(): FormLayout | null {
  const v = new URLSearchParams(window.location.search).get("layout");
  if (v === "classic" || v === "conversational") return v;
  return null;
}

function PublicFormApp() {
  const slug = useMemo(() => slugFromPath(), []);
  const embed = useMemo(() => isEmbedMode(), []);
  const layoutOverride = useMemo(() => layoutOverrideFromSearch(), []);
  const [data, setData] = useState<PublicFormPayload | null | undefined>(undefined);
  const [index, setIndex] = useState(0);
  const [answers, setAnswers] = useState<Record<string, AnswerValue>>({});
  const [error, setError] = useState<string | null>(null);
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});
  const [submitted, setSubmitted] = useState(false);
  const [busy, setBusy] = useState(false);
  const [response, setResponse] = useState<{ id: string; token: string } | null>(null);
  const honeypotRef = useRef<HTMLInputElement | null>(null);
  const lastPostedHeightRef = useRef(-1);

  // Optional auto-resize notification for embedded iframes (?embed=1).
  // Emits layout height only (integer px); never sends answers or PII.
  useEffect(() => {
    if (!embed || !slug || window.parent === window) return;
    const rootEl = document.getElementById("public-root");
    if (!rootEl) return;

    let rafId = 0;
    const publishHeight = () => {
      rafId = 0;
      const target = rootEl.querySelector<HTMLElement>(".pcf-runner") || rootEl;
      const height = Math.ceil(target.getBoundingClientRect().height);
      if (height > 0 && height !== lastPostedHeightRef.current) {
        lastPostedHeightRef.current = height;
        window.parent.postMessage(
          { type: "pocketcontext-forms:resize", slug, height },
          "*",
        );
      }
    };
    const schedule = () => {
      if (rafId) cancelAnimationFrame(rafId);
      rafId = requestAnimationFrame(publishHeight);
    };

    schedule();
    const ro = typeof ResizeObserver !== "undefined" ? new ResizeObserver(schedule) : null;
    if (ro) {
      ro.observe(rootEl);
    }
    window.addEventListener("resize", schedule);
    return () => {
      if (rafId) cancelAnimationFrame(rafId);
      ro?.disconnect();
      window.removeEventListener("resize", schedule);
    };
  }, [embed, slug, data, index, submitted, fieldErrors, error]);

  useEffect(() => {
    if (!slug) {
      setData(null);
      return;
    }
    let cancelled = false;
    fetch(`/api/forms/public/${encodeURIComponent(slug)}`, {
      headers: { Accept: "application/json" },
    })
      .then(async (res) => {
        if (!res.ok) return null;
        return (await res.json()) as PublicFormPayload;
      })
      .then((payload) => {
        if (!cancelled) {
          setData(payload);
          if (payload?.form.title) {
            document.title = payload.form.title;
          }
        }
      })
      .catch(() => {
        if (!cancelled) setData(null);
      });
    return () => {
      cancelled = true;
    };
  }, [slug]);

  const runnerCls = embed ? "pcf-runner pcf-runner--embed" : "pcf-runner";

  if (data === undefined) {
    return (
      <div className={runnerCls}>
        <main className="pcf-main">
          <div className="pcf-layout">
            <p className="pcf-desc">Loading form…</p>
          </div>
        </main>
      </div>
    );
  }

  if (data === null) {
    return (
      <div className={runnerCls}>
        <main className="pcf-main">
          <div className="pcf-layout">
            <h1 className="pcf-title">This form isn’t open</h1>
            <p className="pcf-desc">
              It may have been closed, unpublished, or the link may be incorrect.
            </p>
          </div>
        </main>
      </div>
    );
  }

  const { form, blocks } = data;
  const activeLayout: FormLayout =
    layoutOverride || form.settings.layout || "conversational";
  const block = blocks[index];
  const questions = blocks.filter((b) => isQuestionBlock(b.type));
  const answeredCount = questions.filter((q) => {
    const v = answers[q.id];
    return v !== undefined && v !== null && v !== "" && !(Array.isArray(v) && v.length === 0);
  }).length;
  const progress = questions.length
    ? Math.round((answeredCount / questions.length) * 100)
    : 0;
  const questionNumber =
    block && isQuestionBlock(block.type)
      ? questions.findIndex((q) => q.id === block.id) + 1
      : undefined;
  const isLastQuestion =
    block !== undefined &&
    blocks.slice(index + 1).every((b) => !isQuestionBlock(b.type));

  async function ensureStarted(): Promise<{ id: string; token: string }> {
    if (response) return response;
    const hp = honeypotRef.current?.value || "";
    const res = await fetch(`/api/forms/public/${encodeURIComponent(form.slug)}/start`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ _hp: hp }),
    });
    if (!res.ok) {
      const msg = await res.json().catch(() => ({}));
      throw new Error(msg.message || "Could not start response.");
    }
    const created = (await res.json()) as { response_id: string; token: string };
    const next = { id: created.response_id, token: created.token };
    setResponse(next);
    return next;
  }

  async function handleNext() {
    if (!block || busy) return;
    const val = answers[block.id];
    const problem = validateAnswerClient(block, val);
    if (problem) {
      setError(problem);
      return;
    }
    setError(null);
    setBusy(true);
    try {
      const nextIndex = index + 1;
      const completes = blocks.slice(nextIndex).every((b) => !isQuestionBlock(b.type));
      const r = await ensureStarted();
      const hp = honeypotRef.current?.value || "";
      if (isQuestionBlock(block.type) || completes) {
        const res = await fetch(
          `/api/forms/public/${encodeURIComponent(form.slug)}/answer`,
          {
            method: "POST",
            headers: {
              "Content-Type": "application/json",
              "X-Forms-Response-Token": r.token,
            },
            body: JSON.stringify({
              response_id: r.id,
              block_id: isQuestionBlock(block.type) ? block.id : "",
              value: isQuestionBlock(block.type) ? (val ?? null) : null,
              complete: completes,
              _hp: hp,
            }),
          },
        );
        if (!res.ok) {
          const msg = await res.json().catch(() => ({}));
          throw new Error(msg.message || "Could not save your answer.");
        }
      }
      setIndex(nextIndex);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Could not save your answer.");
    } finally {
      setBusy(false);
    }
  }

  async function handleClassicSubmit() {
    if (busy) return;
    const nextFieldErrors: Record<string, string> = {};
    for (const q of questions) {
      const problem = validateAnswerClient(q, answers[q.id]);
      if (problem) {
        nextFieldErrors[q.id] = problem;
      }
    }
    if (Object.keys(nextFieldErrors).length > 0) {
      setFieldErrors(nextFieldErrors);
      setError("Please check the highlighted fields before submitting.");
      return;
    }
    setFieldErrors({});
    setError(null);
    setBusy(true);
    try {
      const r = await ensureStarted();
      const hp = honeypotRef.current?.value || "";
      const payloadAnswers: Record<string, AnswerValue> = {};
      for (const q of questions) {
        payloadAnswers[q.id] = answers[q.id] ?? null;
      }
      const res = await fetch(
        `/api/forms/public/${encodeURIComponent(form.slug)}/answer`,
        {
          method: "POST",
          headers: {
            "Content-Type": "application/json",
            "X-Forms-Response-Token": r.token,
          },
          body: JSON.stringify({
            response_id: r.id,
            answers: payloadAnswers,
            complete: true,
            _hp: hp,
          }),
        },
      );
      if (!res.ok) {
        const msg = await res.json().catch(() => ({}));
        throw new Error(msg.message || "Could not submit your response.");
      }
      setSubmitted(true);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Could not submit your response.");
    } finally {
      setBusy(false);
    }
  }

  if (activeLayout === "classic") {
    return (
      <>
        <input
          ref={honeypotRef}
          type="text"
          name="website_url"
          tabIndex={-1}
          autoComplete="off"
          aria-hidden="true"
          className="pcf-honeypot"
        />
        <ClassicFormView
          title={form.title}
          blocks={blocks}
          theme={form.theme}
          embed={embed}
          logoUrl={form.logo_url}
          answers={answers}
          onChange={(blockId, val) => {
            setError(null);
            setFieldErrors((prev) => {
              if (!prev[blockId]) return prev;
              const copy = { ...prev };
              delete copy[blockId];
              return copy;
            });
            setAnswers((prev) => ({ ...prev, [blockId]: val }));
          }}
          onSubmit={handleClassicSubmit}
          fieldErrors={fieldErrors}
          formError={error}
          submitted={submitted}
          busy={busy}
        />
      </>
    );
  }

  if (!block) {
    return (
      <div className="pcf-runner" data-theme={form.theme}>
        <main className="pcf-main">
          <div className="pcf-layout">
            <h1 className="pcf-title">Thank you!</h1>
            <p className="pcf-desc">Your response has been recorded.</p>
          </div>
        </main>
      </div>
    );
  }

  return (
    <>
      <input
        ref={honeypotRef}
        type="text"
        name="website_url"
        tabIndex={-1}
        autoComplete="off"
        aria-hidden="true"
        className="pcf-honeypot"
      />
      <ScreenView
        block={block}
        theme={form.theme}
        embed={embed}
        logoUrl={form.logo_url}
        showProgress={form.settings.showProgress !== false}
        progress={progress}
        questionNumber={questionNumber}
        totalQuestions={questions.length}
        value={answers[block.id]}
        onChange={(v) => {
          setError(null);
          setAnswers((prev) => ({ ...prev, [block.id]: v }));
        }}
        onNext={handleNext}
        onBack={
          index > 0 && block.type !== "end"
            ? () => {
                setError(null);
                setIndex((i) => Math.max(0, i - 1));
              }
            : undefined
        }
        error={error}
        isLastQuestion={isLastQuestion}
        busy={busy}
      />
    </>
  );
}

const el = document.getElementById("public-root");
if (el) {
  createRoot(el).render(
    <StrictMode>
      <PublicFormApp />
    </StrictMode>,
  );
}
