import { describe, expect, it } from "vitest";
import { render, screen } from "@testing-library/react";
import Brand from "./Brand";

describe("Brand", () => {
  it("renders PocketContext Forms wordmark", () => {
    render(<Brand />);
    expect(screen.getByText("PocketContext")).toBeInTheDocument();
    expect(screen.getByText("Forms")).toBeInTheDocument();
  });
});
