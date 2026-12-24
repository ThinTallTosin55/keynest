// Simulated card checks. Everything here runs in the browser only: the API
// receives just "success" or "decline", never card details (DECISIONS.md #5).

/** The one test number that simulates a declined payment. */
export const DECLINE_CARD = '4000000000000002'

export const digitsOnly = (s: string) => s.replace(/\D/g, '')

/** "4242424242424242" -> "4242 4242 4242 4242" (max 19 digits). */
export function formatCardNumber(s: string) {
  return digitsOnly(s).slice(0, 19).replace(/(\d{4})(?=\d)/g, '$1 ')
}

/** "1228" -> "12/28" while typing. */
export function formatExpiry(s: string) {
  const d = digitsOnly(s).slice(0, 4)
  return d.length > 2 ? `${d.slice(0, 2)}/${d.slice(2)}` : d
}

/**
 * Luhn checksum: double every second digit from the right, subtract 9 from
 * results over 9, and the sum must end in 0. It catches typos (one wrong
 * digit, most swapped pairs); it says nothing about whether a card is real.
 */
export function luhnValid(number: string) {
  const d = digitsOnly(number)
  if (d.length < 13 || d.length > 19) return false
  let sum = 0
  for (let i = 0; i < d.length; i++) {
    let n = Number(d[d.length - 1 - i])
    if (i % 2 === 1) {
      n *= 2
      if (n > 9) n -= 9
    }
    sum += n
  }
  return sum % 10 === 0
}

/** MM/YY that is not before the current month. */
export function expiryValid(value: string, now = new Date()) {
  const m = /^(\d{2})\/(\d{2})$/.exec(value)
  if (!m) return false
  const month = Number(m[1])
  const year = 2000 + Number(m[2])
  if (month < 1 || month > 12) return false
  return year > now.getFullYear() || (year === now.getFullYear() && month >= now.getMonth() + 1)
}

export interface CardForm {
  name: string
  number: string
  expiry: string
  cvc: string
}

export function validateCard(c: CardForm): Partial<Record<keyof CardForm, string>> {
  const errors: Partial<Record<keyof CardForm, string>> = {}
  if (c.name.trim().length < 2) errors.name = 'Enter the name on the card.'
  if (!luhnValid(c.number)) errors.number = 'This card number is not valid.'
  if (!expiryValid(c.expiry)) errors.expiry = 'Enter a valid expiry date (MM/YY) that has not passed.'
  if (!/^\d{3,4}$/.test(c.cvc)) errors.cvc = 'CVC is 3 or 4 digits.'
  return errors
}

/** Which simulated result this (already valid) card produces. */
export const simulatedOutcome = (number: string): 'success' | 'decline' =>
  digitsOnly(number) === DECLINE_CARD ? 'decline' : 'success'
