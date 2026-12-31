import { expect, test } from "vitest";

import { fileName } from "./save";

test("a download's name is read as Go writes it: plain, quoted or encoded", () => {
  expect(fileName("attachment; filename=plans.pdf")).toBe("plans.pdf");
  expect(fileName('attachment; filename="Site plans.pdf"')).toBe("Site plans.pdf");
  expect(fileName("attachment; filename*=utf-8''Devis%20%C3%A9t%C3%A9.pdf")).toBe("Devis été.pdf");
  expect(fileName("attachment")).toBeUndefined();
});
