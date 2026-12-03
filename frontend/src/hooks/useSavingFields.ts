import { useCallback, useState } from "react";
import { checkSaving, NO_SAVING } from "@/lib/saving";
import type { SavingPayload } from "@/lib/saving";
import { minorToMajor } from "@/lib/money";
import type { SavingPeriod, Win } from "@/types";

export type SavingValidation =
  | { ok: true; payload: SavingPayload }
  | { ok: false; focusId: string };

// Form state for the cost saving fields, shared by the full win form and the
// quick-add panel so both validate a saving the same way. idPrefix keeps the
// element ids unique if both ever render on one page.
export function useSavingFields(idPrefix: string) {
  const [amount, setAmount] = useState("");
  const [currency, setCurrency] = useState("GBP");
  const [period, setPeriod] = useState<SavingPeriod>("one_off");
  const [amountError, setAmountError] = useState("");
  const [currencyError, setCurrencyError] = useState("");

  const ids = {
    hint: `${idPrefix}-saving-hint`,
    amount: `${idPrefix}-saving-amount`,
    currency: `${idPrefix}-saving-currency`,
  };

  const populate = useCallback((win: Win) => {
    if (win.saving_minor != null) setAmount(String(minorToMajor(win.saving_minor)));
    setCurrency(win.saving_currency ?? "GBP");
    setPeriod(win.saving_period ?? "one_off");
  }, []);

  const reset = useCallback(() => {
    setAmount("");
    setCurrency("GBP");
    setPeriod("one_off");
    setAmountError("");
    setCurrencyError("");
  }, []);

  // A saving only applies to cost saving wins, so anything else sends nulls and
  // never shows an error for fields the user cannot see.
  const validate = useCallback(
    (isCostSaving: boolean): SavingValidation => {
      if (!isCostSaving) {
        setAmountError("");
        setCurrencyError("");
        return { ok: true, payload: NO_SAVING };
      }
      const check = checkSaving(amount, currency, period);
      setAmountError(check.amountError);
      setCurrencyError(check.currencyError);
      if (check.amountError) return { ok: false, focusId: ids.amount };
      if (check.currencyError) return { ok: false, focusId: ids.currency };
      return { ok: true, payload: check.payload };
    },
    [amount, currency, period, ids.amount, ids.currency],
  );

  const fieldProps = {
    ids,
    amount,
    currency,
    period,
    amountError,
    currencyError,
    onAmountChange: (value: string) => {
      setAmount(value);
      setAmountError("");
    },
    onCurrencyChange: (value: string) => {
      setCurrency(value);
      setCurrencyError("");
    },
    onPeriodChange: setPeriod,
  };

  return { fieldProps, populate, reset, validate };
}
