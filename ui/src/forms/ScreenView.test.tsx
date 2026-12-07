import { describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen } from "@testing-library/react";
import { ScreenView } from "./ScreenView";
import type { BlockRecord } from "./types";

describe("ScreenView", () => {
  it("renders a multiple choice screen and responds to keyboard shortcut", () => {
    const onChange = vi.fn();
    const onNext = vi.fn();
    const block: BlockRecord = {
      id: "blk000000000001",
      position: 0,
      type: "multiple_choice",
      title: "Pick a color",
      description: "Choose your favorite",
      required: true,
      image_url: "",
      options: { choices: ["Green", "Blue"] },
    };
    render(
      <ScreenView
        block={block}
        theme="ocean"
        value={undefined}
        onChange={onChange}
        onNext={onNext}
        questionNumber={1}
        totalQuestions={2}
      />,
    );
    expect(screen.getByText("Pick a color")).toBeInTheDocument();
    fireEvent.keyDown(window, { key: "b" });
    expect(onChange).toHaveBeenCalledWith("Blue");
  });
});
