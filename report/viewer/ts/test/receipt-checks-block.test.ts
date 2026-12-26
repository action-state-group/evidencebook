// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom

// actionstate#3457, Sherlock's words for the x-deal-v1 receipt: the order of the
// Checks list, one line that counts the tests of Technical details, what a shared
// copy says it leaves out, and who recorded a payment or a refund.

import { describe, expect, it } from "vitest";
import {
  drawPage,
  editedDealPage,
  read,
} from "./helpers/receipt-deal-v1-pages.js";

type Obj = Record<string, any>; // eslint-disable-line @typescript-eslint/no-explicit-any

const fixture = (dir: string, name: string) => ({
  name: `${dir}/${name}`,
  bundle: () => read(dir, `${name}.bundle.json`),
  report: () => read(dir, `${name}.verify.json`),
});
const own = () => fixture("shop-unsigned", "seller");
const shared = () => fixture("shop-unsigned", "seller-shared");

const headline = (el: Element): string =>
  el.querySelector("[data-headline]")?.textContent ?? "";

/** The seller's model with its payment step turned into a settled refund of the given leg. */
const refund =
  (leg: "payer_observed" | "payee_observed", role: "seller" | "buyer") =>
  (model: any): void => {
    // eslint-disable-line @typescript-eslint/no-explicit-any
    model.role = role;
    const step = model.sealed_steps.find((s: Obj) => s.leg !== null);
    step.refund = true;
    step.reverses = true;
    step.leg.value.leg = leg;
    if (leg === "payer_observed") step.money.amount = step.money.received;
  };

describe("the Checks list", () => {
  it("draws every failed and not-checked line above the fold of what passed, which names no number", async () => {
    const el = await drawPage(own(), null);
    const rows = [
      ...el.querySelectorAll(
        '[data-surface="proof"] ul.cv-rcpt-proof:not(.cv-rcpt-proof--folded) > li, ul.cv-rcpt-proof:not(.cv-rcpt-proof--folded) > li',
      ),
    ];
    const at = rows.findIndex((r) => r.matches("[data-trust-fold]"));
    expect(at).toBeGreaterThan(0);
    const after = rows
      .slice(at)
      .map((r) => r.getAttribute("data-check-state"))
      .filter((s) => s === "failed" || s === "not_checked");
    expect(after).toEqual([]);
    expect(
      el.querySelector('[data-trust-fold="passed"] [data-pill]')?.textContent,
    ).toBe("✓ Checks that passed");
  });

  it("counts the listed tests in one line that adds up to the rows", async () => {
    for (const [f, line] of [
      [own(), "11 tests: 5 passed, 3 not checked here, 3 not in this file."],
      [shared(), "11 tests: 5 passed, 2 not checked here, 4 not in this file."],
    ] as const) {
      const el = await drawPage(f, null);
      const said = el.querySelector("[data-tests-line]")?.textContent ?? "";
      expect(said).toBe(line);
      const [total, ...parts] = (said.match(/\d+/gu) ?? []).map(Number);
      expect(parts.reduce((a, b) => a + b, 0)).toBe(total);
      expect(
        el.querySelectorAll("[data-technical-details] li[data-rung]"),
      ).toHaveLength(total!);
      expect(el.querySelector('[data-total="run"]')).toBeNull();
      document.body.replaceChildren();
    }
  });

  it("asks for a cited record only where one is missing", async () => {
    const el = await drawPage(own(), null);
    expect(el.textContent).not.toContain("Ask for the cited record");
  });
});

describe("what a copy says about itself", () => {
  it("says whose file a shared copy is from and what it leaves out", async () => {
    const el = await drawPage(shared(), null);
    expect(el.textContent).toContain(
      "A shared copy from the seller's file. It leaves out names, payees and contact details.",
    );
    expect(el.textContent).not.toContain("lists nothing as left out");
  });

  it("names no adjudicator where there is none", async () => {
    const el = await drawPage(own(), null);
    expect(el.textContent).toContain("About the money");
    expect(el.textContent).not.toContain("About the adjudicator");
  });
});

describe("a refund only one side recorded", () => {
  it("says the seller's own record of paying it, on the seller's page", async () => {
    const el = await editedDealPage(own(), refund("payer_observed", "seller"));
    expect(headline(el)).toBe(
      "You recorded refunding the buyer $40.00. This file holds no record of the buyer receiving it.",
    );
    expect(el.textContent).toContain(
      "You recorded refunding $40.00 to the buyer.",
    );
  });

  it("says the buyer's own record of receiving it, on the buyer's page", async () => {
    const el = await editedDealPage(own(), refund("payee_observed", "buyer"));
    expect(headline(el)).toBe(
      "You recorded receiving $40.00 back. This file holds no record of the seller paying it.",
    );
    expect(el.textContent).toContain("You recorded receiving a $40.00 refund.");
  });

  it("keeps the status in the line, and no such headline, for a refund not settled", async () => {
    const el = await editedDealPage(own(), (model: any) => {
      refund("payer_observed", "seller")(model);
      model.sealed_steps.find((s: Obj) => s.reverses).leg.value.status =
        "failed";
    });
    expect(el.textContent).toContain("Refund recorded as failed: $40.00");
    expect(headline(el)).not.toContain("refunding the buyer");
  });
});

describe("a payment the file also records as refunded", () => {
  it.each([
    ["all of it", null, "Recorded as refunded in full"],
    ["part of it", "1500", "$15.00 recorded as refunded"],
  ])(
    "says %s under the amount, and the buyer's two records in one line",
    async (_, value, under) => {
      const el = await editedDealPage(
        fixture("buyer-paid", "keep-copy"),
        (model: any) => {
          // eslint-disable-line @typescript-eslint/no-explicit-any
          model.role = "buyer";
          const paid = model.sealed_steps.find((s: Obj) => s.leg !== null);
          const back = structuredClone(paid);
          back.record = "ab".repeat(32);
          back.refund = true;
          back.reverses = true;
          back.leg.value.leg = "payee_observed";
          back.money.received = structuredClone(paid.money.amount);
          if (value !== null) back.money.received.value.value = value;
          model.sealed_steps.push(back);
        },
      );
      expect(el.textContent).toContain(under);
      expect(headline(el)).toMatch(
        /^Payment recorded; you recorded receiving \S+ back\.$/u,
      );
    },
  );
});

describe("the side the records are from", () => {
  it("is named on a shared copy in place of 'the holder'", async () => {
    const el = await drawPage(shared(), "page");
    const said = [...el.querySelectorAll('[data-src="pack"]')]
      .map((n) => n.textContent)
      .join(" ");
    expect(said).toContain("the seller");
    expect(said).not.toMatch(/the holder/iu);
  });
});

describe("a payment step from the other side's records", () => {
  it.each([
    ["settled", /The buyer recorded paying \S+/u],
    ["failed", /The buyer recorded a payment of .+ as failed/u],
  ])("names the side that recorded it (%s)", async (status, line) => {
    const el = await editedDealPage(
      fixture("buyer-paid", "keep-copy"),
      (model: any) => {
        // eslint-disable-line @typescript-eslint/no-explicit-any
        model.role = "seller";
        const step = model.sealed_steps.find((s: Obj) => s.leg !== null);
        step.book = { value: "other", src: step.leg.src };
        step.leg.value.status = status;
      },
    );
    expect(el.textContent).toMatch(line);
  });
});
