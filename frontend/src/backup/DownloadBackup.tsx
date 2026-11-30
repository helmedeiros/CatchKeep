import { useHost } from "../session/useSession";
import { secondaryButton } from "../ui/styles";

const privacy =
  "It holds personal data and a scrambled copy of each PIN, so keep it somewhere private.";

/** For the signed-in trainer: save a backup of their own data. */
export function DownloadMyBackup() {
  return (
    <section aria-label="Backup" className="flex flex-col gap-2 text-sm">
      <a
        href="/api/v1/backup"
        download
        className={`${secondaryButton} self-start`}
      >
        Download my backup
      </a>
      <p className="text-xs text-muted">
        A .catchkeep file with your Pokémon, rules, teams and history. {privacy}
      </p>
    </section>
  );
}

/** On the computer running CatchKeep: save a backup of every profile. */
export function DownloadAllBackup() {
  const host = useHost();
  if (!host.data?.admin) return null;
  return (
    <section
      aria-label="Back up every profile"
      className="mt-3 flex flex-col gap-2 border-t border-line pt-3 text-sm"
    >
      <a
        href="/api/v1/backup?scope=all"
        download
        className={`${secondaryButton} self-start`}
      >
        Download a backup of every profile
      </a>
      <p className="text-xs text-muted">
        Sign-ins and the sign-in log are left out. {privacy}
      </p>
    </section>
  );
}
