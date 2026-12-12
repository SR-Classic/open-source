/*
===========================================================================

gold-digits.ts - how a gold amount is written where the original prints bare digits

Port-only, not native (the server's SRO_SR_CLASSIC_GROUPED_GOLD). The
original groups the digits of some gold readouts with commas (the
inventory's money control 597F70, the stall network's commission 755960,
the job reward 75D5C0) and prints others with a plain "%d" or "%I64d" (the
shop's buy row 6BD2FD, a cargo's total 6A8240, a gold heap's label
86E740, the party's share 7511C0). With the shard's rule every drawn gold
amount is grouped; off, each place writes what it wrote before.

Only the drawn text changes. Amounts sent and stored stay numbers, and an
entry field keeps its plain digits.

===========================================================================
*/

/*
================
goldDigits

The amount as text: bare decimal digits, or with a comma every three
digits when the shard groups gold. A value that is not a whole number is
returned as it is, so a missing amount stays empty.
================
*/
export function goldDigits( value: string | number | bigint, grouped: boolean ): string {
	const text = String( value );
	if ( !grouped || !/^[-+]?\d+$/.test( text ) ) return text;
	return text.replace( /\B(?=(\d{3})+(?!\d))/g, "," );
}
