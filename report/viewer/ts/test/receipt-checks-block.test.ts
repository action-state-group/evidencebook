// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom

// actionstate#3457, Sherlock's words for the x-deal-v1 receipt: the order of the
// Checks list, one line that counts the tests of Technical details, what a shared
// copy says it leaves out, and who recorded a payment or a refund.

import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { renderReceipt } from "../src/receipt.js";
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
    if (leg === "payer_observed" && step.money.received)
      step.money.amount = step.money.received;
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

  it("leaves the provider receipt's order as it was: the passed fold first, what was not checked last", async () => {
    const root = document.createElement("div");
    document.body.replaceChildren(root);
    await renderReceipt(
      readFileSync(
        resolve(
          process.cwd(),
          "..",
          "tests",
          "testdata",
          "receipt",
          "mesh-provider-selected.bundle.json",
        ),
        "utf8",
      ),
      root,
    );
    const rows = [
      ...root.querySelectorAll(
        "ul.cv-rcpt-proof:not(.cv-rcpt-proof--folded) > li",
      ),
    ];
    const states = rows.map((r) =>
      r.matches("[data-trust-fold]")
        ? "fold"
        : r.getAttribute("data-check-state"),
    );
    expect(states[0]).toBe("fold");
    expect(states.indexOf("reported")).toBeGreaterThan(0);
    expect(states.lastIndexOf("reported")).toBeLessThan(
      states.indexOf("not_checked"),
    );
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

  it("tells the buyer they paid money back to the seller", async () => {
    const el = await editedDealPage(own(), refund("payer_observed", "buyer"));
    expect(headline(el)).toBe(
      "You recorded paying $40.00 back to the seller. This file holds no record of the seller receiving it.",
    );
    expect(el.textContent).not.toContain("to the buyer.");
  });

  it.each([
    [false, "This file holds no record of the seller receiving it."],
    [true, "You recorded receiving it."],
  ])(
    "on the seller's page, says what the file holds of receiving the buyer's money back (%s)",
    async (received, second) => {
      const el = await editedDealPage(
        fixture("buyer-paid", "keep-copy"),
        (model: any) => {
          // eslint-disable-line @typescript-eslint/no-explicit-any
          const step = model.sealed_steps.find((s: Obj) => s.leg !== null);
          const mine = structuredClone(step);
          refund("payer_observed", "seller")(model);
          step.book = { value: "other", src: step.leg.src };
          if (!received) return;
          mine.record = "ef".repeat(32);
          mine.refund = true;
          mine.reverses = true;
          mine.leg.value.leg = "payee_observed";
          mine.money = { received: structuredClone(mine.money.amount) };
          model.sealed_steps.push(mine);
        },
      );
      expect(headline(el)).toBe(
        `The buyer recorded paying $45.00 back to the seller. ${second}`,
      );
    },
  );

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

const paidPage = (
  edit: (model: any, leg: Obj) => void, // eslint-disable-line @typescript-eslint/no-explicit-any
) =>
  editedDealPage(fixture("buyer-paid", "keep-copy"), (model: any) => {
    // eslint-disable-line @typescript-eslint/no-explicit-any
    model.role = "buyer";
    edit(
      model,
      model.sealed_steps.find((s: Obj) => s.leg !== null),
    );
  });

/** The buyer-paid model with a row of *value* the seller owes, the payment turned into the given record of it or removed. */
const cashback =
  (
    record: "received" | "paid" | "both" | "none",
    role: "buyer" | "seller" = "buyer",
  ) =>
  (model: any, step: Obj): void => {
    // eslint-disable-line @typescript-eslint/no-explicit-any
    model.role = role;
    const row = structuredClone(model.rows[0]);
    row.id = "cashback";
    row.owed_by = "seller";
    // A sum of its own, so the purchase's record is not read as the cashback.
    row.owed.amount_minor = 4000;
    model.rows.push(row);
    const amount = structuredClone(step.money.amount);
    amount.value.value = String(row.owed.amount_minor);
    amount.value.assetCode = row.owed.currency;
    const leg = (side: "buyer" | "seller"): Obj => {
      const s = structuredClone(step);
      s.record = (side === "buyer" ? "ab" : "cd").repeat(32);
      s.book = { value: side === role ? "holder" : "other", src: step.leg.src };
      s.leg.value.leg = side === "buyer" ? "payee_observed" : "payer_observed";
      s.leg.value.status = "settled";
      s.money =
        side === "buyer"
          ? { received: structuredClone(amount) }
          : { amount: structuredClone(amount) };
      return s;
    };
    if (record === "received" || record === "both")
      model.sealed_steps.push(leg("buyer"));
    if (record === "paid" || record === "both")
      model.sealed_steps.push(leg("seller"));
  };

const owesLine = (el: Element): string =>
  el.querySelector('[data-seller-owes="cashback"]')?.textContent ?? "";

describe("money the seller pays the buyer by the deal", () => {
  it.each([
    ["received", "buyer", "the seller pays you", "You recorded receiving it."],
    ["paid", "buyer", "the seller pays you", "The seller recorded paying it."],
    [
      "received",
      "seller",
      "you pay the buyer",
      "The buyer recorded receiving it.",
    ],
    ["paid", "seller", "you pay the buyer", "You recorded paying it."],
    [
      "none",
      "buyer",
      "the seller pays you",
      "Nothing is recorded as paid yet.",
    ],
  ] as const)(
    "says who recorded it (%s, the %s's own page)",
    async (record, role, who, said) => {
      const el = await paidPage(cashback(record, role));
      expect(owesLine(el)).toMatch(
        new RegExp(`^By this deal ${who} \\S+ \\(cashback\\)\\. `, "u"),
      );
      expect(owesLine(el).endsWith(said)).toBe(true);
    },
  );

  it("says both records where the file holds both", async () => {
    const el = await paidPage(cashback("both"));
    expect(owesLine(el)).toContain(
      "You recorded receiving it. The seller recorded paying it.",
    );
  });
});

describe("a balance left", () => {
  const short = (value: string) => (model: any, step: Obj) => {
    // eslint-disable-line @typescript-eslint/no-explicit-any
    step.money.amount.value.value = value;
    model.settled = false;
    model.rows[0].status = "not_due";
  };

  it("says what is not recorded as paid", async () => {
    const el = await paidPage(short("100"));
    expect(el.textContent).toMatch(/\$[\d,.]+ not recorded as paid/u);
  });

  it("says no balance of a term both sides agreed", async () => {
    const el = await paidPage((model: any, step: Obj) => {
      // eslint-disable-line @typescript-eslint/no-explicit-any
      short("100")(model, step);
      model.rows[0].status = "agreed";
    });
    expect(el.textContent).not.toContain("not recorded as paid");
  });

  it("says nothing where the whole sum is recorded", async () => {
    const el = await paidPage(() => {});
    expect(el.textContent).not.toContain("not recorded as paid");
  });
});

describe("a payment and its refund", () => {
  const refunded = (value: string | null) => (model: any, step: Obj) => {
    // eslint-disable-line @typescript-eslint/no-explicit-any
    const back = structuredClone(step);
    back.record = "ef".repeat(32);
    back.refund = true;
    back.reverses = true;
    back.leg.value.leg = "payee_observed";
    back.money = { received: structuredClone(step.money.amount) };
    if (value !== null) back.money.received.value.value = value;
    model.sealed_steps.push(back);
  };

  it("closes with both recorded as settled", async () => {
    const el = await paidPage(refunded(null));
    expect(el.textContent).toContain(
      "The payment and its refund are recorded as settled; this page checks no payment proof.",
    );
  });

  // The seller's copy: the seller paid the refund, so only the seller's own settled record of it closes the page as one.
  const sellersRefund =
    (book: "holder" | "other", status: string) => (model: any, step: Obj) => {
      // eslint-disable-line @typescript-eslint/no-explicit-any
      model.role = "seller";
      step.leg.value.leg = "payee_observed";
      step.money = { received: structuredClone(step.money.amount) };
      const back = structuredClone(step);
      back.record = "ef".repeat(32);
      back.refund = true;
      back.reverses = true;
      back.book = { value: book, src: step.leg.src };
      back.leg.value.leg =
        book === "holder" ? "payer_observed" : "payee_observed";
      back.leg.value.status = status;
      back.money =
        book === "holder"
          ? { amount: structuredClone(step.money.received) }
          : { received: structuredClone(step.money.received) };
      model.sealed_steps.push(back);
    };
  const note = (el: HTMLElement) =>
    el.querySelector('[data-surface="payment-note"]')?.textContent;

  it.each([
    [
      "its own, settled",
      "holder",
      "settled",
      " The payment and its refund are recorded as settled; this page checks no payment proof.",
    ],
    [
      "its own, pending",
      "holder",
      "pending",
      " The payment is recorded as settled; this page checks no payment proof.",
    ],
    [
      "its own, failed",
      "holder",
      "failed",
      " The payment is recorded as settled; this page checks no payment proof.",
    ],
    [
      "the buyer's record only",
      "other",
      "settled",
      " The payment is recorded as settled; this page checks no payment proof.",
    ],
  ] as const)(
    "closes the seller's copy by the refund record it holds (%s)",
    async (_, book, status, line) => {
      const el = await paidPage(sellersRefund(book, status));
      expect(note(el)).toBe(line);
    },
  );

  it.each([
    [
      null,
      /^Payment recorded and refunded: the buyer recorded receiving \S+ back\.$/u,
    ],
    ["100", /^Payment recorded; the buyer recorded receiving \S+ back\.$/u],
  ])("says it on a shared copy (%s)", async (value, line) => {
    const el = await editedDealPage(
      fixture("shop-unsigned", "seller-shared"),
      (model: any) => {
        // eslint-disable-line @typescript-eslint/no-explicit-any
        const step = model.sealed_steps.find((s: Obj) => s.leg !== null);
        refunded(value)(model, {
          ...step,
          money: { amount: step.money.received },
        });
        model.sealed_steps.at(-1).book = {
          value: "other",
          src: step.leg.src,
        };
      },
    );
    expect(headline(el)).toMatch(line);
  });
});

describe("the step that records a cashback", () => {
  it("says a cashback paid and received in cash was in cash", async () => {
    const el = await paidPage((model: any, step: Obj) => {
      // eslint-disable-line @typescript-eslint/no-explicit-any
      cashback("both")(model, step);
      for (const s of model.sealed_steps.filter((x: Obj) => x.leg !== null))
        if (s.record !== step.record)
          s.leg.value.payment_ref = { type: "x-deal-v1.cash", value: "" };
    });
    expect(el.textContent).toMatch(
      /You recorded receiving \S+ in cash \(cashback\)/u,
    );
    expect(el.textContent).toMatch(
      /The seller recorded paying \S+ in cash \(cashback\)/u,
    );
  });

  it("is not worded as a payment for the purchase", async () => {
    const el = await paidPage(cashback("both"));
    expect(el.textContent).toMatch(/You recorded receiving \S+ \(cashback\)/u);
    expect(el.textContent).toMatch(
      /The seller recorded paying \S+ \(cashback\)/u,
    );
  });
});

// A refund's or a remedy's settle among the records a term rests on (#3473).
describe("a leg that gives money back", () => {
  // Sealed samples (tests/testdata/deal-v1/refund-leg): each row lists a seller's refund among what it rests on.
  it.each([
    ["not-checked-buyer-keep", 3, 1],
    ["not-checked-buyer-shared", 3, 1],
    ["old-remedy-buyer-keep", 1, 0],
    ["old-remedy-buyer-shared", 1, 0],
    ["old-states-row-buyer-keep", 1, 0],
    ["old-states-row-buyer-shared", 1, 0],
  ])(
    "marks only a refund the payment check did not read (%s)",
    async (name, rows, marks) => {
      const el = await editedDealPage(
        {
          name,
          bundle: () => read("refund-leg", `${name}.bundle.json`),
          report: () => ({}),
        },
        () => {},
      );
      const basis = [...el.querySelectorAll("li[data-basis]")];
      expect(basis).toHaveLength(rows);
      expect(
        basis.filter((li) => li.querySelector("[data-not-checked]")),
      ).toHaveLength(marks);
      expect(el.textContent).toContain(
        "The seller recorded refunding $45.00 to the buyer.",
      );
    },
  );

  it.each(["reverses", "remedy_for"])(
    "is not read as a payment of the row (%s)",
    async (member) => {
      const bundle = read("cash", "cash-one.bundle.json") as Obj;
      const relied = bundle["extensions"]["x-deal-v1"]["book"]["relied_on"];
      for (const entry of Object.values(relied) as Obj[])
        if (entry["record"].settlement)
          entry["payload"].body[member] = "ab".repeat(32);
      let legs = -1;
      await editedDealPage(
        { ...fixture("cash", "cash-one"), bundle: () => bundle },
        (model: any) => {
          // eslint-disable-line @typescript-eslint/no-explicit-any
          legs = model.rows.flatMap((r: Obj) => r.legs).length;
        },
      );
      expect(legs).toBe(0);
    },
  );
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
