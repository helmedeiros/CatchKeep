import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { toast } from "sonner";
import type { components } from "../api/schema.gen";
import { ApiError, unwrap } from "../api/errors";
import { useApi } from "../api/useApi";
import { useHost } from "../session/useSession";
import { alert, primaryButton, secondaryButton } from "../ui/styles";

type Preview = components["schemas"]["RestorePreview"];

const count = (n: number) => n.toLocaleString();

function described(p: Preview["profiles"][number]): string {
  const brings = `${p.displayName}: ${count(p.pokemon)} Pokémon`;
  return p.replaces
    ? `${brings}, replacing the ${count(p.currentPokemon ?? 0)} there now`
    : `${brings}, as a new profile`;
}

function useRestore() {
  const api = useApi();
  return useMutation({
    mutationFn: async ({ file, confirm }: { file: File; confirm: boolean }) =>
      unwrap(
        await api.POST("/restore", {
          params: { query: { confirm } },
          body: file as unknown as string,
          bodySerializer: (b: unknown) => b as BodyInit,
          headers: { "Content-Type": "application/zip" },
        }),
      ),
  });
}

/**
 * On the computer running CatchKeep: pick a .catchkeep backup, see what
 * restoring it would replace, then restore it (spec §13).
 */
export function RestoreBackup() {
  const host = useHost();
  const queryClient = useQueryClient();
  const restore = useRestore();
  const [file, setFile] = useState<File>();
  const [preview, setPreview] = useState<Preview>();
  const [picker, setPicker] = useState(0);

  if (!host.data?.admin) return null;

  const reset = () => {
    setPicker(picker + 1);
    setFile(undefined);
    setPreview(undefined);
    restore.reset();
  };
  const choose = (chosen: File | undefined) => {
    setPreview(undefined);
    restore.reset();
    if (!chosen) return;
    setFile(chosen);
    restore.mutate(
      { file: chosen, confirm: false },
      { onSuccess: (p) => setPreview(p) },
    );
  };
  const confirm = () => {
    if (!file) return;
    restore.mutate(
      { file, confirm: true },
      {
        onSuccess: () => {
          toast.success("Backup restored.");
          reset();
          void queryClient.invalidateQueries();
        },
      },
    );
  };

  const failure =
    restore.error instanceof ApiError
      ? restore.error.message
      : restore.error && "Couldn't read that backup.";
  const profiles = preview?.profiles.length ?? 0;

  return (
    <section
      aria-label="Restore from a backup"
      className="mt-3 flex flex-col gap-2 border-t border-line pt-3 text-sm"
    >
      <h2 className="font-semibold">Restore from a backup</h2>
      <label className="text-muted">
        Choose a .catchkeep file
        <input
          key={picker}
          type="file"
          accept=".catchkeep,application/zip"
          className="mt-1 block w-full text-sm text-ink"
          onChange={(e) => choose(e.target.files?.[0])}
        />
      </label>
      {failure && <p className={alert}>{failure}</p>}
      {preview && (
        <div
          role="region"
          aria-label="Backup preview"
          className="flex flex-col gap-2"
        >
          <p>
            Made{" "}
            {new Date(preview.createdAt).toLocaleString(undefined, {
              dateStyle: "medium",
              timeStyle: "short",
            })}{" "}
            by CatchKeep {preview.appVersion}. It holds:
          </p>
          <ul className="list-disc pl-5">
            {preview.profiles.map((p) => (
              <li key={p.id}>{described(p)}</li>
            ))}
          </ul>
          <p className={alert}>
            Restoring replaces{" "}
            {profiles === 1 ? "this profile" : "these profiles"} and signs{" "}
            {profiles === 1 ? "it" : "them"} out. Other profiles stay as they
            are.
          </p>
          <div className="flex gap-2">
            <button
              type="button"
              className={primaryButton}
              disabled={restore.isPending}
              onClick={confirm}
            >
              {profiles === 1
                ? "Restore 1 profile"
                : `Restore ${profiles} profiles`}
            </button>
            <button type="button" className={secondaryButton} onClick={reset}>
              Cancel
            </button>
          </div>
        </div>
      )}
    </section>
  );
}
