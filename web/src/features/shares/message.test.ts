import { describe, expect, it } from "vitest";

import i18next from "i18next";

import en from "@/locales/en.json";
import fr from "@/locales/fr.json";

import { message } from "./message";

const i18n = i18next.createInstance();
await i18n.init({ resources: { en: { translation: en }, fr: { translation: fr } }, lng: "en", interpolation: { escapeValue: false } });

const share = { name: "Summer trip 2026.mp4", url: "https://dl.example.com/d/q9Xc", maxDownloads: 1, expiresAt: "2026-12-12T18:00:00Z" };

describe("message", () => {
  it("says what is shared, until when, the link and the password", () => {
    expect(message(share, "maple-river", i18n.getFixedT("en"), "en")).toBe(
      "Summer trip 2026.mp4, 1 download, until Sat, Dec 12\nhttps://dl.example.com/d/q9Xc\nPassword: maple-river",
    );
  });
  it("leaves the password out when there is none, in French too", () => {
    expect(message({ ...share, maxDownloads: null }, "", i18n.getFixedT("fr"), "fr")).toBe(
      "Summer trip 2026.mp4, téléchargements illimités, jusqu'au sam. 12 déc.\nhttps://dl.example.com/d/q9Xc",
    );
  });
});
