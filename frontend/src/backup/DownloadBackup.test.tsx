import { screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { jsonResponse, renderWithApi } from "../test/render";
import { DownloadAllBackup, DownloadMyBackup } from "./DownloadBackup";

const host =
  (admin: boolean): typeof fetch =>
  async () =>
    jsonResponse(200, { admin, addresses: [] });

describe("DownloadBackup", () => {
  it("offers the trainer their own backup", () => {
    renderWithApi(<DownloadMyBackup />, host(false));
    const link = screen.getByRole("link", { name: "Download my backup" });
    expect(link).toHaveAttribute("href", "/api/v1/backup");
    expect(link).toHaveAttribute("download");
    expect(screen.getByText(/keep it somewhere private/)).toBeInTheDocument();
  });

  it("offers every profile only on the computer running CatchKeep", async () => {
    renderWithApi(<DownloadAllBackup />, host(true));
    expect(
      await screen.findByRole("link", {
        name: "Download a backup of every profile",
      }),
    ).toHaveAttribute("href", "/api/v1/backup?scope=all");
  });

  it("hides the every-profile backup on other devices", async () => {
    const { container } = renderWithApi(<DownloadAllBackup />, host(false));
    await new Promise((r) => setTimeout(r, 50));
    expect(container).toBeEmptyDOMElement();
  });
});
