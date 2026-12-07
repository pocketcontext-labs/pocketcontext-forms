import { useEffect, useRef, useState } from "react";
import {
  ArrowDown,
  ArrowUp,
  ChevronDown,
  ImagePlus,
  Monitor,
  Plus,
  Smartphone,
  Tablet,
  Trash2,
  X,
} from "lucide-react";
import { api } from "../api";
import {
  Accordion,
  AccordionHeader,
  AccordionItem,
  AccordionPanel,
  AccordionTrigger,
  Button,
  SegmentedControl,
  SegmentedControlItem,
  Switch,
  toast,
} from "../components/ui/primitives";
import { ScreenView } from "../forms/ScreenView";
import type {
  AnswerValue,
  BlockOptions,
  BlockRecord,
  BlockType,
  FormRecord,
  ImageSide,
} from "../forms/types";
import {
  BLOCK_TYPE_LABELS,
  QUESTION_BLOCK_TYPES,
  isQuestionBlock,
} from "../forms/types";

type ViewportMode = "mobile" | "tablet" | "monitor";

export function BuildTab({
  form,
  blocks,
  onBlocksChange,
  onFormChange,
  onSaveStatus,
}: {
  form: FormRecord;
  blocks: BlockRecord[];
  onBlocksChange: (next: BlockRecord[]) => void;
  onFormChange: (next: FormRecord) => void;
  onSaveStatus: (state: "saved" | "saving" | "error") => void;
}) {
  const [selectedId, setSelectedId] = useState<string>(blocks[0]?.id ?? "");
  const [viewport, setViewport] = useState<ViewportMode>("tablet");
  const [addType, setAddType] = useState<BlockType>("short_text");
  const [previewAnswer, setPreviewAnswer] = useState<AnswerValue>(undefined);

  // Keep selectedId valid if blocks change
  useEffect(() => {
    if (!blocks.some((b) => b.id === selectedId) && blocks.length > 0) {
      setSelectedId(blocks[0].id);
    }
  }, [blocks, selectedId]);

  // Debounced per-block patch accumulator (600ms)
  const timersRef = useRef<Map<string, ReturnType<typeof setTimeout>>>(new Map());
  const pendingRef = useRef<Map<string, Record<string, unknown>>>(new Map());

  const flushBlock = async (blockId: string) => {
    const timer = timersRef.current.get(blockId);
    if (timer) {
      clearTimeout(timer);
      timersRef.current.delete(blockId);
    }
    const patch = pendingRef.current.get(blockId);
    if (!patch) return;
    pendingRef.current.delete(blockId);
    onSaveStatus("saving");
    try {
      const res = await api.writeOp<{ block: BlockRecord; form: FormRecord }>(
        "block.update",
        { block_id: blockId, ...patch },
      );
      onFormChange(res.form);
      onSaveStatus("saved");
    } catch (e) {
      onSaveStatus("error");
      toast({ title: "Could not save block", description: String(e) });
    }
  };

  useEffect(() => {
    return () => {
      for (const id of Array.from(pendingRef.current.keys())) {
        void flushBlock(id);
      }
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const schedulePatch = (
    blockId: string,
    localUpdate: Partial<BlockRecord>,
    serverPatch: Record<string, unknown>,
  ) => {
    onBlocksChange(
      blocks.map((b) => (b.id === blockId ? { ...b, ...localUpdate } : b)),
    );
    const prev = pendingRef.current.get(blockId) || {};
    const merged: Record<string, unknown> = { ...prev, ...serverPatch };
    if (prev.options && serverPatch.options) {
      merged.options = {
        ...(prev.options as Record<string, unknown>),
        ...(serverPatch.options as Record<string, unknown>),
      };
    }
    pendingRef.current.set(blockId, merged);
    const existing = timersRef.current.get(blockId);
    if (existing) clearTimeout(existing);
    onSaveStatus("saving");
    timersRef.current.set(
      blockId,
      setTimeout(() => void flushBlock(blockId), 600),
    );
  };

  const hasWelcome = blocks.some((b) => b.type === "welcome");
  const hasEnd = blocks.some((b) => b.type === "end");

  const handleAddBlock = async (type: BlockType) => {
    onSaveStatus("saving");
    try {
      const title =
        type === "welcome"
          ? "Welcome"
          : type === "end"
            ? "Thank you!"
            : BLOCK_TYPE_LABELS[type];
      const res = await api.writeOp<{
        block: BlockRecord;
        blocks: BlockRecord[];
        form: FormRecord;
      }>("block.create", { form_id: form.id, type, title });
      onBlocksChange(res.blocks);
      onFormChange(res.form);
      setSelectedId(res.block.id);
      onSaveStatus("saved");
    } catch (e) {
      onSaveStatus("error");
      toast({ title: "Could not add screen", description: String(e) });
    }
  };

  const handleMove = async (index: number, delta: -1 | 1) => {
    const target = index + delta;
    if (target < 0 || target >= blocks.length) return;
    const next = [...blocks];
    const [moved] = next.splice(index, 1);
    next.splice(target, 0, moved);
    const reindexed = next.map((b, i) => ({ ...b, position: i }));
    onBlocksChange(reindexed);
    onSaveStatus("saving");
    try {
      const res = await api.writeOp<{ blocks: BlockRecord[]; form: FormRecord }>(
        "block.reorder",
        { form_id: form.id, block_ids: reindexed.map((b) => b.id) },
      );
      onBlocksChange(res.blocks);
      onFormChange(res.form);
      onSaveStatus("saved");
    } catch (e) {
      onSaveStatus("error");
      toast({ title: "Could not reorder screens", description: String(e) });
    }
  };

  const handleArchiveBlock = async (blockId: string) => {
    onSaveStatus("saving");
    try {
      const res = await api.writeOp<{ blocks: BlockRecord[]; form: FormRecord }>(
        "block.archive",
        { block_id: blockId },
      );
      onBlocksChange(res.blocks);
      onFormChange(res.form);
      onSaveStatus("saved");
    } catch (e) {
      onSaveStatus("error");
      toast({ title: "Could not remove screen", description: String(e) });
    }
  };

  const handleUploadBlockImage = async (block: BlockRecord, file: File) => {
    onSaveStatus("saving");
    try {
      const asset = await api.uploadAsset(form.id, "block_image", file);
      const nextSide: ImageSide =
        block.options.imageSide && block.options.imageSide !== "none"
          ? block.options.imageSide
          : "right";
      const nextOpts: BlockOptions = { ...block.options, imageSide: nextSide };
      const res = await api.writeOp<{ block: BlockRecord; form: FormRecord }>(
        "block.update",
        {
          block_id: block.id,
          image_asset_id: asset.id,
          options: { imageSide: nextSide },
        },
      );
      onBlocksChange(
        blocks.map((b) =>
          b.id === block.id
            ? { ...res.block, options: nextOpts }
            : b,
        ),
      );
      onFormChange(res.form);
      onSaveStatus("saved");
    } catch (e) {
      onSaveStatus("error");
      toast({ title: "Image upload failed", description: String(e) });
    }
  };

  const handleClearBlockImage = async (block: BlockRecord) => {
    schedulePatch(
      block.id,
      {
        image_asset_id: "",
        image_url: "",
        options: { ...block.options, imageSide: "none" },
      },
      { image_asset_id: "", options: { imageSide: "none" } },
    );
  };

  const selectedBlock = blocks.find((b) => b.id === selectedId) || blocks[0];
  const questions = blocks.filter((b) => isQuestionBlock(b.type));
  const selectedQuestionNum =
    selectedBlock && isQuestionBlock(selectedBlock.type)
      ? questions.findIndex((q) => q.id === selectedBlock.id) + 1
      : undefined;

  const blockBadge = (b: BlockRecord): string => {
    if (b.type === "welcome") return "W";
    if (b.type === "end") return "E";
    const idx = questions.findIndex((q) => q.id === b.id);
    return String(idx + 1);
  };

  return (
    <div
      className={
        viewport === "monitor"
          ? "grid grid-cols-1 lg:grid-cols-[64px_1fr] gap-5 items-start"
          : "grid grid-cols-1 lg:grid-cols-[420px_1fr] gap-6 items-start"
      }
    >
      {/* Left pane: folded numbered rail in Monitor mode, accordion list otherwise */}
      {viewport === "monitor" ? (
        <div className="flex lg:flex-col gap-1.5 overflow-x-auto pb-2">
          {blocks.map((b) => (
            <button
              key={b.id}
              type="button"
              title={b.title || BLOCK_TYPE_LABELS[b.type]}
              onClick={() => {
                setSelectedId(b.id);
                setViewport("tablet");
              }}
              className={`h-11 w-11 rounded-lg border text-xs font-semibold shrink-0 cursor-pointer transition-colors ${
                b.id === selectedId
                  ? "bg-[var(--pc-accent)] text-[var(--pc-accent-text)] border-[var(--pc-accent)]"
                  : "bg-[var(--pc-surface)] text-[var(--pc-text)] border-[var(--pc-border)] hover:border-[var(--pc-accent)]"
              }`}
            >
              {blockBadge(b)}
            </button>
          ))}
        </div>
      ) : (
        <div className="space-y-3">
          {/* Add screen toolbar */}
          <div className="pc-card p-3 flex items-center gap-2">
            <select
              aria-label="Choose screen type"
              value={addType}
              onChange={(e) => setAddType(e.target.value as BlockType)}
              className="pc-select flex-1"
            >
              {!hasWelcome && <option value="welcome">Welcome screen</option>}
              {QUESTION_BLOCK_TYPES.map((t) => (
                <option key={t} value={t}>
                  {BLOCK_TYPE_LABELS[t]}
                </option>
              ))}
              {!hasEnd && <option value="end">Thank you screen</option>}
            </select>
            <Button variant="primary" size="sm" onClick={() => void handleAddBlock(addType)}>
              <Plus size={15} />
              Add
            </Button>
          </div>

          <Accordion
            value={selectedId ? [selectedId] : []}
            onValueChange={(vals) => {
              const next = vals[vals.length - 1];
              if (next) {
                setSelectedId(next);
                setPreviewAnswer(undefined);
              }
            }}
            className="pc-acc space-y-2.5"
          >
            {blocks.map((block, index) => (
              <AccordionItem key={block.id} value={block.id} className="pc-acc-item">
                <AccordionHeader className="flex items-center pr-2">
                  <AccordionTrigger className="pc-acc-trigger flex-1 min-w-0">
                    <span className="inline-flex items-center justify-center w-6 h-6 rounded-md text-xs font-semibold bg-[var(--pc-surface-subtle)] text-[var(--pc-text-muted)] shrink-0">
                      {blockBadge(block)}
                    </span>
                    <span className="truncate flex-1">
                      {block.title || BLOCK_TYPE_LABELS[block.type]}
                    </span>
                    <ChevronDown
                      size={15}
                      className="pc-acc-chevron text-[var(--pc-text-muted)] shrink-0"
                    />
                  </AccordionTrigger>
                  <div className="flex items-center gap-0.5 shrink-0">
                    <Button
                      variant="ghost"
                      size="icon"
                      disabled={index === 0}
                      aria-label="Move screen up"
                      onClick={() => void handleMove(index, -1)}
                    >
                      <ArrowUp size={14} />
                    </Button>
                    <Button
                      variant="ghost"
                      size="icon"
                      disabled={index === blocks.length - 1}
                      aria-label="Move screen down"
                      onClick={() => void handleMove(index, 1)}
                    >
                      <ArrowDown size={14} />
                    </Button>
                  </div>
                </AccordionHeader>

                <AccordionPanel className="pc-acc-panel space-y-3.5">
                  <div className="flex items-center justify-between text-xs text-[var(--pc-text-muted)]">
                    <span className="font-medium">{BLOCK_TYPE_LABELS[block.type]}</span>
                    <Button
                      variant="ghost"
                      size="sm"
                      className="text-[var(--pc-danger)]"
                      onClick={() => void handleArchiveBlock(block.id)}
                    >
                      <Trash2 size={13} />
                      Remove
                    </Button>
                  </div>

                  <label className="block space-y-1 text-xs font-medium">
                    <span>Title</span>
                    <input
                      type="text"
                      maxLength={300}
                      value={block.title}
                      onChange={(e) =>
                        schedulePatch(
                          block.id,
                          { title: e.target.value },
                          { title: e.target.value },
                        )
                      }
                      className="pc-input"
                    />
                  </label>

                  <label className="block space-y-1 text-xs font-medium">
                    <span>Supporting text</span>
                    <textarea
                      rows={2}
                      maxLength={1000}
                      value={block.description}
                      onChange={(e) =>
                        schedulePatch(
                          block.id,
                          { description: e.target.value },
                          { description: e.target.value },
                        )
                      }
                      className="pc-textarea"
                    />
                  </label>

                  {block.type === "welcome" && (
                    <label className="block space-y-1 text-xs font-medium">
                      <span>Button label</span>
                      <input
                        type="text"
                        maxLength={60}
                        value={block.options.buttonLabel || ""}
                        placeholder="Start"
                        onChange={(e) =>
                          schedulePatch(
                            block.id,
                            { options: { ...block.options, buttonLabel: e.target.value } },
                            { options: { buttonLabel: e.target.value } },
                          )
                        }
                        className="pc-input"
                      />
                    </label>
                  )}

                  {(block.type === "short_text" ||
                    block.type === "long_text" ||
                    block.type === "email" ||
                    block.type === "number") && (
                    <div className="grid grid-cols-1 sm:grid-cols-2 gap-2.5">
                      <label className="block space-y-1 text-xs font-medium">
                        <span>Placeholder</span>
                        <input
                          type="text"
                          value={block.options.placeholder || ""}
                          onChange={(e) =>
                            schedulePatch(
                              block.id,
                              { options: { ...block.options, placeholder: e.target.value } },
                              { options: { placeholder: e.target.value } },
                            )
                          }
                          className="pc-input"
                        />
                      </label>
                      {(block.type === "short_text" || block.type === "long_text") && (
                        <label className="block space-y-1 text-xs font-medium">
                          <span>Max characters</span>
                          <input
                            type="number"
                            min={1}
                            max={5000}
                            value={
                              block.options.maxLength ||
                              (block.type === "short_text" ? 120 : 2000)
                            }
                            onChange={(e) => {
                              const n = Math.max(1, Math.min(5000, Number(e.target.value) || 120));
                              schedulePatch(
                                block.id,
                                { options: { ...block.options, maxLength: n } },
                                { options: { maxLength: n } },
                              );
                            }}
                            className="pc-input"
                          />
                        </label>
                      )}
                    </div>
                  )}

                  {(block.type === "multiple_choice" ||
                    block.type === "checkboxes" ||
                    block.type === "dropdown") && (
                    <label className="block space-y-1 text-xs font-medium">
                      <span>Choices (one per line, up to 50)</span>
                      <textarea
                        rows={4}
                        value={(block.options.choices || []).join("\n")}
                        onChange={(e) => {
                          const choices = e.target.value
                            .split("\n")
                            .map((s) => s.trim())
                            .filter(Boolean)
                            .slice(0, 50);
                          schedulePatch(
                            block.id,
                            { options: { ...block.options, choices } },
                            { options: { choices } },
                          );
                        }}
                        className="pc-textarea font-mono text-xs"
                      />
                    </label>
                  )}

                  {isQuestionBlock(block.type) && (
                    <div className="flex items-center justify-between pt-1">
                      <span className="text-xs font-medium">Required</span>
                      <Switch
                        checked={block.required}
                        aria-label="Required question"
                        onCheckedChange={(checked) =>
                          schedulePatch(
                            block.id,
                            { required: checked },
                            { required: checked },
                          )
                        }
                      />
                    </div>
                  )}

                  {/* Screen image upload + placement */}
                  <div className="pt-2 border-t border-[var(--pc-border)] space-y-2.5">
                    <div className="flex items-center justify-between">
                      <span className="text-xs font-medium">Screen image</span>
                      {block.image_url ? (
                        <Button
                          variant="ghost"
                          size="sm"
                          onClick={() => void handleClearBlockImage(block)}
                        >
                          <X size={13} />
                          Remove image
                        </Button>
                      ) : (
                        <label className="pc-btn pc-btn--secondary pc-btn--sm cursor-pointer">
                          <ImagePlus size={14} />
                          Upload
                          <input
                            type="file"
                            accept="image/png,image/jpeg,image/webp,image/gif"
                            className="sr-only"
                            onChange={(e) => {
                              const file = e.target.files?.[0];
                              if (file) void handleUploadBlockImage(block, file);
                              e.target.value = "";
                            }}
                          />
                        </label>
                      )}
                    </div>
                    {block.image_url && (
                      <div className="space-y-1.5">
                        <span className="text-xs text-[var(--pc-text-muted)] block">
                          Image placement
                        </span>
                        <SegmentedControl
                          value={block.options.imageSide || "right"}
                          onValueChange={(side) => {
                            if (!side) return;
                            schedulePatch(
                              block.id,
                              {
                                options: {
                                  ...block.options,
                                  imageSide: side as ImageSide,
                                },
                              },
                              { options: { imageSide: side } },
                            );
                          }}
                          className="pc-seg flex-wrap"
                        >
                          {(
                            [
                              ["none", "Hide"],
                              ["left", "Left"],
                              ["right", "Right"],
                              ["full-left", "Full L"],
                              ["full-right", "Full R"],
                            ] as const
                          ).map(([val, label]) => (
                            <SegmentedControlItem
                              key={val}
                              value={val}
                              className="pc-seg-item"
                            >
                              {label}
                            </SegmentedControlItem>
                          ))}
                        </SegmentedControl>
                      </div>
                    )}
                  </div>
                </AccordionPanel>
              </AccordionItem>
            ))}
          </Accordion>
        </div>
      )}

      {/* Right pane: sticky live preview using the exact same ScreenView as public.html */}
      <div className="hidden lg:block sticky top-6 space-y-3">
        <div className="flex items-center justify-between">
          <span className="text-xs font-medium uppercase tracking-wider text-[var(--pc-text-muted)]">
            Live preview
          </span>
          <SegmentedControl
            value={viewport}
            onValueChange={(v) => v && setViewport(v as ViewportMode)}
            className="pc-seg"
          >
            <SegmentedControlItem value="mobile" className="pc-seg-item">
              <Smartphone size={14} />
              Mobile
            </SegmentedControlItem>
            <SegmentedControlItem value="tablet" className="pc-seg-item">
              <Tablet size={14} />
              Tablet
            </SegmentedControlItem>
            <SegmentedControlItem value="monitor" className="pc-seg-item">
              <Monitor size={14} />
              Monitor
            </SegmentedControlItem>
          </SegmentedControl>
        </div>

        <div
          className={`pc-card overflow-hidden shadow-sm ${
            viewport === "mobile"
              ? "pcf-frame-mobile"
              : viewport === "tablet"
                ? "pcf-frame-tablet"
                : "pcf-frame-monitor"
          }`}
        >
          {selectedBlock ? (
            <ScreenView
              block={selectedBlock}
              theme={form.theme}
              customTheme={form.settings.customTheme}
              logoUrl={form.logo_url}
              showProgress={form.settings.showProgress}
              progress={
                questions.length && selectedQuestionNum
                  ? Math.round(((selectedQuestionNum - 1) / questions.length) * 100)
                  : 0
              }
              questionNumber={selectedQuestionNum}
              totalQuestions={questions.length}
              value={previewAnswer}
              onChange={setPreviewAnswer}
              onNext={() => {
                const idx = blocks.findIndex((b) => b.id === selectedBlock.id);
                if (idx >= 0 && idx + 1 < blocks.length) {
                  setSelectedId(blocks[idx + 1].id);
                  setPreviewAnswer(undefined);
                }
              }}
              onBack={
                blocks.findIndex((b) => b.id === selectedBlock.id) > 0 &&
                selectedBlock.type !== "end"
                  ? () => {
                      const idx = blocks.findIndex((b) => b.id === selectedBlock.id);
                      if (idx > 0) setSelectedId(blocks[idx - 1].id);
                    }
                  : undefined
              }
              preview
            />
          ) : (
            <div className="p-12 text-center text-sm text-[var(--pc-text-muted)]">
              Add a screen to preview your form.
            </div>
          )}
        </div>
      </div>
    </div>
  );
}
