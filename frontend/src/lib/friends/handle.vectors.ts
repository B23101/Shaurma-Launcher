export const HANDLE_VECTORS: Array<[string, string]> = [
  ['bob', 'bob'], ['  @Bob_4821 ', 'bob_4821'], ['@@bob', ''], ['ab', ''],
  ['a'.repeat(32), 'a'.repeat(32)], ['a'.repeat(33), ''],
  ['bo..b', ''], ['bo__b', ''], ['.bob', ''], ['bob.', ''], ['_bob', ''], ['bob_', ''],
  ['b.o_b', 'b.o_b'], ['bob-1', ''], ['боб', ''], ['bob smith', ''], ['', ''],
]
