import { useCallback, useEffect, useState } from "react";
import { ChevronRight, Eye, Globe, GlobeLock, X } from "lucide-react";
import { api } from "../api";
import {
  Button,
  Dialog,
  DialogBackdrop,
  DialogClose,
  DialogContent,
  DialogTitle,
  Tabs,
  TabsList,
  TabsPanel,
  TabsTab,
  toast,
} from "../components/ui/primitives";
import { ScreenView } from "../forms/ScreenView";
import type { AnswerValue, BlockRecord, FormRecord } from "../forms/types";
import { isQuestionBlock, validateAnswerClient } from "../forms/types";
import { BuildTab } from "./BuildTab";
import { SettingsTab } from "./SettingsTab";
import { ShareTab } from "./ShareTab";
import { ResponsesTab } from "./ResponsesTab";
import type { FormTab } from "../routes";

export function FormWorkspace({
  formId,
  customDomain,
  tab: controlledTab,
  onTabChange,
  onBack,
  onArchived,
  onFormUpdated,
}: {
  formId: string;
  customDomain?: string;
  tab?: FormTab;
  onTabChange?: (next: FormTab) => void;
  onBack: () => void;
  onArchived?: () => void;
  onFormUpdated: () => void;
}) {
  const [loading, setLoading] = useState(true);
  const [form, setForm] = useState<FormRecord | null>(null);
  const [blocks, setBlocks] = useState<BlockRecord[]>([]);
  const [uncontrolledTab, setUncontrolledTab] = useState<FormTab>("build");
  const tab = controlledTab ?? uncontrolledTab;
  const setTab = (next: FormTab) => {
    if (onTabChange) {
      onTabChange(next);
    } else {
      setUncontrolledTab(next);
    }
  };
  const [saveState, setSaveState] = useState<"saved" | "saving" | "error">("saved");
  const [previewOpen, setPreviewOpen] = useState(false);
  const [previewIdx, setPreviewIdx] = useState(0);
  const [previewAnswers, setPreviewAnswers] = useState<Record<string, AnswerValue>>({});
  const [previewError, setPreviewError] = useState<string | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const res = await api.readForm(formId);
      setForm(res.form);
      setBlocks(res.blocks);
    } catch (e) {
      toast({ title: "Could not load form", description: String(e) });
    } finally {
      setLoading(false);
    }
  }, [formId]);

  useEffect(() => {
    void load();
  }, [load]);

  const handleTogglePublish = async () => {
    if (!form) return;
    const op = form.status === "published" ? "form.unpublish" : "form.publish";
    try {
      const res = await api.writeOp<{ form: FormRecord }>(op, { form_id: form.id });
      setForm(res.form);
      onFormUpdated();
      toast({
        title:
          res.form.status === "published" ? "Form published" : "Form unpublished",
        description:
          res.form.status === "published"
            ? `Live at /f/${res.form.slug}`
            : "Public link is now closed.",
      });
    } catch (e) {
      toast({ title: "Could not update status", description: String(e) });
    }
  };

  if (loading || !form) {
    return (
      <div className="p-10 text-center text-sm text-[var(--pc-text-muted)]">
        {loading ? "Loading form…" : "Form not found."}
      </div>
    );
  }

  const questions = blocks.filter((b) => isQuestionBlock(b.type));
  const previewBlock = blocks[previewIdx];

  return (
    <>
      <div className="max-w-6xl mx-auto space-y-5">
      {/* Top workspace header */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-2 min-w-0 text-sm">
          <button
            type="button"
            onClick={onBack}
            className="text-[var(--pc-text-muted)] hover:text-[var(--pc-text)] bg-transparent border-0 p-0 cursor-pointer"
          >
            Forms
          </button>
          <ChevronRight size={15} className="text-[var(--pc-text-muted)] shrink-0" />
          <h1 className="font-semibold text-base truncate">{form.title}</h1>
          <span className={`pc-chip pc-chip--${form.status} ml-1`}>
            {form.status === "published" ? "Published" : "Draft"}
          </span>
        </div>

        <div className="flex items-center gap-2 flex-wrap">
          <span className="text-xs text-[var(--pc-text-muted)]" role="status">
            {saveState === "saving"
              ? "Saving…"
              : saveState === "error"
                ? "Not saved"
                : "All changes saved"}
          </span>
          <Button
            variant="secondary"
            size="sm"
            onClick={() => {
              setPreviewIdx(0);
              setPreviewAnswers({});
              setPreviewError(null);
              setPreviewOpen(true);
            }}
          >
            <Eye size={14} />
            Preview
          </Button>
          <Button
            variant={form.status === "published" ? "secondary" : "primary"}
            size="sm"
            onClick={() => handleTogglePublish()}
          >
            {form.status === "published" ? (
              <>
                <GlobeLock size={14} />
                Unpublish
              </>
            ) : (
              <>
                <Globe size={14} />
                Publish
              </>
            )}
          </Button>
        </div>
      </div>

      {/* 4 Workspace Tabs powered by @ui-sdk/react/tabs */}
      <Tabs
        value={tab}
        onValueChange={(next) => next && setTab(next as typeof tab)}
        className="space-y-5"
      >
        <TabsList className="pc-tabs-list">
          <TabsTab value="build" className="pc-tabs-tab">
            Build
          </TabsTab>
          <TabsTab value="settings" className="pc-tabs-tab">
            Settings
          </TabsTab>
          <TabsTab value="share" className="pc-tabs-tab">
            Share
          </TabsTab>
          <TabsTab value="responses" className="pc-tabs-tab">
            Responses
          </TabsTab>
        </TabsList>

        <TabsPanel value="build">
          <BuildTab
            form={form}
            blocks={blocks}
            onBlocksChange={setBlocks}
            onFormChange={(next) => {
              setForm(next);
              onFormUpdated();
            }}
            onSaveStatus={setSaveState}
          />
        </TabsPanel>

        <TabsPanel value="settings">
          <SettingsTab
            form={form}
            onFormChange={(next) => {
              setForm(next);
              onFormUpdated();
            }}
            onArchived={() => {
              onFormUpdated();
              if (onArchived) {
                onArchived();
              } else {
                onBack();
              }
            }}
            onSaveStatus={setSaveState}
          />
        </TabsPanel>

        <TabsPanel value="share">
          <ShareTab
            form={form}
            customDomain={customDomain}
            onPublish={async () => {
              if (form.status !== "published") {
                await handleTogglePublish();
              }
            }}
          />
        </TabsPanel>

        <TabsPanel value="responses">
          <ResponsesTab form={form} blocks={blocks} />
        </TabsPanel>
      </Tabs>
      </div>

      {/* Interactive full-flow owner preview modal */}
      <Dialog open={previewOpen} onOpenChange={setPreviewOpen}>
        <DialogBackdrop className="pc-dialog-backdrop" />
        <DialogContent className="pc-preview-dialog">
          <div className="flex items-center justify-between px-4 py-2.5 border-b border-[var(--pc-border)] bg-[var(--pc-surface)]">
            <DialogTitle className="text-sm font-semibold">
              Preview — {form.title}
            </DialogTitle>
            <DialogClose className="pc-btn pc-btn--ghost pc-btn--icon" aria-label="Close preview">
              <X size={16} />
            </DialogClose>
          </div>
          <div className="flex-1 overflow-y-auto">
            {previewBlock ? (
              <ScreenView
                block={previewBlock}
                theme={form.theme}
                customTheme={form.settings.customTheme}
                logoUrl={form.logo_url}
                showProgress={form.settings.showProgress}
                progress={
                  questions.length
                    ? Math.round(
                        (questions.filter((q) => {
                          const v = previewAnswers[q.id];
                          return v !== undefined && v !== null && v !== "";
                        }).length /
                          questions.length) *
                          100,
                      )
                    : 0
                }
                questionNumber={
                  isQuestionBlock(previewBlock.type)
                    ? questions.findIndex((q) => q.id === previewBlock.id) + 1
                    : undefined
                }
                totalQuestions={questions.length}
                value={previewAnswers[previewBlock.id]}
                onChange={(v) => {
                  setPreviewError(null);
                  setPreviewAnswers((prev) => ({ ...prev, [previewBlock.id]: v }));
                }}
                onNext={() => {
                  const problem = validateAnswerClient(
                    previewBlock,
                    previewAnswers[previewBlock.id],
                  );
                  if (problem) {
                    setPreviewError(problem);
                    return;
                  }
                  setPreviewError(null);
                  setPreviewIdx((i) => Math.min(blocks.length - 1, i + 1));
                }}
                onBack={
                  previewIdx > 0 && previewBlock.type !== "end"
                    ? () => {
                        setPreviewError(null);
                        setPreviewIdx((i) => Math.max(0, i - 1));
                      }
                    : undefined
                }
                error={previewError}
                isLastQuestion={blocks
                  .slice(previewIdx + 1)
                  .every((b) => !isQuestionBlock(b.type))}
                preview
              />
            ) : null}
          </div>
        </DialogContent>
      </Dialog>
    </>
  );
}
