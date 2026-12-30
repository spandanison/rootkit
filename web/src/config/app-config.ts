import { t } from "@/i18n";

import packageJson from "../../package.json";

const currentYear = new Date().getFullYear();

export const APP_CONFIG = {
  name: "RootKit",
  version: packageJson.version,
  copyright: `© ${currentYear}, RootKit.`,
  meta: {
    title: t("RootKit — Autonomous Security Console"),
    description: t("Give a target. RootKit sets up the agents, scopes the target and reports back."),
  },
};
