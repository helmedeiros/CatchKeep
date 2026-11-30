import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { jsonResponse, renderWithApi } from "../test/render";
import { RestoreBackup } from "./RestoreBackup";

const preview = {
  restored: false,
  appVersion: "v1.0.0",
  createdAt: "2026-11-30T09:00:00Z",
  schemaVersion: 17,
  profiles: [
    {
      id: "01JD2Z8Q4M8V7Y6X5W4T3S2R1P",
      displayName: "Ash",
      pokemon: 2301,
      replaces: true,
      currentPokemon: 2201,
    },
    {
      id: "01JD2Z8Q4M8V7Y6X5W4T3S2R2Q",
      displayName: "Misty",
      pokemon: 12,
      replaces: false,
    },
  ],
};

function host(calls: string[], admin = true): typeof fetch {
  return async (input) => {
    const req = new Request(input);
    if (req.url.endsWith("/host"))
      return jsonResponse(200, { admin, addresses: [] });
    const url = new URL(req.url);
    calls.push(
      `${req.method} ${url.pathname}${url.search} ${req.headers.get("Content-Type")}`,
    );
    if ((await req.text()) === "junk")
      return jsonResponse(422, {
        error: {
          code: "BACKUP_INVALID",
          message: "This isn't a CatchKeep backup, or it is damaged.",
          correlationId: "x",
        },
      });
    return jsonResponse(200, {
      ...preview,
      restored: url.searchParams.get("confirm") === "true",
    });
  };
}

const backup = (body: string) =>
  new File([body], "catchkeep-all-2026-11-30.catchkeep", {
    type: "application/zip",
  });

describe("RestoreBackup", () => {
  it("previews a backup and restores it on confirm", async () => {
    const user = userEvent.setup();
    const calls: string[] = [];
    renderWithApi(<RestoreBackup />, host(calls));

    await user.upload(
      await screen.findByLabelText("Choose a .catchkeep file"),
      backup("zip"),
    );

    expect(
      await screen.findByText(
        "Ash: 2,301 Pokémon, replacing the 2,201 there now",
      ),
    ).toBeInTheDocument();
    expect(
      screen.getByText("Misty: 12 Pokémon, as a new profile"),
    ).toBeInTheDocument();
    expect(screen.getByText(/signs them out/)).toBeInTheDocument();
    await user.click(
      screen.getByRole("button", { name: "Restore 2 profiles" }),
    );
    await expect
      .poll(() => calls)
      .toEqual([
        "POST /api/v1/restore?confirm=false application/zip",
        "POST /api/v1/restore?confirm=true application/zip",
      ]);
    await expect
      .poll(() => screen.queryByRole("region", { name: "Backup preview" }))
      .toBeNull();
  });

  it("says plainly when a file is not a backup", async () => {
    const user = userEvent.setup();
    renderWithApi(<RestoreBackup />, host([]));

    await user.upload(
      await screen.findByLabelText("Choose a .catchkeep file"),
      backup("junk"),
    );

    expect(
      await screen.findByText(/isn't a CatchKeep backup/),
    ).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /^Restore/ })).toBeNull();
  });

  it("stays hidden on other devices", async () => {
    const { container } = renderWithApi(<RestoreBackup />, host([], false));
    await new Promise((r) => setTimeout(r, 50));
    expect(container).toBeEmptyDOMElement();
  });
});
