import { describe, expect, it } from "vitest";

import { ApiError } from "./client";
import { errorMessage, errorRequestId } from "./errors";

describe("errorMessage", () => {
  it("prefers the API's own detail", () => {
    const e = new ApiError(409, {
      type: "about:blank",
      title: "Conflict",
      status: 409,
      detail: "that slug is taken",
    });
    expect(errorMessage(e)).toBe("that slug is taken");
  });

  it("falls back to wording per status", () => {
    expect(errorMessage(new ApiError(0))).toBe(
      "Couldn't reach August. Check your connection and try again.",
    );
    expect(errorMessage(new ApiError(429))).toBe(
      "Too many attempts. Wait a few minutes and try again.",
    );
  });

  it("never shows server internals", () => {
    const e = new ApiError(500, {
      type: "about:blank",
      title: "Internal Server Error",
      status: 500,
      detail: "pq: boom",
    });
    expect(errorMessage(e)).toBe("Something went wrong on our side. Try again in a moment.");
  });

  it("handles anything thrown", () => {
    expect(errorMessage(new Error("x"))).toBe("Something went wrong. Try again.");
    expect(errorRequestId("nope")).toBeUndefined();
  });
});
