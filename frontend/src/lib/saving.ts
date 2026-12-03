import type { SavingPeriod } from "@/types";

// 100,000,000,000 in major units, the largest saving the forms accept. The API
// allows ten times more, so this always fails on the client first.
export const MAX_SAVING_MINOR = 100_000_000_000 * 100;

const CURRENCY_PATTERN = /^[A-Za-z]{3}$/;

// Accepts "12000", "12,000" and "12,000.50". Parsed from the string rather than
// through floating point so that "1.005" cannot drift by a penny.
const AMOUNT_PATTERN = /^(\d+|\d{1,3}(,\d{3})+)(\.\d{1,2})?$/;

export function parseAmountToMinor(text: string): number | null {
  if (!AMOUNT_PATTERN.test(text)) return null;
  const [whole, fraction = ""] = text.replace(/,/g, "").split(".");
  const minor = Number(whole) * 100 + Number(fraction.padEnd(2, "0"));
  return Number.isSafeInteger(minor) ? minor : null;
}

export interface SavingPayload {
  saving_minor: number | null;
  saving_currency: string | null;
  saving_period: SavingPeriod | null;
}

export interface SavingCheck {
  payload: SavingPayload;
  amountError: string;
  currencyError: string;
}

export const NO_SAVING: SavingPayload = {
  saving_minor: null,
  saving_currency: null,
  saving_period: null,
};

// The amount is optional, but anything entered must be a valid figure above zero.
// The currency only matters once there is an amount to attach it to.
export function checkSaving(amountText: string, currencyText: string, period: SavingPeriod) {
  const amount = amountText.trim();
  const currency = currencyText.trim();
  const result: SavingCheck = { payload: NO_SAVING, amountError: "", currencyError: "" };
  if (!amount) return result;

  const minor = parseAmountToMinor(amount);
  if (minor === null) {
    result.amountError = "Enter an amount such as 12000 or 12,000.50.";
  } else if (minor < 1) {
    result.amountError = "Enter an amount greater than 0.";
  } else if (minor > MAX_SAVING_MINOR) {
    result.amountError = "Enter an amount of 100,000,000,000 or less.";
  }
  if (!CURRENCY_PATTERN.test(currency)) {
    result.currencyError = "Enter a 3-letter currency code, such as GBP.";
  }
  if (minor !== null && !result.amountError && !result.currencyError) {
    result.payload = {
      saving_minor: minor,
      saving_currency: currency.toUpperCase(),
      saving_period: period,
    };
  }
  return result;
}
