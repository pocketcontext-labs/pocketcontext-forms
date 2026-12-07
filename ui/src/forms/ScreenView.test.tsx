import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { ScreenView } from "./ScreenView";
import type { BlockRecord } from "./types";

afterEach(cleanup);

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

  it("applies customTheme CSS variables and embed mode class", () => {
    const block: BlockRecord = {
      id: "blk000000000002",
      position: 0,
      type: "short_text",
      title: "Your email",
      description: "",
      required: false,
      image_url: "",
      options: {},
    };
    const { container } = render(
      <ScreenView
        block={block}
        theme="paper"
        customTheme={{
          bg: "transparent",
          accent: "#2563EB",
          font: "plex",
          radius: "lg",
        }}
        embed
        value=""
        onChange={vi.fn()}
        onNext={vi.fn()}
      />,
    );
    const runner = container.querySelector(".pcf-runner") as HTMLElement;
    expect(runner).toBeTruthy();
    expect(runner).toHaveClass("pcf-runner--embed");
    expect(runner.style.getPropertyValue("--f-bg")).toBe("transparent");
    expect(runner.style.getPropertyValue("--f-accent")).toBe("#2563eb");
    expect(runner.style.getPropertyValue("--f-font")).toContain("IBM Plex Sans");
    expect(runner.style.getPropertyValue("--f-radius")).toBe("16px");
  });
});
