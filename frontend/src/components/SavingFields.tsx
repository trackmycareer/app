import { TextInput } from "@/components/TextInput";
import { Select } from "@/components/Select";
import { CurrencyAutocomplete } from "@/components/CurrencyAutocomplete";
import type { SavingPeriod } from "@/types";

interface SavingFieldsProps {
  ids: { hint: string; amount: string; currency: string };
  amount: string;
  currency: string;
  period: SavingPeriod;
  amountError: string;
  currencyError: string;
  onAmountChange: (value: string) => void;
  onCurrencyChange: (value: string) => void;
  onPeriodChange: (value: SavingPeriod) => void;
}

export function SavingFields({
  ids,
  amount,
  currency,
  period,
  amountError,
  currencyError,
  onAmountChange,
  onCurrencyChange,
  onPeriodChange,
}: SavingFieldsProps) {
  return (
    <fieldset>
      <legend className="mb-1.5 text-sm font-medium text-[var(--text-secondary)]">
        Cost saving
      </legend>
      <p id={ids.hint} className="mb-3 text-xs text-[var(--text-secondary)]">
        Optional. Use the figure you would quote in a review.
      </p>
      <div className="grid grid-cols-1 gap-4 sm:grid-cols-3 sm:items-start">
        <TextInput
          id={ids.amount}
          label="Amount saved"
          type="text"
          inputMode="decimal"
          aria-describedby={ids.hint}
          value={amount}
          onChange={(e) => onAmountChange(e.target.value)}
          error={amountError}
        />
        <CurrencyAutocomplete
          id={ids.currency}
          label="Currency"
          value={currency}
          onChange={onCurrencyChange}
          error={currencyError}
        />
        <Select
          label="How often"
          value={period}
          onChange={(e) => onPeriodChange(e.target.value as SavingPeriod)}
        >
          <option value="one_off">One-off</option>
          <option value="annual">Per year</option>
        </Select>
      </div>
    </fieldset>
  );
}
