import { describe, expect, it } from 'vitest'
import { toCsv } from '@/admin/PayoutsAdmin'
import type { Balance } from '@/api/payouts'

const row = (over: Partial<Balance>): Balance => ({ payee_type: 'seller', payee_id: 'a', name: 'Chez Mama', phone: '+243810000001', currency: 'USD',
  earned_minor: 1500, pending_minor: 800, paid_minor: 500, owed_minor: 1000, orders: 2, ...over })

describe('the payouts spreadsheet', () => {
  it('gives one line per payee and currency, in units', () => {
    expect(toCsv([row({})]).split('\n')).toEqual(['nom;telephone;monnaie;a_payer;en_attente;deja_paye', '"Chez Mama";"\'+243810000001";USD;10.00;8.00;5.00'])
  })

  it('never lets a business name become a formula in the spreadsheet', () => {
    expect(toCsv([row({ name: '=HYPERLINK("x")', phone: '0810' })])).toContain('"\'=HYPERLINK(""x"")"')
  })
})
